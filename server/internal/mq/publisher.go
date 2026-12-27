package mq

import (
	"context"
	"encoding/json"
	"fmt"

	amqp "github.com/rabbitmq/amqp091-go"
)

// Publisher reports success after the message was routed and positively
// confirmed by the broker.
type Publisher interface {
	Publish(ctx context.Context, exchange, routingKey string, message amqp.Publishing) error
}

func PublishTask(ctx context.Context, publisher Publisher, message Envelope) error {
	spec, exists := specFor(message.EventType)
	if !exists {
		return fmt.Errorf("%w: unknown event type %q", ErrInvalidEnvelope, message.EventType)
	}
	if err := message.validate(spec); err != nil {
		return err
	}
	if message.Attempt != 0 {
		return fmt.Errorf("%w: initial attempt must be zero", ErrInvalidEnvelope)
	}
	return publishEnvelope(ctx, publisher, TasksExchange, string(message.EventType), message, "")
}

func publishEnvelope(ctx context.Context, publisher Publisher, exchange, key string, message Envelope, expiration string) error {
	body, err := json.Marshal(message)
	if err != nil {
		return fmt.Errorf("encode task envelope: %w", err)
	}
	if err := publisher.Publish(ctx, exchange, key, amqp.Publishing{
		ContentType: "application/json",
		Expiration:  expiration, DeliveryMode: amqp.Persistent,
		MessageId: message.JobID.String(),
		Timestamp: message.CreatedAt,
		Type:      string(message.EventType),
		Body:      body,
	}); err != nil {
		return fmt.Errorf("publish %s/%s: %w", exchange, key, err)
	}
	return nil
}
