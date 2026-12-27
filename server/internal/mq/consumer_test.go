package mq_test

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/luo6667/fantasy-hub/server/internal/mq"
	amqp "github.com/rabbitmq/amqp091-go"
)

type fakeBroker struct {
	fakePublisher
	deliveries  []amqp.Delivery
	acks        []string
	queue       string
	prefetch    int
	qosWasFirst bool
	autoAck     bool
}

func (b *fakeBroker) Qos(count, size int, global bool) error {
	if count <= 0 || size != 0 || global {
		return errors.New("unexpected QoS")
	}
	b.prefetch = count
	return nil
}

func (b *fakeBroker) ConsumeWithContext(_ context.Context, queue, _ string, autoAck, exclusive, noLocal, noWait bool, _ amqp.Table) (<-chan amqp.Delivery, error) {
	if exclusive || noLocal || noWait {
		return nil, errors.New("unexpected consumer options")
	}
	b.queue, b.autoAck, b.qosWasFirst = queue, autoAck, b.prefetch > 0
	stream := make(chan amqp.Delivery, len(b.deliveries))
	for _, delivery := range b.deliveries {
		stream <- delivery
	}
	close(stream)
	return stream, nil
}

func (b *fakeBroker) Ack(_ uint64, multiple bool) error {
	if multiple {
		return errors.New("unexpected batch ACK")
	}
	b.acks = append(b.acks, "ack")
	return nil
}

func (b *fakeBroker) Nack(_ uint64, multiple, requeue bool) error {
	if multiple {
		return errors.New("unexpected batch NACK")
	}
	if requeue {
		b.acks = append(b.acks, "requeue")
	} else {
		b.acks = append(b.acks, "dlq")
	}
	return nil
}

func (b *fakeBroker) Reject(tag uint64, requeue bool) error {
	return b.Nack(tag, false, requeue)
}

func (b *fakeBroker) deliver(t *testing.T, messages ...mq.Envelope) {
	t.Helper()
	for _, message := range messages {
		body, err := json.Marshal(message)
		if err != nil {
			t.Fatal(err)
		}
		b.deliveries = append(b.deliveries, amqp.Delivery{
			Acknowledger: b, DeliveryTag: uint64(len(b.deliveries) + 1), Body: body,
		})
	}
}

type taskHandler struct {
	handle func(context.Context, mq.Envelope) error
	fail   func(context.Context, mq.Envelope, error) error
}

func (h taskHandler) Handle(ctx context.Context, message mq.Envelope) error {
	return h.handle(ctx, message)
}

func (h taskHandler) Failed(ctx context.Context, message mq.Envelope, cause error) error {
	if h.fail == nil {
		return errors.New("unexpected failure callback")
	}
	return h.fail(ctx, message, cause)
}

func TestConsumeSetsQoSAndAcknowledgesCompletedDuplicates(t *testing.T) {
	for _, test := range []struct {
		event    mq.EventType
		prefetch int
	}{
		{mq.BookmarkEnrich, 3}, {mq.KBIngest, 2}, {mq.ReviewExtract, 2},
		{mq.KBReviewAnswer, 3}, {mq.ReportWeekly, 1}, {mq.ReportNotify, 1}, {mq.PRSync, 1},
	} {
		t.Run(string(test.event), func(t *testing.T) {
			message := taskEnvelope(t, test.event)
			broker := &fakeBroker{}
			broker.deliver(t, message, message)
			calls := 0
			consumeToEnd(t, broker, mq.NewMemoryJobStore(), test.event, taskHandler{
				handle: func(_ context.Context, _ mq.Envelope) error {
					calls++
					return nil
				},
			})
			if broker.prefetch != test.prefetch || !broker.qosWasFirst || broker.autoAck || broker.queue != "q."+string(test.event) {
				t.Errorf("consumer setup = %d, QoS first=%v, auto-ACK=%v, queue=%s", broker.prefetch, broker.qosWasFirst, broker.autoAck, broker.queue)
			}
			if calls != 1 || !reflect.DeepEqual(broker.acks, []string{"ack", "ack"}) || len(broker.published) != 0 {
				t.Errorf("calls=%d, dispositions=%v, publishes=%v", calls, broker.acks, broker.published)
			}
		})
	}
}

