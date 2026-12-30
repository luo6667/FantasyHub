package handler

import (
	"errors"
	"mime"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/luo6667/fantasy-hub/server/internal/model"
	"github.com/luo6667/fantasy-hub/server/internal/repo"
	"github.com/luo6667/fantasy-hub/server/internal/response"
	"github.com/luo6667/fantasy-hub/server/internal/service"
)

func WithDashboard(reports *service.ReportService, reviews *service.ReviewService) WorkspaceOption {
	return func(_ *gin.Engine, api *gin.RouterGroup) {
		registerReports(api.Group("/reports"), reports)
		registerReviews(api.Group("/reviews"), reviews)
	}
}

func registerReports(routes *gin.RouterGroup, reports *service.ReportService) {
	routes.GET("", func(c *gin.Context) {
		if databasePage(c, func(page repo.PageRequest) (repo.Page[service.ReportIssue], bool, error) {
			return reports.Page(c.Request.Context(), page)
		}) {
			return
		}
		out, err := reports.List(c.Request.Context())
		out = slices.DeleteFunc(out, func(issue service.ReportIssue) bool {
			return !containsSearch(c.Query("q"), issue.IssueKey, strconv.Itoa(issue.IssueNo))
		})
		listResponse(c, out, err, nil)
	})
	routes.GET("/latest", func(c *gin.Context) {
		reportDetail(c, reports, "")
	})
	routes.GET("/:issue_key", func(c *gin.Context) {
		reportDetail(c, reports, c.Param("issue_key"))
	})
	routes.GET("/:issue_key/trending", func(c *gin.Context) {
		if databasePage(c, func(page repo.PageRequest) (repo.Page[service.RankedTrend], bool, error) {
			return reports.TrendPage(c.Request.Context(), c.Param("issue_key"), c.Query("language"), page)
		}) {
			return
		}
		out, err := reports.Get(c.Request.Context(), c.Param("issue_key"))
		if err != nil {
			writeServiceError(c, err)
			return
		}
		slices.SortStableFunc(out.TrendingRepos, func(a, b service.TrendingRepo) int { return b.DeltaStars - a.DeltaStars })
		type ranked struct {
			Item service.TrendingRepo `json:"item"`
			Rank int                  `json:"rank"`
		}
		rows := []ranked{}
		for i, repo := range out.TrendingRepos {
			language := c.Query("language")
			if language != "" && language != "all" && ((language == "ai" && !aiProject(repo)) || (language != "ai" && language != repo.Lang)) {
				continue
			}
			if containsSearch(c.Query("q"), repo.Name, repo.Desc, repo.Lang) {
				rows = append(rows, ranked{repo, i + 1})
			}
		}
		listResponse(c, rows, nil, nil)
	})
	routes.GET("/:issue_key/recommendations", func(c *gin.Context) {
		if databasePage(c, func(page repo.PageRequest) (repo.Page[service.ReportRecommendation], bool, error) {
			return reports.RecommendationPage(c.Request.Context(), c.Param("issue_key"), page)
		}) {
			return
		}
		out, err := reports.Get(c.Request.Context(), c.Param("issue_key"))
		items := slices.DeleteFunc(out.Recommendations, func(item service.ReportRecommendation) bool {
			return !containsSearch(c.Query("q"), item.Title, item.Desc, item.Lang)
		})
		listResponse(c, items, err, nil)
	})
	routes.POST("/generate", func(c *gin.Context) {
		serviceResponse(c, gin.H{"status": "queued"}, reports.Generate(c.Request.Context()))
	})
	routes.POST("/recommendations/bookmark", func(c *gin.Context) {
		if input, ok := requestJSON[service.SaveRecommendation](c); ok {
			out, err := reports.Bookmark(c.Request.Context(), *input)
			serviceResponse(c, out, err)
		}
	})
}

