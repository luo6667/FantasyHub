package repo

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/luo6667/fantasy-hub/server/internal/model"
	"gorm.io/gorm"
)

type ReviewSelection struct {
	DocID          uuid.UUID
	Filter, Search string
	Categories     []string
	Now            time.Time
}

type ReviewSourceRow struct {
	model.ReviewDocument                              `gorm:"embedded"`
	CardCount, DueCount, LearningCount, MasteredCount int
}

func reviewStatus(q *gorm.DB, filter string, now time.Time) *gorm.DB {
	switch filter {
	case "due":
		return q.Where("c.next_review_at <= ?", now)
	case "learning", "mastered":
		return q.Where("c.mastery_state = ?", filter)
	default:
		return q
	}
}

func reviewCategories(q *gorm.DB, categories []string) *gorm.DB {
	if len(categories) == 0 {
		return q
	}
	return q.Where("EXISTS (SELECT 1 FROM jsonb_array_elements_text(d.categories) AS tag(value) WHERE tag.value IN ?)", categories)
}

const cardMatchesSQL = `(c.question ILIKE ? ESCAPE '!' OR c.answer ILIKE ? ESCAPE '!' OR
	EXISTS (SELECT 1 FROM jsonb_array_elements_text(c.tags) AS tag(value) WHERE tag.value ILIKE ? ESCAPE '!'))`

func (p *PostgresPages) sourceQuery(ctx context.Context, selection ReviewSelection) (*gorm.DB, string) {
	db := p.db.WithContext(ctx)
	q := reviewCategories(db.Table("review_documents d"), selection.Categories)
	if selection.DocID != uuid.Nil {
		q = q.Where("d.id = ?", selection.DocID)
	}
	if selection.Filter != "" && selection.Filter != "all" {
		status := reviewStatus(db.Table("review_cards c").Select("1").Where("c.doc_id = d.id"), selection.Filter, selection.Now)
		q = q.Where("EXISTS (?)", status)
	}
	if strings.TrimSpace(selection.Search) != "" {
		pattern := searchPattern(selection.Search)
		matches := reviewStatus(db.Table("review_cards c").Select("1").Where("c.doc_id = d.id"), selection.Filter, selection.Now).
			Where(cardMatchesSQL, pattern, pattern, pattern)
		q = q.Where("(d.title ILIKE ? ESCAPE '!' OR EXISTS (?))", pattern, matches)
	}
	counts := db.Table("review_cards c").Select(`count(*) AS card_count,
		count(*) FILTER (WHERE c.next_review_at <= ?) AS due_count,
		count(*) FILTER (WHERE c.mastery_state = 'learning') AS learning_count,
		count(*) FILTER (WHERE c.mastery_state = 'mastered') AS mastered_count`, selection.Now).
		Where("c.doc_id = d.id")
	return q.Joins("LEFT JOIN LATERAL (?) AS counts ON true", counts),
		"d.id, d.title, d.categories, d.source_type, d.status, d.error_msg, d.file_size_bytes, counts.*"
}

func (p *PostgresPages) ReviewSources(ctx context.Context, selection ReviewSelection, page PageRequest) (Page[ReviewSourceRow], error) {
	query, columns := p.sourceQuery(ctx, selection)
	return readPage[ReviewSourceRow](query, page, columns, "d.updated_at DESC, d.id ASC", "d.id")
}

func (p *PostgresPages) ReviewSource(ctx context.Context, id uuid.UUID, now time.Time) (ReviewSourceRow, error) {
	var row ReviewSourceRow
	q, columns := p.sourceQuery(ctx, ReviewSelection{DocID: id, Now: now})
	err := q.Select(columns).Take(&row).Error
	return row, translateDBError(err)
}

func (p *PostgresPages) ReviewPoints(ctx context.Context, id uuid.UUID, page PageRequest) (Page[model.ReviewCard], error) {
	q := p.db.WithContext(ctx).Table("review_cards c").
		Joins("LEFT JOIN review_chunks passage ON passage.id = c.chunk_id AND passage.doc_id = c.doc_id").Where("c.doc_id = ?", id)
	return readPage[model.ReviewCard](searchAny(q, page.Search, "c.question"), page, "c.*", "passage.chunk_index ASC NULLS LAST, c.id ASC", "")
}

func queueCandidates(db *gorm.DB, selection ReviewSelection) *gorm.DB {
	q := db.Table("review_cards c").Joins("JOIN review_documents d ON d.id = c.doc_id")
	q = reviewCategories(reviewStatus(q, selection.Filter, selection.Now), selection.Categories)
	if selection.DocID != uuid.Nil {
		q = q.Where("c.doc_id = ?", selection.DocID)
	}
	if strings.TrimSpace(selection.Search) != "" {
		pattern := searchPattern(selection.Search)
		q = q.Where("(d.title ILIKE ? ESCAPE '!' OR "+cardMatchesSQL+")", pattern, pattern, pattern, pattern)
	}
	return q
}

func (p *PostgresPages) ReviewQueuePage(ctx context.Context, selection ReviewSelection, page PageRequest) (Page[model.ReviewCard], error) {
	q := queueCandidates(p.db.WithContext(ctx), selection)
	return readPage[model.ReviewCard](q, page, "c.*", "c.next_review_at ASC, c.id ASC", "")
}
