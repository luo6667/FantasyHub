package mq

import (
	"context"
	"errors"
	"sync"

	"github.com/google/uuid"
)

type JobOutcome uint8

const (
	JobSucceeded JobOutcome = iota + 1
	JobRetryScheduled
	JobFailed
)

type Disposition uint8

const (
	Acknowledge Disposition = iota + 1
	DeadLetter
)

// JobStore must claim a job atomically by ID and active event/dedupe key, skip
// completed work and stale attempts, and record the outcome before returning
// the disposition. If work fails, the delivery stays eligible for redelivery.
// A durable adapter can also skip jobs based on the persisted business status.
type JobStore interface {
	WithJob(ctx context.Context, message Envelope, work func() (JobOutcome, error)) (Disposition, error)
}

type jobKey struct {
	event EventType
	key   string
}

type memoryJob struct {
	key     jobKey
	done    chan struct{}
	outcome JobOutcome
	attempt int
}

// MemoryJobStore is an in-process implementation for tests and local use.
// Consumers in different processes must share a durable JobStore.
type MemoryJobStore struct {
	mu     sync.Mutex
	jobs   map[uuid.UUID]*memoryJob
	active map[jobKey]uuid.UUID
}

func NewMemoryJobStore() *MemoryJobStore {
	return &MemoryJobStore{jobs: make(map[uuid.UUID]*memoryJob), active: make(map[jobKey]uuid.UUID)}
}

func (s *MemoryJobStore) WithJob(ctx context.Context, message Envelope, work func() (JobOutcome, error)) (Disposition, error) {
	key := jobKey{event: message.EventType, key: message.DedupeKey}
	for {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		job, wait, disposition := s.reserve(message, key)
		if job != nil {
			return s.run(message, job, work)
		}
		if wait == nil {
			return disposition, nil
		}
		select {
		case <-wait:
		case <-ctx.Done():
			return 0, ctx.Err()
		}
	}
}

func (s *MemoryJobStore) reserve(message Envelope, key jobKey) (*memoryJob, <-chan struct{}, Disposition) {
	s.mu.Lock()
	defer s.mu.Unlock()

	job, exists := s.jobs[message.JobID]
	if !exists {
		job = &memoryJob{key: key}
		s.jobs[message.JobID] = job
	} else if job.key != key {
		return nil, nil, DeadLetter
	}
	switch job.outcome {
	case JobSucceeded:
		return nil, nil, Acknowledge
	case JobFailed:
		if message.Attempt == job.attempt {
			return nil, nil, DeadLetter
		}
		return nil, nil, Acknowledge
	case JobRetryScheduled:
		if message.Attempt <= job.attempt {
			return nil, nil, Acknowledge
		}
	}
	if owner, occupied := s.active[key]; occupied && owner != message.JobID {
		job.outcome = JobSucceeded
		return nil, nil, Acknowledge
	}
	if job.done != nil {
		return nil, job.done, 0
	}
	s.active[key] = message.JobID
	job.done = make(chan struct{})
	return job, nil, 0
}

func (s *MemoryJobStore) run(message Envelope, job *memoryJob, work func() (JobOutcome, error)) (Disposition, error) {
	var committed JobOutcome
	defer func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if committed != 0 {
			job.outcome, job.attempt = committed, message.Attempt
			if committed != JobRetryScheduled {
				delete(s.active, job.key)
			}
		}
		close(job.done)
		job.done = nil
	}()

	outcome, err := work()
	if err != nil {
		return 0, err
	}
	switch outcome {
	case JobSucceeded, JobRetryScheduled:
		committed = outcome
		return Acknowledge, nil
	case JobFailed:
		committed = outcome
		return DeadLetter, nil
	default:
		return 0, errors.New("unknown job outcome")
	}
}
