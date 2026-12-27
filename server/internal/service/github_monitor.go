package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/luo6667/fantasy-hub/server/internal/model"
)

type GitHubJSON interface {
	GetJSON(context.Context, string, url.Values, any) (bool, error)
	CachedJSON(context.Context, string, any) bool
}

type GitHubMonitor struct{ Client GitHubJSON }

var (
	githubLogin  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,38}$`)
	githubRepo   = regexp.MustCompile(`^[A-Za-z0-9-]+/[A-Za-z0-9_.-]+$`)
	githubCommit = regexp.MustCompile(`^[A-Fa-f0-9]{40,64}$`)
)

type githubPR struct {
	Title          string    `json:"title"`
	URL            string    `json:"html_url"`
	State          string    `json:"state"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
	MergedAt       time.Time `json:"merged_at"`
	Comments       int       `json:"comments"`
	ReviewComments int       `json:"review_comments"`
	User           struct{ Login string }
	Base           struct{ Ref string }
	Head           struct{ Ref, SHA string }
	Labels         []struct{ Name string }
}

type githubActivity struct {
	User        struct{ Login string }
	State       string
	Body        string
	CreatedAt   time.Time `json:"created_at"`
	SubmittedAt time.Time `json:"submitted_at"`
}

func (g GitHubMonitor) DatesForPR(ctx context.Context, row model.GitHubPR) PRDates {
	var details githubPR
	if githubRepo.MatchString(row.RepoFullName) && row.PRNumber > 0 &&
		g.Client.CachedJSON(ctx, pullPath(row.RepoFullName, row.PRNumber), &details) {
		return PRDates{OpenedAt: details.CreatedAt, MergedAt: details.MergedAt}
	}
	return PRDates{}
}

func pullPath(repository string, number int) string {
	return fmt.Sprintf("/repos/%s/pulls/%d", repository, number)
}

func (g GitHubMonitor) PullRequests(ctx context.Context, owner string, now time.Time, previous map[string]model.GitHubPR) ([]ObservedPR, error) {
	if !githubLogin.MatchString(owner) {
		return nil, errors.New("invalid GitHub username")
	}
	query := url.Values{"q": {"is:pr author:" + owner}, "sort": {"updated"}, "order": {"desc"}, "per_page": {"100"}}
	out := make([]ObservedPR, 0)
	seen := make(map[string]bool)
	for page := 1; page <= 10; page++ {
		query.Set("page", strconv.Itoa(page))
		var result struct {
			Items []struct {
				Number        int
				RepositoryURL string `json:"repository_url"`
			}
			Incomplete bool `json:"incomplete_results"`
		}
		if _, err := g.Client.GetJSON(ctx, "/search/issues", query, &result); err != nil {
			return nil, err
		}
		if result.Incomplete {
			return nil, errors.New("GitHub PR search returned incomplete results")
		}
		for _, item := range result.Items {
			repository, ok := strings.CutPrefix(item.RepositoryURL, "https://api.github.com/repos/")
			if !ok || !githubRepo.MatchString(repository) || item.Number < 1 {
				continue
			}
			key := prKey(model.GitHubPR{RepoFullName: repository, PRNumber: item.Number})
			if seen[key] {
				continue
			}
			seen[key] = true
			snapshot, err := g.observePR(ctx, repository, item.Number, owner, now, previous[key])
			if err != nil {
				return nil, err
			}
			out = append(out, snapshot)
		}
		if len(result.Items) < 100 {
			break
		}
	}
	return out, nil
}

func (g GitHubMonitor) observePR(ctx context.Context, repository string, number int, owner string, now time.Time, previous model.GitHubPR) (ObservedPR, error) {
	path := pullPath(repository, number)
	var details githubPR
	if _, err := g.Client.GetJSON(ctx, path, nil, &details); err != nil {
		return ObservedPR{}, err
	}
	state := model.PRState(details.State)
	if !details.MergedAt.IsZero() {
		state = model.PRStateMerged
	}
	if !state.Valid() {
		return ObservedPR{}, errors.New("GitHub returned an unexpected PR state")
	}
	labels := make([]string, 0, len(details.Labels))
	for _, label := range details.Labels {
		labels = append(labels, label.Name)
	}
	encodedLabels, err := json.Marshal(labels)
	if err != nil {
		return ObservedPR{}, err
	}
	result := ObservedPR{Row: model.GitHubPR{
		RepoFullName: repository, PRNumber: number, Title: details.Title, URL: details.URL, State: state,
		Author: details.User.Login, BaseBranch: details.Base.Ref, HeadBranch: details.Head.Ref,
		CommentCount: details.Comments + details.ReviewComments, Labels: encodedLabels, GitHubUpdatedAt: details.UpdatedAt,
		ReviewState: model.PRReviewStatePending, CIStatus: model.CIStatusUnknown,
	}}
	since := now.AddDate(0, 0, -7)
	if !previous.SyncedAt.IsZero() {
		since = previous.SyncedAt
	}
	if previous.State != "" && state != model.PRStateOpen && !details.UpdatedAt.After(since) {
		result.Row.CIStatus, result.Row.CIPassedCount, result.Row.CITotalCount = previous.CIStatus, previous.CIPassedCount, previous.CITotalCount
		result.Row.ReviewState = previous.ReviewState
		return result, nil
	}
	for _, endpoint := range []string{fmt.Sprintf("/repos/%s/issues/%d/comments", repository, number), path + "/comments"} {
		if err := g.readActivity(ctx, endpoint, since, func(entry githubActivity) {
			if entry.CreatedAt.After(since) {
				result.Activities = append(result.Activities, PRActivity{Kind: PRActivityComment, Author: entry.User.Login,
					OccurredAt: entry.CreatedAt, Summary: entry.Body})
			}
		}); err != nil {
			return ObservedPR{}, err
		}
	}
	var reviewedAt time.Time
	if err := g.readActivity(ctx, path+"/reviews", time.Time{}, func(entry githubActivity) {
		kind, state := PRActivityReview, model.PRReviewState(strings.ToLower(entry.State))
		if state == model.PRReviewStatePending || !state.Valid() || entry.SubmittedAt.IsZero() || strings.EqualFold(owner, entry.User.Login) {
			return
		}
		switch state {
		case model.PRReviewStateChangesRequested:
			kind = PRActivityChangesRequested
		case model.PRReviewStateApproved:
			kind = PRActivityApproval
		}
		if entry.SubmittedAt.After(reviewedAt) && (result.Row.ReviewState == model.PRReviewStatePending || state != model.PRReviewStateCommented || result.Row.ReviewState == model.PRReviewStateCommented) {
			result.Row.ReviewState, reviewedAt = state, entry.SubmittedAt
		}
		if entry.SubmittedAt.After(since) {
			result.Activities = append(result.Activities, PRActivity{Kind: kind, Author: entry.User.Login,
				OccurredAt: entry.SubmittedAt, Summary: entry.Body})
		}
	}); err != nil {
		return ObservedPR{}, err
	}
	if githubCommit.MatchString(details.Head.SHA) {
		if err := g.readChecks(ctx, repository, details.Head.SHA, previous.CIStatus, &result); err != nil {
			return ObservedPR{}, err
		}
	}
	return result, nil
}