func TestConsumeConfirmsRetryBeforeAcknowledgingOriginal(t *testing.T) {
	msg := taskEnvelope(t, mq.BookmarkEnrich)
	duplicate := msg
	duplicate.JobID = uuid.New()
	broker := &fakeBroker{}
	broker.deliver(t, msg, msg, duplicate)
	broker.onPublish = func() {
		if len(broker.acks) != 0 {
			t.Error("original was acknowledged before the retry publication was confirmed")
		}
	}
	store := mq.NewMemoryJobStore()
	calls := 0
	consumeToEnd(t, broker, store, msg.EventType, taskHandler{handle: func(_ context.Context, _ mq.Envelope) error {
		calls++
		return mq.Retryable(errors.New("upstream rate limited"))
	}})
	if calls != 1 || !reflect.DeepEqual(broker.acks, []string{"ack", "ack", "ack"}) || len(broker.published) != 1 {
		t.Fatalf("calls=%d, dispositions=%v, publications=%d", calls, broker.acks, len(broker.published))
	}
	p := broker.published[0]
	var retry mq.Envelope
	if err := json.Unmarshal(p.message.Body, &retry); err != nil {
		t.Fatal(err)
	}
	if p.exchange != "fh.retry" || p.key != "bookmark.enrich.retry.1" || p.message.Expiration != "" ||
		retry.Attempt != 1 || retry.MaxRetries != 3 || retry.JobID != msg.JobID || retry.DedupeKey != msg.DedupeKey ||
		!retry.CreatedAt.Equal(msg.CreatedAt) || string(retry.Payload) != string(msg.Payload) {
		t.Errorf("retry publication = %+v, decoded = %+v", p, retry)
	}

	replay := &fakeBroker{}
	replay.deliver(t, retry, duplicate, retry)
	calls = 0
	consumeToEnd(t, replay, store, msg.EventType, taskHandler{handle: func(_ context.Context, envelope mq.Envelope) error {
		calls++
		if envelope.Attempt != 1 || envelope.JobID != msg.JobID {
			t.Errorf("replayed wrong task: %+v", envelope)
		}
		return nil
	}})
	if calls != 1 || !reflect.DeepEqual(replay.acks, []string{"ack", "ack", "ack"}) {
		t.Errorf("retry handler calls=%d, dispositions=%v", calls, replay.acks)
	}
}

func TestConsumeCallsFailureHookBeforeDeadLettering(t *testing.T) {
	for _, test := range []struct {
		name    string
		attempt int
		cause   error
	}{
		{"retry exhausted", 2, mq.Retryable(errors.New("still unavailable"))},
		{"permanent failure", 0, errors.New("invalid source data")},
	} {
		t.Run(test.name, func(t *testing.T) {
			msg := taskEnvelope(t, mq.PRSync)
			msg.Attempt = test.attempt
			broker := &fakeBroker{}
			broker.deliver(t, msg, msg)
			failures := 0
			consumeToEnd(t, broker, mq.NewMemoryJobStore(), msg.EventType, taskHandler{
				handle: func(_ context.Context, _ mq.Envelope) error { return test.cause },
				fail: func(_ context.Context, envelope mq.Envelope, err error) error {
					failures++
					if len(broker.acks) != 0 || envelope.JobID != msg.JobID || !errors.Is(err, test.cause) {
						t.Error("failure hook was called too late or received the wrong task or error")
					}
					return nil
				},
			})
			if failures != 1 || !reflect.DeepEqual(broker.acks, []string{"dlq", "dlq"}) || len(broker.published) != 0 {
				t.Errorf("failures=%d, dispositions=%v, publishes=%v", failures, broker.acks, broker.published)
			}
		})
	}
}

