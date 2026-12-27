package handler_test

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	einomodel "github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
	"github.com/google/uuid"
	"github.com/luo6667/fantasy-hub/server/internal/ai"
	"github.com/luo6667/fantasy-hub/server/internal/model"
	"github.com/luo6667/fantasy-hub/server/internal/mq"
	"github.com/luo6667/fantasy-hub/server/internal/repo"
	"github.com/luo6667/fantasy-hub/server/internal/service"
	"github.com/pgvector/pgvector-go"
)

type kbMockVectors struct{}

func (kbMockVectors) Embed(_ context.Context, texts []string) ([][]float32, error) {
	vectors := make([][]float32, len(texts))
	for i := range vectors {
		vectors[i] = readyVector()
	}
	return vectors, nil
}

func readyVector() []float32 {
	vector := make([]float32, ai.EmbeddingDimension)
	vector[0] = 1
	return vector
}

type kbMockModel struct{ t *testing.T }

func (m kbMockModel) Generate(context.Context, []*schema.Message, ...einomodel.Option) (*schema.Message, error) {
	return nil, errors.New("expected a chat stream")
}

func (m kbMockModel) Stream(_ context.Context, messages []*schema.Message, _ ...einomodel.Option) (*schema.StreamReader[*schema.Message], error) {
	prompt := messages[len(messages)-1].Content
	if !strings.Contains(prompt, "索引切片的原文") || strings.Contains(prompt, "不可选文档的内容") {
		m.t.Errorf("unexpected retrieval scope in prompt: %s", prompt)
	}
	return schema.StreamReaderFromArray([]*schema.Message{
		schema.AssistantMessage("第一段", nil), schema.AssistantMessage(" [1]", nil),
	}), nil
}

