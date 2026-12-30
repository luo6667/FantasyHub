package scraper

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/redis/go-redis/v9"
)

const trendingFreshFor = 6 * time.Hour

type TrendingSnapshot struct {
	Projects  []TrendingProject
	FetchedAt time.Time
}

type CachedTrending struct {
	upstream interface {
		Trending(context.Context, TrendingPeriod) ([]TrendingProject, error)
	}
	redis   redis.Cmdable
	now     func() time.Time
	periods map[TrendingPeriod]*trendingCacheEntry
}

type trendingCacheEntry struct {
	lock     chan struct{}
	snapshot TrendingSnapshot
	retryAt  time.Time
	lastErr  error
}

func NewCachedTrending(upstream interface {
	Trending(context.Context, TrendingPeriod) ([]TrendingProject, error)
}, cache redis.Cmdable, now func() time.Time) *CachedTrending {
	return &CachedTrending{upstream: upstream, redis: cache, now: now, periods: map[TrendingPeriod]*trendingCacheEntry{
		TrendingWeek: {lock: make(chan struct{}, 1)}, TrendingMonth: {lock: make(chan struct{}, 1)},
	}}
}

func (c *CachedTrending) WeeklyTrending(ctx context.Context) ([]TrendingProject, error) {
	snapshot, _, err := c.Get(ctx, TrendingWeek)
	return snapshot.Projects, err
}

func (c *CachedTrending) Get(ctx context.Context, period TrendingPeriod) (TrendingSnapshot, bool, error) {
	entry := c.periods[period]
	if entry == nil {
		return TrendingSnapshot{}, false, errors.New("invalid GitHub Trending period")
	}
	select {
	case entry.lock <- struct{}{}:
		defer func() { <-entry.lock }()
	case <-ctx.Done():
		return TrendingSnapshot{}, false, ctx.Err()
	}
	if err := ctx.Err(); err != nil {
		return TrendingSnapshot{}, false, err
	}
	now := c.now()
	if !entry.snapshot.FetchedAt.IsZero() && now.Sub(entry.snapshot.FetchedAt) < trendingFreshFor {
		return entry.snapshot, false, nil
	}
	if now.Before(entry.retryAt) {
		return entry.fallback()
	}

	refreshCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 18*time.Second)
	defer cancel()
	key := "fh:github:trending:v1:" + string(period)
	if c.redis != nil {
		var saved TrendingSnapshot
		if raw, err := c.redis.Get(refreshCtx, key).Bytes(); err == nil &&
			json.Unmarshal(raw, &saved) == nil && len(saved.Projects) > 0 && saved.FetchedAt.After(entry.snapshot.FetchedAt) {
			entry.snapshot = saved
			if now.Sub(saved.FetchedAt) < trendingFreshFor {
				return saved, false, nil
			}
		}
	}
	projects, err := c.upstream.Trending(refreshCtx, period)
	if err != nil {
		entry.retryAt, entry.lastErr = c.now().Add(time.Minute), err
		return entry.fallback()
	}
	entry.snapshot = TrendingSnapshot{Projects: projects, FetchedAt: c.now()}
	entry.retryAt, entry.lastErr = time.Time{}, nil
	if c.redis != nil {
		if raw, err := json.Marshal(entry.snapshot); err == nil {
			// Keep the last successful response for use during an outage.
			_ = c.redis.Set(refreshCtx, key, raw, 0).Err()
		}
	}
	return entry.snapshot, false, nil
}

func (e *trendingCacheEntry) fallback() (TrendingSnapshot, bool, error) {
	if !e.snapshot.FetchedAt.IsZero() {
		return e.snapshot, true, nil
	}
	return TrendingSnapshot{}, false, e.lastErr
}