func TestConsumeRequeuesIfRetryPublishOrFailureHookFails(t *testing.T) {
	cannotPersist := errors.New("temporarily unavailable")
	for _, test := range []struct {
		name      string
		handleErr error
		confirm   error
	}{
		{"unconfirmed retry", mq.Retryable(errors.New("upstream timed out")), cannotPersist},
		{"failure hook error", errors.New("invalid task data"), nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			message := taskEnvelope(t, mq.KBIngest)
			broker := &fakeBroker{fakePublisher: fakePublisher{result: test.confirm}}
			broker.deliver(t, message)
			err := mq.Consume(context.Background(), broker, broker, mq.NewMemoryJobStore(), message.EventType, taskHandler{
				handle: func(_ context.Context, _ mq.Envelope) error { return test.handleErr },
				fail:   func(_ context.Context, _ mq.Envelope, _ error) error { return cannotPersist },
			})
			if !errors.Is(err, cannotPersist) || !reflect.DeepEqual(broker.acks, []string{"requeue"}) {
				t.Errorf("error=%v, dispositions=%v, want infra error and requeue", err, broker.acks)
			}
		})
	}
}

func TestConsumeDeadLettersMalformedAndMisroutedTasks(t *testing.T) {
	broker := &fakeBroker{}
	broker.deliver(t, taskEnvelope(t, mq.PRSync))
	broker.deliveries = append(broker.deliveries, amqp.Delivery{
		Acknowledger: broker, DeliveryTag: 2, Body: []byte(`{"not":"an envelope"}`),
	})
	consumeToEnd(t, broker, mq.NewMemoryJobStore(), mq.KBIngest, taskHandler{
		handle: func(_ context.Context, _ mq.Envelope) error {
			t.Fatal("invalid task reached the handler")
			return nil
		},
	})
	if !reflect.DeepEqual(broker.acks, []string{"dlq", "dlq"}) {
		t.Errorf("dispositions = %v, want two DLQ NACKs", broker.acks)
	}
}

func TestConcurrentConsumersRunTheSameJobOnce(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	store := mq.NewMemoryJobStore()
	message := taskEnvelope(t, mq.ReportWeekly)
	first, second := &fakeBroker{}, &fakeBroker{}
	first.deliver(t, message)
	second.deliver(t, message)
	scheduled := make(chan struct{})
	release := make(chan struct{})
	var calls atomic.Int32
	handler := taskHandler{handle: func(ctx context.Context, _ mq.Envelope) error {
		if calls.Add(1) == 1 {
			close(scheduled)
		}
		select {
		case <-release:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}}
	results := make(chan error, 2)
	go func() { results <- mq.Consume(ctx, first, first, store, message.EventType, handler) }()
	select {
	case <-scheduled:
	case <-ctx.Done():
		t.Fatal("first job did not run")
	}
	go func() { results <- mq.Consume(ctx, second, second, store, message.EventType, handler) }()
	close(release)
	for range 2 {
		if err := <-results; !errors.Is(err, mq.ErrConsumerClosed) {
			t.Fatalf("consumer returned %v", err)
		}
	}
	if calls.Load() != 1 || !reflect.DeepEqual(first.acks, []string{"ack"}) ||
		!reflect.DeepEqual(second.acks, []string{"ack"}) {
		t.Errorf("handler calls=%d, first dispositions=%v, second dispositions=%v", calls.Load(), first.acks, second.acks)
	}
}

func taskEnvelope(t *testing.T, event mq.EventType) mq.Envelope {
	t.Helper()
	message, err := mq.NewEnvelope(uuid.New(), event, string(event)+":item", time.Now(), json.RawMessage(`{"id":"item"}`))
	if err != nil {
		t.Fatal(err)
	}
	return message
}

func consumeToEnd(t *testing.T, broker *fakeBroker, store mq.JobStore, event mq.EventType, handler mq.Handler) {
	t.Helper()
	if err := mq.Consume(context.Background(), broker, broker, store, event, handler); !errors.Is(err, mq.ErrConsumerClosed) {
		t.Fatalf("Consume returned %v, want drained fake delivery stream", err)
	}
}
