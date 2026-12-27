package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/luo6667/fantasy-hub/server/internal/middleware"
	"github.com/luo6667/fantasy-hub/server/internal/response"
)

func NewRouter(allowedOrigins []string) http.Handler {
	return newRouter(allowedOrigins)
}

func newRouter(allowedOrigins []string) *gin.Engine {
	router := gin.New()
	router.RedirectTrailingSlash = false
	router.HandleMethodNotAllowed = true
	router.ForwardedByClientIP = false
	router.Use(gin.Logger(), middleware.Recovery(), middleware.CORS(allowedOrigins))

	router.NoRoute(func(c *gin.Context) {
		response.Error(c, http.StatusNotFound, response.CodeNotFound, "not found")
	})
	router.NoMethod(func(c *gin.Context) {
		response.Error(c, http.StatusMethodNotAllowed, response.CodeInvalidParameter, "method not allowed")
	})

	router.GET("/api/health", func(c *gin.Context) {
		response.OK(c, gin.H{"status": "ok"})
	})
	return router
}
