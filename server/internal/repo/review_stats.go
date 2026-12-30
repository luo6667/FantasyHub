package repo

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/luo6667/fantasy-hub/server/internal/model"
	"gorm.io/gorm"
)

type ReviewStateCount struct {
	MasteryState model.MasteryState
	Total, Due   int
}

type ReviewStatsRecord struct {
	CardID       uuid.UUID
	Question     string
	Rating       model.ReviewRating
	IntervalDays int
	ReviewedAt   time.Time
}

type ReviewStatsRows struct {
	States        []ReviewStateCount
	Records       []ReviewStatsRecord
	Retention     []struct{ Day, Retention int }
	ReviewedToday int
}

func (p *PostgresPages) ReviewStats(ctx context.Context, now, today, tomorrow time.Time) (ReviewStatsRows, error) {
	db := p.db.WithContext(ctx)
	var rows ReviewStatsRows
	if err := db.Table("review_cards").Select("mastery_state, count(*) AS total, count(*) FILTER (WHERE next_review_at <= ?) AS due", now).
		Group("mastery_state").Scan(&rows.States).Error; err != nil {
		return rows, err
	}
	logs := db.Table("review_logs l").Joins("JOIN review_cards c ON c.id = l.card_id")
	var reviewedToday int64
	if err := logs.Session(&gorm.Session{}).Where("l.reviewed_at >= ? AND l.reviewed_at < ?", today, tomorrow).
		Distinct("l.card_id").Count(&reviewedToday).Error; err != nil {
		return rows, err
	}
	rows.ReviewedToday = int(reviewedToday)
	if err := logs.Select("l.card_id, c.question, l.rating, l.interval_days, l.reviewed_at").
		Order("l.reviewed_at DESC, l.id ASC").Limit(8).Scan(&rows.Records).Error; err != nil {
		return rows, err
	}
	err := db.Raw(`SELECT days.day, round(100 * avg(power(2.0, -days.day::double precision / c.interval_days)))::int AS retention
		FROM review_cards c CROSS JOIN (VALUES (0),(1),(3),(7),(14),(30)) days(day)
		WHERE c.last_reviewed_at IS NOT NULL AND c.interval_days > 0 GROUP BY days.day ORDER BY days.day`).Scan(&rows.Retention).Error
	return rows, err
}

func (p *PostgresPages) DueReviewCount(ctx context.Context, now time.Time) (int, error) {
	var count int64
	err := p.db.WithContext(ctx).Table("review_cards").Where("next_review_at <= ?", now).Count(&count).Error
	return int(count), err
}
