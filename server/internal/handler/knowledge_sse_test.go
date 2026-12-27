package handler_test

import (
	"context"
	"encoding/json"
	"errors"
	"mime"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/luo6667/fantasy-hub/server/internal/ai"
	"github.com/luo6667/fantasy-hub/server/internal/handler"
	"github.com/luo6667/fantasy-hub/server/internal/model"
	"github.com/luo6667/fantasy-hub/server/internal/repo"
	"github.com/luo6667/fantasy-hub/server/internal/service"
	"github.com/luo6667/fantasy-hub/server/internal/ws"
)

type mockChatStream func(context.Context, ai.RAGRequest, func(ai.RAGEvent) error) error

func (f mockChatStream) Stream(ctx context.Context, request ai.RAGRequest, emit func(ai.RAGEvent) error) error {
	return f(ctx, request, emit)
}

type knowledgeFixture struct {
	router    http.Handler
	repos     *repo.Repositories
	broker    *brokerMock
	service   *service.KnowledgeService
	mount     func(handler.ChatStreamer) http.Handler
	uploadDir string
	now       time.Time
}

func newKnowledgeFixture(t *testing.T, chat handler.ChatStreamer) knowledgeFixture {
	t.Helper()
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	repositories := repo.NewMemory()
	broker := &brokerMock{}
	hub := ws.NewHub(nil)
	t.Cleanup(hub.Close)
	jobs := service.NewJobDispatcher(repositories.JobRuns, broker, clock)
	bookmarks := service.NewBookmarkService(repositories, jobs, nil, clock)
	system := service.NewSystemService(repositories, jobs, repo.NewMemoryReservations(clock), hub, service.SystemOptions{Now: clock})
	dir := t.TempDir()
	knowledge := service.NewKnowledgeService(repositories, jobs, service.NewDiskDocuments(dir), "bge-m3", clock)
	mount := func(stream handler.ChatStreamer) http.Handler {
		return handler.NewWorkspaceRouter(nil, bookmarks, system, hub, handler.WithKnowledge(knowledge, stream))
	}
	return knowledgeFixture{mount(chat), repositories, broker, knowledge, mount, dir, now}
}

func TestKnowledgeSSEFramesAndErrors(t *testing.T) {
	conversationID, answerID := uuid.New(), uuid.New()
	var gotRequest ai.RAGRequest
	fixture := newKnowledgeFixture(t, mockChatStream(func(_ context.Context, request ai.RAGRequest, emit func(ai.RAGEvent) error) error {
		gotRequest = request
		if request.Question == "超时" {
			return errors.Join(ai.ErrUpstream, context.DeadlineExceeded)
		}
		for _, event := range []ai.RAGEvent{
			{Name: "citations", Data: ai.CitationsEvent{MessageID: answerID, Citations: []model.Citation{}}},
			{Name: "delta", Data: ai.DeltaEvent{Text: "结果\n下一行"}},
			{Name: "done", Data: ai.DoneEvent{MessageID: answerID, ReviewStatus: model.AnswerReviewStatusPending}},
		} {
			if err := emit(event); err != nil {
				return err
			}
		}
		return ai.ErrReviewDispatch
	}))
	saveRow(t, fixture.repos.Conversations, model.KBConversation{ID: conversationID, Title: "问答"})
	rec := callWorkspace(fixture.router, http.MethodPost, "/api/kb/chat/stream",
		`{"conversation_id":"`+conversationID.String()+`","question":"问题","selected_doc_ids":[]}`)
	mediaType, _, err := mime.ParseMediaType(rec.Header().Get("Content-Type"))
	if rec.Code != 200 || err != nil || mediaType != "text/event-stream" ||
		!rec.Flushed || rec.Header().Get("Cache-Control") != "no-cache, no-transform" {
		t.Fatalf("invalid SSE headers: %d %v / %v", rec.Code, rec.Header(), err)
	}
	if gotRequest.ConversationID != conversationID || gotRequest.Question != "问题" {
		t.Errorf("unexpected RAG request: %+v", gotRequest)
	}
	frames := decodeSSE(t, rec.Body.String())
	if got := frameNames(frames); !slices.Equal(got, []string{"citations", "delta", "done"}) {
		t.Fatalf("SSE frames=%v, want citations, delta, done", got)
	}
	if string(frames[0].data) != `{"message_id":"`+answerID.String()+`","citations":[]}` ||
		string(frames[1].data) != `{"text":"结果\n下一行"}` ||
		string(frames[2].data) != `{"message_id":"`+answerID.String()+`","latency_ms":0,"review_status":"pending"}` {
		t.Errorf("SSE payloads=%s", rec.Body.String())
	}
	failure := callWorkspace(fixture.router, http.MethodPost, "/api/kb/chat/stream",
		`{"conversation_id":"`+conversationID.String()+`","question":"超时","selected_doc_ids":[]}`)
	frames = decodeSSE(t, failure.Body.String())
	if len(frames) != 1 || frames[0].name != "error" || string(frames[0].data) != `{"code":50301,"msg":"模型接口超时"}` {
		t.Errorf("invalid SSE error: %s", failure.Body.String())
	}
	notFound := callWorkspace(fixture.router, http.MethodPost, "/api/kb/chat/stream",
		`{"conversation_id":"`+uuid.NewString()+`","question":"无会话"}`)
	parseWorkspaceResponse[any](t, notFound, 404, 40401)
}

