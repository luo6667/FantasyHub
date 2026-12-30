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
	if got.IssueKey != "2026-W53" || !got.GenerateReport || !got.NotifyReviewDue || got.DueReviewCount != 18 {
		t.Errorf("catch-up = %+v, want 2026-W53, a weekly report, and a reminder for 18 cards", got)
	}
}

func TestPlanCatchUpSkipsFreshActiveAndAlreadyHandledWork(t *testing.T) {
	now := time.Date(2027, 1, 1, 1, 0, 0, 0, time.FixedZone("UTC+8", 8*60*60))
	got := service.PlanCatchUp(service.CatchUpInput{
		Now:                   now,
		WeeklyReportIssueKeys: []string{"2026-W53"},
		DueReviewCount:        3,
		LastReviewReminderAt:  time.Date(2026, 12, 31, 16, 30, 0, 0, time.UTC),
	})
	if got.GenerateReport || got.NotifyReviewDue || got.DueReviewCount != 3 {
		t.Errorf("catch-up = %+v, want no jobs/reminder for the ready report", got)
	}

	got = service.PlanCatchUp(service.CatchUpInput{
		Now:                         now,
		ActiveWeeklyReportIssueKeys: []string{"2026-W53"},
	})
	if got.GenerateReport || got.NotifyReviewDue {
		t.Errorf("catch-up = %+v, want no duplicates or empty reminder", got)
	}
}