func TestKnowledgeRAGCommitsTurnBeforeDoneAndPublishesReviewAfterFlush(t *testing.T) {
	f := newKnowledgeFixture(t, nil)
	ctx := context.Background()
	docID, chunkID, conversationID := uuid.New(), uuid.New(), uuid.New()
	other := uuid.New()
	for _, id := range []uuid.UUID{docID, other} {
		saveRow(t, f.repos.Documents, model.KBDocument{
			ID: id, Status: model.DocStatusReady, Title: "教程", EmbeddingModel: "bge-m3",
		})
	}
	saveRow(t, f.repos.Chunks, model.KBChunk{
		ID: chunkID, DocID: docID, Content: "索引切片的原文", EmbeddingModel: "bge-m3", Embedding: pgvector.NewVector(readyVector()),
	})
	saveRow(t, f.repos.Chunks, model.KBChunk{
		ID: uuid.New(), DocID: other, Content: "不可选文档的内容", EmbeddingModel: "bge-m3", Embedding: pgvector.NewVector(readyVector()),
	})
	saveRow(t, f.repos.Conversations, model.KBConversation{
		ID: conversationID, Title: "新对话", SelectedDocIDs: []uuid.UUID{docID}, UpdatedAt: f.now,
	})
	rag, err := ai.NewRAG(ctx, kbMockVectors{}, repo.MemoryKnowledgeRetriever{Repositories: f.repos}, nil,
		kbMockModel{t}, f.service, f.service)
	if err != nil {
		t.Fatal(err)
	}
	releasePublisher := make(chan struct{})
	var unblock sync.Once
	release := func() { unblock.Do(func() { close(releasePublisher) }) }
	defer release()
	f.broker.beforePublish = func(ctx context.Context, task mq.Envelope) error {
		if task.EventType != mq.KBReviewAnswer {
			t.Errorf("unexpected publication event: %s", task.EventType)
		}
		select {
		case <-releasePublisher:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	server := httptest.NewServer(f.mount(rag))
	// Release the blocked publisher before closing the server on assertion failures.
	t.Cleanup(server.Close)
	client := server.Client()
	client.Timeout = 5 * time.Second
	body := `{"conversation_id":"` + conversationID.String() + `","question":"如何索引？"}`
	response, err := client.Post(server.URL+"/api/kb/chat/stream", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("unexpected streaming HTTP status: %s", response.Status)
	}
	scanner := bufio.NewScanner(response.Body)
	var frames []streamFrame
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			continue
		}
		if !scanner.Scan() {
			t.Fatalf("SSE frame %q has no data", line)
		}
		frame := decodeSSE(t, line+"\n"+scanner.Text())[0]
		frames = append(frames, frame)
		if frame.name == "done" {
			break
		}
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	if got := frameNames(frames); !slices.Equal(got, []string{"citations", "delta", "delta", "done"}) {
		t.Fatalf("live stream frames = %v", got)
	}
	var citations ai.CitationsEvent
	var done ai.DoneEvent
	if err := json.Unmarshal(frames[0].data, &citations); err != nil || len(citations.Citations) != 1 ||
		citations.Citations[0].ChunkID != chunkID || citations.Citations[0].Num != 1 || citations.Citations[0].PageNo != nil {
		t.Fatalf("unexpected live citations: %s, err=%v", frames[0].data, err)
	}
	if err := json.Unmarshal(frames[3].data, &done); err != nil || done.MessageID != citations.MessageID ||
		done.ReviewStatus != model.AnswerReviewStatusPending {
		t.Fatalf("unexpected completion: %s, err=%v", frames[3].data, err)
	}
	answer, err := f.repos.Messages.Get(ctx, done.MessageID)
	if err != nil || answer.Content != "第一段 [1]" || answer.ReviewStatus != model.AnswerReviewStatusPending {
		t.Fatalf("answer was not committed before done: %+v, err=%v", answer, err)
	}
	job, err := f.repos.JobRuns.Get(ctx, done.MessageID)
	if err != nil || job.JobType != string(mq.KBReviewAnswer) || job.Status != model.JobStatusQueued {
		t.Fatalf("review intent was not committed before done: %+v, err=%v", job, err)
	}
	if len(f.broker.tasks()) != 0 {
		t.Error("publication completed before the done frame was received")
	}
	// Closing the connection after done must not cancel review dispatch.
	if err := response.Body.Close(); err != nil {
		t.Fatal(err)
	}
	// Permit the mock publish to finish, then wait for the HTTP handler via Close.
	release()
	server.Close()
	tasks := f.broker.tasks()
	if len(tasks) != 1 || tasks[0].JobID != done.MessageID {
		t.Fatalf("review publication = %+v", tasks)
	}
	after := parseWorkspaceResponse[[]service.ConversationMessage](t, callWorkspace(f.mount(rag), http.MethodGet,
		"/api/kb/conversations/"+conversationID.String()+"/messages", ""), 200, 0)
	if len(after) != 2 || after[0].Role != model.MessageRoleUser || after[1].ID != done.MessageID {
		t.Fatalf("persisted message order = %+v", after)
	}
}

func TestKnowledgeAnswerTransactionRollsBackWhenIntentCannotBeSaved(t *testing.T) {
	f := newKnowledgeFixture(t, nil)
	ctx := context.Background()
	convID, userID, answerID := uuid.New(), uuid.New(), uuid.New()
	saveRow(t, f.repos.Conversations, model.KBConversation{ID: convID, Title: "新对话"})
	saveRow(t, f.repos.JobRuns, model.JobRun{ID: answerID, JobType: string(mq.KBReviewAnswer)})
	err := f.service.SaveTurn(ctx, ai.AnswerTurn{
		User:      model.KBMessage{ID: userID, ConversationID: convID, Role: model.MessageRoleUser, Content: "问题"},
		Assistant: model.KBMessage{ID: answerID, ConversationID: convID, Role: model.MessageRoleAssistant, Content: "回答"},
		Review:    ai.ReviewTask{ConversationID: convID, MessageID: answerID, QuestionMessageID: userID},
	})
	if !errors.Is(err, repo.ErrConflict) {
		t.Fatalf("commit failure = %v", err)
	}
	messages, err := f.repos.Messages.List(ctx)
	if err != nil || len(messages) != 0 {
		t.Errorf("uncommitted messages = %+v, err=%v", messages, err)
	}
	conversation, err := f.repos.Conversations.Get(ctx, convID)
	if err != nil || conversation.Title != "新对话" {
		t.Errorf("uncommitted title change = %+v, err=%v", conversation, err)
	}
}