func TestKnowledgeSSEEndsWithAnErrorWhenTheModelTimesOutMidAnswer(t *testing.T) {
	answerID, conversationID := uuid.New(), uuid.New()
	fixture := newKnowledgeFixture(t, mockChatStream(func(_ context.Context, _ ai.RAGRequest, emit func(ai.RAGEvent) error) error {
		if err := emit(ai.RAGEvent{Name: "citations", Data: ai.CitationsEvent{MessageID: answerID}}); err != nil {
			return err
		}
		if err := emit(ai.RAGEvent{Name: "delta", Data: ai.DeltaEvent{Text: "一部分回答"}}); err != nil {
			return err
		}
		return errors.Join(ai.ErrUpstream, context.DeadlineExceeded)
	}))
	saveRow(t, fixture.repos.Conversations, model.KBConversation{ID: conversationID, Title: "问答"})
	rec := callWorkspace(fixture.router, http.MethodPost, "/api/kb/chat/stream",
		`{"conversation_id":"`+conversationID.String()+`","question":"问题"}`)
	frames := decodeSSE(t, rec.Body.String())
	if rec.Code != http.StatusOK || !rec.Flushed || !slices.Equal(frameNames(frames), []string{"citations", "delta", "error"}) ||
		string(frames[2].data) != `{"code":50301,"msg":"模型接口超时"}` {
		t.Fatalf("unexpected interrupted answer stream: HTTP %d, %s", rec.Code, rec.Body.String())
	}
	if len(fixture.broker.tasks()) != 0 {
		t.Fatal("an incomplete answer queued a review")
	}
}

type streamFrame struct {
	name string
	data json.RawMessage
}

func decodeSSE(t *testing.T, body string) []streamFrame {
	t.Helper()
	var frames []streamFrame
	for _, wire := range strings.Split(strings.TrimSpace(body), "\n\n") {
		lines := strings.Split(wire, "\n")
		if len(lines) != 2 || !strings.HasPrefix(lines[0], "event: ") || !strings.HasPrefix(lines[1], "data: ") {
			t.Fatalf("invalid SSE frame %q", wire)
		}
		data := strings.TrimPrefix(lines[1], "data: ")
		if !json.Valid([]byte(data)) {
			t.Fatalf("invalid SSE JSON %q", data)
		}
		frames = append(frames, streamFrame{strings.TrimPrefix(lines[0], "event: "), json.RawMessage(data)})
	}
	return frames
}

func frameNames(frames []streamFrame) []string {
	names := make([]string, len(frames))
	for i, frame := range frames {
		names[i] = frame.name
	}
	return names
}

func readUploadedFile(t *testing.T, path string) []byte {
	t.Helper()
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return body
}
