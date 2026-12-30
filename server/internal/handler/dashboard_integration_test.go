package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/luo6667/fantasy-hub/server/internal/handler"
	"github.com/luo6667/fantasy-hub/server/internal/model"
	"github.com/luo6667/fantasy-hub/server/internal/mq"
	"github.com/luo6667/fantasy-hub/server/internal/repo"
	"github.com/luo6667/fantasy-hub/server/internal/response"
	"github.com/luo6667/fantasy-hub/server/internal/service"
	"github.com/luo6667/fantasy-hub/server/internal/ws"
)

type dashboardFixture struct {
	router http.Handler
	repos  *repo.Repositories
	broker *brokerMock
	now    time.Time
}

func newDashboardFixture(t *testing.T) dashboardFixture {
	t.Helper()
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	repositories := repo.NewMemory()
	broker := &brokerMock{}
	jobs := service.NewJobDispatcher(repositories.JobRuns, broker, clock)
	hub := ws.NewHub(nil)
	t.Cleanup(hub.Close)
	bookmarks := service.NewBookmarkService(repositories, jobs, clock)
	system := service.NewSystemService(repositories, jobs, repo.NewMemoryReservations(clock), hub, service.SystemOptions{Now: clock})
	reports := service.NewReportService(repositories, jobs, bookmarks, clock)
	prs := service.NewPRService(repositories, jobs, clock)
	reviews := service.NewReviewService(repositories, clock)
	router := handler.NewWorkspaceRouter(nil, bookmarks, system, hub, handler.WithDashboard(reports, prs, reviews))
	return dashboardFixture{router, repositories, broker, now}
}

func TestDashboardEmptyListsUseContractArrays(t *testing.T) {
	f := newDashboardFixture(t)
	for _, path := range []string{"/api/reports", "/api/prs", "/api/reviews/sources", "/api/reviews/queue"} {
		rec := callWorkspace(f.router, http.MethodGet, path, "")
		if rec.Code != 200 {
			t.Fatalf("%s returned %d: %s", path, rec.Code, rec.Body.String())
		}
		assertJSON(t, rec, `{"code":0,"data":[],"msg":"ok"}`)
	}
}

func TestWeeklyReportRoutesAndLiveRecommendationState(t *testing.T) {
	f := newDashboardFixture(t)
	saveRow(t, f.repos.Reports, model.WeeklyReport{
		IssueKey: "2026-W51", IssueNo: 8, Status: model.ReportStatusReady,
		PeriodStart: f.now.AddDate(0, 0, -12), PeriodEnd: f.now.AddDate(0, 0, -6),
	})
	saveRow(t, f.repos.Reports, model.WeeklyReport{
		IssueKey: "2026-W52", IssueNo: 9, Status: model.ReportStatusReady,
		PeriodStart: f.now.AddDate(0, 0, -5), PeriodEnd: f.now.AddDate(0, 0, 1),
		Metrics: json.RawMessage(`{"new_stars":42,"pr_alerts":2,"week_over_week":{"pr_alerts":20},"sparklines":{"pr_alerts":[1,2]}}`), TrendingRepos: json.RawMessage(`[{"name":"sample/project"}]`),
		Recommendations: json.RawMessage(`[{"title":"RAG","url":"https://example.com/rag","is_bookmarked":true}]`),
	})
	list := callWorkspace(f.router, http.MethodGet, "/api/reports", "")
	issues := parseWorkspaceResponse[[]service.ReportIssue](t, list, 200, 0)
	if len(issues) != 2 || issues[0].IssueKey != "2026-W52" || issues[0].PeriodStart != "2026-12-21" {
		t.Fatalf("report archive = %+v", issues)
	}
	rec := callWorkspace(f.router, http.MethodGet, "/api/reports/latest", "")
	report := parseWorkspaceResponse[service.ReportView](t, rec, 200, 0)
	if report.Metrics.NewStars != 42 || len(report.Recommendations) != 1 || report.Recommendations[0].IsBookmarked ||
		report.AINews == nil || report.TrendingRepos[0].Tags == nil || bytes.Contains(rec.Body.Bytes(), []byte("pr_alerts")) {
		t.Fatalf("latest report = %+v", report)
	}
	rec = callWorkspace(f.router, http.MethodPost, "/api/reports/recommendations/bookmark",
		`{"title":"RAG","url":"https://example.com/rag","purpose":"reference","tags":["RAG"]}`)
	saved := parseWorkspaceResponse[service.BookmarkView](t, rec, 200, 0)
	if saved.Purpose != model.PurposeReference || saved.Source != model.BookmarkSourceReport || len(saved.Tags) != 1 {
		t.Fatalf("saved recommendation = %+v", saved)
	}
	rec = callWorkspace(f.router, http.MethodGet, "/api/reports/2026-W52", "")
	report = parseWorkspaceResponse[service.ReportView](t, rec, 200, 0)
	if !report.Recommendations[0].IsBookmarked {
		t.Fatal("saved recommendation missing from live report")
	}
	rec = callWorkspace(f.router, http.MethodGet, "/api/reports/2026-W54", "")
	parseWorkspaceResponse[any](t, rec, 400, response.CodeInvalidParameter)
	for i := 0; i < 2; i++ {
		rec = callWorkspace(f.router, http.MethodPost, "/api/reports/generate", "")
		assertJSON(t, rec, `{"code":0,"data":{"status":"queued"},"msg":"ok"}`)
	}
	tasks := f.broker.tasks()
	if len(tasks) != 2 || tasks[0].EventType != mq.BookmarkEnrich || tasks[1].EventType != mq.ReportWeekly ||
		string(tasks[1].Payload) != `{"issue_key":"2026-W52"}` {
		t.Fatalf("report tasks = %+v", tasks)
	}
}

