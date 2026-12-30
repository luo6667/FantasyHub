package service_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/luo6667/fantasy-hub/server/internal/handler"
	"github.com/luo6667/fantasy-hub/server/internal/model"
	"github.com/luo6667/fantasy-hub/server/internal/mq"
	"github.com/luo6667/fantasy-hub/server/internal/service"
	"github.com/luo6667/fantasy-hub/server/internal/ws"
)

type wireWorkspaceEvent struct {
	Type string          `json:"type"`
	TS   time.Time       `json:"ts"`
	Data json.RawMessage `json:"data"`
}

func connectWorkerEvents(t *testing.T, serverURL string) <-chan []byte {
	t.Helper()
	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(serverURL, "http")+"/api/ws", nil)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	t.Cleanup(func() {
		close(done)
		_ = conn.Close()
	})
	if err := conn.SetReadDeadline(time.Now().Add(15 * time.Second)); err != nil {
		t.Fatal(err)
	}
	pong := make(chan struct{}, 1)
	conn.SetPongHandler(func(string) error { pong <- struct{}{}; return nil })
	received := make(chan []byte, 16)
	go func() {
		defer close(received)
		for {
			_, raw, err := conn.ReadMessage()
			if err != nil {
				return
			}
			select {
			case received <- raw:
			case <-done:
				return
			}
		}
	}()
	if err := conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	select {
	case <-pong:
	case <-time.After(5 * time.Second):
		t.Fatal("WebSocket subscription did not respond to ping")
	}
	return received
}

func expectWorkerEvent(t *testing.T, received <-chan []byte, name, payload string) {
	t.Helper()
	select {
	case wire, ok := <-received:
		if !ok {
			t.Fatalf("WebSocket closed before %s", name)
		}
		decoder := json.NewDecoder(bytes.NewReader(wire))
		decoder.DisallowUnknownFields()
		var event wireWorkspaceEvent
		if err := decoder.Decode(&event); err != nil || event.Type != name || event.TS.IsZero() {
			t.Fatalf("WebSocket event %s, want %s with RFC3339 timestamp (decode error %v)", wire, name, err)
		}
		var got, want any
		if err := json.Unmarshal([]byte(payload), &want); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(event.Data, &got); err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("%s data = %s, want %s", name, event.Data, payload)
		}
	case <-time.After(5 * time.Second):
		t.Fatalf("timed out waiting for %s", name)
	}
}