func registerReviews(routes *gin.RouterGroup, reviews *service.ReviewService) {
	routes.POST("/sources/upload", func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, service.MaxDocumentBytes+(1<<20))
		if err := c.Request.ParseMultipartForm(1 << 20); err != nil {
			response.Error(c, http.StatusBadRequest, response.CodeInvalidParameter, "请选择 32 MiB 以内的 PDF 或 Markdown 文件")
			return
		}
		defer c.Request.MultipartForm.RemoveAll()
		file, header, err := c.Request.FormFile("file")
		if err != nil {
			response.Error(c, http.StatusBadRequest, response.CodeInvalidParameter, "请选择要上传的文件")
			return
		}
		defer file.Close()
		out, err := reviews.Upload(c.Request.Context(), header.Filename, file, c.Request.MultipartForm.Value["categories"])
		serviceResponse(c, out, err)
	})
	routes.PATCH("/sources/:id/categories", func(c *gin.Context) {
		if id, ok := pathID(c); ok {
			if input, ok := requestJSON[struct {
				Categories *[]string `json:"categories"`
			}](c); ok {
				if input.Categories == nil {
					response.Error(c, http.StatusBadRequest, response.CodeInvalidParameter, "请选择要保存的资料标签")
					return
				}
				serviceResponse(c, nil, reviews.SetCategories(c.Request.Context(), id, *input.Categories))
			}
		}
	})
	routes.DELETE("/sources/:id", func(c *gin.Context) {
		if id, ok := pathID(c); ok {
			serviceResponse(c, nil, reviews.DeleteSource(c.Request.Context(), id))
		}
	})
	routes.POST("/sources/:id/retry", func(c *gin.Context) {
		if id, ok := pathID(c); ok {
			serviceResponse(c, gin.H{"status": "queued"}, reviews.RetryImport(c.Request.Context(), id))
		}
	})
	routes.GET("/excerpts/:id", func(c *gin.Context) {
		if id, ok := pathID(c); ok {
			out, err := reviews.Excerpt(c.Request.Context(), id)
			serviceResponse(c, out, err)
		}
	})
	routes.GET("/sources/:id", func(c *gin.Context) {
		if id, ok := pathID(c); ok {
			out, err := reviews.Source(c.Request.Context(), id)
			serviceResponse(c, out, err)
		}
	})
	routes.GET("/sources/:id/points", func(c *gin.Context) {
		if id, ok := pathID(c); ok {
			if databasePage(c, func(page repo.PageRequest) (repo.Page[service.ReviewCardView], bool, error) {
				return reviews.PointPage(c.Request.Context(), id, page)
			}) {
				return
			}
			out, err := reviews.Points(c.Request.Context(), id)
			out = slices.DeleteFunc(out, func(card service.ReviewCardView) bool { return !containsSearch(c.Query("q"), card.Question) })
			listResponse(c, out, err, nil)
		}
	})
	routes.GET("/sources/:id/original", func(c *gin.Context) {
		if id, ok := pathID(c); ok {
			doc, file, err := reviews.OpenOriginal(c.Request.Context(), id)
			if err != nil {
				writeServiceError(c, err)
				return
			}
			defer file.Close()
			mediaType := "text/plain; charset=utf-8"
			if doc.SourceType == model.SourceTypePDF {
				mediaType = "application/pdf"
			}
			c.Header("Content-Type", mediaType)
			c.Header("X-Content-Type-Options", "nosniff")
			c.Header("Content-Disposition", mime.FormatMediaType("inline", map[string]string{"filename": doc.Title}))
			http.ServeContent(c.Writer, c.Request, doc.Title, doc.CreatedAt, file)
		}
	})

	routes.GET("/sources", func(c *gin.Context) {
		if databasePage(c, func(page repo.PageRequest) (repo.Page[service.ReviewSource], bool, error) {
			return reviews.SourcePage(c.Request.Context(), c.Query("filter"), c.QueryArray("categories[]"), page)
		}) {
			return
		}
		out, err := reviews.Sources(c.Request.Context())
		if c.Request.URL.Query().Has("page") {
			out, err = filterReviewSources(c, reviews, out, err)
		}
		listResponse(c, out, err, func(source service.ReviewSource) string { return source.DocID.String() })
	})
	routes.GET("/queue", func(c *gin.Context) {
		var id uuid.UUID
		if raw := c.Query("doc_id"); raw != "" {
			parsed, err := uuid.Parse(raw)
			if err != nil || parsed == uuid.Nil {
				response.Error(c, http.StatusBadRequest, response.CodeInvalidParameter, "invalid doc_id")
				return
			}
			id = parsed
		}
		order, query := c.Query("order"), c.Query("q")
		if order == "count_desc" || order == "count_asc" {
			page, size, ok := parseListPage(c)
			if !ok {
				return
			}
			out, err := reviews.SummaryPage(c.Request.Context(), query, order == "count_desc", page, size)
			serviceResponse(c, out, err)
			return
		}
		if databasePage(c, func(page repo.PageRequest) (repo.Page[service.ReviewCardView], bool, error) {
			return reviews.QueuePage(c.Request.Context(), id, c.Query("filter"), page)
		}) {
			return
		}
		out, err := reviews.Queue(c.Request.Context(), id, c.Query("filter"))
		if err == nil && query != "" {
			docs, docErr := reviews.Sources(c.Request.Context())
			if docErr != nil {
				writeServiceError(c, docErr)
				return
			}
			titles := make(map[uuid.UUID]string, len(docs))
			for _, doc := range docs {
				titles[doc.DocID] = doc.Title
			}
			out = slices.DeleteFunc(out, func(card service.ReviewCardView) bool {
				return !containsSearch(query, append([]string{titles[card.DocID], card.Question, card.Answer}, card.Tags...)...)
			})
		}
		listResponse(c, out, err, nil)
	})
	routes.GET("/round", func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		var selection repo.ReviewSelection
		var cursor repo.ReviewRoundCursor
		for _, field := range []struct {
			key string
			id  *uuid.UUID
		}{{"doc_id", &selection.DocID}, {"round_id", &cursor.RoundID}} {
			if raw := c.Query(field.key); raw != "" {
				parsed, err := uuid.Parse(raw)
				if err != nil || parsed == uuid.Nil {
					response.Error(c, http.StatusBadRequest, response.CodeInvalidParameter, "invalid "+field.key)
					return
				}
				*field.id = parsed
			}
		}
		position, positionErr := strconv.Atoi(c.DefaultQuery("cursor", "0"))
		if positionErr != nil || position < 0 || (cursor.RoundID == uuid.Nil && position != 0) {
			response.Error(c, http.StatusBadRequest, response.CodeInvalidParameter, "invalid queue cursor")
			return
		}
		cursor.Position, cursor.Limit, cursor.Backward = position, 16, c.Query("direction") == "previous"
		selection.Filter, selection.Search, selection.Categories = c.Query("filter"), c.Query("q"), c.QueryArray("categories[]")
		out, err := reviews.Round(c.Request.Context(), selection, cursor, c.Query("order"))
		serviceResponse(c, out, err)
	})
	routes.POST("/:id/rate", func(c *gin.Context) {
		id, ok := pathID(c)
		if !ok {
			return
		}
		if input, ok := requestJSON[struct {
			Rating  model.ReviewRating `json:"rating"`
			RoundID uuid.UUID          `json:"round_id"`
		}](c); ok {
			out, err := reviews.RateInRound(c.Request.Context(), id, input.Rating, input.RoundID)
			reviewMutationResponse(c, out, err)
		}
	})
	routes.DELETE("/:id", func(c *gin.Context) {
		if id, ok := pathID(c); ok {
			serviceResponse(c, nil, reviews.DeleteCard(c.Request.Context(), id))
		}
	})
	routes.PATCH("/:id", func(c *gin.Context) {
		id, ok := pathID(c)
		if !ok {
			return
		}
		if patch, ok := requestJSON[service.ReviewPatch](c); ok {
			out, err := reviews.Edit(c.Request.Context(), id, *patch)
			reviewMutationResponse(c, out, err)
		}
	})
	routes.GET("/stats", func(c *gin.Context) {
		out, err := reviews.Stats(c.Request.Context())
		serviceResponse(c, out, err)
	})
}

