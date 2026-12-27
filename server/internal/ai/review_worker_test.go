package ai_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/luo6667/fantasy-hub/server/internal/ai"
	"github.com/luo6667/fantasy-hub/server/internal/model"
	"github.com/luo6667/fantasy-hub/server/internal/mq"
	amqp "github.com/rabbitmq/amqp091-go"
)

type reviewPublisher func(exchange, key string, message amqp.Publishing) error

func (p reviewPublisher) Publish(_ context.Context, exchange, key string, message amqp.Publishing) error {
	return p(exchange, key, message)
}

type reviewStoreMock struct {
	stored ai.StoredReview
	writes int
	failed string
}

func (s *reviewStoreMock) LoadForReview(context.Context, ai.ReviewTask) (ai.StoredReview, error) {
	return s.stored, nil
}

func (s *reviewStoreMock) SaveReadyReview(_ context.Context, _ ai.ReviewTask, result ai.ReviewResult) (bool, error) {
	s.stored.Status, s.stored.Result = model.AnswerReviewStatusReady, &result
	s.writes++
	return true, nil
}

func (s *reviewStoreMock) FailPendingReview(_ context.Context, _ ai.ReviewTask, reason string) error {
	if s.stored.Status == model.AnswerReviewStatusPending {
		s.stored.Status = model.AnswerReviewStatusFailed
		s.failed = reason
	}
	return nil
}

type reviewNotify func(ai.ReviewReady) error

func (n reviewNotify) NotifyReviewReady(_ context.Context, event ai.ReviewReady) error {
	return n(event)
}

type reviewJudge func(ai.ReviewInput) (ai.ReviewResult, error)

func (j reviewJudge) JudgeAnswer(_ context.Context, input ai.ReviewInput) (ai.ReviewResult, error) {
	return j(input)
}

func TestAnswerReviewQueuesThenPersistsAndReusesResultOnNotifyRetry(t *testing.T) {
	ctx := context.Background()
	task := ai.ReviewTask{ConversationID: uuid.New(), MessageID: uuid.New(), QuestionMessageID: uuid.New()}
	var envelope mq.Envelope
	queue := ai.RabbitReviewQueue{Publisher: reviewPublisher(func(exchange, key string, message amqp.Publishing) error {
		if exchange != "fh.tasks" || key != "kb.review_answer" {
			t.Errorf("unexpected publication %s/%s", exchange, key)
		}
		return json.Unmarshal(message.Body, &envelope)
	})}
	if err := queue.EnqueueReview(ctx, task); err != nil {
		t.Fatal(err)
	}
	if envelope.JobID != task.MessageID || envelope.DedupeKey != "kb_review:"+task.MessageID.String() {
		t.Errorf("unstable review identity: %+v", envelope)
	}
	store := &reviewStoreMock{stored: ai.StoredReview{
		Status: model.AnswerReviewStatusPending, Input: ai.ReviewInput{Answer: "来源 [1]"},
	}}
	var judgments, notices int
	dropped := errors.New("notification unavailable")
	worker := ai.ReviewWorker{
		Store: store,
		Judge: reviewJudge(func(input ai.ReviewInput) (ai.ReviewResult, error) {
			judgments++
			if input.Answer != "来源 [1]" {
				t.Errorf("review got wrong answer: %+v", input)
			}
			return ai.ReviewResult{ReviewVerdict: ai.ReviewVerdict{Score: 88}}, nil
		}),
		Notifier: reviewNotify(func(event ai.ReviewReady) error {
			notices++
			if store.stored.Status != model.AnswerReviewStatusReady || event.MessageID != task.MessageID ||
				event.ConversationID != task.ConversationID || event.ReviewResult.Score != 88 {
				t.Errorf("review notification=%+v, persisted state=%+v", event, store.stored)
			}
			if notices == 1 {
				return dropped
			}
			return nil
		}),
	}
	if err := worker.Handle(ctx, envelope); !errors.Is(err, dropped) {
		t.Fatalf("first review returned %v, want notification failure", err)
	}
	if err := worker.Handle(ctx, envelope); err != nil {
		t.Fatal(err)
	}
	if judgments != 1 || store.writes != 1 || notices != 2 {
		t.Errorf("judge calls=%d, DB writes=%d, notifications=%d", judgments, store.writes, notices)
	}
	store.stored.Status = model.AnswerReviewStatusPending
	if err := worker.Failed(ctx, envelope, errors.New("review exhausted retries")); err != nil ||
		store.stored.Status != model.AnswerReviewStatusFailed || store.failed != "review exhausted retries" {
		t.Errorf("terminal review failure was not persisted: status=%s, reason=%q, err=%v", store.stored.Status, store.failed, err)
	}
}