func TestWorkspacePublishesContractEventsFromMockJobs(t *testing.T) {
	ctx := context.Background()
	w, publisher, ledger := fixtureWorkers()
	hub := ws.NewHub(nil)
	t.Cleanup(hub.Close)
	w.Events = hub
	w.PRs = workerPR{service.ObservedPR{
		Row: model.GitHubPR{RepoFullName: "example/project", PRNumber: 4, Title: "Improve retrieval",
			State: model.PRStateOpen, ReviewState: model.PRReviewStateChangesRequested},
		Activities: []service.PRActivity{
			{Kind: service.PRActivityChangesRequested, Author: "maintainer", OccurredAt: w.Now().Add(-time.Minute)},
		},
	}}
	bookmarks := service.NewBookmarkService(w.Repos, w.Jobs, w.Now)
	system := service.NewSystemService(w.Repos, w.Jobs, ledger.Reservations, hub, service.SystemOptions{
		Now: w.Now, PRMonitoringEnabled: true, PRSyncStaleAfter: 15 * time.Minute,
	})
	reports := service.NewReportService(w.Repos, w.Jobs, bookmarks, w.Now)
	prs := service.NewPRService(w.Repos, w.Jobs, w.Now)
	reviews := service.NewReviewService(w.Repos, w.Now)
	router := handler.NewWorkspaceRouter(nil, bookmarks, system, hub,
		handler.WithDashboard(reports, prs, reviews))
	httpServer := httptest.NewServer(router)
	t.Cleanup(httpServer.Close)
	received := connectWorkerEvents(t, httpServer.URL)
	delivered := 0
	consumeNext := func(event mq.EventType) mq.Envelope {
		t.Helper()
		if delivered >= len(publisher.messages) || publisher.messages[delivered].EventType != event ||
			publisher.routes[delivered] != "fh.tasks/"+string(event) {
			t.Fatalf("expected %s at position %d, published routes %v", event, delivered, publisher.routes)
		}
		message := publisher.messages[delivered]
		delivered++
		runRegistered(t, w, ledger, message)
		return message
	}

	purpose := model.PurposeLearn
	bookmark, err := bookmarks.Create(ctx, service.BookmarkCreate{URL: "https://example.com/rag", Purpose: &purpose})
	if err != nil {
		t.Fatal(err)
	}
	consumeNext(mq.BookmarkEnrich)
	expectWorkerEvent(t, received, "bookmark.ready", fmt.Sprintf(`{"bookmark_id":%q,"status":"ready"}`, bookmark.ID.String()))

	files := service.NewDiskDocuments(t.TempDir())
	reviews.EnableImports(service.ReviewImports{Files: files, Jobs: w.Jobs})
	w.Documents = service.LocalDocumentLoader{}
	categories := []string{"backend", "engineering"}
	doc, err := reviews.Upload(ctx, "notes.md", strings.NewReader("# Markdown\n\nGo supports goroutines."), categories)
	if err != nil {
		t.Fatal(err)
	}
	consumeNext(mq.ReviewImport)
	payload := fmt.Sprintf(`{"doc_id":%q}`, doc.DocID.String())
	expectWorkerEvent(t, received, "review.source.status", payload)
	expectWorkerEvent(t, received, "review.source.status", payload)
	sources, err := reviews.Sources(ctx)
	if err != nil || len(sources) != 1 || !slices.Equal(sources[0].Categories, categories) {
		t.Fatalf("review source categories after generation: %+v, %v", sources, err)
	}
	cards, err := reviews.Queue(ctx, doc.DocID, "")
	if err != nil || len(cards) != 1 || cards[0].ChunkID == nil {
		t.Fatalf("generated cards: %+v, %v", cards, err)
	}
	excerpt, err := reviews.Excerpt(ctx, *cards[0].ChunkID)
	if err != nil || excerpt.HeadingPath != "Markdown" || !strings.Contains(excerpt.Content, "goroutines") {
		t.Fatalf("source: %+v, %v", excerpt, err)
	}

	startup, err := system.CatchUp(ctx)
	if err != nil || !slices.Equal(startup.Triggered, []mq.EventType{mq.PRSync, mq.ReportWeekly}) || startup.DueReviewCount != 1 {
		t.Fatalf("startup compensation = %+v, err %v", startup, err)
	}
	expectWorkerEvent(t, received, "review.due", `{"due_count":1}`)
	expectWorkerEvent(t, received, "sync.status", `{"percent":67,"state":"syncing","active_jobs":2}`)
	consumeNext(mq.PRSync)
	pullRequests, err := prs.List(ctx, model.PRFilterHasFeedback, "")
	if err != nil || len(pullRequests) != 1 {
		t.Fatalf("PR feedback = %+v, err %v", pullRequests, err)
	}
	expectWorkerEvent(t, received, "pr.feedback", fmt.Sprintf(`{"pr_id":%q,"repo":"example/project","title":"Improve retrieval","reason":"changes_requested"}`,
		pullRequests[0].ID.String()))
	consumeNext(mq.ReportWeekly)
	expectWorkerEvent(t, received, "report.ready", `{"issue_key":"2026-W52","status":"ready"}`)
	consumeNext(mq.ReportNotify)
	if len(w.Mailer.(*workerMail).subjects) != 1 {
		t.Fatal("ready report did not deliver an SMTP notification")
	}

	if len(publisher.messages) != delivered {
		t.Fatalf("expected all jobs to be consumed, delivered %d out of %d", delivered, len(publisher.messages))
	}
}
