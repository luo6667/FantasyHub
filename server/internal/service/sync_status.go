package service

import (
	"fmt"
	"math"
	"time"
)

type SyncState string

const (
	SyncStateSyncing SyncState = "syncing"
	SyncStateSynced  SyncState = "synced"
	SyncStatePartial SyncState = "partial"
	SyncStateError   SyncState = "error"
)

type SyncStatusInput struct {
	Now                 time.Time
	DocumentTotal       int
	DocumentsReady      int
	BookmarkTotal       int
	BookmarksReady      int
	PRMonitoringEnabled bool
	LastPRSuccessAt     time.Time
	PRSyncStaleAfter    time.Duration
	// LastSyncedAt is the most recent successful document or bookmark sync.
	LastSyncedAt time.Time
	ActiveJobs   int
	HasError     bool
}

type SyncStatus struct {
	Percent         int        `json:"percent"`
	State           SyncState  `json:"state"`
	LastSyncedAt    *time.Time `json:"last_synced_at"`
	LastSyncedHuman string     `json:"last_synced_human"`
	ActiveJobs      int        `json:"active_jobs"`
}

func (s SyncStatus) Label() string {
	return fmt.Sprintf("已同步 %d%% · %s", s.Percent, s.LastSyncedHuman)
}

func CalculateSyncStatus(input SyncStatusInput) SyncStatus {
	documentTotal := max(0, input.DocumentTotal)
	bookmarkTotal := max(0, input.BookmarkTotal)
	documentsReady := min(documentTotal, max(0, input.DocumentsReady))
	bookmarksReady := min(bookmarkTotal, max(0, input.BookmarksReady))
	total := float64(documentTotal) + float64(bookmarkTotal)
	ready := float64(documentsReady) + float64(bookmarksReady)
	complete := documentsReady == documentTotal && bookmarksReady == bookmarkTotal
	lastSyncedAt := input.LastSyncedAt
	if input.PRMonitoringEnabled {
		total++
		if prSyncIsStale(input.Now, input.LastPRSuccessAt, input.PRSyncStaleAfter) {
			complete = false
		} else {
			ready++
		}
		if input.LastPRSuccessAt.After(lastSyncedAt) {
			lastSyncedAt = input.LastPRSuccessAt
		}
	}

	result := SyncStatus{
		Percent:         100,
		LastSyncedHuman: formatLastSynced(input.Now, lastSyncedAt),
		ActiveJobs:      max(0, input.ActiveJobs),
	}
	if !lastSyncedAt.IsZero() {
		result.LastSyncedAt = &lastSyncedAt
	}
	if !complete {
		result.Percent = min(99, int(math.Round(100*ready/total)))
	}
	switch {
	case result.ActiveJobs > 0:
		result.State = SyncStateSyncing
	case input.HasError:
		result.State = SyncStateError
	case complete:
		result.State = SyncStateSynced
	default:
		result.State = SyncStatePartial
	}
	return result
}

func formatLastSynced(now, at time.Time) string {
	if at.IsZero() {
		return "从未同步"
	}
	elapsed := now.Sub(at)
	switch {
	case elapsed < time.Minute:
		return "刚刚"
	case elapsed < time.Hour:
		return fmt.Sprintf("%d分钟前", elapsed/time.Minute)
	case elapsed < 24*time.Hour:
		return fmt.Sprintf("%d小时前", elapsed/time.Hour)
	default:
		return fmt.Sprintf("%d天前", elapsed/(24*time.Hour))
	}
}
