package service_test

import (
	"testing"
	"time"

	"github.com/luo6667/fantasy-hub/server/internal/service"
)

func TestCalculateSyncStatusCountsDocumentsAndBookmarks(t *testing.T) {
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	input := service.SyncStatusInput{
		Now:            now,
		DocumentTotal:  4,
		DocumentsReady: 3,
		BookmarkTotal:  2,
		BookmarksReady: 2,
		LastSyncedAt:   now.Add(-2 * time.Hour),
	}
	got := service.CalculateSyncStatus(input)
	if got.Percent != 83 || got.LastSyncedHuman != "2小时前" ||
		got.LastSyncedAt == nil || !got.LastSyncedAt.Equal(input.LastSyncedAt) {
		t.Errorf("sync status = %+v, want 83%% and the last document/bookmark sync", got)
	}
}

func TestCalculateSyncStatusHandlesNoDataAndStatePrecedence(t *testing.T) {
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	for _, test := range []struct {
		name    string
		input   service.SyncStatusInput
		percent int
		state   service.SyncState
		human   string
	}{
		{"no data", service.SyncStatusInput{Now: now}, 100, service.SyncStateSynced, "从未同步"},
		{"active takes precedence", service.SyncStatusInput{
			Now: now, DocumentTotal: 1, ActiveJobs: 2, HasError: true,
		}, 0, service.SyncStateSyncing, "从未同步"},
		{"failed with no active jobs", service.SyncStatusInput{
			Now: now, BookmarkTotal: 2, BookmarksReady: 1, HasError: true, LastSyncedAt: now.Add(-48 * time.Hour),
		}, 50, service.SyncStateError, "2天前"},
		{"incomplete never displays 100 percent", service.SyncStatusInput{
			Now: now, DocumentTotal: 200, DocumentsReady: 199, LastSyncedAt: now.Add(-time.Second),
		}, 99, service.SyncStatePartial, "刚刚"},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := service.CalculateSyncStatus(test.input)
			if got.Percent != test.percent || got.State != test.state || got.ActiveJobs != test.input.ActiveJobs ||
				got.LastSyncedHuman != test.human {
				t.Errorf("sync status = %+v, want %d%%, %s, %d active jobs, %q", got,
					test.percent, test.state, test.input.ActiveJobs, test.human)
			}
			if test.input.LastSyncedAt.IsZero() && got.LastSyncedAt != nil {
				t.Errorf("last synced at = %v, want nil without a successful sync", got.LastSyncedAt)
			}
		})
	}
}
