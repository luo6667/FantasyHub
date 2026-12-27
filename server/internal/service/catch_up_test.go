package service_test

import (
	"testing"
	"time"

	"github.com/luo6667/fantasy-hub/server/internal/service"
)

func TestPlanCatchUpSchedulesMissingWorkForISOWeek(t *testing.T) {
	local := time.FixedZone("UTC+8", 8*60*60)
	now := time.Date(2027, 1, 1, 1, 0, 0, 0, local)
	got := service.PlanCatchUp(service.CatchUpInput{
		Now:                         now,
		WeeklyReportIssueKeys:       []string{"2026-W52"},
		ActiveWeeklyReportIssueKeys: []string{"2026-W52"},
		DueReviewCount:              18,
		LastReviewReminderAt:        time.Date(2026, 12, 31, 15, 30, 0, 0, time.UTC),
	})
	if got.IssueKey != "2026-W53" || !got.SyncPR || !got.GenerateReport || !got.NotifyReviewDue || got.DueReviewCount != 18 {
		t.Errorf("catch-up = %+v, want 2026-W53, both jobs, and a reminder for 18 cards", got)
	}
}

func TestPlanCatchUpSkipsFreshActiveAndAlreadyHandledWork(t *testing.T) {
	now := time.Date(2027, 1, 1, 1, 0, 0, 0, time.FixedZone("UTC+8", 8*60*60))
	got := service.PlanCatchUp(service.CatchUpInput{
		Now:                   now,
		LastPRSuccessAt:       now.Add(-15 * time.Minute),
		WeeklyReportIssueKeys: []string{"2026-W53"},
		DueReviewCount:        3,
		LastReviewReminderAt:  time.Date(2026, 12, 31, 16, 30, 0, 0, time.UTC),
	})
	if got.SyncPR || got.GenerateReport || got.NotifyReviewDue || got.DueReviewCount != 3 {
		t.Errorf("catch-up = %+v, want no jobs/reminder at the default threshold", got)
	}

	got = service.PlanCatchUp(service.CatchUpInput{
		Now:                         now,
		PRSyncActive:                true,
		ActiveWeeklyReportIssueKeys: []string{"2026-W53"},
	})
	if got.SyncPR || got.GenerateReport || got.NotifyReviewDue {
		t.Errorf("catch-up = %+v, want no duplicates or empty reminder", got)
	}
}

func TestPlanCatchUpUsesConfiguredPRThreshold(t *testing.T) {
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	lastSuccess := now.Add(-10*time.Minute - time.Second)
	if !service.PlanCatchUp(service.CatchUpInput{
		Now: now, LastPRSuccessAt: lastSuccess, PRSyncStaleAfter: 10 * time.Minute,
	}).SyncPR {
		t.Error("expected a PR sync after the configured 10-minute threshold")
	}
	if service.PlanCatchUp(service.CatchUpInput{Now: now, LastPRSuccessAt: lastSuccess}).SyncPR {
		t.Error("PR should still be fresh under the default 15-minute threshold")
	}
}