func TestPRRoutesFilterOverviewAndAcknowledge(t *testing.T) {
	f := newDashboardFixture(t)
	id := uuid.New()
	saveRow(t, f.repos.PullRequests, model.GitHubPR{
		ID: id, RepoFullName: "example/server", PRNumber: 14, Title: "Improve search", State: model.PRStateOpen,
		ReviewState: model.PRReviewStatePending, CIStatus: model.CIStatusFailed, HasNewFeedback: true, GitHubUpdatedAt: f.now,
	})
	saveRow(t, f.repos.PullRequests, model.GitHubPR{
		RepoFullName: "example/client", PRNumber: 21, Title: "Edit menu", State: model.PRStateMerged,
		CIStatus: model.CIStatusPassed, GitHubUpdatedAt: f.now.Add(-time.Hour),
	})
	rec := callWorkspace(f.router, http.MethodGet, "/api/prs?filter=ci_failed&q=search&sort=updated_at", "")
	prs := parseWorkspaceResponse[[]service.PullRequest](t, rec, 200, 0)
	if len(prs) != 1 || prs[0].ID != id || prs[0].Labels == nil {
		t.Fatalf("filtered prs = %+v", prs)
	}
	rec = callWorkspace(f.router, http.MethodGet, "/api/prs/overview", "")
	overview := parseWorkspaceResponse[service.PROverview](t, rec, 200, 0)
	if overview.Total != 2 || overview.PendingCount != 1 || overview.MergedCount != 1 || overview.CIPassRate != 50 ||
		len(overview.Feedback) != 1 || overview.Counts[model.PRFilterPendingReview] != 1 ||
		len(overview.ActivityTrend) != 7 || overview.ActivityTrend[6].Date != "2026-12-26" {
		t.Fatalf("PR overview = %+v", overview)
	}
	rec = callWorkspace(f.router, http.MethodPost, "/api/prs/"+id.String()+"/ack", "")
	if parseWorkspaceResponse[service.PullRequest](t, rec, 200, 0).HasNewFeedback {
		t.Fatal("acknowledged PR still shows new feedback")
	}
	rec = callWorkspace(f.router, http.MethodGet, "/api/prs?filter=has_feedback", "")
	assertJSON(t, rec, `{"code":0,"data":[],"msg":"ok"}`)
	rec = callWorkspace(f.router, http.MethodGet, "/api/prs?filter=invalid", "")
	parseWorkspaceResponse[any](t, rec, 400, response.CodeInvalidParameter)
	rec = callWorkspace(f.router, http.MethodPost, "/api/prs/sync", "")
	assertJSON(t, rec, `{"code":0,"data":{"status":"queued"},"msg":"ok"}`)
	if tasks := f.broker.tasks(); len(tasks) != 1 || tasks[0].EventType != mq.PRSync {
		t.Fatalf("PR tasks = %+v", tasks)
	}
}

