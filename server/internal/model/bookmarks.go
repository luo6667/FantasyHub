package model

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type Bookmark struct {
	ID                 uuid.UUID       `gorm:"type:uuid;primaryKey;default:gen_random_uuid()"`
	URL                string          `gorm:"type:text;not null"`
	URLHash            string          `gorm:"type:char(64);not null;unique"`
	Title              string          `gorm:"type:text;not null;default:'';index:idx_bookmarks_title_trgm,type:gin,expression:title gin_trgm_ops"`
	Domain             string          `gorm:"type:text;not null;default:''"`
	Purpose            Purpose         `gorm:"type:varchar(20);not null;default:learn;check:bookmarks_purpose_check,purpose IN ('learn','use','reference','interview','inspire','tool');index:idx_bookmarks_purpose_updated,priority:1"`
	AISuggestedPurpose *Purpose        `gorm:"column:ai_suggested_purpose;type:varchar(20)"`
	Summary            string          `gorm:"type:text;not null;default:''"`
	ContentSnapshot    string          `gorm:"type:text;not null;default:''"`
	ScrapeStatus       ScrapeStatus    `gorm:"type:varchar(20);not null;default:pending;check:bookmarks_scrape_status_check,scrape_status IN ('pending','success','degraded','failed')"`
	EnrichStatus       EnrichStatus    `gorm:"type:varchar(20);not null;default:pending;check:bookmarks_enrich_status_check,enrich_status IN ('pending','running','ready','failed')"`
	Tags               []string        `gorm:"serializer:json;type:jsonb;not null;default:'[]'::jsonb;index:idx_bookmarks_tags_gin,type:gin"`
	Badges             json.RawMessage `gorm:"serializer:json;type:jsonb;not null;default:'[]'::jsonb"`
	Source             BookmarkSource  `gorm:"type:varchar(20);not null;default:web;check:bookmarks_source_check,source IN ('web','extension','report')"`
	ErrorMsg           string          `gorm:"type:text;not null;default:''"`
	CreatedAt          time.Time       `gorm:"type:timestamptz;not null;default:now()"`
	UpdatedAt          time.Time       `gorm:"type:timestamptz;not null;default:now();index:idx_bookmarks_purpose_updated,priority:2,sort:desc"`
}

func (Bookmark) TableName() string { return "bookmarks" }

type BookmarkDailyDigest struct {
	ID         uuid.UUID       `gorm:"type:uuid;primaryKey;default:gen_random_uuid()"`
	DigestDate time.Time       `gorm:"type:date;not null;unique"`
	Content    string          `gorm:"type:text;not null"`
	Highlights json.RawMessage `gorm:"serializer:json;type:jsonb;not null;default:'[]'::jsonb"`
	CreatedAt  time.Time       `gorm:"type:timestamptz;not null;default:now()"`
}

func (BookmarkDailyDigest) TableName() string { return "bookmark_daily_digests" }
