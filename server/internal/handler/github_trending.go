package handler

import (
	"net/http"
	"slices"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/luo6667/fantasy-hub/server/internal/repo"
	"github.com/luo6667/fantasy-hub/server/internal/response"
	"github.com/luo6667/fantasy-hub/server/internal/scraper"
	"github.com/luo6667/fantasy-hub/server/internal/service"
)

func WithGitHubTrending(trending *scraper.CachedTrending, reports *service.ReportService) WorkspaceOption {
	return func(_ *gin.Engine, api *gin.RouterGroup) {
		api.GET("/reports/trending", func(c *gin.Context) {
			period := scraper.TrendingPeriod(c.DefaultQuery("period", string(scraper.TrendingWeek)))
			if period != scraper.TrendingWeek && period != scraper.TrendingMonth {
				response.Error(c, http.StatusBadRequest, response.CodeInvalidParameter, "invalid GitHub Trending period")
				return
			}
			page, size, ok := parseListPage(c)
			if !ok {
				return
			}
			ctx := c.Request.Context()
			snapshot, stale, err := trending.Get(ctx, period)
			if err != nil {
				response.Error(c, http.StatusServiceUnavailable, response.CodeUpstream, "暂时无法获取 GitHub 热门项目")
				return
			}
			projects := service.TrendingRepos(snapshot.Projects)
			if period == scraper.TrendingWeek && c.Query("issue") != "" {
				notes, _, _ := reports.TrendPage(ctx, c.Query("issue"), "", repo.PageRequest{Number: 1, Size: 100})
				byURL := make(map[string]service.TrendingRepo, len(notes.Items))
				for _, note := range notes.Items {
					byURL[note.Item.URL] = note.Item
				}
				for i := range projects {
					if note, ok := byURL[projects[i].URL]; ok {
						projects[i].AIComment, projects[i].Sparkline = note.AIComment, note.Sparkline
					}
				}
			}
			slices.SortStableFunc(projects, func(a, b service.TrendingRepo) int { return b.DeltaStars - a.DeltaStars })
			languages, hasAI := []string{}, false
			rows := make([]service.RankedTrend, 0, len(projects))
			language, query := c.Query("language"), c.Query("q")
			for i, project := range projects {
				if project.Lang != "" && !slices.Contains(languages, project.Lang) {
					languages = append(languages, project.Lang)
				}
				isAI := aiProject(project)
				hasAI = hasAI || isAI
				if language != "" && language != "all" && ((language == "ai" && !isAI) || (language != "ai" && language != project.Lang)) {
					continue
				}
				if containsSearch(query, project.Name, project.Desc, project.Lang) {
					rows = append(rows, service.RankedTrend{Item: project, Rank: i + 1})
				}
			}
			total := len(rows)
			page = min(page, max(1, (total+size-1)/size))
			start := (page - 1) * size
			response.OK(c, struct {
				repo.Page[service.RankedTrend]
				Languages []string  `json:"languages"`
				HasAI     bool      `json:"has_ai"`
				FetchedAt time.Time `json:"fetched_at"`
				Stale     bool      `json:"stale"`
			}{repo.Page[service.RankedTrend]{Items: rows[start:min(start+size, total)], Page: page, PageSize: size, Total: total},
				languages, hasAI, snapshot.FetchedAt, stale})
		})
	}
}
