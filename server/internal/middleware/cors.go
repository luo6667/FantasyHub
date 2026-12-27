package middleware

import (
	"net/http"
	"slices"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/luo6667/fantasy-hub/server/internal/response"
)

func CORS(allowedOrigins []string) gin.HandlerFunc {
	origins := make(map[string]struct{}, len(allowedOrigins))
	for _, origin := range allowedOrigins {
		origins[origin] = struct{}{}
	}
	methods := []string{http.MethodGet, http.MethodPost, http.MethodPatch, http.MethodDelete, http.MethodOptions}
	allowMethods := strings.Join(methods, ", ")

	return func(c *gin.Context) {
		headers := c.Writer.Header()
		headers.Add("Vary", "Origin")

		origin := c.GetHeader("Origin")
		if origin == "" || origin == requestOrigin(c.Request) {
			return
		}
		if _, allowed := origins[origin]; !allowed {
			response.Error(c, http.StatusForbidden, response.CodeInvalidParameter, "origin not allowed")
			return
		}
		c.Header("Access-Control-Allow-Origin", origin)

		requestedMethod := c.GetHeader("Access-Control-Request-Method")
		if c.Request.Method != http.MethodOptions || requestedMethod == "" {
			return
		}
		headers.Add("Vary", "Access-Control-Request-Method")
		headers.Add("Vary", "Access-Control-Request-Headers")
		if !slices.Contains(methods, requestedMethod) {
			response.Error(c, http.StatusForbidden, response.CodeInvalidParameter, "CORS method not allowed")
			return
		}
		c.Header("Access-Control-Allow-Methods", allowMethods)
		c.Header("Access-Control-Allow-Headers", "Accept, Authorization, Content-Type, Last-Event-ID")
		c.AbortWithStatus(http.StatusNoContent)
	}
}

func requestOrigin(req *http.Request) string {
	if req.TLS != nil {
		return "https://" + req.Host
	}
	return "http://" + req.Host
}
