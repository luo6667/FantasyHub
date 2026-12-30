package mq_test

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/luo6667/fantasy-hub/server/internal/mq"
	amqp "github.com/rabbitmq/amqp091-go"
)

type publication struct {
	exchange, key string
	message       amqp.Publishing
}

type fakePublisher struct {
	published []publication
	result    error
	onPublish func()
}

func (p *fakePublisher) Publish(_ context.Context, exchange, key string, message amqp.Publishing) error {
	p.published = append(p.published, publication{exchange, key, message})
	if p.onPublish != nil {
		p.onPublish()
	}
	return p.result
}

func TestPublishTaskUsesDocumentedEnvelope(t *testing.T) {
	publisher := &fakePublisher{}
	id := uuid.MustParse("00000000-0000-4000-8000-000000000012")
	created := time.Date(2026, 12, 26, 15, 30, 0, 0, time.FixedZone("UTC+8", 8*60*60))
	envelope, err := mq.NewEnvelope(id, mq.ReviewImport, "review_import:doc", created, json.RawMessage(`{"doc_id":"doc"}`))
	if err != nil {
		t.Fatal(err)
	}
	if err := mq.PublishTask(context.Background(), publisher, envelope); err != nil {
		t.Fatal(err)
	}
	if len(publisher.published) != 1 {
		t.Fatalf("publications = %d, want 1", len(publisher.published))
	}
	got := publisher.published[0]
	if got.exchange != "fh.tasks" || got.key != "review.import" || got.message.DeliveryMode != amqp.Persistent ||
		got.message.ContentType != "application/json" || got.message.MessageId != id.String() {
		t.Errorf("unexpected primary publication: %+v", got)
	}
	var actual, want any
	if err := json.Unmarshal(got.message.Body, &actual); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(`{"job_id":"00000000-0000-4000-8000-000000000012","event_type":"review.import","dedupe_key":"review_import:doc","attempt":0,"max_retries":2,"created_at":"2026-12-26T15:30:00+08:00","payload":{"doc_id":"doc"}}`), &want); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(actual, want) {
		t.Errorf("published envelope = %s, want %+v", got.message.Body, want)
	}
}

func TestPublishTaskRejectsInvalidEnvelope(t *testing.T) {
	publisher := &fakePublisher{}
	envelope, err := mq.NewEnvelope(uuid.New(), mq.ReportWeekly, "report:test", time.Now(), nil)
	if err != nil {
		t.Fatal(err)
	}
	envelope.MaxRetries = 5
	if err := mq.PublishTask(context.Background(), publisher, envelope); err == nil || len(publisher.published) != 0 {
		t.Fatalf("invalid envelope published: %+v, err = %v", publisher.published, err)
	}
}
