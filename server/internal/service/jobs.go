package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/luo6667/fantasy-hub/server/internal/model"
	"github.com/luo6667/fantasy-hub/server/internal/mq"
	"github.com/luo6667/fantasy-hub/server/internal/repo"
)

var ErrJobPublish = errors.New("could not publish background task")

type JobDispatcher struct {
	mu        sync.Mutex
	runs      repo.Repository[model.JobRun]
	publisher mq.Publisher
	now       func() time.Time
}

// NewJobDispatcher uses queued JobRuns as the local backlog when publisher is
// nil. A connected publisher confirms dispatch before Enqueue reports success.
func NewJobDispatcher(runs repo.Repository[model.JobRun], publisher mq.Publisher, now func() time.Time) *JobDispatcher {
	return &JobDispatcher{runs: runs, publisher: publisher, now: now}
}

func (d *JobDispatcher) Active(ctx context.Context, event mq.EventType, dedupeKey string) (bool, error) {
	runs, err := d.runs.List(ctx)
	if err != nil {
		return false, err
	}
	for _, run := range runs {
		if run.JobType == string(event) && run.DedupeKey == dedupeKey && activeJob(run.Status) {
			return true, nil
		}
	}
	return false, nil
}

func (d *JobDispatcher) Enqueue(ctx context.Context, event mq.EventType, dedupeKey string, value any) (bool, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	active, err := d.Active(ctx, event, dedupeKey)
	if err != nil || active {
		return false, err
	}

	payload, err := json.Marshal(value)
	if err != nil {
		return false, err
	}
	id, err := uuid.NewRandom()
	if err != nil {
		return false, err
	}
	envelope, err := mq.NewEnvelope(id, event, dedupeKey, d.now(), payload)
	if err != nil {
		return false, err
	}
	run := model.JobRun{
		ID: id, JobType: string(event), DedupeKey: dedupeKey, Status: model.JobStatusQueued,
		Payload: envelope.Payload, CreatedAt: envelope.CreatedAt,
	}
	if err := d.runs.Create(ctx, &run); err != nil {
		return false, err
	}
	if d.publisher == nil {
		return true, nil
	}
	if err := mq.PublishTask(ctx, d.publisher, envelope); err != nil {
		run.Status = model.JobStatusFailed
		run.ErrorMsg = publishErrorText
		finished := d.now()
		run.FinishedAt = &finished
		updateCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		defer cancel()
		return false, errors.Join(fmt.Errorf("%w: %w", ErrJobPublish, err), d.runs.Update(updateCtx, run))
	}
	return true, nil
}

func activeJob(status model.JobStatus) bool {
	return status == model.JobStatusQueued || status == model.JobStatusRunning
}

// DispatchRecorded publishes a queued intent that was saved transactionally
// with its parent record. A failure leaves the intent available for replay.
func (d *JobDispatcher) DispatchRecorded(ctx context.Context, id uuid.UUID) error {
	run, err := d.runs.Get(ctx, id)
	if err != nil || run.Status != model.JobStatusQueued || d.publisher == nil {
		return err
	}
	envelope, err := mq.NewEnvelope(run.ID, mq.EventType(run.JobType), run.DedupeKey, run.CreatedAt, run.Payload)
	if err != nil {
		return err
	}
	if err := mq.PublishTask(ctx, d.publisher, envelope); err != nil {
		return fmt.Errorf("%w: %w", ErrJobPublish, err)
	}
	return nil
}
