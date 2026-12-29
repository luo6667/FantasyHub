package handler_test

import (
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/luo6667/fantasy-hub/server/internal/handler"
	"github.com/luo6667/fantasy-hub/server/internal/repo"
	"github.com/luo6667/fantasy-hub/server/internal/service"
	"github.com/luo6667/fantasy-hub/server/internal/ws"
)

func TestWorkspaceRoutesCoverThePublishedContract(t *testing.T) {
	repositories := repo.NewMemory()
	hub := ws.NewHub(nil)
	t.Cleanup(hub.Close)
	jobs := service.NewJobDispatcher(repositories.JobRuns, &brokerMock{}, time.Now)
	bookmarks := service.NewBookmarkService(repositories, jobs, nil, time.Now)
	system := service.NewSystemService(repositories, jobs, repo.NewMemoryReservations(time.Now), hub, service.SystemOptions{Now: time.Now})
	knowledge := service.NewKnowledgeService(repositories, jobs, service.NewDiskDocuments(t.TempDir()), "bge-m3", time.Now)
	reports := service.NewReportService(repositories, jobs, bookmarks, time.Now)
	prs := service.NewPRService(repositories, jobs, time.Now)
	reviews := service.NewReviewService(repositories, time.Now)
	router := handler.NewWorkspaceRouter(nil, bookmarks, system, hub,
		handler.WithKnowledge(knowledge, nil), handler.WithDashboard(reports, prs, reviews))

	routes, ok := router.(interface{ Routes() gin.RoutesInfo })
	if !ok {
		t.Fatal("workspace router cannot list its registered routes")
	}
	registered := map[string]bool{}
	parameter := regexp.MustCompile(`:[a-z_]+`)
	for _, route := range routes.Routes() {
		registered[route.Method+" "+parameter.ReplaceAllString(route.Path, ":param")] = true
	}
	// The routes below follow docs/05-api-contract.md. Parameter names are
	// normalized because both :id and :chunk_id match the same URL.
	contract := map[string]string{
		"system": `
GET /api/system/sync-status
POST /api/system/catch-up
GET /api/system/search`,
		"bookmarks": `
GET /api/bookmarks
GET /api/bookmarks/groups
POST /api/bookmarks
PATCH /api/bookmarks/:id
DELETE /api/bookmarks/:id
POST /api/bookmarks/:id/re-enrich
GET /api/bookmarks/daily-digest`,
		"knowledge": `
GET /api/kb/documents
POST /api/kb/documents/upload
POST /api/kb/web
POST /api/kb/rss
DELETE /api/kb/documents/:id
POST /api/kb/documents/:id/reindex
GET /api/kb/chunks/:chunk_id
GET /api/kb/conversations
POST /api/kb/conversations
GET /api/kb/conversations/:id/messages
POST /api/kb/conversations/:id/share
POST /api/kb/messages/:id/save-note
POST /api/kb/messages/:id/feedback
POST /api/kb/messages/:id/review-action
GET /api/kb/stats`,
		"reports": `
GET /api/reports
GET /api/reports/latest
GET /api/reports/:issue_key
POST /api/reports/generate
POST /api/reports/recommendations/bookmark`,
		"prs": `
GET /api/prs
GET /api/prs/overview
POST /api/prs/sync
POST /api/prs/:id/ack`,
		"reviews": `
GET /api/reviews/sources
GET /api/reviews/queue
POST /api/reviews/:id/rate
PATCH /api/reviews/:id
GET /api/reviews/stats`,
		"streams": `
POST /api/kb/chat/stream
GET /api/ws`,
	}
	for section, entries := range contract {
		t.Run(section, func(t *testing.T) {
			for _, route := range strings.Split(strings.TrimSpace(entries), "\n") {
				if !registered[parameter.ReplaceAllString(route, ":param")] {
					t.Errorf("missing contract route %s", route)
				}
			}
		})
	}
}
