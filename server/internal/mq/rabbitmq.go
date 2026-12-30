package mq

import (
	"context"
	"errors"
	"fmt"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

const confirmTimeout = 10 * time.Second

type RabbitMQ struct {
	conn *amqp.Connection
}

func Dial(url string) (*RabbitMQ, error) {
	// Recover the connection and its registered consumers even after long sleeps.
	recovery := amqp.DefaultReconnectionConfig.Clone()
	recovery.MaxRetryCount = 1 << 30
	recovery.RetryInterval = 5 * time.Second
	conn, err := amqp.DialConfig(url, amqp.Config{Locale: "en_US", Recovery: &amqp.Recovery{ReconnectionConfig: recovery}})
	if err != nil {
		return nil, fmt.Errorf("connect to RabbitMQ: %w", err)
	}
	if err := initializeTopology(conn); err != nil {
		_ = conn.Close()
		return nil, err
	}
	return &RabbitMQ{conn: conn}, nil
}

func initializeTopology(conn *amqp.Connection) error {
	channel, err := conn.Channel()
	if err != nil {
		return fmt.Errorf("open RabbitMQ topology channel: %w", err)
	}
	defer channel.Close()
	return DeclareTopology(channel)
}

func (b *RabbitMQ) Close() error {
	deadline := time.Now().Add(3 * time.Second)
	closed := make(chan error, 1)
	// CloseDeadline bounds the handshake. An ongoing reconnect can still
	// hold the connection lock, so also bound how long shutdown waits.
	go func() { closed <- b.conn.CloseDeadline(deadline) }()
	timer := time.NewTimer(time.Until(deadline))
	defer timer.Stop()
	select {
	case err := <-closed:
		if errors.Is(err, amqp.ErrClosed) {
			return nil
		}
		return err
	case <-timer.C:
		return context.DeadlineExceeded
	}
}

func (b *RabbitMQ) Consume(ctx context.Context, jobs JobStore, event EventType, handler Handler) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	channel, err := b.conn.Channel()
	if err != nil {
		return fmt.Errorf("open RabbitMQ consumer channel: %w", err)
	}
	defer channel.Close()
	return Consume(ctx, channel, b, jobs, event, handler)
}

func (b *RabbitMQ) Publish(ctx context.Context, exchange, key string, message amqp.Publishing) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	// A dedicated channel keeps a single publication and its return and
	// confirm correlated even when other goroutines publish concurrently.
	channel, err := b.conn.Channel()
	if err != nil {
		return fmt.Errorf("open RabbitMQ publisher channel: %w", err)
	}
	defer channel.Close()

	ctx, cancel := context.WithTimeout(ctx, confirmTimeout)
	defer cancel()
	return publishConfirmed(ctx, channel, exchange, key, message)
}

type confirmationChannel interface {
	Confirm(noWait bool) error
	NotifyReturn(chan amqp.Return) chan amqp.Return
	NotifyPublish(chan amqp.Confirmation) chan amqp.Confirmation
	PublishWithContext(ctx context.Context, exchange, key string, mandatory, immediate bool, message amqp.Publishing) error
}

func publishConfirmed(ctx context.Context, channel confirmationChannel, exchange, key string, message amqp.Publishing) error {
	if err := channel.Confirm(false); err != nil {
		return fmt.Errorf("enable RabbitMQ publisher confirms: %w", err)
	}
	returns := channel.NotifyReturn(make(chan amqp.Return, 1))
	confirms := channel.NotifyPublish(make(chan amqp.Confirmation, 1))
	if err := channel.PublishWithContext(ctx, exchange, key, true, false, message); err != nil {
		return err
	}

	select {
	case <-ctx.Done():
		return ctx.Err()
	case confirmation, open := <-confirms:
		// RabbitMQ sends basic.return before confirming an unroutable
		// mandatory message. amqp091-go dispatches them in that order.
		select {
		case returned, ok := <-returns:
			if ok {
				return fmt.Errorf("RabbitMQ returned message: %d %s", returned.ReplyCode, returned.ReplyText)
			}
		default:
		}
		if !open {
			return errors.New("RabbitMQ publisher channel closed before confirmation")
		}
		if !confirmation.Ack {
			return errors.New("RabbitMQ rejected the publication")
		}
		return nil
	}
}
