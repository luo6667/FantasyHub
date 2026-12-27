package handler_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/luo6667/fantasy-hub/server/internal/handler"
	"github.com/luo6667/fantasy-hub/server/internal/middleware"
)

func TestHealth(t *testing.T) {
	router := handler.NewRouter(nil)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/health", nil))

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.Code)
	}
	if got := response.Header().Get("Content-Type"); got != "application/json; charset=utf-8" {
		t.Errorf("Content-Type = %q, want JSON", got)
	}
	assertJSON(t, response, `{"code":0,"data":{"status":"ok"},"msg":"ok"}`)
}

func TestHealthCORS(t *testing.T) {
	const allowedOrigin = "http://localhost:5173"
	router := handler.NewRouter([]string{allowedOrigin})

	tests := []struct {
		name        string
		method      string
		origin      string
		status      int
		allowOrigin string
	}{
		{"cross-origin GET", http.MethodGet, allowedOrigin, http.StatusOK, allowedOrigin},
		{"preflight", http.MethodOptions, allowedOrigin, http.StatusNoContent, allowedOrigin},
		{"blocked origin", http.MethodGet, "https://unlisted.example", http.StatusForbidden, ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			req := httptest.NewRequest(test.method, "/api/health", nil)
			req.Header.Set("Origin", test.origin)
			if test.method == http.MethodOptions {
				req.Header.Set("Access-Control-Request-Method", http.MethodGet)
			}
			response := httptest.NewRecorder()
			router.ServeHTTP(response, req)

			if response.Code != test.status {
				t.Errorf("status = %d, want %d", response.Code, test.status)
			}
			if got := response.Header().Get("Access-Control-Allow-Origin"); got != test.allowOrigin {
				t.Errorf("Access-Control-Allow-Origin = %q, want %q", got, test.allowOrigin)
			}
			if test.status == http.StatusForbidden {
				assertJSON(t, response, `{"code":40001,"data":null,"msg":"origin not allowed"}`)
			}
		})
	}
}

func TestRoutingErrorsUseResponseEnvelope(t *testing.T) {
	router := handler.NewRouter(nil)
	tests := []struct {
		method string
		path   string
		status int
		body   string
	}{
		{http.MethodGet, "/api/missing", http.StatusNotFound, `{"code":40401,"data":null,"msg":"not found"}`},
		{http.MethodPost, "/api/health", http.StatusMethodNotAllowed, `{"code":40001,"data":null,"msg":"method not allowed"}`},
	}
	for _, test := range tests {
		t.Run(test.method+" "+test.path, func(t *testing.T) {
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(test.method, test.path, nil))
			if response.Code != test.status {
				t.Errorf("status = %d, want %d", response.Code, test.status)
			}
			assertJSON(t, response, test.body)
		})
	}
}

func TestRecoveryUsesResponseEnvelope(t *testing.T) {
	router := gin.New()
	router.Use(middleware.Recovery())
	router.GET("/panic", func(c *gin.Context) { panic("internal detail") })
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/panic", nil))

	if response.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", response.Code)
	}
	assertJSON(t, response, `{"code":50001,"data":null,"msg":"internal server error"}`)
}

func assertJSON(t *testing.T, response *httptest.ResponseRecorder, expected string) {
	t.Helper()
	var got, want any
	if err := json.Unmarshal(response.Body.Bytes(), &got); err != nil {
		t.Fatalf("invalid JSON body %q: %v", response.Body.String(), err)
	}
	if err := json.Unmarshal([]byte(expected), &want); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("body = %s, want %s", response.Body.String(), expected)
	}
}
