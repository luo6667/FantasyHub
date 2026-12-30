package model_test

import (
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/luo6667/fantasy-hub/server/internal/model"
	"gorm.io/gorm/schema"
)

func TestGormTables(t *testing.T) {
	tables := []struct {
		model   any
		name    string
		columns string
	}{
		{model.Bookmark{}, "bookmarks", "id url url_hash title domain purpose ai_suggested_purpose content_snapshot scrape_status enrich_status tags badges source error_msg created_at updated_at"},
		{model.BookmarkCategory{}, "bookmark_categories", "id purpose name icon position"},
		{model.ReviewDocument{}, "review_documents", "id title categories source_type file_path file_size_bytes status error_msg created_at updated_at"},
		{model.ReviewChunk{}, "review_chunks", "id doc_id chunk_index heading_path page_no content"},
		{model.WeeklyReport{}, "weekly_reports", "id issue_key issue_no period_start period_end ai_summary metrics trending_repos ai_news ai_opinions keyword_trends recommendations status notified_at error_msg created_at updated_at"},
		{model.GitHubPR{}, "github_prs", "id repo_full_name pr_number title url state author base_branch head_branch ci_status ci_passed_count ci_total_count has_new_feedback review_state comment_count labels last_feedback_by last_feedback_summary last_feedback_at github_updated_at synced_at"},
		{model.ReviewCard{}, "review_cards", "id doc_id chunk_id heading_path question answer hint difficulty tags mastery_state interval_days ease_factor review_count next_review_at last_reviewed_at created_at updated_at"},
		{model.ReviewLog{}, "review_logs", "id card_id rating interval_days retention_est reviewed_at"},
		{model.JobRun{}, "job_runs", "id job_type dedupe_key status payload error_msg started_at finished_at created_at"},
	}
	cache := &sync.Map{}
	for _, table := range tables {
		t.Run(table.name, func(t *testing.T) {
			s := parseSchema(t, cache, table.model)
			got := slices.Clone(s.DBNames)
			want := strings.Fields(table.columns)
			slices.Sort(got)
			slices.Sort(want)
			if s.Table != table.name || !slices.Equal(got, want) {
				t.Errorf("table/columns = %s %v, want %s %v", s.Table, got, table.name, want)
			}
			id := s.PrioritizedPrimaryField
			if len(s.PrimaryFields) != 1 || id == nil || id.DBName != "id" || id.DataType != "uuid" || id.DefaultValue != "gen_random_uuid()" {
				t.Errorf("expected a UUID primary key with gen_random_uuid() default, got %v", id)
			}
		})
	}
}

func TestGormForeignKeys(t *testing.T) {
	tests := []struct {
		model    any
		column   string
		parent   string
		onDelete string
		required bool
	}{
		{model.ReviewChunk{}, "doc_id", "review_documents", "CASCADE", true},
		{model.ReviewCard{}, "doc_id", "review_documents", "CASCADE", true},
		{model.ReviewCard{}, "chunk_id", "review_chunks", "SET NULL", false},
		{model.ReviewLog{}, "card_id", "review_cards", "CASCADE", true},
	}
	cache := &sync.Map{}
	for _, test := range tests {
		s := parseSchema(t, cache, test.model)
		t.Run(s.Table+"."+test.column, func(t *testing.T) {
			for _, relation := range s.Relationships.Relations {
				fk := relation.ParseConstraint()
				if fk == nil || len(fk.ForeignKeys) != 1 || fk.ForeignKeys[0].DBName != test.column {
					continue
				}
				field := fk.ForeignKeys[0]
				if field.DataType != "uuid" || field.NotNull != test.required ||
					fk.ReferenceSchema.Table != test.parent || fk.References[0].DBName != "id" || fk.OnDelete != test.onDelete {
					t.Errorf("invalid foreign key for %s: %+v", field.DBName, fk)
				}
				return
			}
			t.Errorf("foreign key missing for %s", test.column)
		})
	}
}

func TestGormJSONB(t *testing.T) {
	cache := &sync.Map{}
	for _, test := range []struct {
		model  any
		column string
		value  string
	}{
		{model.Bookmark{}, "tags", "'[]'::jsonb"},
		{model.JobRun{}, "payload", "'{}'::jsonb"},
	} {
		s := parseSchema(t, cache, test.model)
		field := s.LookUpField(test.column)
		if field == nil || field.DataType != "jsonb" || !field.NotNull || field.DefaultValue != test.value {
			t.Errorf("%s.%s must be NOT NULL jsonb with default %s", s.Table, test.column, test.value)
		}
	}
}

func parseSchema(t *testing.T, cache *sync.Map, value any) *schema.Schema {
	t.Helper()
	s, err := schema.Parse(value, cache, schema.NamingStrategy{})
	if err != nil {
		t.Fatal(err)
	}
	return s
}
