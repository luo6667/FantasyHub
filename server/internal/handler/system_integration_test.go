package handler_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"github.com/luo6667/fantasy-hub/server/internal/model"
	"github.com/luo6667/fantasy-hub/server/internal/mq"
	"github.com/luo6667/fantasy-hub/server/internal/service"
	"github.com/luo6667/fantasy-hub/server/internal/ws"
)

func TestSystemSyncStatusAndProjectedGlobalSearch(t *testing.T) {
	f := newWorkspaceFixture(t, nil)
	bookmark := seededBookmark(f.now.Add(-time.Hour), model.PurposeLearn, "RAG Bookmark")
	saveRow(t, f.repos.Bookmarks, bookmark)
	saveRow(t, f.repos.Bookmarks, model.Bookmark{URL: "https://example.com/other", EnrichStatus: model.EnrichStatusPending})
	doc := model.KBDocument{
		ID: uuid.New(), Title: "RAG Handbook", SourceType: model.SourceTypeMarkdown, Status: model.DocStatusReady,
		UpdatedAt: f.now.Add(-30 * time.Minute),
	}
	saveRow(t, f.repos.Documents, doc)
	saveRow(t, f.repos.Documents, model.KBDocument{Title: "Unrelated", Status: model.DocStatusParsing})
	pr := model.GitHubPR{
		ID: uuid.New(), Title: "Improve retrieval", RepoFullName: "owner/rag-api",
		URL: "https://github.com/owner/rag-api/pull/1", GitHubUpdatedAt: f.now,
	}
	saveRow(t, f.repos.PullRequests, pr)
	finished := f.now.Add(-2 * time.Minute)
	saveRow(t, f.repos.JobRuns, model.JobRun{JobType: "pr.sync", Status: model.JobStatusSucceeded, FinishedAt: &finished})
	saveRow(t, f.repos.JobRuns, model.JobRun{JobType: "kb.ingest", Status: model.JobStatusRunning})

	assertJSON(t, callWorkspace(f.router, http.MethodGet, "/api/system/sync-status", ""),
		`{"code":0,"data":{"percent":60,"state":"syncing","last_synced_at":"2026-12-26T11:58:00+08:00","last_synced_human":"2分钟前","active_jobs":1},"msg":"ok"}`)
	assertJSON(t, callWorkspace(f.router, http.MethodGet, "/api/system/search?q=RaG", ""),
		fmt.Sprintf(`{"code":0,"data":{"bookmarks":[{"id":%q,"title":"RAG Bookmark","url":%q}],"documents":[{"id":%q,"title":"RAG Handbook","source_type":"markdown"}],"prs":[{"id":%q,"title":"Improve retrieval","repo_full_name":"owner/rag-api","url":%q}]},"msg":"ok"}`,
			bookmark.ID.String(), bookmark.URL, doc.ID.String(), pr.ID.String(), pr.URL))
}

func TestCatchUpQueuesOnceAndRemindsOnlyConnectedWorkbench(t *testing.T) {
	f := newWorkspaceFixture(t, nil)
	saveRow(t, f.repos.ReviewCards, model.ReviewCard{NextReviewAt: f.now.Add(-time.Minute)})
	saveRow(t, f.repos.ReviewCards, model.ReviewCard{NextReviewAt: f.now})
	saveRow(t, f.repos.ReviewCards, model.ReviewCard{NextReviewAt: f.now.Add(time.Minute)})
	initial := parseWorkspaceResponse[service.CatchUpResult](t, callWorkspace(f.router, http.MethodPost, "/api/system/catch-up", ""), 200, 0)
	if !slices.Equal(initial.Triggered, []mq.EventType{mq.PRSync, mq.ReportWeekly}) || initial.DueReviewCount != 2 {
		t.Fatalf("startup catch-up returned %+v", initial)
	}
	tasks := f.broker.tasks()
	if len(tasks) != 2 || tasks[0].EventType != mq.PRSync || tasks[1].DedupeKey != "report:2026-W52" {
		t.Fatalf("unexpected startup publications: %+v", tasks)
	}
	var weekly map[string]string
	if err := json.Unmarshal(tasks[1].Payload, &weekly); err != nil || weekly["issue_key"] != "2026-W52" {
		t.Errorf("weekly task payload=%s, err=%v", tasks[1].Payload, err)
	}
	server := httptest.NewServer(f.router)
	t.Cleanup(server.Close)
	events := connectWorkspace(t, server.URL)
	assertJSON(t, callWorkspace(f.router, http.MethodPost, "/api/system/catch-up", ""),
		`{"code":0,"data":{"triggered":[],"due_review_count":2},"msg":"ok"}`)
	got := readWorkspaceEvent(t, events)
	if got.Type != ws.ReviewDue || got.TS.IsZero() || string(got.Data) != `{"due_count":2}` {
		t.Errorf("review event=%+v", got)
	}
	assertJSON(t, callWorkspace(f.router, http.MethodPost, "/api/system/catch-up", ""),
		`{"code":0,"data":{"triggered":[],"due_review_count":2},"msg":"ok"}`)
	if count, err := f.hub.Broadcast(ws.BookmarkReady, ws.BookmarkReadyData{BookmarkID: uuid.New(), Status: model.EnrichStatusReady}); err != nil || count != 1 {
		t.Fatalf("bookmark event recipients=%d, err=%v", count, err)
	}
	if got := readWorkspaceEvent(t, events); got.Type != ws.BookmarkReady {
		t.Errorf("unexpected notification after repeated catch-up: %+v", got)
	}
	if len(f.broker.tasks()) != 2 {
		t.Error("repeat catch-up published duplicate jobs")
	}
}