func filterReviewSources(c *gin.Context, reviews *service.ReviewService, sources []service.ReviewSource, err error) ([]service.ReviewSource, error) {
	if err != nil {
		return nil, err
	}
	filter, query := c.Query("filter"), strings.TrimSpace(c.Query("q"))
	categories := c.QueryArray("categories[]")
	matches := make(map[uuid.UUID]bool)
	if query != "" {
		cards, err := reviews.Queue(c.Request.Context(), uuid.Nil, filter)
		if err != nil {
			return nil, err
		}
		for _, card := range cards {
			if containsSearch(query, append([]string{card.Question, card.Answer}, card.Tags...)...) {
				matches[card.DocID] = true
			}
		}
	}
	return slices.DeleteFunc(sources, func(source service.ReviewSource) bool {
		if len(categories) > 0 && !slices.ContainsFunc(categories, func(tag string) bool { return slices.Contains(source.Categories, tag) }) {
			return true
		}
		switch filter {
		case "due":
			if source.DueCount == 0 {
				return true
			}
		case "learning":
			if source.LearningCount == 0 {
				return true
			}
		case "mastered":
			if source.MasteredCount == 0 {
				return true
			}
		}
		return !containsSearch(query, source.Title) && !matches[source.DocID]
	}), nil
}

var aiProjectTag = regexp.MustCompile(`(?i)\b(ai|ml|agent|rag)\b|本地模型|多模态|视觉`)

func aiProject(repo service.TrendingRepo) bool {
	return slices.ContainsFunc(repo.Tags, aiProjectTag.MatchString)
}

func reportDetail(c *gin.Context, reports *service.ReportService, issue string) {
	if c.Query("compact") == "true" {
		compact, handled, err := reports.GetCompact(c.Request.Context(), issue)
		if handled {
			serviceResponse(c, compact, err)
			return
		}
	}
	report, err := reports.Get(c.Request.Context(), issue)
	if err != nil || c.Query("compact") != "true" {
		serviceResponse(c, report, err)
		return
	}
	languages := []string{}
	for _, repo := range report.TrendingRepos {
		if repo.Lang != "" && !slices.Contains(languages, repo.Lang) {
			languages = append(languages, repo.Lang)
		}
	}
	hasAI := slices.ContainsFunc(report.TrendingRepos, aiProject)
	report.TrendingRepos = []service.TrendingRepo{}
	report.Recommendations = []service.ReportRecommendation{}
	response.OK(c, service.CompactReport{ReportView: report, ProjectLanguages: languages, HasAIProjects: hasAI})
}

func reviewMutationResponse(c *gin.Context, out any, err error) {
	if errors.Is(err, repo.ErrConflict) {
		response.Error(c, http.StatusConflict, response.CodeConflict, "卡片已处理，或当前复习轮次已过期")
		return
	}
	serviceResponse(c, out, err)
}
