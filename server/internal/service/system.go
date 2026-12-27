package service

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/luo6667/fantasy-hub/server/internal/model"
	"github.com/luo6667/fantasy-hub/server/internal/mq"
	"github.com/luo6667/fantasy-hub/server/internal/repo"
	"github.com/luo6667/fantasy-hub/server/internal/ws"
)

const (
	catchUpCooldown = time.Minute
	searchLimit     = 8
)

type Broadcaster interface {
	Broadcast(ws.EventType, any) (int, error)
}

type SystemOptions struct {
	Now                 func() time.Time
	PRMonitoringEnabled bool
	PRSyncStaleAfter    time.Duration
}

type SystemService struct {
	repos        *repo.Repositories
	jobs         *JobDispatcher
	reservations repo.Reservations
	events       Broadcaster
	opts         SystemOptions
}

func NewSystemService(repositories *repo.Repositories, jobs *JobDispatcher, reservations repo.Reservations, events Broadcaster, opts SystemOptions) *SystemService {
	return &SystemService{repos: repositories, jobs: jobs, reservations: reservations, events: events, opts: opts}
}

type CatchUpResult struct {
	Triggered      []mq.EventType `json:"triggered"`
	DueReviewCount int            `json:"due_review_count"`
}

func (s *SystemService) SyncStatus(ctx context.Context) (SyncStatus, error) {
	bookmarks, err := s.repos.Bookmarks.List(ctx)
	if err != nil {
		return SyncStatus{}, err
	}
	documents, err := s.repos.Documents.List(ctx)
	if err != nil {
		return SyncStatus{}, err
	}
	jobs, err := s.repos.JobRuns.List(ctx)
	if err != nil {
		return SyncStatus{}, err
	}
	input := SyncStatusInput{
		Now: s.opts.Now(), DocumentTotal: len(documents), BookmarkTotal: len(bookmarks),
		PRMonitoringEnabled: s.opts.PRMonitoringEnabled, PRSyncStaleAfter: s.opts.PRSyncStaleAfter,
	}
	for _, doc := range documents {
		switch doc.Status {
		case model.DocStatusReady:
			input.DocumentsReady++
			last := doc.UpdatedAt
			if doc.LastSyncedAt != nil {
				last = *doc.LastSyncedAt
			}
			input.LastSyncedAt = latestTime(input.LastSyncedAt, last)
		case model.DocStatusFailed:
			input.HasError = true
		}
	}
	for _, bookmark := range bookmarks {
		switch bookmark.EnrichStatus {
		case model.EnrichStatusReady:
			input.BookmarksReady++
			input.LastSyncedAt = latestTime(input.LastSyncedAt, bookmark.UpdatedAt)
		case model.EnrichStatusFailed:
			input.HasError = true
		}
	}
	var newestPR model.JobRun
	for _, job := range jobs {
		if activeJob(job.Status) {
			input.ActiveJobs++
		}
		if job.JobType != string(mq.PRSync) || job.ErrorMsg == duplicateJobText {
			continue
		}
		if job.Status == model.JobStatusSucceeded {
			input.LastPRSuccessAt = latestTime(input.LastPRSuccessAt, completionTime(job))
		}
		if newestPR.ID == uuid.Nil || job.CreatedAt.After(newestPR.CreatedAt) {
			newestPR = job
		}
	}
	input.HasError = input.HasError || s.opts.PRMonitoringEnabled && newestPR.Status == model.JobStatusFailed
	return CalculateSyncStatus(input), nil
}

func (s *SystemService) BroadcastSyncStatus(ctx context.Context) error {
	status, err := s.SyncStatus(ctx)
	if err != nil {
		return err
	}
	_, err = s.events.Broadcast(ws.SyncStatus, ws.SyncStatusData{
		Percent: status.Percent, State: string(status.State), ActiveJobs: status.ActiveJobs,
	})
	return err
}

func (s *SystemService) CatchUp(ctx context.Context) (CatchUpResult, error) {
	now := s.opts.Now()
	cards, err := s.repos.ReviewCards.List(ctx)
	if err != nil {
		return CatchUpResult{}, err
	}
	result := CatchUpResult{Triggered: []mq.EventType{}}
	for _, card := range cards {
		if reviewDue(card, now) {
			result.DueReviewCount++
		}
	}

	taskErr := s.catchUpJobs(ctx, now, &result)
	var notifyErr error
	if result.DueReviewCount > 0 {
		notifyErr = s.remindReview(ctx, now, result.DueReviewCount)
	}
	if len(result.Triggered) > 0 {
		_ = s.BroadcastSyncStatus(ctx)
	}
	return result, errors.Join(taskErr, notifyErr)
}

