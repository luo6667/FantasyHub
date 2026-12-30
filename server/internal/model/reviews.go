package model

import (
	"time"

	"github.com/google/uuid"
)

type ReviewCard struct {
	ID             uuid.UUID    `gorm:"type:uuid;primaryKey;default:gen_random_uuid()"`
	DocID          uuid.UUID    `gorm:"type:uuid;not null;index:idx_review_cards_doc_state,priority:1"`
	ChunkID        *uuid.UUID   `gorm:"type:uuid"`
	HeadingPath    string       `gorm:"type:text;not null;default:''"`
	Question       string       `gorm:"type:text;not null"`
	Answer         string       `gorm:"type:text;not null"`
	Hint           string       `gorm:"type:text;not null;default:''"`
	Difficulty     Difficulty   `gorm:"type:varchar(16);not null;default:medium;check:review_cards_difficulty_check,difficulty IN ('easy','medium','hard')"`
	Tags           []string     `gorm:"serializer:json;type:jsonb;not null;default:'[]'::jsonb"`
	MasteryState   MasteryState `gorm:"type:varchar(20);not null;default:new;check:review_cards_mastery_state_check,mastery_state IN ('new','learning','fading','mastered');index:idx_review_cards_doc_state,priority:2"`
	IntervalDays   int          `gorm:"type:integer;not null;default:0"`
	EaseFactor     float32      `gorm:"type:real;not null;default:2.5"`
	ReviewCount    int          `gorm:"type:integer;not null;default:0"`
	NextReviewAt   time.Time    `gorm:"type:timestamptz;not null;default:now();index:idx_review_cards_due,sort:asc"`
	LastReviewedAt *time.Time   `gorm:"type:timestamptz"`
	CreatedAt      time.Time    `gorm:"type:timestamptz;not null;default:now()"`
	UpdatedAt      time.Time    `gorm:"type:timestamptz;not null;default:now()"`

	Document *ReviewDocument `gorm:"foreignKey:DocID;references:ID;constraint:review_cards_doc_id_fkey,OnDelete:CASCADE" json:"-"`
	Chunk    *ReviewChunk    `gorm:"foreignKey:ChunkID;references:ID;constraint:review_cards_chunk_id_fkey,OnDelete:SET NULL" json:"-"`
}

func (ReviewCard) TableName() string { return "review_cards" }

type ReviewLog struct {
	ID           uuid.UUID    `gorm:"type:uuid;primaryKey;default:gen_random_uuid()"`
	CardID       uuid.UUID    `gorm:"type:uuid;not null"`
	Rating       ReviewRating `gorm:"type:varchar(16);not null;check:review_logs_rating_check,rating IN ('forgot','vague','remembered')"`
	IntervalDays int          `gorm:"type:integer;not null"`
	RetentionEst float32      `gorm:"type:real;not null;default:0"`
	ReviewedAt   time.Time    `gorm:"type:timestamptz;not null;default:now();index:idx_review_logs_time,sort:desc"`

	Card *ReviewCard `gorm:"foreignKey:CardID;references:ID;constraint:review_logs_card_id_fkey,OnDelete:CASCADE" json:"-"`
}

func (ReviewLog) TableName() string { return "review_logs" }
