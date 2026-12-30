package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/luo6667/fantasy-hub/server/internal/model"
	"github.com/luo6667/fantasy-hub/server/internal/mq"
	"github.com/luo6667/fantasy-hub/server/internal/repo"
	"github.com/luo6667/fantasy-hub/server/internal/scraper"
	"github.com/luo6667/fantasy-hub/server/internal/ws"
)

type ReportInputs struct {
	Trending []TrendingRepo  `json:"trending_repos"`
	News     []ReportArticle `json:"ai_news"`
	Opinions []ReportArticle `json:"ai_opinions"`
}

type ReportSource interface {
	LoadWeek(context.Context, time.Time, time.Time) (ReportInputs, error)
}

type FeedFetcher interface {
	FetchFeed(context.Context, string, string, string) (scraper.Feed, error)
}

type WeeklySources struct {
	Trending interface {
		WeeklyTrending(context.Context) ([]scraper.TrendingProject, error)
	}
	Feeds FeedFetcher
}

func (s WeeklySources) LoadWeek(ctx context.Context, start, end time.Time) (ReportInputs, error) {
	trending, err := s.Trending.WeeklyTrending(ctx)
	if err != nil {
		return ReportInputs{}, err
	}
	news, err := s.Feeds.FetchFeed(ctx, "https://openai.com/news/rss.xml", "", "")
	if err != nil {
		return ReportInputs{}, err
	}
	opinions, err := s.Feeds.FetchFeed(ctx, "https://simonwillison.net/atom/everything/", "", "")
	if err != nil {
		return ReportInputs{}, err
	}
	out := ReportInputs{News: reportArticles(news, "OpenAI", start, end, false), Opinions: reportArticles(opinions, "Simon Willison", start, end, true)}
	out.Trending = make([]TrendingRepo, 0, len(trending))
	for _, project := range trending {
		tags := []string{}
		if project.Language != "" {
			tags = append(tags, project.Language)
		}
		out.Trending = append(out.Trending, TrendingRepo{
			Name: project.Name, URL: project.URL, Lang: project.Language, Desc: project.Description,
			Stars: project.Stars, DeltaStars: project.WeeklyStars, Forks: project.Forks, Tags: tags,
		})
	}
	return out, nil
}

func reportArticles(feed scraper.Feed, source string, start, end time.Time, aiOnly bool) []ReportArticle {
	out := make([]ReportArticle, 0)
	for _, entry := range feed.Entries {
		if entry.URL == "" || !inReportPeriod(entry.PublishedAt, start, end) {
			continue
		}
		if aiOnly && !matchesAIArticle(entry.Title+" "+entry.Text) {
			continue
		}
		out = append(out, ReportArticle{Title: entry.Title, URL: entry.URL, Source: source,
			Summary: limitWorkerText(entry.Text, 600), PublishedAt: entry.PublishedAt})
	}
	slices.SortStableFunc(out, func(a, b ReportArticle) int { return b.PublishedAt.Compare(a.PublishedAt) })
	return out[:min(12, len(out))]
}

func matchesAIArticle(text string) bool {
	words := strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return r < 'a' || r > 'z' })
	for _, term := range []string{"ai", "llm", "llms", "claude", "openai", "gemini", "codex", "chatgpt", "gpt"} {
		if slices.Contains(words, term) {
			return true
		}
	}
	return false
}

func inReportPeriod(at, start, end time.Time) bool {
	return !at.Before(start) && at.Before(end.AddDate(0, 0, 1))
}

