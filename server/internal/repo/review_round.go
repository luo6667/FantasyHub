package repo

import (
	"context"
	"database/sql"
	"encoding/json"
	"math/rand/v2"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/luo6667/fantasy-hub/server/internal/model"
	"gorm.io/gorm"
)

const ReviewRoundLifetime = 24 * time.Hour

type ReviewRoundCard struct {
	model.ReviewCard `gorm:"embedded"`
	Position         int
	SourceTitle      string
}

type ReviewRoundBatch struct {
	RoundID                     uuid.UUID
	Items                       []ReviewRoundCard
	Total, Available, Completed int
	Before, After               bool
}

type ReviewRoundCursor struct {
	RoundID         uuid.UUID
	Position, Limit int
	Backward        bool
}

func (p *PostgresPages) StartReviewRound(ctx context.Context, selection ReviewSelection, random bool) (uuid.UUID, error) {
	id := uuid.New()
	err := p.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("DELETE FROM review_rounds WHERE expires_at <= now()").Error; err != nil {
			return err
		}
		categories, err := json.Marshal(selection.Categories)
		if err != nil {
			return err
		}
		if err := tx.Exec("INSERT INTO review_rounds (id, expires_at, filter, categories) VALUES (?, ?, ?, ?::jsonb)",
			id, time.Now().Add(ReviewRoundLifetime), selection.Filter, string(categories)).Error; err != nil {
			return err
		}
		q := queueCandidates(tx, selection)
		order := "c.next_review_at ASC, c.id ASC"
		if random {
			order = "hashtextextended(c.id::text, ?) ASC, c.id ASC"
			q = q.Select("row_number() OVER (ORDER BY "+order+") AS position, c.id", rand.Int64())
		} else {
			q = q.Select("row_number() OVER (ORDER BY " + order + ") AS position, c.id")
		}
		return tx.Exec(`INSERT INTO review_round_entries (round_id, position, card_id)
			SELECT ?, position, id FROM (?) AS candidates`, id, q).Error
	})
	return id, err
}

func (p *PostgresPages) ReviewRoundBatch(ctx context.Context, cursor ReviewRoundCursor, now time.Time) (ReviewRoundBatch, error) {
	result := ReviewRoundBatch{RoundID: cursor.RoundID, Items: []ReviewRoundCard{}}
	err := p.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var round struct {
			Filter     string
			Categories []string `gorm:"serializer:json"`
		}
		if err := tx.Table("review_rounds").Where("id = ? AND expires_at > now()", cursor.RoundID).Take(&round).Error; err != nil {
			return translateDBError(err)
		}
		var available int64
		if err := queueCandidates(tx, ReviewSelection{Filter: round.Filter, Categories: round.Categories, Now: now}).Count(&available).Error; err != nil {
			return err
		}
		result.Available = int(available)
		q := tx.Table("review_round_entries e").Where("e.round_id = ?", cursor.RoundID)
		var stats struct{ Total, Completed int }
		if err := q.Session(&gorm.Session{}).Select(`count(*) FILTER (WHERE NOT consumed) AS total,
			 count(*) FILTER (WHERE consumed) AS completed`).Scan(&stats).Error; err != nil {
			return err
		}
		result.Total, result.Completed = stats.Total, stats.Completed
		q = q.Where("NOT e.consumed")
		items := q.Session(&gorm.Session{}).Joins("JOIN review_cards c ON c.id = e.card_id").
			Joins("JOIN review_documents d ON d.id = c.doc_id").Select("c.*, e.position, d.title AS source_title")
		if cursor.Backward {
			if cursor.Position > 0 {
				items = items.Where("e.position < ?", cursor.Position)
			}
			items = items.Order("e.position DESC")
		} else {
			items = items.Where("e.position > ?", cursor.Position).Order("e.position ASC")
		}
		if err := items.Limit(cursor.Limit).Find(&result.Items).Error; err != nil {
			return err
		}
		if len(result.Items) == 0 {
			return nil
		}
		if cursor.Backward {
			slices.Reverse(result.Items)
		}
		var edges struct{ Before, After bool }
		before := q.Session(&gorm.Session{}).Select("1").Where("e.position < ?", result.Items[0].Position)
		after := q.Session(&gorm.Session{}).Select("1").Where("e.position > ?", result.Items[len(result.Items)-1].Position)
		if err := tx.Raw("SELECT EXISTS (?) AS before, EXISTS (?) AS after", before, after).Scan(&edges).Error; err != nil {
			return err
		}
		result.Before, result.After = edges.Before, edges.After
		return nil
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	return result, err
}

func (p *PostgresPages) ConsumeReviewRoundCard(ctx context.Context, round, card uuid.UUID) error {
	result := p.db.WithContext(ctx).Exec(`UPDATE review_round_entries e SET consumed = true
		FROM review_rounds r WHERE e.round_id = r.id AND r.id = ? AND e.card_id = ?
		AND NOT e.consumed AND r.expires_at > now()`, round, card)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrConflict
	}
	return nil
}
