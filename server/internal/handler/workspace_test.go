package handler_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/luo6667/fantasy-hub/server/internal/handler"
	"github.com/luo6667/fantasy-hub/server/internal/mq"
	"github.com/luo6667/fantasy-hub/server/internal/repo"
	"github.com/luo6667/fantasy-hub/server/internal/service"
	"github.com/luo6667/fantasy-hub/server/internal/ws"
	amqp "github.com/rabbitmq/amqp091-go"
)

type brokerMock struct {
	mu            sync.Mutex
	messages      []mq.Envelope
	err           error
	beforePublish func(context.Context, mq.Envelope) error
}

func (b *brokerMock) Publish(ctx context.Context, exchange, key string, message amqp.Publishing) error {
	var task mq.Envelope
	if err := json.Unmarshal(message.Body, &task); err != nil {
		return err
	}
	if exchange != "fh.tasks" || key != string(task.EventType) {
		panic("unexpected task routing")
	}
	if b.beforePublish != nil {
		if err := b.beforePublish(ctx, task); err != nil {
			return err
		}
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.err != nil {
		return b.err
	}
	b.messages = append(b.messages, task)
	return nil
}

func (b *brokerMock) tasks() []mq.Envelope {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]mq.Envelope(nil), b.messages...)
}

type workspaceFixture struct {
	router http.Handler
	repos  *repo.Repositories
	broker *brokerMock
	hub    *ws.Hub
	now    time.Time
}

func newWorkspaceFixture(t *testing.T, digester service.BookmarkDigester) workspaceFixture {
	t.Helper()
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.FixedZone("UTC+8", 8*60*60))
	clock := func() time.Time { return now }
	repositories := repo.NewMemory()
	broker := &brokerMock{}
	hub := ws.NewHub([]string{"http://localhost:5173"})
	t.Cleanup(hub.Close)
	jobs := service.NewJobDispatcher(repositories.JobRuns, broker, clock)
	bookmarks := service.NewBookmarkService(repositories, jobs, digester, clock)
	system := service.NewSystemService(repositories, jobs, repo.NewMemoryReservations(clock), hub, service.SystemOptions{
		Now: clock, PRMonitoringEnabled: true, PRSyncStaleAfter: 15 * time.Minute,
	})
	router := handler.NewWorkspaceRouter([]string{"http://localhost:5173"}, bookmarks, system, hub)
	return workspaceFixture{router: router, repos: repositories, broker: broker, hub: hub, now: now}
}

func callWorkspace(router http.Handler, method, path, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	return recorder
}

type apiResult[T any] struct {
	Code int    `json:"code"`
	Data T      `json:"data"`
	Msg  string `json:"msg"`
}

func parseWorkspaceResponse[T any](t *testing.T, response *httptest.ResponseRecorder, status, code int) T {
	t.Helper()
	if response.Code != status {
		t.Fatalf("HTTP %d, want %d: %s", response.Code, status, response.Body.String())
	}
	var envelope apiResult[T]
	if err := json.Unmarshal(response.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("decode response %q: %v", response.Body.String(), err)
	}
	if envelope.Code != code || envelope.Msg == "" || (code == 0 && envelope.Msg != "ok") {
		t.Fatalf("wrong API envelope: %s", response.Body.String())
	}
	return envelope.Data
}

func TestWorkspaceEmptySearchAndBookmarkListUseArrays(t *testing.T) {
	fixture := newWorkspaceFixture(t, nil)
	rec := callWorkspace(fixture.router, http.MethodGet, "/api/system/search?q=", "")
	assertJSON(t, rec, `{"code":0,"data":{"bookmarks":[],"documents":[],"prs":[]},"msg":"ok"}`)
	rec = callWorkspace(fixture.router, http.MethodGet, "/api/bookmarks", "")
	assertJSON(t, rec, `{"code":0,"data":[],"msg":"ok"}`)
}