func (w Workers) generateReport(ctx context.Context, message mq.Envelope) error {
	task, err := taskPayload[weeklyTask](message)
	if err != nil {
		return err
	}
	start, end, err := issuePeriod(task.IssueKey, w.Now().Location())
	if err != nil {
		return err
	}
	if w.Reports == nil || w.AI == nil {
		return errors.New("weekly report requires report sources and an AI client")
	}
	row, err := w.beginReport(ctx, task.IssueKey, message.CreatedAt)
	if err != nil {
		return mq.Retryable(err)
	}
	if row.Status == model.ReportStatusReady {
		return w.enqueueNotification(ctx, row)
	}
	input, err := w.Reports.LoadWeek(ctx, start, end)
	if err != nil {
		return mq.Retryable(err)
	}
	bookmarks, err := w.Repos.Bookmarks.List(ctx)
	if err != nil {
		return mq.Retryable(err)
	}
	prs, err := w.Repos.PullRequests.List(ctx)
	if err != nil {
		return mq.Retryable(err)
	}
	history, err := w.Repos.Reports.List(ctx)
	if err != nil {
		return mq.Retryable(err)
	}
	metrics, trends := prepareReport(input, prs, history, start, end)
	slices.SortStableFunc(bookmarks, func(a, b model.Bookmark) int { return b.UpdatedAt.Compare(a.UpdatedAt) })
	type interest struct {
		Title   string        `json:"title"`
		Tags    []string      `json:"tags"`
		Purpose model.Purpose `json:"purpose"`
	}
	interests := make([]interest, 0, min(20, len(bookmarks)))
	for _, bookmark := range bookmarks[:min(20, len(bookmarks))] {
		interests = append(interests, interest{bookmarkTitle(bookmark.Title, bookmark.Domain), bookmark.Tags, bookmark.Purpose})
	}
	summary, err := w.AI.SummarizeWeek(ctx, struct {
		ReportInputs
		Metrics   ReportMetrics `json:"metrics"`
		Interests []interest    `json:"bookmark_interests"`
	}{input, metrics, interests})
	if err != nil {
		return mq.Retryable(err)
	}
	row.AISummary = strings.TrimSpace(summary.AISummary + "\n\n" + summary.AIOpinionsSummary)
	for i := range input.Trending {
		for _, comment := range summary.RepoComments {
			if strings.EqualFold(comment.Name, input.Trending[i].Name) {
				input.Trending[i].AIComment = comment.AIComment
				break
			}
		}
	}
	recommendations := make([]ReportRecommendation, 0, len(summary.Recommendations))
	for _, rec := range summary.Recommendations {
		address, _, err := canonicalBookmarkURL(rec.URL)
		if err != nil {
			continue
		}
		item := ReportRecommendation{Title: rec.Title, URL: address.String(), Reason: rec.Reason, Tags: nonNilSlice(rec.Tags)}
		for _, project := range input.Trending {
			if strings.EqualFold(strings.TrimRight(project.URL, "/"), strings.TrimRight(rec.URL, "/")) {
				item.Lang, item.Stars, item.Desc = project.Lang, project.Stars, project.Desc
				break
			}
		}
		recommendations = append(recommendations, item)
	}
	for _, entry := range []struct {
		dest  *json.RawMessage
		value any
	}{
		{&row.Metrics, metrics}, {&row.TrendingRepos, nonNilSlice(input.Trending)},
		{&row.AINews, nonNilSlice(input.News)}, {&row.AIOpinions, nonNilSlice(input.Opinions)},
		{&row.KeywordTrends, trends}, {&row.Recommendations, recommendations},
	} {
		value, err := json.Marshal(entry.value)
		if err != nil {
			return err
		}
		*entry.dest = value
	}
	if err := w.Repos.Transact(ctx, func(tx *repo.Repositories) error {
		current, err := tx.Reports.Get(ctx, row.ID)
		if err != nil {
			return err
		}
		row.NotifiedAt = current.NotifiedAt
		row.Status, row.UpdatedAt, row.ErrorMsg = model.ReportStatusReady, w.Now(), ""
		return tx.Reports.Update(ctx, row)
	}); err != nil {
		return mq.Retryable(err)
	}
	w.broadcast(ws.ReportReady, map[string]string{"issue_key": row.IssueKey, "status": string(row.Status)})
	return w.enqueueNotification(ctx, row)
}

func (w Workers) beginReport(ctx context.Context, issue string, enqueuedAt time.Time) (model.WeeklyReport, error) {
	var row model.WeeklyReport
	err := w.Repos.Transact(ctx, func(tx *repo.Repositories) error {
		rows, err := tx.Reports.List(ctx)
		if err != nil {
			return err
		}
		no := 1
		for _, candidate := range rows {
			if candidate.IssueKey == issue {
				row = candidate
			}
			no = max(no, candidate.IssueNo+1)
		}
		if row.IssueKey != "" && row.Status == model.ReportStatusReady && !row.UpdatedAt.Before(enqueuedAt.Truncate(time.Microsecond)) {
			return nil
		}
		now := w.Now()
		row.Status, row.UpdatedAt, row.ErrorMsg = model.ReportStatusGenerating, now, ""
		if row.IssueKey != "" {
			return tx.Reports.Update(ctx, row)
		}
		row.IssueKey, row.IssueNo, row.CreatedAt = issue, no, now
		row.PeriodStart, row.PeriodEnd, _ = issuePeriod(issue, time.UTC)
		row.Metrics = json.RawMessage("{}")
		row.TrendingRepos, row.AINews, row.AIOpinions = json.RawMessage("[]"), json.RawMessage("[]"), json.RawMessage("[]")
		row.KeywordTrends, row.Recommendations = json.RawMessage("[]"), json.RawMessage("[]")
		return tx.Reports.Create(ctx, &row)
	})
	return row, err
}

