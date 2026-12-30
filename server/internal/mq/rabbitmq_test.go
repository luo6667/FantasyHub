package mq

import (
	"context"
	"errors"
	"strings"
	"testing"

	amqp "github.com/rabbitmq/amqp091-go"
)

type fakeConfirmChannel struct {
	returns  chan amqp.Return
	confirms chan amqp.Confirmation
	confirm  bool
	send     func(*fakeConfirmChannel)
}

func (c *fakeConfirmChannel) Confirm(noWait bool) error {
	c.confirm = !noWait
	return nil
}

func (c *fakeConfirmChannel) NotifyReturn(ch chan amqp.Return) chan amqp.Return {
	c.returns = ch
	return ch
}

func (c *fakeConfirmChannel) NotifyPublish(ch chan amqp.Confirmation) chan amqp.Confirmation {
	c.confirms = ch
	return ch
}

func (c *fakeConfirmChannel) PublishWithContext(_ context.Context, _, _ string, mandatory, immediate bool, _ amqp.Publishing) error {
	if !c.confirm || c.returns == nil || c.confirms == nil || !mandatory || immediate {
		return errors.New("publication missing confirms, return handler, or mandatory routing")
	}
	c.send(c)
	return nil
}

func TestPublishConfirmedUsesMandatoryRoutingAndBrokerConfirmation(t *testing.T) {
	for _, test := range []struct {
		name  string
		send  func(*fakeConfirmChannel)
		error string
	}{
		{"routed", func(c *fakeConfirmChannel) { c.confirms <- amqp.Confirmation{Ack: true} }, ""},
		{"returned despite ACK", func(c *fakeConfirmChannel) {
			c.returns <- amqp.Return{ReplyCode: 312, ReplyText: "NO_ROUTE"}
			c.confirms <- amqp.Confirmation{Ack: true}
		}, "NO_ROUTE"},
		{"negative confirm", func(c *fakeConfirmChannel) { c.confirms <- amqp.Confirmation{Ack: false} }, "rejected"},
		{"channel closed", func(c *fakeConfirmChannel) { close(c.confirms) }, "closed"},
	} {
		t.Run(test.name, func(t *testing.T) {
			channel := &fakeConfirmChannel{send: test.send}
			err := publishConfirmed(context.Background(), channel, "fh.tasks", "report.weekly", amqp.Publishing{})
			if test.error == "" {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil || !strings.Contains(err.Error(), test.error) {
				t.Errorf("publish returned %v, want %q", err, test.error)
			}
		})
	}
}