func (s *SystemService) catchUpJobs(ctx context.Context, now time.Time, result *CatchUpResult) (err error) {
	release, acquired, err := s.reservations.Reserve(ctx, "catch-up", catchUpCooldown)
	if err != nil || !acquired {
		return err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, releaseAfterRequest(ctx, release))
		}
	}()
	jobs, err := s.repos.JobRuns.List(ctx)
	if err != nil {
		return err
	}
	reports, err := s.repos.Reports.List(ctx)
	if err != nil {
		return err
	}
	input := CatchUpInput{Now: now, PRSyncStaleAfter: s.opts.PRSyncStaleAfter}
	for _, report := range reports {
		if report.Status == model.ReportStatusReady {
			input.WeeklyReportIssueKeys = append(input.WeeklyReportIssueKeys, report.IssueKey)
		}
	}
	for _, job := range jobs {
		switch mq.EventType(job.JobType) {
		case mq.PRSync:
			input.PRSyncActive = input.PRSyncActive || activeJob(job.Status)
			if job.Status == model.JobStatusSucceeded && job.ErrorMsg != duplicateJobText {
				input.LastPRSuccessAt = latestTime(input.LastPRSuccessAt, completionTime(job))
			}
		case mq.ReportWeekly:
			if activeJob(job.Status) {
				if key := reportJobIssue(job); key != "" {
					input.ActiveWeeklyReportIssueKeys = append(input.ActiveWeeklyReportIssueKeys, key)
				}
			}
		}
	}
	plan := PlanCatchUp(input)
	var prErr, reportErr error
	if plan.SyncPR && s.opts.PRMonitoringEnabled {
		var published bool
		published, prErr = s.jobs.Enqueue(ctx, mq.PRSync, "pr:sync", struct{}{})
		if published {
			result.Triggered = append(result.Triggered, mq.PRSync)
		}
	}
	if plan.GenerateReport {
		payload := weeklyTask{IssueKey: plan.IssueKey}
		var published bool
		published, reportErr = s.jobs.Enqueue(ctx, mq.ReportWeekly, "report:"+plan.IssueKey, payload)
		if published {
			result.Triggered = append(result.Triggered, mq.ReportWeekly)
		}
	}
	return errors.Join(prErr, reportErr)
}

type weeklyTask struct {
	IssueKey string `json:"issue_key"`
}

func reportJobIssue(job model.JobRun) string {
	if issue, ok := strings.CutPrefix(job.DedupeKey, "report:"); ok && issue != "" {
		return issue
	}
	var payload weeklyTask
	_ = json.Unmarshal(job.Payload, &payload)
	return payload.IssueKey
}

func (s *SystemService) remindReview(ctx context.Context, now time.Time, due int) error {
	year, month, day := now.Date()
	tomorrow := time.Date(year, month, day+1, 0, 0, 0, 0, now.Location())
	release, acquired, err := s.reservations.Reserve(ctx, "review.due:"+now.Format(time.DateOnly), tomorrow.Sub(now))
	if err != nil || !acquired {
		return err
	}
	recipients, err := s.events.Broadcast(ws.ReviewDue, ws.ReviewDueData{DueCount: due})
	if err != nil || recipients == 0 {
		// A startup check without a connected workbench can notify later.
		return errors.Join(err, releaseAfterRequest(ctx, release))
	}
	return nil
}

func releaseAfterRequest(ctx context.Context, release repo.ReleaseReservation) error {
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	return release(cleanupCtx)
}

func completionTime(job model.JobRun) time.Time {
	if job.FinishedAt != nil {
		return *job.FinishedAt
	}
	if job.StartedAt != nil {
		return *job.StartedAt
	}
	return job.CreatedAt
}

func latestTime(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}

type SearchBookmark struct {
	ID    uuid.UUID `json:"id"`
	Title string    `json:"title"`
	URL   string    `json:"url"`
}

type SearchDocument struct {
	ID         uuid.UUID        `json:"id"`
	Title      string           `json:"title"`
	SourceType model.SourceType `json:"source_type"`
}

type SearchPR struct {
	ID           uuid.UUID `json:"id"`
	Title        string    `json:"title"`
	URL          string    `json:"url"`
	RepoFullName string    `json:"repo_full_name"`
}

type GlobalSearch struct {
	Bookmarks []SearchBookmark `json:"bookmarks"`
	Documents []SearchDocument `json:"documents"`
	PRs       []SearchPR       `json:"prs"`
}

func (s *SystemService) Search(ctx context.Context, query string) (GlobalSearch, error) {
	out := GlobalSearch{Bookmarks: []SearchBookmark{}, Documents: []SearchDocument{}, PRs: []SearchPR{}}
	if query = strings.TrimSpace(query); query == "" {
		return out, nil
	}
	bookmarks, err := s.repos.Bookmarks.List(ctx)
	if err != nil {
		return GlobalSearch{}, err
	}
	documents, err := s.repos.Documents.List(ctx)
	if err != nil {
		return GlobalSearch{}, err
	}
	prs, err := s.repos.PullRequests.List(ctx)
	if err != nil {
		return GlobalSearch{}, err
	}
	sortBookmarks(bookmarks)
	for _, row := range bookmarks {
		if matchesQuery(query, append([]string{row.Title, row.URL}, row.Tags...)...) {
			out.Bookmarks = append(out.Bookmarks, SearchBookmark{row.ID, bookmarkTitle(row.Title, row.Domain), row.URL})
			if len(out.Bookmarks) == searchLimit {
				break
			}
		}
	}
	slices.SortStableFunc(documents, func(a, b model.KBDocument) int { return b.UpdatedAt.Compare(a.UpdatedAt) })
	for _, row := range documents {
		if matchesQuery(query, row.Title) {
			out.Documents = append(out.Documents, SearchDocument{row.ID, row.Title, row.SourceType})
			if len(out.Documents) == searchLimit {
				break
			}
		}
	}
	slices.SortStableFunc(prs, func(a, b model.GitHubPR) int { return b.GitHubUpdatedAt.Compare(a.GitHubUpdatedAt) })
	for _, row := range prs {
		if matchesQuery(query, row.Title, row.RepoFullName) {
			out.PRs = append(out.PRs, SearchPR{row.ID, row.Title, row.URL, row.RepoFullName})
			if len(out.PRs) == searchLimit {
				break
			}
		}
	}
	return out, nil
}
