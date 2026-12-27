package handler

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/luo6667/fantasy-hub/server/internal/model"
	"github.com/luo6667/fantasy-hub/server/internal/response"
	"github.com/luo6667/fantasy-hub/server/internal/service"
)

func registerBookmarks(routes *gin.RouterGroup, bookmarks *service.BookmarkService, system *service.SystemService) {
	routes.GET("", func(c *gin.Context) {
		query := service.BookmarkQuery{Purpose: model.Purpose(c.Query("purpose")), Search: c.Query("q")}
		if sort := c.Query("sort"); sort != "" && sort != "updated_at" {
			response.Error(c, http.StatusBadRequest, response.CodeInvalidParameter, "invalid bookmark sort")
			return
		}
		if raw, present := c.GetQuery("limit_per_group"); present {
			limit, err := strconv.Atoi(raw)
			if err != nil || limit < 1 {
				response.Error(c, http.StatusBadRequest, response.CodeInvalidParameter, "limit_per_group must be a positive integer")
				return
			}
			query.LimitPerGroup = limit
		}
		items, err := bookmarks.List(c.Request.Context(), query)
		if err != nil {
			writeServiceError(c, err)
			return
		}
		response.OK(c, items)
	})
	routes.GET("/groups", func(c *gin.Context) {
		groups, err := bookmarks.Groups(c.Request.Context())
		if err != nil {
			writeServiceError(c, err)
			return
		}
		response.OK(c, groups)
	})
	routes.GET("/daily-digest", func(c *gin.Context) {
		digest, err := bookmarks.DailyDigest(c.Request.Context())
		if err != nil {
			writeServiceError(c, err)
			return
		}
		response.OK(c, digest)
	})
	routes.POST("", func(c *gin.Context) {
		input, ok := requestJSON[service.BookmarkCreate](c)
		if !ok {
			return
		}
		bookmark, err := bookmarks.Create(c.Request.Context(), *input)
		if err != nil {
			writeServiceError(c, err)
			return
		}
		response.OK(c, bookmark)
		_ = system.BroadcastSyncStatus(c.Request.Context())
	})
	routes.PATCH("/:id", func(c *gin.Context) {
		id, ok := pathID(c)
		if !ok {
			return
		}
		input, ok := requestJSON[service.BookmarkPatch](c)
		if !ok {
			return
		}
		bookmark, err := bookmarks.Edit(c.Request.Context(), id, *input)
		if err != nil {
			writeServiceError(c, err)
			return
		}
		response.OK(c, bookmark)
	})
	routes.DELETE("/:id", func(c *gin.Context) {
		id, ok := pathID(c)
		if !ok {
			return
		}
		if err := bookmarks.Delete(c.Request.Context(), id); err != nil {
			writeServiceError(c, err)
			return
		}
		response.OK(c, nil)
		_ = system.BroadcastSyncStatus(c.Request.Context())
	})
	routes.POST("/:id/re-enrich", func(c *gin.Context) {
		id, ok := pathID(c)
		if !ok {
			return
		}
		if err := bookmarks.ReEnrich(c.Request.Context(), id); err != nil {
			writeServiceError(c, err)
			return
		}
		response.OK(c, gin.H{"status": "queued"})
		_ = system.BroadcastSyncStatus(c.Request.Context())
	})
}
