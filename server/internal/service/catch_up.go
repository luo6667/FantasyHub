package service

import (
	"fmt"
	"slices"
	"time"
)

type CatchUpInput struct {
	// Now carries the workspace time zone for ISO weeks and daily reminders.
	Now                         time.Time
	WeeklyReportIssueKeys       []string
	ActiveWeeklyReportIssueKeys []string
	DueReviewCount              int
	LastReviewReminderAt        time.Time
}

type CatchUpPlan struct {
	IssueKey        string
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
		GenerateReport:  !slices.Contains(input.WeeklyReportIssueKeys, issueKey) && !slices.Contains(input.ActiveWeeklyReportIssueKeys, issueKey),
		NotifyReviewDue: due > 0 && !remindedToday(input.Now, input.LastReviewReminderAt),
		DueReviewCount:  due,
	}
}

func remindedToday(now, lastReminder time.Time) bool {
	if lastReminder.IsZero() {
		return false
	}
	year, month, day := now.Date()
	lastYear, lastMonth, lastDay := lastReminder.In(now.Location()).Date()
	return year == lastYear && month == lastMonth && day == lastDay
}
