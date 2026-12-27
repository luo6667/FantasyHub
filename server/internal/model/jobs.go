package model

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type JobRun struct {
	ID         uuid.UUID       `gorm:"type:uuid;primaryKey;default:gen_random_uuid()"`
	JobType    string          `gorm:"type:varchar(32);not null;index:idx_job_runs_type_created,priority:1"`
	DedupeKey  string          `gorm:"type:varchar(128);not null;default:''"`
	Status     JobStatus       `gorm:"type:varchar(20);not null;check:job_runs_status_check,status IN ('queued','running','succeeded','failed')"`
	Payload    json.RawMessage `gorm:"serializer:json;type:jsonb;not null;default:'{}'::jsonb"`
	ErrorMsg   string          `gorm:"type:text;not null;default:''"`
	StartedAt  *time.Time      `gorm:"type:timestamptz"`
	FinishedAt *time.Time      `gorm:"type:timestamptz"`
	CreatedAt  time.Time       `gorm:"type:timestamptz;not null;default:now();index:idx_job_runs_type_created,priority:2,sort:desc"`
}

func (JobRun) TableName() string { return "job_runs" }