func prepareReport(input ReportInputs, prs []model.GitHubPR, history []model.WeeklyReport, start, end time.Time) (ReportMetrics, []KeywordTrend) {
	slices.SortStableFunc(input.Trending, func(a, b TrendingRepo) int { return b.DeltaStars - a.DeltaStars })
	metrics := ReportMetrics{GitHubCount: len(input.Trending), NewsCount: len(input.News)}
	normalizeReportMetrics(&metrics)
	counts := map[string]int{}
	for _, project := range input.Trending {
		metrics.NewStars += project.DeltaStars
		for _, tag := range project.Tags {
			tag = strings.ToLower(strings.TrimSpace(tag))
			if tag != "" {
				counts[tag]++
			}
		}
	}
	for _, article := range append(slices.Clone(input.News), input.Opinions...) {
		title := strings.ToLower(article.Title)
		for _, keyword := range []string{"openai", "claude", "gemini", "codex", "agent", "rag", "embedding", "llm"} {
			if strings.Contains(title, keyword) {
				counts[keyword]++
			}
		}
	}
	for _, pr := range prs {
		if pr.LastFeedbackAt != nil && inReportPeriod(*pr.LastFeedbackAt, start, end) {
			metrics.PRAlerts++
		}
	}
	trends := make([]KeywordTrend, 0, len(counts))
	for keyword, count := range counts {
		trends = append(trends, KeywordTrend{Keyword: keyword, Count: count})
	}
	slices.SortFunc(trends, func(a, b KeywordTrend) int {
		if a.Count != b.Count {
			return b.Count - a.Count
		}
		return strings.Compare(a.Keyword, b.Keyword)
	})
	slices.SortFunc(history, func(a, b model.WeeklyReport) int { return strings.Compare(a.IssueKey, b.IssueKey) })
	from, to := start.Format(time.DateOnly), start.AddDate(0, 0, -42).Format(time.DateOnly)
	priorWeek := start.AddDate(0, 0, -7).Format(time.DateOnly)
	for _, previous := range history {
		date := previous.PeriodStart.Format(time.DateOnly)
		if previous.Status != model.ReportStatusReady || date >= from || date < to {
			continue
		}
		var old ReportMetrics
		if json.Unmarshal(previous.Metrics, &old) != nil {
			continue
		}
		for i, value := range reportMetricValues(old) {
			key := reportMetricKeys[i]
			metrics.Sparklines[key] = append(metrics.Sparklines[key], value)
			if value != 0 && date == priorWeek {
				metrics.WeekOverWeek[key] = 100 * float64(reportMetricValues(metrics)[i]-value) / float64(value)
			}
		}
		var projects []TrendingRepo
		_ = json.Unmarshal(previous.TrendingRepos, &projects)
		for i := range input.Trending {
			for _, project := range projects {
				if input.Trending[i].Name == project.Name {
					input.Trending[i].Sparkline = append(input.Trending[i].Sparkline, project.DeltaStars)
					break
				}
			}
		}
	}
	for i, value := range reportMetricValues(metrics) {
		key := reportMetricKeys[i]
		metrics.Sparklines[key] = append(metrics.Sparklines[key], value)
	}
	for i := range input.Trending {
		input.Trending[i].Sparkline = append(input.Trending[i].Sparkline, input.Trending[i].DeltaStars)
	}
	return metrics, trends[:min(12, len(trends))]
}

func reportMetricValues(m ReportMetrics) [4]int {
	return [4]int{m.GitHubCount, m.NewStars, m.NewsCount, m.PRAlerts}
}

func (w Workers) enqueueNotification(ctx context.Context, row model.WeeklyReport) error {
	if row.NotifiedAt != nil {
		return nil
	}
	return w.enqueueOnce(ctx, mq.ReportNotify, "report_notify:"+row.IssueKey, weeklyTask{IssueKey: row.IssueKey})
}

func (w Workers) notifyReport(ctx context.Context, message mq.Envelope) error {
	task, err := taskPayload[weeklyTask](message)
	if err != nil {
		return err
	}
	if _, _, err := issuePeriod(task.IssueKey, time.UTC); err != nil {
		return err
	}
	if w.Mailer == nil || !w.Mailer.Enabled() {
		return nil
	}
	rows, err := w.Repos.Reports.List(ctx)
	if err != nil {
		return mq.Retryable(err)
	}
	for _, row := range rows {
		if row.IssueKey != task.IssueKey || row.NotifiedAt != nil {
			continue
		}
		if row.Status == model.ReportStatusGenerating {
			return mq.Retryable(errors.New("weekly report is still generating"))
		}
		if row.Status != model.ReportStatusReady {
			return nil
		}
		if err := w.Mailer.Send(ctx, fmt.Sprintf("Fantasy Hub 周报 %s", row.IssueKey), row.AISummary); err != nil {
			return mq.Retryable(err)
		}
		return mq.Retryable(w.Repos.Transact(ctx, func(tx *repo.Repositories) error {
			current, err := tx.Reports.Get(ctx, row.ID)
			if err != nil {
				return err
			}
			at := w.Now()
			current.NotifiedAt = &at
			return tx.Reports.Update(ctx, current)
		}))
	}
	return nil
}

func (w Workers) failReport(ctx context.Context, message mq.Envelope, _ error) error {
	task, err := taskPayload[weeklyTask](message)
	if err != nil {
		return nil
	}
	changed := false
	err = w.Repos.Transact(ctx, func(tx *repo.Repositories) error {
		rows, err := tx.Reports.List(ctx)
		if err != nil {
			return err
		}
		for _, row := range rows {
			if row.IssueKey == task.IssueKey && row.Status == model.ReportStatusGenerating {
				changed = true
				row.Status, row.UpdatedAt, row.ErrorMsg = model.ReportStatusFailed, w.Now(), "weekly report generation failed"
				return tx.Reports.Update(ctx, row)
			}
		}
		return nil
	})
	if err == nil && changed {
		w.broadcast(ws.ReportFailed, map[string]string{"issue_key": task.IssueKey})
	}
	return err
}
