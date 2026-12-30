package service

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/luo6667/fantasy-hub/server/internal/model"
	"github.com/luo6667/fantasy-hub/server/internal/mq"
	"github.com/luo6667/fantasy-hub/server/internal/repo"
)

type ReportService struct {
	repos     *repo.Repositories
	jobs      *JobDispatcher
	bookmarks *BookmarkService
	now       func() time.Time
}

func NewReportService(repos *repo.Repositories, jobs *JobDispatcher, bookmarks *BookmarkService, now func() time.Time) *ReportService {
	return &ReportService{repos, jobs, bookmarks, now}
}

type ReportIssue struct {
	IssueKey    string             `json:"issue_key"`
	IssueNo     int                `json:"issue_no"`
	PeriodStart string             `json:"period_start"`
	PeriodEnd   string             `json:"period_end"`
	Status      model.ReportStatus `json:"status"`
}

type ReportMetrics struct {
	GitHubCount  int                `json:"github_count"`
	NewStars     int                `json:"new_stars"`
	NewsCount    int                `json:"news_count"`
	WeekOverWeek map[string]float64 `json:"week_over_week"`
	Sparklines   map[string][]int   `json:"sparklines"`
}

type TrendingRepo struct {
	Name       string   `json:"name"`
	URL        string   `json:"url"`
	Lang       string   `json:"lang"`
	Stars      int      `json:"stars"`
	DeltaStars int      `json:"delta_stars"`
	Forks      int      `json:"forks"`
	Desc       string   `json:"desc"`
	AIComment  string   `json:"ai_comment"`
	Tags       []string `json:"tags"`
	Sparkline  []int    `json:"sparkline"`
}

type ReportArticle struct {
	Title       string    `json:"title"`
	URL         string    `json:"url"`
	Source      string    `json:"source"`
	Summary     string    `json:"summary"`
	PublishedAt time.Time `json:"published_at"`
}

type ReportRecommendation struct {
	Title        string   `json:"title"`
	URL          string   `json:"url"`
	Reason       string   `json:"reason"`
	Tags         []string `json:"tags"`
	IsBookmarked bool     `json:"is_bookmarked"`
	Lang         string   `json:"lang"`
	Stars        int      `json:"stars"`
	Desc         string   `json:"desc"`
}

type KeywordTrend struct {
	Keyword string `json:"keyword"`
	Count   int    `json:"count"`
}

type ReportView struct {
	ReportIssue
	AISummary       string                 `json:"ai_summary"`
	Metrics         ReportMetrics          `json:"metrics"`
	TrendingRepos   []TrendingRepo         `json:"trending_repos"`
	AINews          []ReportArticle        `json:"ai_news"`
	AIOpinions      []ReportArticle        `json:"ai_opinions"`
	KeywordTrends   []KeywordTrend         `json:"keyword_trends"`
	Recommendations []ReportRecommendation `json:"recommendations"`
}

type SaveRecommendation struct {
	Title   string         `json:"title"`
	URL     string         `json:"url"`
	Purpose *model.Purpose `json:"purpose"`
	Tags    []string       `json:"tags"`
}

func (s *ReportService) List(ctx context.Context) ([]ReportIssue, error) {
	rows, err := s.repos.Reports.List(ctx)
	if err != nil {
		return nil, err
	}
	sortReports(rows)
	out := make([]ReportIssue, 0, len(rows))
	for _, row := range rows {
		out = append(out, reportIssue(row))
	}
	return out, nil
}

func sortReports(rows []model.WeeklyReport) {
	slices.SortStableFunc(rows, func(a, b model.WeeklyReport) int { return strings.Compare(b.IssueKey, a.IssueKey) })
}

func reportIssue(row model.WeeklyReport) ReportIssue {
	return ReportIssue{row.IssueKey, row.IssueNo, row.PeriodStart.Format(time.DateOnly), row.PeriodEnd.Format(time.DateOnly), row.Status}
}

func (s *ReportService) Get(ctx context.Context, issue string) (ReportView, error) {
	if issue != "" {
		if _, _, err := issuePeriod(issue, s.now().Location()); err != nil {
			return ReportView{}, err
		}
	}
	if s.repos.Pages != nil {
		row, err := s.repos.Pages.Report(ctx, issue, false)
		if err != nil {
			return ReportView{}, err
		}
		return s.view(ctx, row)
	}
	rows, err := s.repos.Reports.List(ctx)
	if err != nil {
		return ReportView{}, err
	}
	sortReports(rows)
	for _, row := range rows {
		if issue == "" || row.IssueKey == issue {
			return s.view(ctx, row)
		}
	}
	return ReportView{}, repo.ErrNotFound
}

type CompactReport struct {
	ReportView
	ProjectLanguages []string `json:"project_languages"`
	HasAIProjects    bool     `json:"has_ai_projects"`
}

func (s *ReportService) GetCompact(ctx context.Context, issue string) (CompactReport, bool, error) {
	if s.repos.Pages == nil {
		return CompactReport{}, false, nil
	}
	if issue != "" {
		if _, _, err := issuePeriod(issue, s.now().Location()); err != nil {
			return CompactReport{}, true, err
		}
	}
	row, err := s.repos.Pages.Report(ctx, issue, true)
	if err != nil {
		return CompactReport{}, true, err
	}
	report, err := s.view(ctx, row)
	if err != nil {
		return CompactReport{}, true, err
	}
	facets, err := s.repos.Pages.ReportFacets(ctx, row.ID)
	return CompactReport{report, facets.Languages, facets.HasAI}, true, err
}

