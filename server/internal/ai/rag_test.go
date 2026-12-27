package ai_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/cloudwego/eino/schema"
	"github.com/google/uuid"
	"github.com/luo6667/fantasy-hub/server/internal/ai"
	"github.com/luo6667/fantasy-hub/server/internal/model"
)

type fakeVectors struct{}

func (fakeVectors) Embed(_ context.Context, input []string) ([][]float32, error) {
	vectors := make([][]float32, len(input))
	for i := range vectors {
		vectors[i] = make([]float32, ai.EmbeddingDimension)
		vectors[i][0] = 1
	}
	return vectors, nil
}

type fakeRecall struct {
	check   func([]uuid.UUID, int)
	vector  []ai.RetrievedChunk
	keyword []ai.RetrievedChunk
}

func (r fakeRecall) VectorSearch(_ context.Context, _ []float32, docIDs []uuid.UUID, limit int) ([]ai.RetrievedChunk, error) {
	if r.check != nil {
		r.check(docIDs, limit)
	}
	return r.vector, nil
}

func (r fakeRecall) KeywordSearch(_ context.Context, _ string, docIDs []uuid.UUID, limit int) ([]ai.RetrievedChunk, error) {
	if r.check != nil {
		r.check(docIDs, limit)
	}
	return r.keyword, nil
}

type fakeRanker func([]string, int) ([]ai.RerankHit, error)

func (r fakeRanker) Rerank(_ context.Context, _ string, docs []string, limit int) ([]ai.RerankHit, error) {
	return r(docs, limit)
}

type captureTurn func(ai.AnswerTurn) error

func (f captureTurn) SaveTurn(_ context.Context, turn ai.AnswerTurn) error { return f(turn) }

type captureReviewQueue func(context.Context, ai.ReviewTask) error

func (f captureReviewQueue) EnqueueReview(ctx context.Context, task ai.ReviewTask) error {
	return f(ctx, task)
}

