package model

import (
	"time"

	"github.com/google/uuid"
)

type ReviewDocument struct {
	ID            uuid.UUID `gorm:"type:uuid;primaryKey;default:gen_random_uuid()"`
	Title         string
	Categories    []string `gorm:"serializer:json;type:jsonb;not null;default:'[]'::jsonb"`
	SourceType    SourceType
	FilePath      string
	FileSizeBytes int64
	Status        DocStatus
	ErrorMsg      string
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

type ReviewChunk struct {
	ID          uuid.UUID `gorm:"type:uuid;primaryKey;default:gen_random_uuid()"`
	DocID       uuid.UUID `gorm:"type:uuid;not null"`
	ChunkIndex  int
	HeadingPath string
	PageNo      *int
	Content     string
	Document    *ReviewDocument `gorm:"foreignKey:DocID;constraint:OnDelete:CASCADE"`
}
