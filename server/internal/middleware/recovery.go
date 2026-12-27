package middleware

import (
	"log"
	"net/http"
	"runtime/debug"

	"github.com/gin-gonic/gin"
	"github.com/luo6667/fantasy-hub/server/internal/response"
)

func Recovery() gin.HandlerFunc {
	return gin.CustomRecoveryWithWriter(nil, func(c *gin.Context, recovered any) {
		log.Printf("recovered HTTP panic (%T) on %s %s\n%s",
			recovered, c.Request.Method, c.Request.URL.Path, debug.Stack())
		if c.Writer.Written() {
			c.Abort()
			return
		}
		response.Error(c, http.StatusInternalServerError, response.CodeInternal, "internal server error")
	})
}
