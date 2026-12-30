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
	"github.com/luo6667/fantasy-hub/server/internal/scraper"
)

type ReportService struct {
	repos *repo.Repositories
	jobs  *JobDispatcher
	now   func() time.Time
}

func NewReportService(repos *repo.Repositories, jobs *JobDispatcher, now func() time.Time) *ReportService {
	return &ReportService{repos, jobs, now}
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

func TrendingRepos(projects []scraper.TrendingProject) []TrendingRepo {
	rows := make([]TrendingRepo, 0, len(projects))
	for _, project := range projects {
		tags := []string{}
		if project.Language != "" {
			tags = append(tags, project.Language)
		}
		rows = append(rows, TrendingRepo{
			Name: project.Name, URL: project.URL, Lang: project.Language, Desc: project.Description,
			Stars: project.Stars, DeltaStars: project.PeriodStars, Forks: project.Forks, Tags: tags, Sparkline: []int{},
		})
	}
	return rows
}

type KeywordTrend struct {
	Keyword string `json:"keyword"`
	Count   int    `json:"count"`
}

type ReportView struct {
	ReportIssue
	AISummary     string         `json:"ai_summary"`
	Metrics       ReportMetrics  `json:"metrics"`
	TrendingRepos []TrendingRepo `json:"trending_repos"`
	KeywordTrends []KeywordTrend `json:"keyword_trends"`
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

type TrendingStreak struct {
	Name  string `json:"name"`
	URL   string `json:"url"`
	Weeks int    `json:"weeks"`
}

func (s *ReportService) TrendingStreaks(ctx context.Context, issue string) ([]TrendingStreak, error) {
	start, _, err := issuePeriod(issue, time.UTC)
	if err != nil {
		return nil, err
	}
	var history []model.WeeklyReport
	if s.repos.Pages != nil {
		history, err = s.repos.Pages.ReportTrendingHistory(ctx, issue)
	} else {
		history, err = s.repos.Reports.List(ctx)
	}
	if err != nil {
		return nil, err
	}
	byIssue := make(map[string]model.WeeklyReport, len(history))
	for _, row := range history {
		byIssue[row.IssueKey] = row
	}
	if _, exists := byIssue[issue]; !exists {
		return nil, repo.ErrNotFound
	}
	streaks := []TrendingStreak{}
	seen := map[string]int{}
	for week := 1; ; week++ {
		year, number := start.AddDate(0, 0, -7*(week-1)).ISOWeek()
		row := byIssue[fmt.Sprintf("%04d-W%02d", year, number)]
		if row.Status != model.ReportStatusReady || len(row.TrendingRepos) == 0 {
			break
		}
		var projects []TrendingRepo
		if err := json.Unmarshal(row.TrendingRepos, &projects); err != nil {
			return nil, fmt.Errorf("decode weekly trending history: %w", err)
		}
		continued := false
		for _, project := range projects {
			key := strings.ToLower(strings.TrimRight(strings.TrimSpace(project.URL), "/"))
			if key == "" {
				continue
			}
			index, exists := seen[key]
			if week == 1 && !exists {
				seen[key] = len(streaks)
				streaks = append(streaks, TrendingStreak{project.Name, project.URL, 1})
				continued = true
			} else if exists && streaks[index].Weeks == week-1 {
				streaks[index].Weeks = week
				continued = true
			}
		}
		if !continued {
			break
		}
	}
	streaks = slices.DeleteFunc(streaks, func(streak TrendingStreak) bool { return streak.Weeks < 2 })
	slices.SortStableFunc(streaks, func(a, b TrendingStreak) int { return b.Weeks - a.Weeks })
	return streaks[:min(len(streaks), 5)], nil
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
		return s.view(row)
	}
	rows, err := s.repos.Reports.List(ctx)
	if err != nil {
		return ReportView{}, err
	}
	sortReports(rows)
	for _, row := range rows {
		if issue == "" || row.IssueKey == issue {
			return s.view(row)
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
	report, err := s.view(row)
	if err != nil {
		return CompactReport{}, true, err
	}
	facets, err := s.repos.Pages.ReportFacets(ctx, row.ID)
	return CompactReport{report, facets.Languages, facets.HasAI}, true, err
}

func (s *ReportService) view(row model.WeeklyReport) (ReportView, error) {
	out := ReportView{ReportIssue: reportIssue(row), AISummary: row.AISummary}
	for _, field := range []struct {
		raw json.RawMessage
		out any
	}{
		{row.Metrics, &out.Metrics}, {row.TrendingRepos, &out.TrendingRepos},
		{row.KeywordTrends, &out.KeywordTrends},
	} {
		if len(field.raw) != 0 {
			if err := json.Unmarshal(field.raw, field.out); err != nil {
				return ReportView{}, fmt.Errorf("decode stored weekly report: %w", err)
			}
		}
	}
	out.TrendingRepos = nonNilSlice(out.TrendingRepos)
	out.KeywordTrends = nonNilSlice(out.KeywordTrends)
	normalizeReportMetrics(&out.Metrics)
	for i := range out.TrendingRepos {
		item := &out.TrendingRepos[i]
		item.Sparkline, item.Tags = nonNilSlice(item.Sparkline), nonNilSlice(item.Tags)
	}
	return out, nil
}

func normalizeReportMetrics(metrics *ReportMetrics) {
	if metrics.WeekOverWeek == nil {
		metrics.WeekOverWeek = map[string]float64{}
	}
	if metrics.Sparklines == nil {
		metrics.Sparklines = map[string][]int{}
	}
	delete(metrics.WeekOverWeek, "news_count")
	delete(metrics.Sparklines, "news_count")
	delete(metrics.WeekOverWeek, "pr_alerts")
	delete(metrics.Sparklines, "pr_alerts")
	for _, key := range reportMetricKeys {
		metrics.WeekOverWeek[key] = metrics.WeekOverWeek[key]
		metrics.Sparklines[key] = nonNilSlice(metrics.Sparklines[key])
	}
}

var reportMetricKeys = [...]string{"github_count", "new_stars"}

func (s *ReportService) Generate(ctx context.Context) error {
	year, week := s.now().ISOWeek()
	issue := fmt.Sprintf("%04d-W%02d", year, week)
	_, err := s.jobs.Enqueue(ctx, mq.ReportWeekly, "report:"+issue, weeklyTask{IssueKey: issue})
	return err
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
