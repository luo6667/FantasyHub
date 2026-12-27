package mq

import (
	"context"
	"fmt"
	"sync"
	"time"
)

type Registration struct {
	Event   EventType
	Handler Handler
}

type ConsumerRunner interface {
	Consume(context.Context, JobStore, EventType, Handler) error
}

func ValidateConsumers(registrations []Registration) error {
	seen := make(map[EventType]bool, len(registrations))
	for _, r := range registrations {
		if _, ok := specFor(r.Event); !ok || r.Handler == nil || seen[r.Event] {
			return fmt.Errorf("invalid consumer registration for %s", r.Event)
		}
		seen[r.Event] = true
	}
	for _, spec := range taskSpecs {
		if !seen[spec.event] {
			return fmt.Errorf("missing consumer for %s", spec.event)
		}
	}
	return nil
}

// RunConsumers keeps one consumer channel per task queue. Channel errors
// restart the affected subscription after a delay, allowing safe requeues.
func RunConsumers(ctx context.Context, broker ConsumerRunner, jobs JobStore, registrations []Registration, onError func(EventType, error)) error {
	if err := ValidateConsumers(registrations); err != nil {
		return err
	}
	var workers sync.WaitGroup
	for _, registration := range registrations {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for ctx.Err() == nil {
				err := broker.Consume(ctx, jobs, registration.Event, registration.Handler)
				if ctx.Err() != nil {
					return
				}
				if err != nil && onError != nil {
					onError(registration.Event, err)
				}
				timer := time.NewTimer(2 * time.Second)
				select {
				case <-ctx.Done():
					timer.Stop()
					return
				case <-timer.C:
				}
			}
		}()
	}
	workers.Wait()
	return ctx.Err()
}
