package service_test

import (
	"testing"
	"time"

	"github.com/luo6667/fantasy-hub/server/internal/service"
)

func TestCalculateSyncStatusCountsOnlyEnabledAndRecentPR(t *testing.T) {
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	input := service.SyncStatusInput{
		Now:                 now,
		DocumentTotal:       4,
		DocumentsReady:      3,
		BookmarkTotal:       2,
		BookmarksReady:      2,
		PRMonitoringEnabled: true,
		LastPRSuccessAt:     now.Add(-15 * time.Minute),
		LastSyncedAt:        now.Add(-2 * time.Hour),
	}
	got := service.CalculateSyncStatus(input)
	if got.Percent != 86 || got.State != service.SyncStatePartial {
		t.Errorf("sync status = %+v, want partial at 86%%", got)
	}
	if got.LastSyncedAt == nil || !got.LastSyncedAt.Equal(input.LastPRSuccessAt) ||
		got.LastSyncedHuman != "15分钟前" || got.Label() != "已同步 86% · 15分钟前" {
		t.Errorf("sync timestamp/label = %v / %q", got.LastSyncedAt, got.Label())
	}

	input.LastPRSuccessAt = now.Add(-16 * time.Minute)
	if got := service.CalculateSyncStatus(input); got.Percent != 71 || got.State != service.SyncStatePartial {
		t.Errorf("sync status with stale PR = %+v, want partial at 71%%", got)
	}
	input.PRMonitoringEnabled = false
	got = service.CalculateSyncStatus(input)
	if got.Percent != 83 || got.LastSyncedHuman != "2小时前" ||
		got.LastSyncedAt == nil || !got.LastSyncedAt.Equal(input.LastSyncedAt) {
		t.Errorf("status with PR monitoring disabled = %+v, want 83%% and the last document/bookmark sync", got)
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
		{"unsynced PR is one outstanding item", service.SyncStatusInput{
			Now: now, DocumentTotal: 1, DocumentsReady: 1, PRMonitoringEnabled: true,
		}, 50, service.SyncStatePartial, "从未同步"},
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
