package repo_test

import (
	"context"
	"testing"
	"time"

	"github.com/luo6667/fantasy-hub/server/internal/repo"
)

func TestReservationReleaseDoesNotRemoveANewerClaim(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 26, 0, 0, 0, 0, time.UTC)
	gate := repo.NewMemoryReservations(func() time.Time { return now })
	first, acquired, err := gate.Reserve(ctx, "catch-up", time.Minute)
	if err != nil || !acquired {
		t.Fatalf("first claim acquired=%v, err=%v", acquired, err)
	}
	now = now.Add(time.Minute)
	_, acquired, err = gate.Reserve(ctx, "catch-up", time.Minute)
	if err != nil || !acquired {
		t.Fatalf("claim after expiry acquired=%v, err=%v", acquired, err)
	}
	if err := first(ctx); err != nil {
		t.Fatal(err)
	}
	_, acquired, err = gate.Reserve(ctx, "catch-up", time.Minute)
	if err != nil || acquired {
		t.Errorf("old owner's release affected the active claim: acquired=%v, err=%v", acquired, err)
	}
}
