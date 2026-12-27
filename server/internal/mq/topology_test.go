package mq_test

import (
	"fmt"
	"testing"

	"github.com/luo6667/fantasy-hub/server/internal/mq"
	amqp "github.com/rabbitmq/amqp091-go"
)

type declaredExchange struct {
	name, kind                          string
	durable, autoDelete, internal, wait bool
}

type declaredQueue struct {
	durable, autoDelete, exclusive, wait bool
	args                                 amqp.Table
}

type binding struct {
	queue, routingKey, exchange string
	wait                        bool
}

type topologyBroker struct {
	exchanges []declaredExchange
	queues    map[string]declaredQueue
	bindings  map[binding]bool
}

func (b *topologyBroker) ExchangeDeclare(name, kind string, durable, autoDelete, internal, noWait bool, _ amqp.Table) error {
	b.exchanges = append(b.exchanges, declaredExchange{name, kind, durable, autoDelete, internal, !noWait})
	return nil
}

func (b *topologyBroker) QueueDeclare(name string, durable, autoDelete, exclusive, noWait bool, args amqp.Table) (amqp.Queue, error) {
	b.queues[name] = declaredQueue{durable, autoDelete, exclusive, !noWait, args}
	return amqp.Queue{Name: name}, nil
}

func (b *topologyBroker) QueueBind(queue, key, exchange string, noWait bool, _ amqp.Table) error {
	b.bindings[binding{queue, key, exchange, !noWait}] = true
	return nil
}

func TestDeclareTopologyBuildsDelayedRoutesAndDLQ(t *testing.T) {
	broker := &topologyBroker{queues: make(map[string]declaredQueue), bindings: make(map[binding]bool)}
	if err := mq.DeclareTopology(broker); err != nil {
		t.Fatal(err)
	}
	if len(broker.exchanges) != 3 || len(broker.queues) != 26 || len(broker.bindings) != 26 {
		t.Fatalf("exchanges/queues/bindings = %d/%d/%d, want 3/26/26", len(broker.exchanges), len(broker.queues), len(broker.bindings))
	}
	for _, name := range []string{"fh.tasks", "fh.retry", "fh.dlx"} {
		found := false
		for _, exchange := range broker.exchanges {
			if exchange == (declaredExchange{name, "direct", true, false, false, true}) {
				found = true
			}
		}
		if !found {
			t.Errorf("durable direct exchange %q missing", name)
		}
	}
	for name, queue := range broker.queues {
		if !queue.durable || queue.autoDelete || queue.exclusive || !queue.wait {
			t.Errorf("queue %s has incorrect durability or declaration flags: %+v", name, queue)
		}
	}
	if !broker.bindings[binding{"q.dlq.tasks", "dlq.tasks", "fh.dlx", true}] {
		t.Error("DLQ binding missing")
	}

	delays := map[string][]int32{
		"bookmark.enrich":  {15000, 60000, 180000},
		"kb.ingest":        {30000, 120000, 300000},
		"review.extract":   {30000, 120000},
		"kb.review_answer": {10000, 30000},
		"report.weekly":    {60000, 300000},
		"report.notify":    {60000, 180000, 600000},
		"pr.sync":          {30000, 120000},
	}
	for event, retries := range delays {
		main := "q." + event
		queue := broker.queues[main]
		if queue.args["x-dead-letter-exchange"] != "fh.dlx" || queue.args["x-dead-letter-routing-key"] != "dlq.tasks" ||
			!broker.bindings[binding{main, event, "fh.tasks", true}] {
			t.Errorf("main queue %s is missing the task or dead-letter route", main)
		}
		for i, delay := range retries {
			key := fmt.Sprintf("%s.retry.%d", event, i+1)
			queue := broker.queues["q."+key]
			if queue.args["x-message-ttl"] != delay || queue.args["x-dead-letter-exchange"] != "fh.tasks" ||
				queue.args["x-dead-letter-routing-key"] != event ||
				!broker.bindings[binding{"q." + key, key, "fh.retry", true}] {
				t.Errorf("retry queue for %s has wrong TTL or routes: %+v", key, queue)
			}
		}
	}
}