func (g GitHubMonitor) readActivity(ctx context.Context, path string, since time.Time, visit func(githubActivity)) error {
	query := url.Values{"per_page": {"100"}}
	if !since.IsZero() {
		query.Set("since", since.UTC().Format(time.RFC3339))
	}
	for page := 1; ; page++ {
		query.Set("page", strconv.Itoa(page))
		var entries []githubActivity
		if _, err := g.Client.GetJSON(ctx, path, query, &entries); err != nil {
			return err
		}
		for _, entry := range entries {
			visit(entry)
		}
		if len(entries) < 100 {
			return nil
		}
	}
}

type ciCheck struct {
	status model.CIStatus
	actor  string
	at     time.Time
	detail string
}

func (g GitHubMonitor) readChecks(ctx context.Context, repository, sha string, previous model.CIStatus, out *ObservedPR) error {
	path := fmt.Sprintf("/repos/%s/commits/%s", repository, sha)
	var checks []ciCheck
	query := url.Values{"per_page": {"100"}}
	for page := 1; ; page++ {
		query.Set("page", strconv.Itoa(page))
		var result struct {
			Runs []struct {
				Name        string
				Status      string
				Conclusion  string
				CompletedAt time.Time `json:"completed_at"`
				App         struct{ Slug string }
			} `json:"check_runs"`
		}
		if _, err := g.Client.GetJSON(ctx, path+"/check-runs", query, &result); err != nil {
			return err
		}
		for _, run := range result.Runs {
			status := model.CIStatusPending
			if run.Status == "completed" {
				switch run.Conclusion {
				case "success", "neutral", "skipped":
					status = model.CIStatusPassed
				case "failure", "timed_out", "action_required", "startup_failure", "stale", "cancelled":
					status = model.CIStatusFailed
				default:
					status = model.CIStatusUnknown
				}
			}
			checks = append(checks, ciCheck{status, run.App.Slug, run.CompletedAt, run.Name})
		}
		if len(result.Runs) < 100 {
			break
		}
	}
	for page := 1; ; page++ {
		query.Set("page", strconv.Itoa(page))
		var result struct {
			Statuses []struct {
				State     string
				Context   string
				UpdatedAt time.Time `json:"updated_at"`
				Creator   struct{ Login string }
			}
		}
		if _, err := g.Client.GetJSON(ctx, path+"/status", query, &result); err != nil {
			return err
		}
		for _, status := range result.Statuses {
			value := model.CIStatusUnknown
			switch status.State {
			case "success":
				value = model.CIStatusPassed
			case "failure", "error":
				value = model.CIStatusFailed
			case "pending":
				value = model.CIStatusPending
			}
			checks = append(checks, ciCheck{value, status.Creator.Login, status.UpdatedAt, status.Context})
		}
		if len(result.Statuses) < 100 {
			break
		}
	}
	out.Row.CITotalCount = len(checks)
	pending := false
	for _, check := range checks {
		switch check.status {
		case model.CIStatusPassed:
			out.Row.CIPassedCount++
		case model.CIStatusPending:
			pending = true
		case model.CIStatusFailed:
			out.Row.CIStatus = model.CIStatusFailed
			out.Activities = append(out.Activities, PRActivity{
				Kind: PRActivityCI, Author: check.actor, OccurredAt: check.at, CIStatus: check.status, PreviousCIStatus: previous, Summary: check.detail,
			})
		}
	}
	if out.Row.CIStatus != model.CIStatusFailed {
		if pending {
			out.Row.CIStatus = model.CIStatusPending
		} else if len(checks) > 0 && out.Row.CIPassedCount == len(checks) {
			out.Row.CIStatus = model.CIStatusPassed
		}
	}
	return nil
}
