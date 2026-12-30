package repo

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/luo6667/fantasy-hub/server/internal/model"
	"gorm.io/gorm"
)

type PageRequest struct {
	Number, Size  int
	Search, Focus string
}

type Page[T any] struct {
	Items    []T `json:"items"`
	Total    int `json:"total"`
	Page     int `json:"page"`
	PageSize int `json:"page_size"`
}

func MapPage[A, B any](page Page[A], convert func(A) B) Page[B] {
	result := Page[B]{Items: make([]B, 0, len(page.Items)), Total: page.Total, Page: page.Page, PageSize: page.PageSize}
	for _, row := range page.Items {
		result.Items = append(result.Items, convert(row))
	}
	return result
}

type PostgresPages struct{ db *gorm.DB }

func searchPattern(text string) string {
	return "%" + strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(strings.TrimSpace(text)) + "%"
}

// expressions are static SQL fragments supplied by callers in this package.
func searchAny(query *gorm.DB, text string, expressions ...string) *gorm.DB {
	if strings.TrimSpace(text) == "" {
		return query
	}
	parts := make([]string, 0, len(expressions))
	args := make([]any, 0, len(expressions))
	for _, expression := range expressions {
		parts = append(parts, expression+" ILIKE ? ESCAPE '!'")
		args = append(args, searchPattern(text))
	}
	return query.Where("("+strings.Join(parts, " OR ")+")", args...)
}

func readPage[T any](query *gorm.DB, request PageRequest, columns, order, idColumn string) (Page[T], error) {
	result := Page[T]{Items: []T{}, PageSize: request.Size}
	var count int64
	if err := query.Session(&gorm.Session{}).Count(&count).Error; err != nil {
		return result, err
	}
	result.Total = int(count)
	if id, err := uuid.Parse(request.Focus); err == nil && idColumn != "" {
		ranks := query.Session(&gorm.Session{}).Select(idColumn + " AS focus_id, row_number() OVER (ORDER BY " + order + ") AS position")
		var position int
		if err := query.Session(&gorm.Session{NewDB: true}).Table("(?) AS ranked", ranks).
			Select("position").Where("focus_id = ?", id).Scan(&position).Error; err != nil {
			return result, err
		}
		if position > 0 {
			request.Number = (position-1)/request.Size + 1
		}
	}
	result.Page = min(request.Number, max(1, (result.Total+request.Size-1)/request.Size))
	err := query.Select(columns).Order(order).Offset((result.Page - 1) * request.Size).Limit(request.Size).Find(&result.Items).Error
	return result, err
}

func (p *PostgresPages) bookmarks(ctx context.Context, purpose model.Purpose, text string, limit int) *gorm.DB {
	q := p.db.WithContext(ctx).Table("bookmarks")
	if purpose != "" {
		q = q.Where("purpose = ?", purpose)
	}
	if strings.TrimSpace(text) != "" {
		pattern := searchPattern(text)
		q = q.Where(`(COALESCE(NULLIF(btrim(title), ''), domain) ILIKE ? ESCAPE '!' OR
			url ILIKE ? ESCAPE '!' OR EXISTS (SELECT 1 FROM jsonb_array_elements_text(tags) tag WHERE tag ILIKE ? ESCAPE '!'))`,
			pattern, pattern, pattern)
	}
	if limit > 0 {
		ranked := q.Select("bookmarks.*, row_number() OVER (PARTITION BY purpose ORDER BY updated_at DESC, id ASC) AS position")
		q = p.db.WithContext(ctx).Table("(?) AS previews", ranked).Where("position <= ?", limit)
	}
	return q
}

func (p *PostgresPages) BookmarkPage(ctx context.Context, purpose model.Purpose, limit int, page PageRequest) (Page[model.Bookmark], error) {
	return readPage[model.Bookmark](p.bookmarks(ctx, purpose, page.Search, limit), page, "*", "updated_at DESC, id ASC", "id")
}

func (p *PostgresPages) BookmarkPreviews(ctx context.Context, purpose model.Purpose, text string, limit int) ([]model.Bookmark, error) {
	rows := []model.Bookmark{}
	err := p.bookmarks(ctx, purpose, text, limit).Order("updated_at DESC, id ASC").Find(&rows).Error
	return rows, err
}

type BookmarkCount struct {
	Purpose        model.Purpose
	Total, WeekNew int
}

func (p *PostgresPages) BookmarkCounts(ctx context.Context, cutoff time.Time) ([]BookmarkCount, error) {
	var counts []BookmarkCount
	err := p.db.WithContext(ctx).Table("bookmarks").Select("purpose, count(*) AS total, count(*) FILTER (WHERE created_at >= ?) AS week_new", cutoff).
		Group("purpose").Scan(&counts).Error
	return counts, err
}

type BookmarkTagCount struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

func (p *PostgresPages) BookmarkTagPage(ctx context.Context, page PageRequest) (Page[BookmarkTagCount], error) {
	db := p.db.WithContext(ctx)
	counts := db.Table("bookmarks b").Joins("CROSS JOIN LATERAL jsonb_array_elements_text(b.tags) AS tag(value)").
		Select(`btrim(tag.value) AS name, count(DISTINCT b.id) AS count`).Where("btrim(tag.value) <> ''").Group("btrim(tag.value)")
	q := db.Table("bookmark_tags catalog FULL JOIN (?) AS used ON used.name = catalog.name", counts)
	q = searchAny(q, page.Search, "COALESCE(catalog.name, used.name)")
	return readPage[BookmarkTagCount](q, page, "COALESCE(catalog.name, used.name) AS name, COALESCE(used.count, 0) AS count",
		`COALESCE(catalog.name, used.name) COLLATE "C" ASC`, "")
}

func (p *PostgresPages) ReportPage(ctx context.Context, page PageRequest) (Page[model.WeeklyReport], error) {
	q := searchAny(p.db.WithContext(ctx).Table("weekly_reports"), page.Search, "issue_key", "issue_no::text")
	return readPage[model.WeeklyReport](q, page, "issue_key, issue_no, period_start, period_end, status", "issue_key DESC, id ASC", "")
}

func (p *PostgresPages) Report(ctx context.Context, issue string, compact bool) (model.WeeklyReport, error) {
	var row model.WeeklyReport
	q := p.db.WithContext(ctx).Order("issue_key DESC")
	if compact {
		q = q.Omit("trending_repos", "recommendations")
	}
	if issue != "" {
		q = q.Where("issue_key = ?", issue)
	}
	err := q.Take(&row).Error
	return row, translateDBError(err)
}

func (p *PostgresPages) SavedURLHashes(ctx context.Context, hashes []string) ([]string, error) {
	if len(hashes) == 0 {
		return nil, nil
	}
	var saved []string
	err := p.db.WithContext(ctx).Table("bookmarks").Where("url_hash IN ?", hashes).Pluck("url_hash", &saved).Error
	return saved, err
}
