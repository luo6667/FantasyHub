package handler

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/luo6667/fantasy-hub/server/internal/ai"
	"github.com/luo6667/fantasy-hub/server/internal/repo"
	"github.com/luo6667/fantasy-hub/server/internal/response"
	"github.com/luo6667/fantasy-hub/server/internal/service"
	"github.com/luo6667/fantasy-hub/server/internal/ws"
)

type WorkspaceOption func(*gin.Engine, *gin.RouterGroup)

func NewWorkspaceRouter(allowedOrigins []string, bookmarks *service.BookmarkService, system *service.SystemService, hub *ws.Hub, options ...WorkspaceOption) http.Handler {
	router := newRouter(allowedOrigins)
	api := router.Group("/api")
	registerSystem(api.Group("/system"), system)
	registerBookmarks(api.Group("/bookmarks"), bookmarks, system)
	api.GET("/ws", gin.WrapH(hub))
	for _, option := range options {
		option(router, api)
	}
	return router
}

func writeServiceError(c *gin.Context, err error) {
	var failure *ai.ModelCallError
	switch {
	case errors.Is(err, service.ErrInvalidInput):
		msg := strings.TrimPrefix(err.Error(), service.ErrInvalidInput.Error()+": ")
		response.Error(c, http.StatusBadRequest, response.CodeInvalidParameter, msg)
	case errors.Is(err, repo.ErrNotFound):
		response.Error(c, http.StatusNotFound, response.CodeNotFound, "not found")
	case errors.As(err, &failure):
		response.Error(c, http.StatusServiceUnavailable, response.CodeUpstream, failure.Message)
	case errors.Is(err, ai.ErrUpstream), errors.Is(err, service.ErrJobPublish):
		response.Error(c, http.StatusServiceUnavailable, response.CodeUpstream, "upstream service unavailable")
	default:
		response.Error(c, http.StatusInternalServerError, response.CodeInternal, "internal server error")
	}
}

func pathID(c *gin.Context) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil || id == uuid.Nil {
		response.Error(c, http.StatusBadRequest, response.CodeInvalidParameter, "invalid id")
		return uuid.Nil, false
	}
	return id, true
}

func requestJSON[T any](c *gin.Context) (*T, bool) {
	const maxBody = 1 << 20
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBody)
	decoder := json.NewDecoder(c.Request.Body)
	decoder.DisallowUnknownFields()
	var value *T
	if err := decoder.Decode(&value); err != nil || value == nil {
		response.Error(c, http.StatusBadRequest, response.CodeInvalidParameter, "invalid JSON body")
		return nil, false
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		response.Error(c, http.StatusBadRequest, response.CodeInvalidParameter, "expected a single JSON object")
		return nil, false
	}
	return value, true
}

func serviceResponse(c *gin.Context, out any, err error) {
	if err != nil {
		writeServiceError(c, err)
		return
	}
	response.OK(c, out)
}