func TestRAGStreamsBeforeCompletionAndDispatchesReviewAfterDone(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	docID, conversationID := uuid.New(), uuid.New()
	a := ai.RetrievedChunk{ChunkID: uuid.New(), DocID: docID, Content: "向量召回原文", DocTitle: "手册"}
	b := ai.RetrievedChunk{ChunkID: uuid.New(), DocID: docID, Content: "关键词原文"}
	outside := ai.RetrievedChunk{ChunkID: uuid.New(), DocID: uuid.New(), Content: "其他文档"}
	retriever := fakeRecall{
		check: func(got []uuid.UUID, limit int) {
			if !slices.Equal(got, []uuid.UUID{docID}) || limit != 20 {
				t.Errorf("recall arguments = %v, limit %d", got, limit)
			}
		},
		vector: []ai.RetrievedChunk{outside, a, b}, keyword: []ai.RetrievedChunk{b},
	}
	rerank := fakeRanker(func(docs []string, limit int) ([]ai.RerankHit, error) {
		if !slices.Equal(docs, []string{b.Content, a.Content}) || limit != 2 {
			t.Errorf("reranker candidates=%v, limit=%d", docs, limit)
		}
		return []ai.RerankHit{{Index: 1, Score: 0.95}, {Index: 0, Score: 0.6}}, nil
	})
	history := make([]model.KBMessage, 14)
	for i := range history {
		history[i] = model.KBMessage{Role: model.MessageRoleUser, Content: fmt.Sprintf("history-%02d", i)}
		if i%2 == 1 {
			history[i].Role = model.MessageRoleAssistant
		}
	}
	citationsEmitted := make(chan struct{})
	firstDelta := make(chan struct{})
	chat := fakeChat{stream: func(ctx context.Context, messages []*schema.Message) (*schema.StreamReader[*schema.Message], error) {
		select {
		case <-citationsEmitted:
		default:
			t.Error("chat began before citations were emitted")
		}
		if len(messages) != 14 || messages[1].Content != "history-02" || !strings.Contains(messages[0].Content, "仅根据") ||
			!strings.Contains(messages[len(messages)-1].Content, a.Content) ||
			strings.Contains(messages[len(messages)-1].Content, outside.Content) {
			t.Errorf("unexpected RAG prompt: %+v", messages)
		}
		reader, writer := schema.Pipe[*schema.Message](0)
		go func() {
			defer writer.Close()
			if writer.Send(schema.AssistantMessage("召回", nil), nil) {
				return
			}
			select {
			case <-firstDelta:
				writer.Send(schema.AssistantMessage("来自资料 [1]。", nil), nil)
			case <-ctx.Done():
			}
		}()
		return reader, nil
	}}
	var turn ai.AnswerTurn
	var order []string
	store := captureTurn(func(saved ai.AnswerTurn) error {
		turn = saved
		order = append(order, "commit")
		return nil
	})
	queue := captureReviewQueue(func(_ context.Context, task ai.ReviewTask) error {
		order = append(order, "queue")
		if task != turn.Review || task.MessageID != turn.Assistant.ID || task.QuestionMessageID != turn.User.ID {
			t.Errorf("review task=%+v, turn=%+v", task, turn)
		}
		return nil
	})
	rag, err := ai.NewRAG(ctx, fakeVectors{}, retriever, rerank, chat, store, queue)
	if err != nil {
		t.Fatal(err)
	}
	var citationEvent ai.CitationsEvent
	var doneEvent ai.DoneEvent
	err = rag.Stream(ctx, ai.RAGRequest{ConversationID: conversationID, Question: "怎么召回？",
		SelectedDocIDs: []uuid.UUID{docID}, History: history}, func(event ai.RAGEvent) error {
		order = append(order, event.Name)
		switch data := event.Data.(type) {
		case ai.CitationsEvent:
			citationEvent = data
			close(citationsEmitted)
		case ai.DeltaEvent:
			if data.Text == "召回" {
				close(firstDelta)
			}
		case ai.DoneEvent:
			doneEvent = data
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(order, []string{"citations", "delta", "delta", "commit", "done", "queue"}) {
		t.Errorf("event order = %v", order)
	}
	if turn.Assistant.Content != "召回来自资料 [1]。" || doneEvent.MessageID != turn.Assistant.ID ||
		citationEvent.MessageID != doneEvent.MessageID || doneEvent.ReviewStatus != model.AnswerReviewStatusPending ||
		len(citationEvent.Citations) != 2 || citationEvent.Citations[0].ChunkID != a.ChunkID ||
		citationEvent.Citations[0].Num != 1 || citationEvent.Citations[0].Score != 0.95 {
		t.Errorf("unexpected turn or event data: turn=%+v citations=%+v done=%+v", turn, citationEvent, doneEvent)
	}
}

func TestRAGWithNoRecallStatesInsufficientEvidence(t *testing.T) {
	store := captureTurn(func(turn ai.AnswerTurn) error {
		if !strings.Contains(turn.Assistant.Content, "资料不足") || turn.Assistant.Citations == nil || len(turn.Assistant.Citations) != 0 {
			t.Errorf("unexpected answer without evidence: %+v", turn.Assistant)
		}
		return nil
	})
	queue := captureReviewQueue(func(context.Context, ai.ReviewTask) error { return nil })
	ctx := context.Background()
	rag, err := ai.NewRAG(ctx, fakeVectors{}, fakeRecall{}, nil, fakeChat{}, store, queue)
	if err != nil {
		t.Fatal(err)
	}
	var events []string
	err = rag.Stream(ctx, ai.RAGRequest{ConversationID: uuid.New(), Question: "没有材料的问题"}, func(event ai.RAGEvent) error {
		events = append(events, event.Name)
		return nil
	})
	if err != nil || !slices.Equal(events, []string{"citations", "delta", "done"}) {
		t.Errorf("no evidence stream events=%v, err=%v", events, err)
	}
}

func TestRAGDispatchRequiresCommittedTurn(t *testing.T) {
	storeFailure := errors.New("could not commit turn")
	publishFailure := errors.New("could not publish review")
	for _, test := range []struct {
		name     string
		storeErr error
		queueErr error
		wantErr  error
		events   []string
	}{
		{"commit failed", storeFailure, nil, storeFailure, []string{"citations", "delta", "commit"}},
		{"publish failed after done", nil, publishFailure, ai.ErrReviewDispatch, []string{"citations", "delta", "commit", "done", "queue"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			var events []string
			rag, err := ai.NewRAG(context.Background(), fakeVectors{}, fakeRecall{}, nil, fakeChat{},
				captureTurn(func(ai.AnswerTurn) error {
					events = append(events, "commit")
					return test.storeErr
				}),
				captureReviewQueue(func(_ context.Context, _ ai.ReviewTask) error {
					events = append(events, "queue")
					return test.queueErr
				}),
			)
			if err != nil {
				t.Fatal(err)
			}
			err = rag.Stream(context.Background(), ai.RAGRequest{ConversationID: uuid.New(), Question: "question"}, func(event ai.RAGEvent) error {
				events = append(events, event.Name)
				return nil
			})
			if !errors.Is(err, test.wantErr) || !slices.Equal(events, test.events) {
				t.Errorf("events=%v, err=%v, want %v and %v", events, err, test.events, test.wantErr)
			}
		})
	}
}
