package mq

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

var ErrInvalidEnvelope = errors.New("invalid task envelope")

type Envelope struct {
	JobID      uuid.UUID       `json:"job_id"`
	EventType  EventType       `json:"event_type"`
	DedupeKey  string          `json:"dedupe_key"`
	Attempt    int             `json:"attempt"`
	MaxRetries int             `json:"max_retries"`
	CreatedAt  time.Time       `json:"created_at"`
	Payload    json.RawMessage `json:"payload"`
}

func NewEnvelope(id uuid.UUID, event EventType, dedupeKey string, createdAt time.Time, payload json.RawMessage) (Envelope, error) {
	spec, exists := specFor(event)
	if !exists {
		return Envelope{}, fmt.Errorf("%w: unknown event type %q", ErrInvalidEnvelope, event)
	}
	if len(payload) == 0 {
		payload = json.RawMessage("{}")
	}
	message := Envelope{
		JobID: id, EventType: event, DedupeKey: dedupeKey, MaxRetries: len(spec.retryDelays),
		CreatedAt: createdAt, Payload: bytes.Clone(payload),
	}
	if err := message.validate(spec); err != nil {
		return Envelope{}, err
	}
	return message, nil
}

func (e Envelope) validate(spec taskSpec) error {
	if e.EventType != spec.event {
		return fmt.Errorf("%w: event %q does not match %q", ErrInvalidEnvelope, e.EventType, spec.event)
	}
	if e.JobID == uuid.Nil || e.CreatedAt.IsZero() || strings.TrimSpace(e.DedupeKey) == "" ||
		!utf8.ValidString(e.DedupeKey) || utf8.RuneCountInString(e.DedupeKey) > 128 {
		return fmt.Errorf("%w: missing or invalid job_id, created_at, or dedupe_key", ErrInvalidEnvelope)
	}
	if e.MaxRetries < 0 || e.MaxRetries > len(spec.retryDelays) || e.Attempt < 0 || e.Attempt > e.MaxRetries {
		return fmt.Errorf("%w: invalid retry limits", ErrInvalidEnvelope)
	}
	payload := bytes.TrimSpace(e.Payload)
	if len(payload) == 0 || payload[0] != '{' || !json.Valid(payload) {
		return fmt.Errorf("%w: payload must be a JSON object", ErrInvalidEnvelope)
	}
	return nil
}