func TestReviewRoutesScheduleAndRecordProgress(t *testing.T) {
	f := newDashboardFixture(t)
	docID, cardID := uuid.New(), uuid.New()
	saveRow(t, f.repos.Documents, model.ReviewDocument{
		ID: docID, Title: "RAG.md", SourceType: model.SourceTypeMarkdown, Status: model.DocStatusReady,
	})
	saveRow(t, f.repos.ReviewCards, model.ReviewCard{
		ID: cardID, DocID: docID, Question: "What is retrieval?", Answer: "Find evidence.", Difficulty: model.DifficultyMedium,
		MasteryState: model.MasteryStateNew, NextReviewAt: f.now,
	})
	rec := callWorkspace(f.router, http.MethodGet, "/api/reviews/sources", "")
	sources := parseWorkspaceResponse[[]service.ReviewSource](t, rec, 200, 0)
	if len(sources) != 1 || sources[0].DocID != docID || sources[0].CardCount != 1 || sources[0].DueCount != 1 {
		t.Fatalf("review sources = %+v", sources)
	}
	queueURL := "/api/reviews/queue?doc_id=" + docID.String() + "&filter=due"
	rec = callWorkspace(f.router, http.MethodGet, queueURL, "")
	cards := parseWorkspaceResponse[[]service.ReviewCardView](t, rec, 200, 0)
	if len(cards) != 1 || cards[0].ID != cardID || !strings.Contains(rec.Body.String(), `"chunk_id":null`) {
		t.Fatalf("review queue = %s", rec.Body.String())
	}
	cardURL := "/api/reviews/" + cardID.String()
	rec = callWorkspace(f.router, http.MethodPost, cardURL+"/rate", `{"rating":"invalid"}`)
	parseWorkspaceResponse[any](t, rec, 400, response.CodeInvalidParameter)
	rec = callWorkspace(f.router, http.MethodPost, cardURL+"/rate", `{"rating":"vague"}`)
	schedule := parseWorkspaceResponse[service.ReviewScheduleView](t, rec, 200, 0)
	if schedule.IntervalDays != 3 || schedule.MasteryState != model.MasteryStateLearning ||
		!schedule.NextReviewAt.Equal(f.now.AddDate(0, 0, 3)) {
		t.Fatalf("schedule = %+v", schedule)
	}
	rec = callWorkspace(f.router, http.MethodGet, "/api/reviews/sources", "")
	sources = parseWorkspaceResponse[[]service.ReviewSource](t, rec, 200, 0)
	if len(sources) != 1 || sources[0].DueCount != 0 || sources[0].LearningCount != 1 || sources[0].MasteredCount != 0 {
		t.Fatalf("learning source counts = %+v", sources)
	}
	rec = callWorkspace(f.router, http.MethodGet, queueURL, "")
	assertJSON(t, rec, `{"code":0,"data":[],"msg":"ok"}`)
	rec = callWorkspace(f.router, http.MethodPatch, cardURL, `{"question":"What does RAG retrieve?","mastery_state":"mastered"}`)
	updated := parseWorkspaceResponse[service.ReviewCardView](t, rec, 200, 0)
	if updated.MasteryState != model.MasteryStateMastered || updated.ReviewCount != 1 || updated.Question != "What does RAG retrieve?" {
		t.Fatalf("updated card = %+v", updated)
	}
	rec = callWorkspace(f.router, http.MethodGet, "/api/reviews/sources", "")
	sources = parseWorkspaceResponse[[]service.ReviewSource](t, rec, 200, 0)
	if len(sources) != 1 || sources[0].DueCount != 0 || sources[0].LearningCount != 0 || sources[0].MasteredCount != 1 {
		t.Fatalf("mastered source counts = %+v", sources)
	}
	rec = callWorkspace(f.router, http.MethodGet, "/api/reviews/stats", "")
	stats := parseWorkspaceResponse[service.ReviewStats](t, rec, 200, 0)
	if stats.MasteryDistribution[model.MasteryStateMastered] != 1 || stats.TodayProgress.ReviewedCount != 1 ||
		stats.TodayProgress.DueCount != 0 || len(stats.RecentReviews) != 1 || stats.RecentReviews[0].Rating != model.ReviewRatingVague ||
		len(stats.ForgettingCurve) != 6 || stats.ForgettingCurve[0].Retention != 100 {
		t.Fatalf("review stats = %+v", stats)
	}
	logs, err := f.repos.ReviewLogs.List(context.Background())
	if err != nil || len(logs) != 1 || logs[0].CardID != cardID || logs[0].IntervalDays != 3 {
		t.Fatalf("review logs = %+v, err %v", logs, err)
	}

	rec = callWorkspace(f.router, http.MethodPatch, cardURL, `{"tags":[" 算法 ","哈希表","算法"," "]}`)
	tagged := parseWorkspaceResponse[service.ReviewCardView](t, rec, 200, 0)
	if !slices.Equal(tagged.Tags, []string{"算法", "哈希表"}) || tagged.MasteryState != updated.MasteryState ||
		!tagged.NextReviewAt.Equal(updated.NextReviewAt) || tagged.ReviewCount != updated.ReviewCount {
		t.Fatalf("tag edit changed card state or did not normalize tags: %+v", tagged)
	}
	rec = callWorkspace(f.router, http.MethodPatch, cardURL, `{"tags":["数据结构"]}`)
	renamed := parseWorkspaceResponse[service.ReviewCardView](t, rec, 200, 0)
	if !slices.Equal(renamed.Tags, []string{"数据结构"}) {
		t.Fatalf("renamed tags: %v", renamed.Tags)
	}
	rec = callWorkspace(f.router, http.MethodPatch, cardURL, `{"tags":[]}`)
	cleared := parseWorkspaceResponse[service.ReviewCardView](t, rec, 200, 0)
	stored, err := f.repos.ReviewCards.Get(context.Background(), cardID)
	if err != nil || cleared.Tags == nil || len(cleared.Tags) != 0 || len(stored.Tags) != 0 {
		t.Fatalf("cleared tags: %v, stored %v, %v", cleared.Tags, stored.Tags, err)
	}
}

