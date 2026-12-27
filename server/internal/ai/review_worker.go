package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/luo6667/fantasy-hub/server/internal/model"
	"github.com/luo6667/fantasy-hub/server/internal/mq"
)

type ReviewTask struct {
	ConversationID    uuid.UUID `json:"conversation_id"`
	MessageID         uuid.UUID `json:"message_id"`
	QuestionMessageID uuid.UUID `json:"question_message_id"`
}

func (task ReviewTask) validate() error {
	if task.ConversationID == uuid.Nil || task.MessageID == uuid.Nil || task.QuestionMessageID == uuid.Nil ||
		task.MessageID == task.QuestionMessageID {
		return errors.New("invalid answer review task")
	}
	return nil
}

type RabbitReviewQueue struct {
	Publisher mq.Publisher
}

func (queue RabbitReviewQueue) EnqueueReview(ctx context.Context, task ReviewTask) error {
	if err := task.validate(); err != nil {
		return err
	}
	if queue.Publisher == nil {
		return errors.New("answer review publisher is required")
	}
	payload, err := json.Marshal(task)
	if err != nil {
		return err
	}
	envelope, err := mq.NewEnvelope(task.MessageID, mq.KBReviewAnswer, "kb_review:"+task.MessageID.String(), time.Now(), payload)
	if err != nil {
		return err
	}
	return mq.PublishTask(ctx, queue.Publisher, envelope)
}

type StoredReview struct {
	Status model.AnswerReviewStatus
	Input  ReviewInput
	Result *ReviewResult
}

type ReviewStore interface {
	// LoadForReview loads the matching question, answer and full cited chunks.
	LoadForReview(context.Context, ReviewTask) (StoredReview, error)
	// SaveReadyReview changes pending to ready and stores the result atomically.
	SaveReadyReview(context.Context, ReviewTask, ReviewResult) (updated bool, err error)
	FailPendingReview(context.Context, ReviewTask, string) error
}

type ReviewReady struct {
	ConversationID uuid.UUID    `json:"conversation_id"`
	MessageID      uuid.UUID    `json:"message_id"`
	ReviewResult   ReviewResult `json:"review_result"`
}

type ReviewNotifier interface {
	NotifyReviewReady(context.Context, ReviewReady) error
}

type ReviewJudge interface {
	JudgeAnswer(context.Context, ReviewInput) (ReviewResult, error)
}

type ReviewWorker struct {
	Store    ReviewStore
	Judge    ReviewJudge
	Notifier ReviewNotifier
}

var _ mq.Handler = ReviewWorker{}

func (w ReviewWorker) Handle(ctx context.Context, envelope mq.Envelope) error {
	task, err := decodeReviewTask(envelope)
	if err != nil {
		return err
	}
	stored, err := w.Store.LoadForReview(ctx, task)
	if err != nil {
		return mq.Retryable(err)
	}
	var result ReviewResult
	switch stored.Status {
	case model.AnswerReviewStatusReady:
		// A notification retry can reuse the persisted judgment.
		if stored.Result == nil {
			return errors.New("ready answer review has no result")
		}
		result = *stored.Result
	case model.AnswerReviewStatusPending:
		result, err = w.Judge.JudgeAnswer(ctx, stored.Input)
		if err != nil {
			return fmt.Errorf("judge answer: %w", mq.Retryable(err))
		}
		updated, err := w.Store.SaveReadyReview(ctx, task, result)
		if err != nil {
			return mq.Retryable(err)
		}
		if !updated {
			return nil
		}
	default:
		return nil
	}
	if err := w.Notifier.NotifyReviewReady(ctx, ReviewReady{task.ConversationID, task.MessageID, result}); err != nil {
		return mq.Retryable(err)
	}
	return nil
}

func (w ReviewWorker) Failed(ctx context.Context, envelope mq.Envelope, cause error) error {
	task, err := decodeReviewTask(envelope)
	if err != nil {
		// A malformed task has no target to update.
		return nil
	}
	return w.Store.FailPendingReview(ctx, task, cause.Error())
}

func decodeReviewTask(envelope mq.Envelope) (ReviewTask, error) {
	var task ReviewTask
	if envelope.EventType != mq.KBReviewAnswer {
		return task, errors.New("unexpected answer review event type")
	}
	if err := json.Unmarshal(envelope.Payload, &task); err != nil {
		return task, fmt.Errorf("decode answer review task: %w", err)
	}
	return task, task.validate()
}
