package service_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/luo6667/fantasy-hub/server/internal/model"
	"github.com/luo6667/fantasy-hub/server/internal/service"
)

type githubResponses struct {
	t        *testing.T
	bodies   map[string]string
	requests []string
}

func (g *githubResponses) GetJSON(_ context.Context, path string, query url.Values, out any) (bool, error) {
	g.t.Helper()
	g.requests = append(g.requests, path)
	if path == "/search/issues" && query.Get("q") != "is:pr author:owner" {
		g.t.Fatalf("wrong query: %v", query)
	}
	if strings.Contains(path, "comments") && query.Get("since") != "2026-12-25T12:00:00Z" {
		g.t.Fatalf("wrong comments checkpoint: %v", query)
	}
	body, ok := g.bodies[path]
	if !ok {
		return false, fmt.Errorf("unexpected GitHub request %s", path)
	}
	return false, json.Unmarshal([]byte(body), out)
}

func (g *githubResponses) CachedJSON(_ context.Context, path string, out any) bool {
	body, exists := g.bodies[path]
	return exists && json.Unmarshal([]byte(body), out) == nil
}

func TestGitHubMonitorMapsPRFeedbackCIChecksAndActivityDates(t *testing.T) {
	const (
		pull   = "/repos/example/project/pulls/6"
		sha    = "1111111111111111111111111111111111111111"
		commit = "/repos/example/project/commits/" + sha
	)
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	client := &githubResponses{t: t, bodies: map[string]string{
		"/search/issues": `{"items":[{"number":6,"repository_url":"https://api.github.com/repos/example/project"}]}`,
		pull: `{"state":"closed","title":"Improve CI","html_url":"https://github.com/example/project/pull/6",
			"created_at":"2026-12-22T06:00:00Z","updated_at":"2026-12-26T08:00:00Z","merged_at":"2026-12-26T08:00:00Z",
			"user":{"login":"owner"},"base":{"ref":"main"},"head":{"ref":"feature","sha":"` + sha + `"},
			"comments":2,"review_comments":1,"labels":[{"name":"feature"}]}`,
		"/repos/example/project/issues/6/comments": `[{"created_at":"2026-12-26T07:55:00Z","user":{"login":"owner"},"body":"My reply"}]`,
		pull + "/comments":                         `[{"created_at":"2026-12-26T07:15:00Z","user":{"login":"maintainer"},"body":"One question"}]`,
		pull + "/reviews": `[
			{"state":"APPROVED","submitted_at":"2026-12-26T07:45:00Z","user":{"login":"maintainer"},"body":"Looks good"},
			{"state":"COMMENTED","submitted_at":"2026-12-26T07:50:00Z","user":{"login":"owner"}}
		]`,
		commit + "/check-runs": `{"check_runs":[
			{"name":"lint","status":"completed","conclusion":"failure","completed_at":"2026-12-26T07:30:00Z","app":{"slug":"github-actions"}},
			{"name":"unit","status":"completed","conclusion":"success","app":{"slug":"github-actions"}}
		]}`,
		commit + "/status": `{"statuses":[{"context":"build","state":"success","creator":{"login":"ci"}}]}`,
	}}
	monitor := service.GitHubMonitor{Client: client}
	previous := map[string]model.GitHubPR{"example/project#6": {
		State: model.PRStateOpen, CIStatus: model.CIStatusPending, SyncedAt: now.AddDate(0, 0, -1),
	}}
	snapshots, err := monitor.PullRequests(context.Background(), "owner", now, previous)
	if err != nil || len(snapshots) != 1 {
		t.Fatalf("snapshots = %+v, err %v", snapshots, err)
	}
	row := snapshots[0].Row
	if row.State != model.PRStateMerged || row.ReviewState != model.PRReviewStateApproved ||
		row.CommentCount != 3 || row.CIStatus != model.CIStatusFailed || row.CIPassedCount != 2 || row.CITotalCount != 3 ||
		row.HeadBranch != "feature" || row.BaseBranch != "main" || string(row.Labels) != `["feature"]` {
		t.Fatalf("GitHub PR = %+v", row)
	}
	feedback, ok := service.LatestPRFeedback("owner", now.AddDate(0, 0, -1), snapshots[0].Activities)
	if !ok || feedback.Reason != "approved" || feedback.Summary != "Looks good" {
		t.Fatalf("latest feedback = %+v", feedback)
	}
	dates := monitor.DatesForPR(context.Background(), row)
	if dates.OpenedAt.Format(time.DateOnly) != "2026-12-22" || dates.MergedAt.Format(time.DateOnly) != "2026-12-26" ||
		len(client.requests) != 7 {
		t.Fatalf("dates = %+v, API requests = %v", dates, client.requests)
	}
}
