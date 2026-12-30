package scraper_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/luo6667/fantasy-hub/server/internal/scraper"
)

func TestTrendingCacheSeparatesPeriodsAndKeepsLastSuccess(t *testing.T) {
	now := time.Date(2026, time.December, 30, 12, 0, 0, 0, time.UTC)
	fetchedAt := now
	requests := map[string]int{}
	offline := false
	client := &http.Client{Transport: roundTrip(func(req *http.Request) (*http.Response, error) {
		requests[req.URL.Query().Get("since")]++
		if offline {
			return response(req, http.StatusServiceUnavailable, "", nil), nil
		}
		page := `<article><h2><a href="/sample/weekly">Weekly project</a></h2><span>12 stars this week</span></article>
			<article><h2><a href="/sample/monthly">Monthly project</a></h2><span>1,234 stars this month</span></article>`
		return response(req, http.StatusOK, page, nil), nil
	})}
	cache := scraper.NewCachedTrending(scraper.NewTrendingClient(client), nil, func() time.Time { return now })
	ctx := context.Background()
	for range 2 {
		weekly, stale, err := cache.Get(ctx, scraper.TrendingWeek)
		if err != nil || stale || len(weekly.Projects) != 1 || weekly.Projects[0].PeriodStars != 12 {
			t.Fatalf("weekly snapshot = %+v, stale=%v, err=%v", weekly, stale, err)
		}
		monthly, stale, err := cache.Get(ctx, scraper.TrendingMonth)
		if err != nil || stale || len(monthly.Projects) != 1 || monthly.Projects[0].PeriodStars != 1234 {
			t.Fatalf("monthly snapshot = %+v, stale=%v, err=%v", monthly, stale, err)
		}
	}
	if requests["weekly"] != 1 || requests["monthly"] != 1 {
		t.Fatalf("unexpected requests within cache lifetime: %v", requests)
	}

	now = now.Add(6 * time.Hour)
	offline = true
	for range 2 {
		weekly, stale, err := cache.Get(ctx, scraper.TrendingWeek)
		if err != nil || !stale || !weekly.FetchedAt.Equal(fetchedAt) || len(weekly.Projects) != 1 {
			t.Fatalf("stale snapshot = %+v, stale=%v, err=%v", weekly, stale, err)
		}
	}
	if requests["weekly"] != 2 || requests["monthly"] != 1 {
		t.Fatalf("unexpected requests during the outage: %v", requests)
	}

	now = now.Add(time.Minute)
	offline = false
	weekly, stale, err := cache.Get(ctx, scraper.TrendingWeek)
	if err != nil || stale || !weekly.FetchedAt.Equal(now) || requests["weekly"] != 3 {
		t.Fatalf("refreshed snapshot = %+v, stale=%v, err=%v, requests=%v", weekly, stale, err, requests)
	}
}
