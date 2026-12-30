package response

import (
	"encoding/json"
	"net/http"

	"github.com/gin-gonic/gin"
)

const (
	CodeOK               = 0
	CodeInvalidParameter = 40001
	CodeNotFound         = 40401
	CodeConflict         = 40901
	CodeInternal         = 50001
	CodeUpstream         = 50301
)

type envelope struct {
	Code int    `json:"code"`
	Data any    `json:"data"`
	Msg  string `json:"msg"`
}

func OK(c *gin.Context, data any) {
	c.JSON(http.StatusOK, envelope{Code: CodeOK, Data: data, Msg: "ok"})
}

func Error(c *gin.Context, status, code int, msg string) {
	c.AbortWithStatusJSON(status, envelope{Code: code, Data: nil, Msg: msg})
}

func ErrorHTTP(w http.ResponseWriter, status, code int, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(envelope{Code: code, Msg: msg})
}
