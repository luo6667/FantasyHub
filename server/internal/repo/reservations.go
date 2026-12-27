package repo

import (
	"context"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

type ReleaseReservation func(context.Context) error

// Reservations claims a key until TTL expiry or an explicit release. Release
// affects only the claim returned to its owner.
type Reservations interface {
	Reserve(ctx context.Context, key string, ttl time.Duration) (ReleaseReservation, bool, error)
}

type reservation struct {
	token     uuid.UUID
	expiresAt time.Time
}

type MemoryReservations struct {
	mu      sync.Mutex
	now     func() time.Time
	entries map[string]reservation
}

func NewMemoryReservations(now func() time.Time) *MemoryReservations {
	return &MemoryReservations{now: now, entries: make(map[string]reservation)}
}

func (m *MemoryReservations) Reserve(ctx context.Context, key string, ttl time.Duration) (ReleaseReservation, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	now := m.now()
	for name, claim := range m.entries {
		if !claim.expiresAt.After(now) {
			delete(m.entries, name)
		}
	}
	if _, occupied := m.entries[key]; occupied {
		return nil, false, nil
	}
	claim := reservation{token: uuid.New(), expiresAt: now.Add(ttl)}
	m.entries[key] = claim
	return func(ctx context.Context) error {
		m.mu.Lock()
		defer m.mu.Unlock()
		if err := ctx.Err(); err != nil {
			return err
		}
		if m.entries[key].token == claim.token {
			delete(m.entries, key)
		}
		return nil
	}, true, nil
}

type RedisReservations struct {
	Client redis.Cmdable
}

var releaseOwnedReservation = redis.NewScript(`
if redis.call("GET", KEYS[1]) == ARGV[1] then
    return redis.call("DEL", KEYS[1])
end
return 0
`)

func (r RedisReservations) Reserve(ctx context.Context, key string, ttl time.Duration) (ReleaseReservation, bool, error) {
	token, err := uuid.NewRandom()
	if err != nil {
		return nil, false, err
	}
	key = "fh:reservation:" + key
	accepted, err := r.Client.SetNX(ctx, key, token.String(), ttl).Result()
	if err != nil || !accepted {
		return nil, false, err
	}
	return func(ctx context.Context) error {
		return releaseOwnedReservation.Run(ctx, r.Client, []string{key}, token.String()).Err()
	}, true, nil
}