func TestCatchUpUsesJobAndWeeklyReportHistory(t *testing.T) {
	f := newWorkspaceFixture(t, nil)
	saveRow(t, f.repos.JobRuns, model.JobRun{
		JobType: "pr.sync", Status: model.JobStatusSucceeded, CreatedAt: f.now.Add(-15 * time.Minute),
	})
	saveRow(t, f.repos.Reports, model.WeeklyReport{IssueKey: "2026-W52", Status: model.ReportStatusReady})
	assertJSON(t, callWorkspace(f.router, http.MethodPost, "/api/system/catch-up", ""),
		`{"code":0,"data":{"triggered":[],"due_review_count":0},"msg":"ok"}`)
	if len(f.broker.tasks()) != 0 {
		t.Error("catch-up queued fresh work")
	}
}

func TestCatchUpRestartsAnUnfinishedReportWhenNoJobIsActive(t *testing.T) {
	f := newWorkspaceFixture(t, nil)
	saveRow(t, f.repos.JobRuns, model.JobRun{
		JobType: "pr.sync", Status: model.JobStatusSucceeded, CreatedAt: f.now,
	})
	saveRow(t, f.repos.Reports, model.WeeklyReport{IssueKey: "2026-W52", Status: model.ReportStatusGenerating})
	assertJSON(t, callWorkspace(f.router, http.MethodPost, "/api/system/catch-up", ""),
		`{"code":0,"data":{"triggered":["report.weekly"],"due_review_count":0},"msg":"ok"}`)
	tasks := f.broker.tasks()
	if len(tasks) != 1 || tasks[0].EventType != mq.ReportWeekly || tasks[0].DedupeKey != "report:2026-W52" {
		t.Fatalf("expected one recovery job for the unfinished report, got %+v", tasks)
	}
}

func TestCatchUpRetriesUnpublishedWorkAfterFailure(t *testing.T) {
	f := newWorkspaceFixture(t, nil)
	f.broker.err = errors.New("broker unavailable")
	parseWorkspaceResponse[any](t, callWorkspace(f.router, http.MethodPost, "/api/system/catch-up", ""), 503, 50301)
	f.broker.err = nil
	assertJSON(t, callWorkspace(f.router, http.MethodPost, "/api/system/catch-up", ""),
		`{"code":0,"data":{"triggered":["pr.sync","report.weekly"],"due_review_count":0},"msg":"ok"}`)
	jobs, err := f.repos.JobRuns.List(context.Background())
	if err != nil || len(jobs) != 4 || len(f.broker.tasks()) != 2 {
		t.Errorf("job ledger=%+v, publications=%d, err=%v", jobs, len(f.broker.tasks()), err)
	}
}

func TestCatchUpConcurrentRequestsClaimEachJobOnce(t *testing.T) {
	f := newWorkspaceFixture(t, nil)
	const requests = 8
	start := make(chan struct{})
	results := make(chan *httptest.ResponseRecorder, requests)
	for range requests {
		go func() {
			<-start
			results <- callWorkspace(f.router, http.MethodPost, "/api/system/catch-up", "")
		}()
	}
	close(start)
	triggered := 0
	for range requests {
		result := parseWorkspaceResponse[service.CatchUpResult](t, <-results, 200, 0)
		triggered += len(result.Triggered)
	}
	if triggered != 2 || len(f.broker.tasks()) != 2 {
		t.Errorf("concurrent catch-up reported %d triggers and published %d jobs", triggered, len(f.broker.tasks()))
	}
}

func TestWebSocketInvalidHandshakesKeepHTTPEnvelope(t *testing.T) {
	f := newWorkspaceFixture(t, nil)
	rec := callWorkspace(f.router, http.MethodGet, "/api/ws", "")
	parseWorkspaceResponse[any](t, rec, 400, 40001)

	server := httptest.NewServer(f.router)
	defer server.Close()
	conn, response, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http")+"/api/ws",
		http.Header{"Origin": {"https://unlisted.example"}})
	if conn != nil {
		defer conn.Close()
	}
	if err == nil || response == nil || response.StatusCode != http.StatusForbidden {
		t.Fatalf("WebSocket origin rejection: status=%v, err=%v", response, err)
	}
	defer response.Body.Close()
	var envelope apiResult[any]
	if err := json.NewDecoder(response.Body).Decode(&envelope); err != nil || envelope.Code != 40001 {
		t.Errorf("invalid handshake envelope=%+v, err=%v", envelope, err)
	}
}

type realtimeEvent struct {
	Type ws.EventType    `json:"type"`
	TS   time.Time       `json:"ts"`
	Data json.RawMessage `json:"data"`
}

func connectWorkspace(t *testing.T, serverURL string) <-chan realtimeEvent {
	t.Helper()
	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(serverURL, "http")+"/api/ws",
		http.Header{"Origin": {"http://localhost:5173"}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	if err := conn.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	pong := make(chan struct{}, 1)
	conn.SetPongHandler(func(string) error { pong <- struct{}{}; return nil })
	events := make(chan realtimeEvent, 8)
	go func() {
		defer close(events)
		for {
			var event realtimeEvent
			if err := conn.ReadJSON(&event); err != nil {
				return
			}
			events <- event
		}
	}()
	// A handled ping means the server has registered this connection.
	if err := conn.WriteControl(websocket.PingMessage, []byte("ready"), time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	select {
	case <-pong:
	case <-time.After(5 * time.Second):
		t.Fatal("WebSocket did not answer the test ping")
	}
	return events
}

func readWorkspaceEvent(t *testing.T, events <-chan realtimeEvent) realtimeEvent {
	t.Helper()
	select {
	case event, ok := <-events:
		if !ok {
			t.Fatal("WebSocket closed without the expected event")
		}
		return event
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for WebSocket event")
		return realtimeEvent{}
	}
}
