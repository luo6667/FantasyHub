package service

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/luo6667/fantasy-hub/server/internal/model"
	"github.com/luo6667/fantasy-hub/server/internal/mq"
	"github.com/luo6667/fantasy-hub/server/internal/repo"
)

type PRService struct {
	repos *repo.Repositories
	jobs  *JobDispatcher
	now   func() time.Time
	Dates PRDatesReader
}

type PRDates struct {
	OpenedAt time.Time
	MergedAt time.Time
}

type PRDatesReader interface {
	DatesForPR(context.Context, model.GitHubPR) PRDates
}

func NewPRService(repos *repo.Repositories, jobs *JobDispatcher, now func() time.Time) *PRService {
	return &PRService{repos: repos, jobs: jobs, now: now}
}

type PullRequest struct {
	ID                  uuid.UUID           `json:"id"`
	RepoFullName        string              `json:"repo_full_name"`
	PRNumber            int                 `json:"pr_number"`
	Title               string              `json:"title"`
	URL                 string              `json:"url"`
	State               model.PRState       `json:"state"`
	Author              string              `json:"author"`
	BaseBranch          string              `json:"base_branch"`
	HeadBranch          string              `json:"head_branch"`
	CIStatus            model.CIStatus      `json:"ci_status"`
	CIPassedCount       int                 `json:"ci_passed_count"`
	CITotalCount        int                 `json:"ci_total_count"`
	HasNewFeedback      bool                `json:"has_new_feedback"`
	ReviewState         model.PRReviewState `json:"review_state"`
	CommentCount        int                 `json:"comment_count"`
	Labels              []string            `json:"labels"`
	LastFeedbackBy      string              `json:"last_feedback_by"`
	LastFeedbackSummary string              `json:"last_feedback_summary"`
	LastFeedbackAt      *time.Time          `json:"last_feedback_at"`
	GitHubUpdatedAt     time.Time           `json:"github_updated_at"`
	SyncedAt            time.Time           `json:"synced_at"`
}

type PRActivityDay struct {
	Date   string `json:"date"`
	Opened int    `json:"opened"`
	Merged int    `json:"merged"`
}

type PROverview struct {
	Total          int                    `json:"total"`
	PendingCount   int                    `json:"pending_count"`
	MergedCount    int                    `json:"merged_count"`
	CIPassRate     int                    `json:"ci_pass_rate"`
	CIDistribution map[model.CIStatus]int `json:"ci_distribution"`
	Feedback       []PullRequest          `json:"feedback"`
	Counts         map[model.PRFilter]int `json:"counts"`
	ActivityTrend  []PRActivityDay        `json:"activity_trend"`
}

func (s *PRService) List(ctx context.Context, filter model.PRFilter, query string) ([]PullRequest, error) {
	if filter == "" {
		filter = model.PRFilterAll
	}
	if !filter.Valid() {
		return nil, fmt.Errorf("%w: invalid PR filter", ErrInvalidInput)
	}
	rows, err := s.sorted(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]PullRequest, 0)
	for _, row := range rows {
		if prMatchesFilter(row, filter) && matchesQuery(query, row.Title, row.RepoFullName, row.Author, strconv.Itoa(row.PRNumber)) {
			out = append(out, pullRequestView(row))
		}
	}
	return out, nil
}

func (s *PRService) sorted(ctx context.Context) ([]model.GitHubPR, error) {
	rows, err := s.repos.PullRequests.List(ctx)
	if err != nil {
		return nil, err
	}
	slices.SortStableFunc(rows, func(a, b model.GitHubPR) int { return b.GitHubUpdatedAt.Compare(a.GitHubUpdatedAt) })
	return rows, nil
}

func prMatchesFilter(row model.GitHubPR, filter model.PRFilter) bool {
	switch filter {
	case model.PRFilterAll:
		return true
	case model.PRFilterPendingReview:
		return row.State == model.PRStateOpen && row.ReviewState == model.PRReviewStatePending
	case model.PRFilterHasFeedback:
		return row.HasNewFeedback
	case model.PRFilterCIFailed:
		return row.CIStatus == model.CIStatusFailed
	case model.PRFilterMerged:
		return row.State == model.PRStateMerged
	default:
		return false
	}
}

