package service

import (
	"strings"
	"time"

	"github.com/luo6667/fantasy-hub/server/internal/model"
)

type PRActivityKind string

const (
	PRActivityComment          PRActivityKind = "comment"
	PRActivityReview           PRActivityKind = "review"
	PRActivityApproval         PRActivityKind = "approved"
	PRActivityChangesRequested PRActivityKind = "changes_requested"
	PRActivityCI               PRActivityKind = "ci"
)

type PRActivity struct {
	Kind             PRActivityKind
	Author           string
	Summary          string
	OccurredAt       time.Time
	PreviousCIStatus model.CIStatus
	CIStatus         model.CIStatus
}

type PRFeedback struct {
	Author     string
	Reason     string
	Summary    string
	OccurredAt time.Time
}

// LatestPRFeedback finds the newest actionable activity strictly after the
// checkpoint. The author of a CI activity is the GitHub actor for that activity.
func LatestPRFeedback(owner string, since time.Time, activities []PRActivity) (PRFeedback, bool) {
	owner = strings.TrimSpace(owner)
	var latest PRFeedback
	if owner == "" {
		return latest, false
	}
	for _, activity := range activities {
		author := strings.TrimSpace(activity.Author)
		if author == "" || strings.EqualFold(author, owner) {
			continue
		}
		if !activity.OccurredAt.After(since) || !activity.OccurredAt.After(latest.OccurredAt) {
			continue
		}
		reason := prFeedbackReason(activity)
		if reason != "" {
			latest = PRFeedback{Author: author, Reason: reason, Summary: strings.TrimSpace(activity.Summary), OccurredAt: activity.OccurredAt}
		}
	}
	return latest, latest.Reason != ""
}

func prFeedbackReason(activity PRActivity) string {
	switch activity.Kind {
	case PRActivityComment, PRActivityReview, PRActivityApproval, PRActivityChangesRequested:
		return string(activity.Kind)
	case PRActivityCI:
		if activity.CIStatus == model.CIStatusFailed && activity.PreviousCIStatus != model.CIStatusFailed {
			return "ci_failed"
		}
	}
	return ""
}
