package model

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type WeeklyReport struct {
	ID              uuid.UUID       `gorm:"type:uuid;primaryKey;default:gen_random_uuid()"`
	IssueKey        string          `gorm:"type:varchar(16);not null;unique"`
	IssueNo         int             `gorm:"type:integer;not null"`
	PeriodStart     time.Time       `gorm:"type:date;not null"`
	PeriodEnd       time.Time       `gorm:"type:date;not null"`
	AISummary       string          `gorm:"column:ai_summary;type:text;not null;default:''"`
	Metrics         json.RawMessage `gorm:"serializer:json;type:jsonb;not null;default:'{}'::jsonb"`
	TrendingRepos   json.RawMessage `gorm:"serializer:json;type:jsonb;not null;default:'[]'::jsonb"`
	AINews          json.RawMessage `gorm:"column:ai_news;serializer:json;type:jsonb;not null;default:'[]'::jsonb"`
	AIOpinions      json.RawMessage `gorm:"column:ai_opinions;serializer:json;type:jsonb;not null;default:'[]'::jsonb"`
	KeywordTrends   json.RawMessage `gorm:"serializer:json;type:jsonb;not null;default:'[]'::jsonb"`
	Recommendations json.RawMessage `gorm:"serializer:json;type:jsonb;not null;default:'[]'::jsonb"`
	Status          ReportStatus    `gorm:"type:varchar(20);not null;default:generating;check:weekly_reports_status_check,status IN ('generating','ready','failed')"`
	NotifiedAt      *time.Time      `gorm:"type:timestamptz"`
	ErrorMsg        string          `gorm:"type:text;not null;default:''"`
	CreatedAt       time.Time       `gorm:"type:timestamptz;not null;default:now()"`
	UpdatedAt       time.Time       `gorm:"type:timestamptz;not null;default:now()"`
}

func (WeeklyReport) TableName() string { return "weekly_reports" }
