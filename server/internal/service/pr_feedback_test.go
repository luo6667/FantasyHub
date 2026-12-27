package service_test

import (
	"testing"
	"time"

	"github.com/luo6667/fantasy-hub/server/internal/model"
	"github.com/luo6667/fantasy-hub/server/internal/service"
)

func TestLatestPRFeedbackFiltersOwnAndHistoricalActivity(t *testing.T) {
	since := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	reviewedAt := since.Add(2 * time.Minute)
	events := []service.PRActivity{
		{Kind: service.PRActivityReview, Author: "maintainer", OccurredAt: reviewedAt},
		{Kind: service.PRActivityComment, Author: "luo6667", OccurredAt: since.Add(8 * time.Minute)},
		{Kind: service.PRActivityChangesRequested, Author: "LUO6667", OccurredAt: since.Add(7 * time.Minute)},
		{Kind: service.PRActivityComment, Author: "old", OccurredAt: since},
		{Kind: service.PRActivityComment, Author: "earlier", OccurredAt: since.Add(time.Minute)},
		{Kind: "merged", Author: "maintainer", OccurredAt: since.Add(6 * time.Minute)},
		{Kind: service.PRActivityChangesRequested, OccurredAt: since.Add(9 * time.Minute)},
	}
	got, found := service.LatestPRFeedback("luo6667", since, events)
	if !found || got.Author != "maintainer" || got.Reason != "review" || !got.OccurredAt.Equal(reviewedAt) {
		t.Errorf("feedback = %+v, found = %v, want the maintainer's review", got, found)
	}
}

func TestLatestPRFeedbackOnlyAlertsOnNewExternalCIFailure(t *testing.T) {
	since := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	at := since.Add(time.Minute)
	for _, test := range []struct {
		name   string
		author string
		before model.CIStatus
		after  model.CIStatus
		want   bool
	}{
		{"new failure", "ci-bot", model.CIStatusPending, model.CIStatusFailed, true},
		{"still failing", "ci-bot", model.CIStatusFailed, model.CIStatusFailed, false},
		{"recovered", "ci-bot", model.CIStatusFailed, model.CIStatusPassed, false},
		{"own check", "luo6667", model.CIStatusPassed, model.CIStatusFailed, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, found := service.LatestPRFeedback("luo6667", since, []service.PRActivity{{
				Kind: service.PRActivityCI, Author: test.author, OccurredAt: at,
				PreviousCIStatus: test.before, CIStatus: test.after,
			}})
			if found != test.want || (found && got.Reason != "ci_failed") {
				t.Errorf("feedback = %+v, found = %v, want alert = %v", got, found, test.want)
			}
		})
	}
}

func TestLatestPRFeedbackRecognizesExternalCommentsAndChangeRequests(t *testing.T) {
	since := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	for _, test := range []struct {
		kind   service.PRActivityKind
		reason string
	}{
		{service.PRActivityComment, "comment"},
		{service.PRActivityChangesRequested, "changes_requested"},
	} {
		t.Run(test.reason, func(t *testing.T) {
			got, found := service.LatestPRFeedback("luo6667", since, []service.PRActivity{{
				Kind: test.kind, Author: "maintainer", OccurredAt: since.Add(time.Second),
			}})
			if !found || got.Reason != test.reason {
				t.Errorf("feedback = %+v, found = %v, want %q", got, found, test.reason)
			}
		})
	}
}
