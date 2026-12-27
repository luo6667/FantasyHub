package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/luo6667/fantasy-hub/server/internal/ai"
	"github.com/luo6667/fantasy-hub/server/internal/model"
	"github.com/luo6667/fantasy-hub/server/internal/mq"
	"github.com/luo6667/fantasy-hub/server/internal/repo"
	"github.com/luo6667/fantasy-hub/server/internal/scraper"
	"github.com/luo6667/fantasy-hub/server/internal/ws"
)

type WorkerAI interface {
	ai.ReviewJudge
	EnrichBookmark(context.Context, ai.BookmarkInput) (ai.BookmarkEnrichment, error)
	ExtractCards(context.Context, []ai.StudySource) (ai.ExtractedCards, error)
	SummarizeWeek(context.Context, any) (ai.WeeklySummary, error)
}

type PageFetcher interface {
	Fetch(context.Context, string, string) (scraper.Page, error)
}

type ReportMailer interface {
	Enabled() bool
	Send(context.Context, string, string) error
}

type Workers struct {
	Repos     *repo.Repositories
	Jobs      *JobDispatcher
	Knowledge *KnowledgeService
	AI        WorkerAI
	Vectors   ai.Vectorizer
	Pages     PageFetcher
	Documents DocumentLoader
	Reports   ReportSource
	PRs       PRMonitor
	PROwner   string
	Mailer    ReportMailer
	Events    Broadcaster
	Now       func() time.Time
}

func (w Workers) Registrations() []mq.Registration {
	review := ai.ReviewWorker{Store: w.Knowledge, Judge: w.AI, Notifier: reviewEvents{w.Events}}
	return []mq.Registration{
		{Event: mq.BookmarkEnrich, Handler: workerHandler{w.enrichBookmark, w.failBookmark}},
		{Event: mq.KBIngest, Handler: workerHandler{w.ingestDocument, w.failDocument}},
		{Event: mq.ReviewExtract, Handler: workerHandler{w.extractCards, nil}},
		{Event: mq.KBReviewAnswer, Handler: workerHandler{review.Handle, review.Failed}},
		{Event: mq.ReportWeekly, Handler: workerHandler{w.generateReport, w.failReport}},
		{Event: mq.ReportNotify, Handler: workerHandler{w.notifyReport, nil}},
		{Event: mq.PRSync, Handler: workerHandler{w.syncPRs, nil}},
	}
}

type workerHandler struct {
	handle func(context.Context, mq.Envelope) error
	failed func(context.Context, mq.Envelope, error) error
}

func (h workerHandler) Handle(ctx context.Context, message mq.Envelope) error {
	bounded, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	return h.handle(bounded, message)
}

func (h workerHandler) Failed(ctx context.Context, message mq.Envelope, cause error) error {
	if h.failed == nil {
		return nil
	}
	bounded, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return h.failed(bounded, message, cause)
}

type reviewEvents struct{ events Broadcaster }

func (n reviewEvents) NotifyReviewReady(_ context.Context, event ai.ReviewReady) error {
	if n.events == nil {
		return nil
	}
	_, err := n.events.Broadcast(ws.KBReviewReady, event)
	return err
}

func (w Workers) broadcast(event ws.EventType, value any) {
	if w.Events != nil {
		_, _ = w.Events.Broadcast(event, value)
	}
}

func taskPayload[T any](message mq.Envelope) (T, error) {
	var payload T
	err := json.Unmarshal(message.Payload, &payload)
	if err != nil {
		return payload, fmt.Errorf("decode %s payload: %w", message.EventType, err)
	}
	return payload, nil
}

func missingTaskID(kind string, id uuid.UUID) error {
	if id == uuid.Nil {
		return fmt.Errorf("%s task requires its target ID", kind)
	}
	return nil
}

func retryUnlessMissing(err error) error {
	if errors.Is(err, repo.ErrNotFound) {
		return nil
	}
	return mq.Retryable(err)
}

func (w Workers) enqueueOnce(ctx context.Context, event mq.EventType, key string, payload any) error {
	rows, err := w.Repos.JobRuns.List(ctx)
	if err != nil {
		return mq.Retryable(err)
	}
	for _, row := range rows {
		if row.JobType == string(event) && row.DedupeKey == key &&
			row.Status == model.JobStatusSucceeded && row.ErrorMsg != duplicateJobText {
			return nil
		}
	}
	_, err = w.Jobs.Enqueue(ctx, event, key, payload)
	return mq.Retryable(err)
}
