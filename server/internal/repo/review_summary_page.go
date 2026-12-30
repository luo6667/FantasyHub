package repo

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type ReviewSummaryRow struct {
	ID             uuid.UUID  `json:"id"`
	DocID          uuid.UUID  `json:"doc_id"`
	Question       string     `json:"question"`
	ReviewCount    int        `json:"review_count"`
	LastReviewedAt *time.Time `json:"last_reviewed_at"`
}

type ReviewSummaryPage struct {
	Items    []ReviewSummaryRow `json:"items"`
	Total    int                `json:"total"`
	Page     int                `json:"page"`
	PageSize int                `json:"page_size"`
}

func queryReviewSummary(db *gorm.DB, ctx context.Context, text string, desc bool, page, size int) (ReviewSummaryPage, error) {
	result := ReviewSummaryPage{Items: []ReviewSummaryRow{}, PageSize: size}
	query := db.WithContext(ctx).Table("review_cards")
	if text = strings.TrimSpace(text); text != "" {
		literal := strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(text)
		query = query.Where("question ILIKE ? ESCAPE '!'", "%"+literal+"%")
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return result, err
	}
	result.Total = int(total)
	result.Page = min(page, max(1, (result.Total+size-1)/size))
	order := "review_count ASC, id ASC"
	if desc {
		order = "review_count DESC, id ASC"
	}
	err := query.Select("id, doc_id, question, review_count, last_reviewed_at").
		Order(order).Offset((result.Page - 1) * size).Limit(size).Find(&result.Items).Error
	return result, err
}
