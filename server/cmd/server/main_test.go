package main

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/luo6667/fantasy-hub/server/internal/model"
	"github.com/luo6667/fantasy-hub/server/internal/mq"
	"github.com/luo6667/fantasy-hub/server/internal/repo"
	"github.com/luo6667/fantasy-hub/server/internal/service"
	"github.com/luo6667/fantasy-hub/server/internal/ws"
	amqp "github.com/rabbitmq/amqp091-go"
)

type startupBroker struct {
	routes    []string
	tasks     []mq.Envelope
	replayErr error
}

func (b *startupBroker) Publish(_ context.Context, exchange, key string, wire amqp.Publishing) error {
	var message mq.Envelope
	if err := json.Unmarshal(wire.Body, &message); err != nil {
		return err
	}
	b.routes = append(b.routes, exchange+"/"+key)
	b.tasks = append(b.tasks, message)
	if message.EventType == mq.ReviewImport {
		return b.replayErr
	}
	return nil
}

func TestStartupReplaysQueuedIntentsAndRunsCompensationWhenReplayFails(t *testing.T) {
	for _, replayErr := range []error{nil, errors.New("mock publish failure")} {
		name := "success"
		if replayErr != nil {
			name = "replay failure"
		}
		t.Run(name, func(t *testing.T) {
			now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
			clock := func() time.Time { return now }
			ctx := context.Background()
			r := repo.NewMemory()
			broker := &startupBroker{replayErr: replayErr}
			jobs := service.NewJobDispatcher(r.JobRuns, broker, clock)
			hub := ws.NewHub(nil)
			t.Cleanup(hub.Close)
			system := service.NewSystemService(r, jobs, repo.NewMemoryReservations(clock), hub, service.SystemOptions{
				Now: clock, PRMonitoringEnabled: true, PRSyncStaleAfter: 15 * time.Minute,
			})
			pendingID := uuid.New()
			for _, row := range []model.JobRun{
				{ID: pendingID, JobType: "review.import", DedupeKey: "review_import:test", Status: model.JobStatusQueued,
					CreatedAt: now.Add(-time.Minute), Payload: json.RawMessage(`{"doc_id":"7580fa29-f4a0-484d-9f96-71869880c16b"}`)},
				{JobType: "bookmark.enrich", DedupeKey: "bookmark:test", Status: model.JobStatusQueued,
					CreatedAt: now.Add(-time.Minute), Payload: json.RawMessage(`{"_retry_attempt":1}`)},
				{JobType: "pr.sync", DedupeKey: "pr:sync", Status: model.JobStatusSucceeded, CreatedAt: now.Add(-16 * time.Minute)},
			} {
				if err := r.JobRuns.Create(ctx, &row); err != nil {
					t.Fatal(err)
				}
			}
			err := runStartupTasks(ctx, jobs, system)
			if !errors.Is(err, replayErr) {
				t.Fatalf("startup error = %v, want %v", err, replayErr)
			}
			if !slices.Equal(broker.routes, []string{"fh.tasks/review.import", "fh.tasks/pr.sync", "fh.tasks/report.weekly"}) {
				t.Fatalf("startup task routes = %v", broker.routes)
			}
			if broker.tasks[0].JobID != pendingID || broker.tasks[0].Attempt != 0 ||
				string(broker.tasks[2].Payload) != `{"issue_key":"2026-W52"}` {
				t.Fatalf("startup envelopes = %+v", broker.tasks)
			}
		})
	}
}