func TestDeleteReviewSourceRemovesOnlyItsCardsAndHistory(t *testing.T) {
	f := newDashboardFixture(t)
	ctx := context.Background()
	doc, other := uuid.New(), uuid.New()
	chunk := uuid.New()
	card, otherCard := uuid.New(), uuid.New()
	for _, id := range []uuid.UUID{doc, other} {
		saveRow(t, f.repos.Documents, model.ReviewDocument{ID: id, Status: model.DocStatusReady})
	}
	saveRow(t, f.repos.Chunks, model.ReviewChunk{ID: chunk, DocID: doc, Content: "Sample"})
	saveRow(t, f.repos.ReviewCards, model.ReviewCard{ID: card, DocID: doc, ChunkID: &chunk})
	saveRow(t, f.repos.ReviewCards, model.ReviewCard{ID: otherCard, DocID: other})
	saveRow(t, f.repos.ReviewLogs, model.ReviewLog{CardID: card, ReviewedAt: f.now})
	saveRow(t, f.repos.ReviewLogs, model.ReviewLog{CardID: otherCard, ReviewedAt: f.now})
	path := "/api/reviews/sources/" + doc.String()
	assertJSON(t, callWorkspace(f.router, http.MethodDelete, path, ""), `{"code":0,"data":null,"msg":"ok"}`)
	parseWorkspaceResponse[any](t, callWorkspace(f.router, http.MethodGet,
		"/api/reviews/excerpts/"+chunk.String(), ""), 404, response.CodeNotFound)
	parseWorkspaceResponse[any](t, callWorkspace(f.router, http.MethodDelete, path, ""), 404, response.CodeNotFound)
	sources, err := f.repos.Documents.List(ctx)
	if err != nil || len(sources) != 1 || sources[0].ID != other {
		t.Fatalf("sources after deletion: %+v, %v", sources, err)
	}
	cards, err := f.repos.ReviewCards.List(ctx)
	if err != nil || len(cards) != 1 || cards[0].ID != otherCard {
		t.Fatalf("cards after deletion: %+v, %v", cards, err)
	}
	logs, err := f.repos.ReviewLogs.List(ctx)
	if err != nil || len(logs) != 1 || logs[0].CardID != otherCard {
		t.Fatalf("review records after deletion: %+v, %v", logs, err)
	}
}

