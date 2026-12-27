package service_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	einomodel "github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"github.com/luo6667/fantasy-hub/server/internal/ai"
	"github.com/luo6667/fantasy-hub/server/internal/handler"
	"github.com/luo6667/fantasy-hub/server/internal/model"
	"github.com/luo6667/fantasy-hub/server/internal/mq"
	"github.com/luo6667/fantasy-hub/server/internal/repo"
	"github.com/luo6667/fantasy-hub/server/internal/service"
	"github.com/luo6667/fantasy-hub/server/internal/ws"
)

type workerEinoModel struct{}

func (workerEinoModel) Generate(context.Context, []*schema.Message, ...einomodel.Option) (*schema.Message, error) {
	return schema.AssistantMessage(`{"score":96,"consistency":"pass","warnings":[],"summary":"引用有效"}`, nil), nil
}

func (workerEinoModel) Stream(context.Context, []*schema.Message, ...einomodel.Option) (*schema.StreamReader[*schema.Message], error) {
	return schema.StreamReaderFromArray([]*schema.Message{
		schema.AssistantMessage("向量是数值序列", nil), schema.AssistantMessage(" [1]。", nil),
	}), nil
}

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

func TestWorkspaceStreamsPublishAllSevenContractEventsFromMockJobs(t *testing.T) {
	ctx := context.Background()
	w, publisher, ledger := fixtureWorkers()
	hub := ws.NewHub(nil)
	t.Cleanup(hub.Close)
	w.Events = hub
	w.Knowledge = service.NewKnowledgeService(w.Repos, w.Jobs, service.NewDiskDocuments(t.TempDir()), "bge-m3", w.Now)
	w.PRs = workerPR{service.ObservedPR{
		Row: model.GitHubPR{RepoFullName: "example/project", PRNumber: 4, Title: "Improve retrieval",
			State: model.PRStateOpen, ReviewState: model.PRReviewStateChangesRequested},
		Activities: []service.PRActivity{
			{Kind: service.PRActivityChangesRequested, Author: "maintainer", OccurredAt: w.Now().Add(-time.Minute)},
		},
	}}
	bookmarks := service.NewBookmarkService(w.Repos, w.Jobs, nil, w.Now)
	system := service.NewSystemService(w.Repos, w.Jobs, ledger.Reservations, hub, service.SystemOptions{
		Now: w.Now, PRMonitoringEnabled: true, PRSyncStaleAfter: 15 * time.Minute,
	})
	reports := service.NewReportService(w.Repos, w.Jobs, bookmarks, w.Now)
	prs := service.NewPRService(w.Repos, w.Jobs, w.Now)
	reviews := service.NewReviewService(w.Repos, w.Now)
	rag, err := ai.NewRAG(ctx, w.Vectors, repo.MemoryKnowledgeRetriever{Repositories: w.Repos},
		nil, workerEinoModel{}, w.Knowledge, w.Knowledge)
	if err != nil {
		t.Fatal(err)
	}
	router := handler.NewWorkspaceRouter(nil, bookmarks, system, hub,
		handler.WithKnowledge(w.Knowledge, rag), handler.WithDashboard(reports, prs, reviews))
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

	bookmark, err := bookmarks.Create(ctx, service.BookmarkCreate{URL: "https://example.com/rag"})
	if err != nil {
		t.Fatal(err)
	}
	consumeNext(mq.BookmarkEnrich)
	expectWorkerEvent(t, received, "bookmark.ready", fmt.Sprintf(`{"bookmark_id":%q,"status":"ready"}`, bookmark.ID.String()))

	doc, err := w.Knowledge.Upload(ctx, "RAG.md", strings.NewReader("# RAG\n\n向量是数值序列。"))
	if err != nil {
		t.Fatal(err)
	}
	consumeNext(mq.KBIngest)
	expectWorkerEvent(t, received, "kb.doc.status", fmt.Sprintf(`{"doc_id":%q,"status":"parsing","chunk_count":0}`, doc.ID.String()))
	expectWorkerEvent(t, received, "kb.doc.status", fmt.Sprintf(`{"doc_id":%q,"status":"embedding","chunk_count":0}`, doc.ID.String()))
	expectWorkerEvent(t, received, "kb.doc.status", fmt.Sprintf(`{"doc_id":%q,"status":"ready","chunk_count":1}`, doc.ID.String()))
	consumeNext(mq.ReviewExtract)
	expectWorkerEvent(t, received, "review.cards.ready", fmt.Sprintf(`{"doc_id":%q}`, doc.ID.String()))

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

	conversation, err := w.Knowledge.CreateConversation(ctx, service.ConversationCreate{SelectedDocIDs: []uuid.UUID{doc.ID}})
	if err != nil {
		t.Fatal(err)
	}
	body := fmt.Sprintf(`{"conversation_id":%q,"question":"向量是什么？"}`, conversation.ID.String())
	request := httptest.NewRequest(http.MethodPost, "/api/kb/chat/stream", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, request)
	if rec.Code != http.StatusOK || !rec.Flushed || rec.Header().Get("Content-Type") != "text/event-stream; charset=utf-8" ||
		rec.Header().Get("Cache-Control") != "no-cache, no-transform" || rec.Header().Get("X-Accel-Buffering") != "no" {
		t.Fatalf("SSE handshake: HTTP %d, headers %v", rec.Code, rec.Header())
	}
	frames := strings.Split(strings.TrimSpace(rec.Body.String()), "\n\n")
	var eventNames []string
	var answerID uuid.UUID
	for _, frame := range frames {
		name, payload, ok := strings.Cut(frame, "\ndata: ")
		if !ok || !json.Valid([]byte(payload)) {
			t.Fatalf("invalid SSE frame %q", frame)
		}
		eventNames = append(eventNames, name)
		if name == "event: done" {
			var done ai.DoneEvent
			if err := json.Unmarshal([]byte(payload), &done); err != nil || done.ReviewStatus != model.AnswerReviewStatusPending {
				t.Fatalf("invalid SSE completion %s", payload)
			}
			answerID = done.MessageID
		}
	}
	if !slices.Equal(eventNames, []string{"event: citations", "event: delta", "event: delta", "event: done"}) ||
		answerID == uuid.Nil {
		t.Fatalf("unexpected answer stream: %s", rec.Body.String())
	}
	if task := consumeNext(mq.KBReviewAnswer); task.JobID != answerID {
		t.Fatalf("review task ID %s does not match streamed answer ID %s", task.JobID, answerID)
	}
	expectWorkerEvent(t, received, "kb.review.ready", fmt.Sprintf(
		`{"conversation_id":%q,"message_id":%q,"review_result":{"score":96,"consistency":"pass","warnings":[],"summary":"引用有效","citation_total":1,"citation_verified":1}}`,
		conversation.ID.String(), answerID.String()))
	if len(publisher.messages) != delivered {
		t.Fatalf("expected all jobs to be consumed, delivered %d out of %d", delivered, len(publisher.messages))
	}
}