func (s *ReportService) view(ctx context.Context, row model.WeeklyReport) (ReportView, error) {
	out := ReportView{ReportIssue: reportIssue(row), AISummary: row.AISummary}
	for _, field := range []struct {
		raw json.RawMessage
		out any
	}{
		{row.Metrics, &out.Metrics}, {row.TrendingRepos, &out.TrendingRepos}, {row.AINews, &out.AINews},
		{row.AIOpinions, &out.AIOpinions}, {row.KeywordTrends, &out.KeywordTrends}, {row.Recommendations, &out.Recommendations},
	} {
		if len(field.raw) != 0 {
			if err := json.Unmarshal(field.raw, field.out); err != nil {
				return ReportView{}, fmt.Errorf("decode stored weekly report: %w", err)
			}
		}
	}
	out.TrendingRepos = nonNilSlice(out.TrendingRepos)
	out.AINews, out.AIOpinions = nonNilSlice(out.AINews), nonNilSlice(out.AIOpinions)
	out.KeywordTrends, out.Recommendations = nonNilSlice(out.KeywordTrends), nonNilSlice(out.Recommendations)
	normalizeReportMetrics(&out.Metrics)
	for i := range out.TrendingRepos {
		item := &out.TrendingRepos[i]
		item.Sparkline, item.Tags = nonNilSlice(item.Sparkline), nonNilSlice(item.Tags)
	}
	return out, s.setRecommendationBookmarks(ctx, out.Recommendations)
}

func (s *ReportService) setRecommendationBookmarks(ctx context.Context, recommendations []ReportRecommendation) error {
	if len(recommendations) == 0 {
		return nil
	}
	hashes := make([]string, len(recommendations))
	var valid []string
	for i, item := range recommendations {
		if address, _, err := canonicalBookmarkURL(item.URL); err == nil {
			hashes[i] = bookmarkURLHash(*address)
			valid = append(valid, hashes[i])
		}
	}
	saved := make(map[string]bool)
	if s.repos.Pages != nil {
		rows, err := s.repos.Pages.SavedURLHashes(ctx, valid)
		if err != nil {
			return err
		}
		for _, hash := range rows {
			saved[hash] = true
		}
	} else {
		rows, err := s.repos.Bookmarks.List(ctx)
		if err != nil {
			return err
		}
		for _, bookmark := range rows {
			if address, _, err := canonicalBookmarkURL(bookmark.URL); err == nil {
				saved[bookmarkURLHash(*address)] = true
			}
		}
	}
	for i := range recommendations {
		recommendations[i].Tags = nonNilSlice(recommendations[i].Tags)
		recommendations[i].IsBookmarked = saved[hashes[i]]
	}
	return nil
}

func normalizeReportMetrics(metrics *ReportMetrics) {
	if metrics.WeekOverWeek == nil {
		metrics.WeekOverWeek = map[string]float64{}
	}
	if metrics.Sparklines == nil {
		metrics.Sparklines = map[string][]int{}
	}
	delete(metrics.WeekOverWeek, "pr_alerts")
	delete(metrics.Sparklines, "pr_alerts")
	for _, key := range reportMetricKeys {
		metrics.WeekOverWeek[key] = metrics.WeekOverWeek[key]
		metrics.Sparklines[key] = nonNilSlice(metrics.Sparklines[key])
	}
}

var reportMetricKeys = [...]string{"github_count", "new_stars", "news_count"}

func (s *ReportService) Generate(ctx context.Context) error {
	year, week := s.now().ISOWeek()
	issue := fmt.Sprintf("%04d-W%02d", year, week)
	_, err := s.jobs.Enqueue(ctx, mq.ReportWeekly, "report:"+issue, weeklyTask{IssueKey: issue})
	return err
}

func (s *ReportService) Bookmark(ctx context.Context, input SaveRecommendation) (BookmarkView, error) {
	return s.bookmarks.CreateRecommendation(ctx, input.Title, input.URL, input.Purpose, input.Tags)
}

var issuePattern = regexp.MustCompile(`^(\d{4})-W(\d{2})$`)

func issuePeriod(issue string, location *time.Location) (time.Time, time.Time, error) {
	match := issuePattern.FindStringSubmatch(issue)
	if match == nil {
		return time.Time{}, time.Time{}, fmt.Errorf("%w: invalid ISO week issue key", ErrInvalidInput)
	}
	year, _ := strconv.Atoi(match[1])
	week, _ := strconv.Atoi(match[2])
	jan4 := time.Date(year, time.January, 4, 0, 0, 0, 0, location)
	offset := (int(jan4.Weekday()) + 6) % 7
	start := jan4.AddDate(0, 0, (week-1)*7-offset)
	if gotYear, gotWeek := start.ISOWeek(); year < 1 || gotYear != year || gotWeek != week {
		return time.Time{}, time.Time{}, fmt.Errorf("%w: invalid ISO week issue key", ErrInvalidInput)
	}
	return start, start.AddDate(0, 0, 6), nil
}
