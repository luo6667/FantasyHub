package mq

import (
	"fmt"
	"strconv"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

type EventType string

const (
	BookmarkEnrich EventType = "bookmark.enrich"
	KBIngest       EventType = "kb.ingest"
	ReviewExtract  EventType = "review.extract"
	KBReviewAnswer EventType = "kb.review_answer"
	ReportWeekly   EventType = "report.weekly"
	ReportNotify   EventType = "report.notify"
	PRSync         EventType = "pr.sync"

	TasksExchange = "fh.tasks"
	RetryExchange = "fh.retry"
	DLXExchange   = "fh.dlx"
	DLQ           = "q.dlq.tasks"
	dlqRoutingKey = "dlq.tasks"
)

type taskSpec struct {
	event       EventType
	prefetch    int
	retryDelays []time.Duration
}

var taskSpecs = [...]taskSpec{
	{BookmarkEnrich, 3, []time.Duration{15 * time.Second, 60 * time.Second, 180 * time.Second}},
	{KBIngest, 2, []time.Duration{30 * time.Second, 120 * time.Second, 300 * time.Second}},
	{ReviewExtract, 2, []time.Duration{30 * time.Second, 120 * time.Second}},
	{KBReviewAnswer, 3, []time.Duration{10 * time.Second, 30 * time.Second}},
	{ReportWeekly, 1, []time.Duration{60 * time.Second, 300 * time.Second}},
	{ReportNotify, 1, []time.Duration{60 * time.Second, 180 * time.Second, 600 * time.Second}},
	{PRSync, 1, []time.Duration{30 * time.Second, 120 * time.Second}},
}

func specFor(event EventType) (taskSpec, bool) {
	for _, spec := range taskSpecs {
		if spec.event == event {
			return spec, true
		}
	}
	return taskSpec{}, false
}

func retryRoutingKey(event EventType, attempt int) string {
	return string(event) + ".retry." + strconv.Itoa(attempt)
}

type TopologyChannel interface {
	ExchangeDeclare(name, kind string, durable, autoDelete, internal, noWait bool, args amqp.Table) error
	QueueDeclare(name string, durable, autoDelete, exclusive, noWait bool, args amqp.Table) (amqp.Queue, error)
	QueueBind(name, key, exchange string, noWait bool, args amqp.Table) error
}

func DeclareTopology(channel TopologyChannel) error {
	for _, exchange := range []string{TasksExchange, RetryExchange, DLXExchange} {
		if err := channel.ExchangeDeclare(exchange, "direct", true, false, false, false, nil); err != nil {
			return fmt.Errorf("declare exchange %s: %w", exchange, err)
		}
	}
	if err := declareBoundQueue(channel, DLQ, DLXExchange, dlqRoutingKey, nil); err != nil {
		return err
	}

	// Per-message expiration honours longer GitHub rate limit windows.
	if err := declareBoundQueue(channel, "q.pr.sync.cooldown", RetryExchange, "pr.sync.cooldown", amqp.Table{
		"x-dead-letter-exchange": TasksExchange, "x-dead-letter-routing-key": string(PRSync),
	}); err != nil {
		return err
	}
	for _, spec := range taskSpecs {
		eventKey := string(spec.event)
		if err := declareBoundQueue(channel, "q."+eventKey, TasksExchange, eventKey, amqp.Table{
			"x-dead-letter-exchange":    DLXExchange,
			"x-dead-letter-routing-key": dlqRoutingKey,
		}); err != nil {
			return err
		}
		for i, delay := range spec.retryDelays {
			key := retryRoutingKey(spec.event, i+1)
			if err := declareBoundQueue(channel, "q."+key, RetryExchange, key, amqp.Table{
				"x-message-ttl":             int32(delay.Milliseconds()),
				"x-dead-letter-exchange":    TasksExchange,
				"x-dead-letter-routing-key": eventKey,
			}); err != nil {
				return err
			}
		}
	}
	return nil
}

func declareBoundQueue(channel TopologyChannel, queue, exchange, key string, args amqp.Table) error {
	if _, err := channel.QueueDeclare(queue, true, false, false, false, args); err != nil {
		return fmt.Errorf("declare queue %s: %w", queue, err)
	}
	if err := channel.QueueBind(queue, key, exchange, false, nil); err != nil {
		return fmt.Errorf("bind queue %s to %s: %w", queue, exchange, err)
	}
	return nil
}
