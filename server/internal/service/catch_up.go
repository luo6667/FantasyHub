package service

import (
	"fmt"
	"slices"
	"time"
)

const defaultPRSyncStaleAfter = 15 * time.Minute

type CatchUpInput struct {
	// Now carries the workspace time zone for ISO weeks and daily reminders.
	Now                         time.Time
	LastPRSuccessAt             time.Time
	PRSyncStaleAfter            time.Duration
	PRSyncActive                bool
	WeeklyReportIssueKeys       []string
	ActiveWeeklyReportIssueKeys []string
	DueReviewCount              int
	LastReviewReminderAt        time.Time
}

type CatchUpPlan struct {
	IssueKey        string
	SyncPR          bool
	GenerateReport  bool
	NotifyReviewDue bool
	DueReviewCount  int
}

// PlanCatchUp evaluates a snapshot supplied by the caller. Active jobs
// include queued and running work, keyed by issue for weekly reports.
func PlanCatchUp(input CatchUpInput) CatchUpPlan {
	year, week := input.Now.ISOWeek()
	issueKey := fmt.Sprintf("%04d-W%02d", year, week)
	due := max(0, input.DueReviewCount)
	return CatchUpPlan{
		IssueKey:        issueKey,
		SyncPR:          !input.PRSyncActive && prSyncIsStale(input.Now, input.LastPRSuccessAt, input.PRSyncStaleAfter),
		GenerateReport:  !slices.Contains(input.WeeklyReportIssueKeys, issueKey) && !slices.Contains(input.ActiveWeeklyReportIssueKeys, issueKey),
		NotifyReviewDue: due > 0 && !remindedToday(input.Now, input.LastReviewReminderAt),
		DueReviewCount:  due,
	}
}

func prSyncIsStale(now, lastSuccess time.Time, staleAfter time.Duration) bool {
	if staleAfter <= 0 {
		staleAfter = defaultPRSyncStaleAfter
	}
	return lastSuccess.IsZero() || now.Sub(lastSuccess) > staleAfter
}

func remindedToday(now, lastReminder time.Time) bool {
	if lastReminder.IsZero() {
		return false
	}
	year, month, day := now.Date()
	lastYear, lastMonth, lastDay := lastReminder.In(now.Location()).Date()
	return year == lastYear && month == lastMonth && day == lastDay
}