func (s *PRService) Overview(ctx context.Context) (PROverview, error) {
	rows, err := s.sorted(ctx)
	if err != nil {
		return PROverview{}, err
	}
	out := PROverview{
		Total: len(rows), Feedback: []PullRequest{},
		CIDistribution: map[model.CIStatus]int{"passed": 0, "failed": 0, "pending": 0, "unknown": 0},
		Counts:         map[model.PRFilter]int{"all": len(rows), "pending_review": 0, "has_feedback": 0, "ci_failed": 0, "merged": 0},
		ActivityTrend:  make([]PRActivityDay, 7),
	}
	now := s.now()
	dayIndex := make(map[string]int, len(out.ActivityTrend))
	for i := range out.ActivityTrend {
		date := now.AddDate(0, 0, i-6).Format(time.DateOnly)
		out.ActivityTrend[i].Date = date
		dayIndex[date] = i
	}
	for _, row := range rows {
		if row.State == model.PRStateOpen {
			out.PendingCount++
		}
		for _, filter := range []model.PRFilter{model.PRFilterPendingReview, model.PRFilterHasFeedback, model.PRFilterCIFailed, model.PRFilterMerged} {
			if prMatchesFilter(row, filter) {
				out.Counts[filter]++
			}
		}
		out.CIDistribution[ciState(row.CIStatus)]++
		if row.HasNewFeedback {
			out.Feedback = append(out.Feedback, pullRequestView(row))
		}
		if s.Dates != nil {
			dates := s.Dates.DatesForPR(ctx, row)
			if i, ok := dayIndex[dates.OpenedAt.In(now.Location()).Format(time.DateOnly)]; ok {
				out.ActivityTrend[i].Opened++
			}
			if i, ok := dayIndex[dates.MergedAt.In(now.Location()).Format(time.DateOnly)]; ok {
				out.ActivityTrend[i].Merged++
			}
		}
	}
	out.MergedCount = out.Counts[model.PRFilterMerged]
	passed, failed := out.CIDistribution[model.CIStatusPassed], out.CIDistribution[model.CIStatusFailed]
	if passed+failed > 0 {
		out.CIPassRate = int(math.Round(100 * float64(passed) / float64(passed+failed)))
	}
	return out, nil
}

func (s *PRService) Sync(ctx context.Context) error {
	_, err := s.jobs.Enqueue(ctx, mq.PRSync, "pr:sync", struct{}{})
	return err
}

func (s *PRService) Acknowledge(ctx context.Context, id uuid.UUID) (PullRequest, error) {
	var out PullRequest
	err := s.repos.Transact(ctx, func(tx *repo.Repositories) error {
		row, err := tx.PullRequests.Get(ctx, id)
		if err != nil {
			return err
		}
		row.HasNewFeedback = false
		out = pullRequestView(row)
		return tx.PullRequests.Update(ctx, row)
	})
	return out, err
}

func pullRequestView(row model.GitHubPR) PullRequest {
	var labels []string
	_ = json.Unmarshal(row.Labels, &labels)
	reviewState := row.ReviewState
	if !reviewState.Valid() {
		reviewState = model.PRReviewStatePending
	}
	return PullRequest{
		ID: row.ID, RepoFullName: row.RepoFullName, PRNumber: row.PRNumber, Title: row.Title, URL: row.URL,
		State: row.State, Author: row.Author, BaseBranch: row.BaseBranch, HeadBranch: row.HeadBranch,
		CIStatus: ciState(row.CIStatus), CIPassedCount: row.CIPassedCount, CITotalCount: row.CITotalCount,
		HasNewFeedback: row.HasNewFeedback, ReviewState: reviewState, CommentCount: row.CommentCount, Labels: nonNilSlice(labels),
		LastFeedbackBy: row.LastFeedbackBy, LastFeedbackSummary: row.LastFeedbackSummary, LastFeedbackAt: row.LastFeedbackAt,
		GitHubUpdatedAt: row.GitHubUpdatedAt, SyncedAt: row.SyncedAt,
	}
}

func ciState(status model.CIStatus) model.CIStatus {
	if status.Valid() {
		return status
	}
	return model.CIStatusUnknown
}
