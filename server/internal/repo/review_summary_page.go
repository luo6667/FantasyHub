package repo

import (
	"context"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type ReviewSummaryRow struct {
	ID             uuid.UUID  `json:"id"`
	DocID          uuid.UUID  `json:"doc_id"`
	SourceTitle    string     `json:"source_title"`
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
	query := searchAny(db.WithContext(ctx).Table("review_cards c").
		Joins("JOIN review_documents d ON d.id = c.doc_id"), text, "c.question")
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return result, err
	}
	result.Total = int(total)
	result.Page = min(page, max(1, (result.Total+size-1)/size))
	order := "c.review_count ASC, c.id ASC"
	if desc {
		order = "c.review_count DESC, c.id ASC"
	}
	err := query.Select("c.id, c.doc_id, d.title AS source_title, c.question, c.review_count, c.last_reviewed_at").
		Order(order).Offset((result.Page - 1) * size).Limit(size).Find(&result.Items).Error
	return result, err
}
