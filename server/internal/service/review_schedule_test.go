package service_test

import (
	"errors"
	"testing"
	"time"

	"github.com/luo6667/fantasy-hub/server/internal/model"
	"github.com/luo6667/fantasy-hub/server/internal/service"
)

func TestScheduleReview(t *testing.T) {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 3, 7, 12, 30, 0, 0, loc)
	lastReview := now.Add(-72 * time.Hour)
	card := model.ReviewCard{IntervalDays: 3, LastReviewedAt: &lastReview}

	for _, test := range []struct {
		rating model.ReviewRating
		days   int
		state  model.MasteryState
		date   string
	}{
		{model.ReviewRatingForgot, 1, model.MasteryStateFading, "2026-03-08T12:30:00-04:00"},
		{model.ReviewRatingVague, 3, model.MasteryStateLearning, "2026-03-10T12:30:00-04:00"},
		{model.ReviewRatingRemembered, 7, model.MasteryStateMastered, "2026-03-14T12:30:00-04:00"},
	} {
		t.Run(string(test.rating), func(t *testing.T) {
			got, err := service.ScheduleReview(card, test.rating, now)
			if err != nil {
				t.Fatal(err)
			}
			if got.IntervalDays != test.days || got.MasteryState != test.state ||
				got.NextReviewAt.Format(time.RFC3339) != test.date || got.RetentionEst != 0.5 {
				t.Errorf("schedule = %+v, want %d days, %s, %s and retention 0.5", got, test.days, test.state, test.date)
			}
		})
	}
}

func TestScheduleReviewValidatesRatingAndEstimatesRetention(t *testing.T) {
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	if _, err := service.ScheduleReview(model.ReviewCard{}, "invalid", now); !errors.Is(err, service.ErrInvalidReviewRating) {
		t.Fatalf("invalid rating returned %v", err)
	}
	got, err := service.ScheduleReview(model.ReviewCard{}, model.ReviewRatingRemembered, now)
	if err != nil || got.RetentionEst != 0 {
		t.Fatalf("first-review retention = %v, err = %v", got.RetentionEst, err)
	}
	if got := service.EstimateRetention(now, 3, now.Add(144*time.Hour)); got != 0.25 {
		t.Errorf("retention after two half-lives = %v, want 0.25", got)
	}
	if got := service.EstimateRetention(now, 3, now.Add(-time.Hour)); got != 1 {
		t.Errorf("retention before the previous review = %v, want 1", got)
	}
}
