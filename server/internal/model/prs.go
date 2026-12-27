package model

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type GitHubPR struct {
	ID                  uuid.UUID       `gorm:"type:uuid;primaryKey;default:gen_random_uuid()"`
	RepoFullName        string          `gorm:"type:text;not null;uniqueIndex:github_prs_repo_full_name_pr_number_key,priority:1"`
	PRNumber            int             `gorm:"column:pr_number;type:integer;not null;uniqueIndex:github_prs_repo_full_name_pr_number_key,priority:2"`
	Title               string          `gorm:"type:text;not null"`
	URL                 string          `gorm:"type:text;not null"`
	State               PRState         `gorm:"type:varchar(16);not null;check:github_prs_state_check,state IN ('open','closed','merged');index:idx_github_prs_state,priority:1"`
	Author              string          `gorm:"type:varchar(64);not null"`
	BaseBranch          string          `gorm:"type:varchar(128);not null;default:''"`
	HeadBranch          string          `gorm:"type:varchar(128);not null;default:''"`
	CIStatus            CIStatus        `gorm:"column:ci_status;type:varchar(20);not null;default:unknown;check:github_prs_ci_status_check,ci_status IN ('passed','failed','pending','unknown')"`
	CIPassedCount       int             `gorm:"column:ci_passed_count;type:integer;not null;default:0"`
	CITotalCount        int             `gorm:"column:ci_total_count;type:integer;not null;default:0"`
	HasNewFeedback      bool            `gorm:"type:boolean;not null;default:false;index:idx_github_prs_feedback,priority:1"`
	ReviewState         PRReviewState   `gorm:"type:varchar(24);not null;default:pending"`
	CommentCount        int             `gorm:"type:integer;not null;default:0"`
	Labels              json.RawMessage `gorm:"serializer:json;type:jsonb;not null;default:'[]'::jsonb"`
	LastFeedbackBy      string          `gorm:"type:varchar(64);not null;default:''"`
	LastFeedbackSummary string          `gorm:"type:text;not null;default:''"`
	LastFeedbackAt      *time.Time      `gorm:"type:timestamptz"`
	GitHubUpdatedAt     time.Time       `gorm:"column:github_updated_at;type:timestamptz;not null;index:idx_github_prs_state,priority:2,sort:desc;index:idx_github_prs_feedback,priority:2,sort:desc"`
	SyncedAt            time.Time       `gorm:"type:timestamptz;not null;default:now()"`
}

func (GitHubPR) TableName() string { return "github_prs" }
