package handler

import (
	"net/http"
	"slices"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/luo6667/fantasy-hub/server/internal/model"
	"github.com/luo6667/fantasy-hub/server/internal/repo"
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
		if databasePage(c, func(page repo.PageRequest) (repo.Page[service.BookmarkView], bool, error) {
			return bookmarks.BookmarkPage(c.Request.Context(), query, page)
		}) {
			return
		}
		items, err := bookmarks.List(c.Request.Context(), query)
		listResponse(c, items, err, func(item service.BookmarkView) string { return item.ID.String() })
	})
	routes.GET("/groups", func(c *gin.Context) {
		groups, err := bookmarks.Groups(c.Request.Context())
		if err != nil {
			writeServiceError(c, err)
			return
		}
		response.OK(c, groups)
	})
	routes.POST("/groups", func(c *gin.Context) {
		saveBookmarkCategory(c, bookmarks, "")
	})
	routes.PATCH("/groups/order", func(c *gin.Context) {
		input, ok := requestJSON[struct {
			Order []model.Purpose `json:"order"`
		}](c)
		if !ok {
			return
		}
		if err := bookmarks.OrderCategories(c.Request.Context(), input.Order); err != nil {
			writeServiceError(c, err)
			return
		}
		response.OK(c, nil)
	})
	routes.PATCH("/groups/:purpose", func(c *gin.Context) {
		saveBookmarkCategory(c, bookmarks, model.Purpose(c.Param("purpose")))
	})
	routes.DELETE("/groups/:purpose", func(c *gin.Context) {
		err := bookmarks.DeleteCategory(c.Request.Context(), model.Purpose(c.Param("purpose")), model.Purpose(c.Query("target")))
		if err != nil {
			writeServiceError(c, err)
			return
		}
		response.OK(c, nil)
	})
	routes.GET("/tags", func(c *gin.Context) {
		if databasePage(c, func(page repo.PageRequest) (repo.Page[repo.BookmarkTagCount], bool, error) {
			return bookmarks.TagPage(c.Request.Context(), page)
		}) {
			return
		}
		tags, err := bookmarks.Tags(c.Request.Context())
		if err != nil {
			writeServiceError(c, err)
			return
		}
		tags = slices.DeleteFunc(tags, func(tag service.BookmarkTagView) bool { return !containsSearch(c.Query("q"), tag.Name) })
		listResponse(c, tags, nil, nil)
	})
	routes.POST("/tags", func(c *gin.Context) {
		input, ok := requestJSON[struct {
			Name     string `json:"name"`
			Previous string `json:"previous"`
		}](c)
		if !ok {
			return
		}
		if err := bookmarks.SaveTag(c.Request.Context(), input.Previous, input.Name); err != nil {
			writeServiceError(c, err)
			return
		}
		response.OK(c, nil)
	})
	routes.DELETE("/tags", func(c *gin.Context) {
		if err := bookmarks.DeleteTag(c.Request.Context(), c.Query("name")); err != nil {
			writeServiceError(c, err)
			return
		}
		response.OK(c, nil)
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

}

func saveBookmarkCategory(c *gin.Context, bookmarks *service.BookmarkService, purpose model.Purpose) {
	input, ok := requestJSON[service.BookmarkCategoryInput](c)
	if !ok {
		return
	}
	category, err := bookmarks.SaveCategory(c.Request.Context(), purpose, *input)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	response.OK(c, category)
}
