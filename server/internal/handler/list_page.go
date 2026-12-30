package handler

import (
	"slices"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/luo6667/fantasy-hub/server/internal/response"
)

type listPage[T any] struct {
	Items    []T `json:"items"`
	Total    int `json:"total"`
	Page     int `json:"page"`
	PageSize int `json:"page_size"`
}

func listResponse[T any](c *gin.Context, items []T, err error, id func(T) string) {
	if err != nil {
		writeServiceError(c, err)
		return
	}
	if !c.Request.URL.Query().Has("page") {
		serviceResponse(c, items, nil)
		return
	}
	page, size, ok := parseListPage(c)
	if !ok {
		return
	}
	count := len(items)
	if focus := c.Query("focus"); focus != "" && id != nil {
		if index := slices.IndexFunc(items, func(item T) bool { return id(item) == focus }); index >= 0 {
			page = index/size + 1
		}
	}
	page = min(page, max(1, (count+size-1)/size))
	start := (page - 1) * size
	chunk := items[start:min(start+size, count)]
	if chunk == nil {
		chunk = []T{}
	}
	response.OK(c, listPage[T]{chunk, count, page, size})
}

func containsSearch(query string, fields ...string) bool {
	query = strings.ToLower(strings.TrimSpace(query))
	return query == "" || slices.ContainsFunc(fields, func(field string) bool { return strings.Contains(strings.ToLower(field), query) })
}

func parseListPage(c *gin.Context) (int, int, bool) {
	page, pageErr := strconv.Atoi(c.Query("page"))
	size, sizeErr := strconv.Atoi(c.DefaultQuery("page_size", "30"))
	if pageErr != nil || sizeErr != nil || page < 1 || size < 1 || size > 100 {
		response.Error(c, 400, response.CodeInvalidParameter, "invalid pagination")
		return 0, 0, false
	}
	return page, size, true
}
