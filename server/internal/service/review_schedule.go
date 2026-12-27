package service

import (
	"errors"
	"math"
	"time"

	"github.com/luo6667/fantasy-hub/server/internal/model"
)

var ErrInvalidReviewRating = errors.New("invalid review rating")

type ReviewSchedule struct {
	NextReviewAt time.Time
	IntervalDays int
	MasteryState model.MasteryState
	RetentionEst float32
}

func ScheduleReview(card model.ReviewCard, rating model.ReviewRating, reviewedAt time.Time) (ReviewSchedule, error) {
	var schedule ReviewSchedule
	switch rating {
	case model.ReviewRatingForgot:
		schedule.IntervalDays = 1
		schedule.MasteryState = model.MasteryStateFading
	case model.ReviewRatingVague:
		schedule.IntervalDays = 3
		schedule.MasteryState = model.MasteryStateLearning
	case model.ReviewRatingRemembered:
		schedule.IntervalDays = 7
		schedule.MasteryState = model.MasteryStateMastered
	default:
		return ReviewSchedule{}, ErrInvalidReviewRating
	}

	schedule.NextReviewAt = reviewedAt.AddDate(0, 0, schedule.IntervalDays)
	if card.LastReviewedAt != nil {
		schedule.RetentionEst = EstimateRetention(*card.LastReviewedAt, card.IntervalDays, reviewedAt)
	}
	return schedule, nil
}

// EstimateRetention uses the previous review interval as the half-life, in days.
// With no prior interval, there is no retention estimate and the log stores zero.
func EstimateRetention(lastReviewedAt time.Time, intervalDays int, at time.Time) float32 {
	if lastReviewedAt.IsZero() || intervalDays <= 0 {
		return 0
	}
	elapsedDays := float64(max(0, at.Sub(lastReviewedAt))) / float64(24*time.Hour)
	return float32(math.Exp2(-elapsedDays / float64(intervalDays)))
}
