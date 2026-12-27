package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/luo6667/fantasy-hub/server/internal/model"
	"github.com/luo6667/fantasy-hub/server/internal/response"
	"github.com/luo6667/fantasy-hub/server/internal/service"
)

func WithDashboard(reports *service.ReportService, prs *service.PRService, reviews *service.ReviewService) WorkspaceOption {
	return func(_ *gin.Engine, api *gin.RouterGroup) {
		registerReports(api.Group("/reports"), reports)
		registerPRs(api.Group("/prs"), prs)
		registerReviews(api.Group("/reviews"), reviews)
	}
}

func registerReports(routes *gin.RouterGroup, reports *service.ReportService) {
	routes.GET("", func(c *gin.Context) {
		out, err := reports.List(c.Request.Context())
		knowledgeResponse(c, out, err)
	})
	routes.GET("/latest", func(c *gin.Context) {
		out, err := reports.Get(c.Request.Context(), "")
		knowledgeResponse(c, out, err)
	})
	routes.GET("/:issue_key", func(c *gin.Context) {
		out, err := reports.Get(c.Request.Context(), c.Param("issue_key"))
		knowledgeResponse(c, out, err)
	})
	routes.POST("/generate", func(c *gin.Context) {
		knowledgeResponse(c, gin.H{"status": "queued"}, reports.Generate(c.Request.Context()))
	})
	routes.POST("/recommendations/bookmark", func(c *gin.Context) {
		if input, ok := requestJSON[service.SaveRecommendation](c); ok {
			out, err := reports.Bookmark(c.Request.Context(), *input)
			knowledgeResponse(c, out, err)
		}
	})
}

func registerPRs(routes *gin.RouterGroup, prs *service.PRService) {
	routes.GET("", func(c *gin.Context) {
		if sort := c.Query("sort"); sort != "" && sort != "updated_at" {
			response.Error(c, http.StatusBadRequest, response.CodeInvalidParameter, "invalid PR sort")
			return
		}
		out, err := prs.List(c.Request.Context(), model.PRFilter(c.Query("filter")), c.Query("q"))
		knowledgeResponse(c, out, err)
	})
	routes.GET("/overview", func(c *gin.Context) {
		out, err := prs.Overview(c.Request.Context())
		knowledgeResponse(c, out, err)
	})
	routes.POST("/sync", func(c *gin.Context) {
		knowledgeResponse(c, gin.H{"status": "queued"}, prs.Sync(c.Request.Context()))
	})
	routes.POST("/:id/ack", func(c *gin.Context) {
		if id, ok := pathID(c); ok {
			out, err := prs.Acknowledge(c.Request.Context(), id)
			knowledgeResponse(c, out, err)
		}
	})
}

func registerReviews(routes *gin.RouterGroup, reviews *service.ReviewService) {
	routes.GET("/sources", func(c *gin.Context) {
		out, err := reviews.Sources(c.Request.Context())
		knowledgeResponse(c, out, err)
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
		out, err := reviews.Queue(c.Request.Context(), id, c.Query("filter"))
		knowledgeResponse(c, out, err)
	})
	routes.POST("/:id/rate", func(c *gin.Context) {
		id, ok := pathID(c)
		if !ok {
			return
		}
		if input, ok := requestJSON[struct {
			Rating model.ReviewRating `json:"rating"`
		}](c); ok {
			out, err := reviews.Rate(c.Request.Context(), id, input.Rating)
			knowledgeResponse(c, out, err)
		}
	})
	routes.PATCH("/:id", func(c *gin.Context) {
		id, ok := pathID(c)
		if !ok {
			return
		}
		if patch, ok := requestJSON[service.ReviewPatch](c); ok {
			out, err := reviews.Edit(c.Request.Context(), id, *patch)
			knowledgeResponse(c, out, err)
		}
	})
	routes.GET("/stats", func(c *gin.Context) {
		out, err := reviews.Stats(c.Request.Context())
		knowledgeResponse(c, out, err)
	})
}