func TestReviewSourceCategoriesAndSingleCardDeletion(t *testing.T) {
	f := newDashboardFixture(t)
	doc, chunk, first, second := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	saveRow(t, f.repos.Documents, model.ReviewDocument{ID: doc, Status: model.DocStatusReady})
	saveRow(t, f.repos.Chunks, model.ReviewChunk{ID: chunk, DocID: doc, Content: "Test excerpt"})
	for _, id := range []uuid.UUID{first, second} {
		saveRow(t, f.repos.ReviewCards, model.ReviewCard{ID: id, DocID: doc, ChunkID: &chunk})
	}
	for _, id := range []uuid.UUID{first, first, second} {
		saveRow(t, f.repos.ReviewLogs, model.ReviewLog{CardID: id, ReviewedAt: f.now})
	}
	categoriesURL := "/api/reviews/sources/" + doc.String() + "/categories"
	parseWorkspaceResponse[any](t, callWorkspace(f.router, http.MethodPatch, categoriesURL,
		`{"categories":["unknown"]}`), 400, response.CodeInvalidParameter)
	assertJSON(t, callWorkspace(f.router, http.MethodPatch, categoriesURL, `{"categories":["frontend","engineering","frontend"]}`),
		`{"code":0,"data":null,"msg":"ok"}`)
	sources := parseWorkspaceResponse[[]service.ReviewSource](t,
		callWorkspace(f.router, http.MethodGet, "/api/reviews/sources", ""), 200, 0)
	if len(sources) != 1 || !slices.Equal(sources[0].Categories, []string{"frontend", "engineering"}) {
		t.Fatalf("source categories: %+v", sources)
	}
	stats := parseWorkspaceResponse[service.ReviewStats](t, callWorkspace(f.router, http.MethodGet, "/api/reviews/stats", ""), 200, 0)
	if stats.TodayProgress.ReviewedCount != 2 {
		t.Fatalf("reviewed unique cards: %+v", stats.TodayProgress)
	}
	assertJSON(t, callWorkspace(f.router, http.MethodDelete, "/api/reviews/"+first.String(), ""),
		`{"code":0,"data":null,"msg":"ok"}`)
	stats = parseWorkspaceResponse[service.ReviewStats](t, callWorkspace(f.router, http.MethodGet, "/api/reviews/stats", ""), 200, 0)
	if stats.TodayProgress.ReviewedCount != 1 || len(stats.RecentReviews) != 1 || stats.RecentReviews[0].CardID != second {
		t.Fatalf("history after deletion: %+v", stats)
	}
	cards := parseWorkspaceResponse[[]service.ReviewCardView](t,
		callWorkspace(f.router, http.MethodGet, "/api/reviews/sources/"+doc.String()+"/points", ""), 200, 0)
	if len(cards) != 1 || cards[0].ID != second {
		t.Fatalf("remaining knowledge points: %+v", cards)
	}
	parseWorkspaceResponse[service.ReviewExcerpt](t, callWorkspace(f.router, http.MethodGet, "/api/reviews/excerpts/"+chunk.String(), ""), 200, 0)
}

func TestReviewSummaryPagesGloballyBeforeReturningRows(t *testing.T) {
	f := newDashboardFixture(t)
	for i, title := range []string{"Search only in answer", "Binary needle lower", "Needle upper", "Needle middle"} {
		saveRow(t, f.repos.ReviewCards, model.ReviewCard{Question: title, Answer: "needle", ReviewCount: i})
	}
	base := "/api/reviews/queue?page_size=1&q=NEEDLE&order=count_desc"
	first := parseWorkspaceResponse[struct {
		Items []model.ReviewCard
		Total int
		Page  int
	}](t,
		callWorkspace(f.router, http.MethodGet, base+"&page=1", ""), 200, 0)
	if len(first.Items) != 1 || first.Items[0].Question != "Needle middle" || first.Total != 3 || first.Page != 1 {
		t.Fatalf("first summary page: %+v", first)
	}
	last := parseWorkspaceResponse[struct {
		Items []model.ReviewCard
		Total int
		Page  int
	}](t,
		callWorkspace(f.router, http.MethodGet, base+"&page=3", ""), 200, 0)
	if len(last.Items) != 1 || last.Items[0].Question != "Binary needle lower" || last.Total != 3 || last.Page != 3 {
		t.Fatalf("last summary page: %+v", last)
	}
}
