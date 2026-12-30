package repo

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"
	"github.com/luo6667/fantasy-hub/server/internal/model"
	"gorm.io/gorm"
)

type ReportItem struct {
	Item json.RawMessage `gorm:"serializer:json"`
	Rank int
}

const aiReportTag = `\m(ai|ml|agent|rag)\M|本地模型|多模态|视觉`

func (p *PostgresPages) ReportTrendingHistory(ctx context.Context, issue string) ([]model.WeeklyReport, error) {
	var rows []model.WeeklyReport
	err := p.db.WithContext(ctx).Select("issue_key", "status", "trending_repos").
		Where("issue_key <= ?", issue).Find(&rows).Error
	return rows, err
}

func (p *PostgresPages) ReportItems(ctx context.Context, issue, language string, page PageRequest) (Page[ReportItem], error) {
	db := p.db.WithContext(ctx)
	var exists int64
	if err := db.Table("weekly_reports").Where("issue_key = ?", issue).Count(&exists).Error; err != nil {
		return Page[ReportItem]{}, err
	}
	if exists == 0 {
		return Page[ReportItem]{}, ErrNotFound
	}
	items := db.Table("weekly_reports").
		Joins("CROSS JOIN LATERAL jsonb_array_elements(COALESCE(NULLIF(trending_repos, 'null'::jsonb), '[]'::jsonb)) WITH ORDINALITY AS entries(item, ordinality)").
		Where("issue_key = ?", issue).Select("item, row_number() OVER (ORDER BY COALESCE((item->>'delta_stars')::int, 0) DESC, ordinality ASC) AS rank")
	q := filterReportLanguage(db.Table("(?) AS ranked", items), language)
	q = searchAny(q, page.Search, "item->>'name'", "item->>'desc'", "item->>'lang'")
	return readPage[ReportItem](q, page, "item, rank", "rank ASC", "")
}

func filterReportLanguage(q *gorm.DB, language string) *gorm.DB {
	switch language {
	case "ai":
		return q.Where(`EXISTS (SELECT 1 FROM jsonb_array_elements_text(COALESCE(NULLIF(item->'tags', 'null'::jsonb), '[]'::jsonb)) AS tag(value)
			WHERE tag.value ~* ?)`, aiReportTag)
	case "", "all":
		return q
	default:
		return q.Where("item->>'lang' = ?", language)
	}
}

type ReportFacets struct {
	Languages []string
	HasAI     bool
}

func (p *PostgresPages) ReportFacets(ctx context.Context, id uuid.UUID) (ReportFacets, error) {
	var row struct {
		Languages []string `gorm:"serializer:json"`
		HasAI     bool
	}
	err := p.db.WithContext(ctx).Raw(`WITH entries AS (
		SELECT item, item->>'lang' AS language, ordinality FROM weekly_reports
		CROSS JOIN LATERAL jsonb_array_elements(COALESCE(NULLIF(trending_repos, 'null'::jsonb), '[]'::jsonb))
			WITH ORDINALITY AS repos(item, ordinality)
		WHERE id = ?
	), languages AS (
		SELECT language, min(ordinality) AS first_occurrence FROM entries WHERE language <> '' GROUP BY language
	)
	SELECT COALESCE((SELECT jsonb_agg(language ORDER BY first_occurrence) FROM languages), '[]'::jsonb) AS languages,
		EXISTS (SELECT 1 FROM entries
			CROSS JOIN LATERAL jsonb_array_elements_text(COALESCE(NULLIF(item->'tags', 'null'::jsonb), '[]'::jsonb)) AS tags(value)
			WHERE tags.value ~* ?) AS has_ai`, id, aiReportTag).Scan(&row).Error
	return ReportFacets{row.Languages, row.HasAI}, err
}
