package handler

import (
	"github.com/gin-gonic/gin"
	"github.com/luo6667/fantasy-hub/server/internal/response"
	"github.com/luo6667/fantasy-hub/server/internal/service"
)

func registerSystem(routes *gin.RouterGroup, system *service.SystemService) {
	routes.GET("/sync-status", func(c *gin.Context) {
		status, err := system.SyncStatus(c.Request.Context())
		if err != nil {
			writeServiceError(c, err)
			return
		}
		response.OK(c, status)
	})
	routes.POST("/catch-up", func(c *gin.Context) {
		result, err := system.CatchUp(c.Request.Context())
		if err != nil {
			writeServiceError(c, err)
			return
		}
		response.OK(c, result)
	})
	routes.GET("/search", func(c *gin.Context) {
		found, err := system.Search(c.Request.Context(), c.Query("q"))
		if err != nil {
			writeServiceError(c, err)
			return
		}
		response.OK(c, found)
	})
}
