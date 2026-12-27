package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/luo6667/fantasy-hub/server/internal/model"
	"github.com/luo6667/fantasy-hub/server/internal/mq"
	"github.com/luo6667/fantasy-hub/server/internal/repo"
)

const (
	retryAttemptField = "_retry_attempt"
	publishErrorText  = "task publication failed"
	duplicateJobText  = "coalesced with an overlapping task"
)

type JobLedger struct {
	Runs         repo.Repository[model.JobRun]
	Reservations repo.Reservations
	Now          func() time.Time
	Changed      func(context.Context) error
}

func (l JobLedger) WithJob(ctx context.Context, message mq.Envelope, work func() (mq.JobOutcome, error)) (disposition mq.Disposition, err error) {
	release, claimed, err := l.Reservations.Reserve(ctx, "job:"+string(message.EventType)+":"+message.DedupeKey, 10*time.Minute)
	if err != nil {
		return 0, err
	}
	if !claimed {
		return 0, errors.New("job already claimed")
	}
	defer func() {
		// The persisted outcome governs redelivery even if a release fails.
		_ = releaseAfterRequest(ctx, release)
	}()
	run, err := l.Runs.Get(ctx, message.JobID)
	if errors.Is(err, repo.ErrNotFound) {
		run = model.JobRun{ID: message.JobID, JobType: string(message.EventType), DedupeKey: message.DedupeKey,
			Payload: message.Payload, Status: model.JobStatusQueued, CreatedAt: message.CreatedAt}
		if err := l.Runs.Create(ctx, &run); err != nil {
			return 0, err
		}
	} else if err != nil {
		return 0, err
	}
	if run.JobType != string(message.EventType) || run.DedupeKey != message.DedupeKey {
		return mq.DeadLetter, nil
	}
	if run.Status == model.JobStatusSucceeded || message.Attempt < recordedAttempt(run.Payload) {
		return mq.Acknowledge, nil
	}
	if run.Status == model.JobStatusFailed && run.ErrorMsg != publishErrorText {
		return mq.DeadLetter, nil
	}
	now := l.Now()
	if run.StartedAt == nil {
		duplicate, err := l.hasOverlappingExecution(ctx, run)
		if err != nil {
			return 0, err
		}
		if duplicate {
			run.Status, run.ErrorMsg, run.FinishedAt = model.JobStatusSucceeded, duplicateJobText, &now
			if err := l.Runs.Update(ctx, run); err != nil {
				return 0, err
			}
			l.changed(ctx)
			return mq.Acknowledge, nil
		}
	}
	run.Status, run.StartedAt, run.FinishedAt, run.ErrorMsg = model.JobStatusRunning, &now, nil, ""
	if err := l.Runs.Update(ctx, run); err != nil {
		return 0, err
	}
	l.changed(ctx)
	outcome, workErr := work()
	attempt := message.Attempt
	switch {
	case workErr != nil:
		run.Status = model.JobStatusQueued
	case outcome == mq.JobSucceeded:
		run.Status = model.JobStatusSucceeded
		disposition = mq.Acknowledge
	case outcome == mq.JobRetryScheduled:
		run.Status = model.JobStatusQueued
		attempt++
		disposition = mq.Acknowledge
	case outcome == mq.JobFailed:
		run.Status, run.ErrorMsg = model.JobStatusFailed, "task failed; see business state and DLQ"
		disposition = mq.DeadLetter
	default:
		return 0, errors.New("unknown task outcome")
	}
	if run.Status != model.JobStatusQueued {
		finished := l.Now()
		run.FinishedAt = &finished
	}
	run.Payload, err = payloadWithAttempt(message.Payload, attempt)
	if err != nil {
		return 0, err
	}
	finishCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := l.Runs.Update(finishCtx, run); err != nil {
		return 0, errors.Join(workErr, err)
	}
	l.changed(finishCtx)
	return disposition, workErr
}

// The reservation prevents simultaneous execution. The ledger also preserves
// ownership between retry deliveries, when the reservation has been released.
func (l JobLedger) hasOverlappingExecution(ctx context.Context, run model.JobRun) (bool, error) {
	runs, err := l.Runs.List(ctx)
	if err != nil {
		return false, err
	}
	for _, candidate := range runs {
		if candidate.ID == run.ID || candidate.JobType != run.JobType || candidate.DedupeKey != run.DedupeKey || candidate.StartedAt == nil {
			continue
		}
		if activeJob(candidate.Status) || candidate.Status == model.JobStatusSucceeded &&
			candidate.FinishedAt != nil && run.CreatedAt.Before(*candidate.FinishedAt) {
			return true, nil
		}
	}
	return false, nil
}

func (l JobLedger) changed(ctx context.Context) {
	if l.Changed != nil {
		_ = l.Changed(ctx)
	}
}

func payloadWithAttempt(raw json.RawMessage, attempt int) (json.RawMessage, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil || fields == nil {
		return nil, errors.New("invalid task payload for job ledger")
	}
	fields[retryAttemptField] = json.RawMessage(fmt.Sprint(attempt))
	return json.Marshal(fields)
}

func recordedAttempt(raw json.RawMessage) int {
	var payload struct {
		Attempt int `json:"_retry_attempt"`
	}
	_ = json.Unmarshal(raw, &payload)
	return payload.Attempt
}

// ReplayQueued republishes initial queued intents on startup. The broker
// already owns delayed retry messages, so their ledger entries are skipped.
func (d *JobDispatcher) ReplayQueued(ctx context.Context) error {
	if d.publisher == nil {
		return nil
	}
	runs, err := d.runs.List(ctx)
	if err != nil {
		return err
	}
	var failures []error
	for _, run := range runs {
		if err := ctx.Err(); err != nil {
			return errors.Join(append(failures, err)...)
		}
		if run.Status == model.JobStatusQueued && recordedAttempt(run.Payload) == 0 {
			if err := d.DispatchRecorded(ctx, run.ID); err != nil {
				failures = append(failures, fmt.Errorf("replay %s: %w", run.ID, err))
			}
		}
	}
	return errors.Join(failures...)
}
