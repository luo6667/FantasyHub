package mq

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strconv"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

var ErrConsumerClosed = errors.New("RabbitMQ delivery stream closed")

type ConsumerChannel interface {
	Qos(prefetchCount, prefetchSize int, global bool) error
	ConsumeWithContext(ctx context.Context, queue, consumer string, autoAck, exclusive, noLocal, noWait bool, args amqp.Table) (<-chan amqp.Delivery, error)
}

type Handler interface {
	Handle(ctx context.Context, message Envelope) error
	// Failed records terminal business failure and can notify subscribers.
	// It can be replayed, so its side effects must be idempotent.
	Failed(ctx context.Context, message Envelope, cause error) error
}

// Consume runs one business queue on a dedicated consumer channel. On an
// infrastructure failure it requeues the delivery and returns to the caller.
func Consume(ctx context.Context, channel ConsumerChannel, publisher Publisher, jobs JobStore, event EventType, handler Handler) error {
	spec, exists := specFor(event)
	if !exists {
		return fmt.Errorf("unknown consumer event %q", event)
	}
	if channel == nil || publisher == nil || jobs == nil || handler == nil {
		return errors.New("consumer channel, publisher, job store and handler are required")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	queue := "q." + string(event)
	if err := channel.Qos(spec.prefetch, 0, false); err != nil {
		return fmt.Errorf("set QoS for %s: %w", queue, err)
	}
	deliveries, err := channel.ConsumeWithContext(ctx, queue, "", false, false, false, false, nil)
	if err != nil {
		return fmt.Errorf("consume %s: %w", queue, err)
	}
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case delivery, open := <-deliveries:
			if !open {
				if err := ctx.Err(); err != nil {
					return err
				}
				return fmt.Errorf("%w: %s", ErrConsumerClosed, queue)
			}
			if err := consumeDelivery(ctx, publisher, jobs, spec, handler, delivery); err != nil {
				return fmt.Errorf("consume delivery on %s: %w", queue, err)
			}
		}
	}
}

func consumeDelivery(ctx context.Context, publisher Publisher, jobs JobStore, spec taskSpec, handler Handler, delivery amqp.Delivery) error {
	if err := ctx.Err(); err != nil {
		return errors.Join(err, delivery.Nack(false, true))
	}
	message, err := decodeEnvelope(delivery.Body, spec)
	if err != nil {
		return delivery.Nack(false, false)
	}
	outcome, err := jobs.WithJob(ctx, message, func() (JobOutcome, error) {
		cause := handler.Handle(ctx, message)
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		if cause == nil {
			return JobSucceeded, nil
		}
		if message.Attempt < message.MaxRetries && isRetryable(cause) {
			next := message
			next.Attempt++
			key, expiration := retryRoute(spec, next.Attempt, cause)
			if err := publishEnvelope(ctx, publisher, RetryExchange, key, next, expiration); err != nil {
				return 0, err
			}
			return JobRetryScheduled, nil
		}
		if err := handler.Failed(ctx, message, cause); err != nil {
			return 0, fmt.Errorf("record terminal failure for %s: %w", message.JobID, err)
		}
		return JobFailed, nil
	})
	if err != nil {
		return errors.Join(err, delivery.Nack(false, true))
	}
	switch outcome {
	case Acknowledge:
		return delivery.Ack(false)
	case DeadLetter:
		return delivery.Nack(false, false)
	default:
		return errors.Join(errors.New("unknown job disposition"), delivery.Nack(false, true))
	}
}

func decodeEnvelope(body []byte, spec taskSpec) (Envelope, error) {
	var wire struct {
		Envelope
		Attempt    *int `json:"attempt"`
		MaxRetries *int `json:"max_retries"`
	}
	if err := json.Unmarshal(body, &wire); err != nil {
		return Envelope{}, err
	}
	if wire.Attempt == nil || wire.MaxRetries == nil {
		return Envelope{}, fmt.Errorf("%w: attempt and max_retries are required", ErrInvalidEnvelope)
	}
	message := wire.Envelope
	message.Attempt, message.MaxRetries = *wire.Attempt, *wire.MaxRetries
	return message, message.validate(spec)
}

type retryableError struct{ error }

func (e retryableError) Unwrap() error { return e.error }

// Retryable marks a transient handler error, such as an upstream HTTP 429.
func Retryable(err error) error {
	if err == nil {
		return nil
	}
	return retryableError{err}
}

func isRetryable(err error) bool {
	var marked retryableError
	if errors.As(err, &marked) {
		return true
	}
	var timeout net.Error
	return errors.As(err, &timeout) && timeout.Timeout()
}

func retryRoute(spec taskSpec, attempt int, cause error) (string, string) {
	var limited interface{ RetryDelay() time.Duration }
	if spec.event == PRSync && errors.As(cause, &limited) && limited.RetryDelay() > spec.retryDelays[attempt-1] {
		return "pr.sync.cooldown", strconv.FormatInt(limited.RetryDelay().Milliseconds()+1, 10)
	}
	return retryRoutingKey(spec.event, attempt), ""
}
