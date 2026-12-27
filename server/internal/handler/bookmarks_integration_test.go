package handler_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/luo6667/fantasy-hub/server/internal/ai"
	"github.com/luo6667/fantasy-hub/server/internal/model"
	"github.com/luo6667/fantasy-hub/server/internal/mq"
	"github.com/luo6667/fantasy-hub/server/internal/service"
)

func TestBookmarkCRUDPublishesAndDeduplicatesEnrichment(t *testing.T) {
	f := newWorkspaceFixture(t, nil)
	ctx := context.Background()
	created := parseWorkspaceResponse[service.BookmarkView](t, callWorkspace(f.router, http.MethodPost, "/api/bookmarks",
		`{"url":"https://Example.com:443/guide#intro","title":" RAG 资料 ","purpose":"reference","source":"extension","selected_text":"选中的内容"}`), 200, 0)
	if created.ID == uuid.Nil || created.URL != "https://example.com/guide#intro" || created.Domain != "example.com" ||
		created.Title != "RAG 资料" || created.Purpose != model.PurposeReference || created.Source != model.BookmarkSourceExtension ||
		created.EnrichStatus != model.EnrichStatusPending || created.ScrapeStatus != model.ScrapeStatusPending ||
		created.Tags == nil || created.Badges == nil || created.AISuggestedPurpose != nil {
		t.Fatalf("unexpected saved bookmark: %+v", created)
	}
	tasks := f.broker.tasks()
	if len(tasks) != 1 || tasks[0].EventType != mq.BookmarkEnrich || tasks[0].DedupeKey != "bookmark:"+created.ID.String() {
		t.Fatalf("unexpected task publications: %+v", tasks)
	}
	var input service.BookmarkEnrichTask
	if err := json.Unmarshal(tasks[0].Payload, &input); err != nil || input.BookmarkID != created.ID || input.SelectedText != "选中的内容" {
		t.Fatalf("enrichment payload=%s, err=%v", tasks[0].Payload, err)
	}
	row, err := f.repos.Bookmarks.Get(ctx, created.ID)
	if err != nil || row.ContentSnapshot != "选中的内容" || len(row.URLHash) != 64 {
		t.Fatalf("persisted bookmark=%+v, err=%v", row, err)
	}
	duplicateResponse := callWorkspace(f.router, http.MethodPost, "/api/bookmarks", `{"url":"https://example.com/guide#other"}`)
	duplicate := parseWorkspaceResponse[service.BookmarkView](t, duplicateResponse, 200, 0)
	if duplicate.ID != created.ID || len(f.broker.tasks()) != 1 {
		t.Errorf("duplicate id=%s, publications=%d", duplicate.ID, len(f.broker.tasks()))
	}
	var fields apiResult[map[string]json.RawMessage]
	if err := json.Unmarshal(duplicateResponse.Body.Bytes(), &fields); err != nil || len(fields.Data) != 15 {
		t.Fatalf("bookmark response fields=%v, err=%v", fields.Data, err)
	}
	for _, field := range []string{"id", "url", "title", "domain", "purpose", "ai_suggested_purpose", "summary",
		"scrape_status", "enrich_status", "tags", "badges", "source", "error_msg", "created_at", "updated_at"} {
		if _, ok := fields.Data[field]; !ok {
			t.Errorf("bookmark response missing %s", field)
		}
	}

	path := "/api/bookmarks/" + created.ID.String()
	patched := parseWorkspaceResponse[service.BookmarkView](t, callWorkspace(f.router, http.MethodPatch, path,
		`{"title":"新的标题","purpose":"tool","tags":["Go","RAG"]}`), 200, 0)
	if patched.Title != "新的标题" || patched.Purpose != model.PurposeTool || !slices.Equal(patched.Tags, []string{"Go", "RAG"}) {
		t.Errorf("patch returned %+v", patched)
	}
	assertJSON(t, callWorkspace(f.router, http.MethodPost, path+"/re-enrich", ""),
		`{"code":0,"data":{"status":"queued"},"msg":"ok"}`)
	if len(f.broker.tasks()) != 1 {
		t.Fatal("re-enrich published a duplicate active job")
	}
	run, err := f.repos.JobRuns.Get(ctx, tasks[0].JobID)
	if err != nil {
		t.Fatal(err)
	}
	run.Status = model.JobStatusSucceeded
	if err := f.repos.JobRuns.Update(ctx, run); err != nil {
		t.Fatal(err)
	}
	assertJSON(t, callWorkspace(f.router, http.MethodPost, path+"/re-enrich", ""),
		`{"code":0,"data":{"status":"queued"},"msg":"ok"}`)
	tasks = f.broker.tasks()
	if len(tasks) != 2 {
		t.Fatalf("re-enrich did not publish: %+v", tasks)
	}
	input = service.BookmarkEnrichTask{}
	if err := json.Unmarshal(tasks[1].Payload, &input); err != nil || input.BookmarkID != created.ID || !input.Force || input.SelectedText != "" {
		t.Errorf("re-enrichment task payload=%s, err=%v", tasks[1].Payload, err)
	}
	assertJSON(t, callWorkspace(f.router, http.MethodDelete, path, ""), `{"code":0,"data":null,"msg":"ok"}`)
	parseWorkspaceResponse[any](t, callWorkspace(f.router, http.MethodPatch, path, `{"title":"gone"}`), 404, 40401)
}

func TestBookmarkListsAndGroupsUseContractFiltersAndCounts(t *testing.T) {
	f := newWorkspaceFixture(t, nil)
	for i := range 5 {
		row := seededBookmark(f.now.Add(-time.Duration(i)*time.Hour), model.PurposeReference, "RAG reference")
		if i == 0 {
			row.Tags = []string{"中文"}
			row.Summary = "最新的 AI 摘要"
		}
		if i >= 3 {
			row.EnrichStatus = model.EnrichStatusPending
			row.CreatedAt = f.now.Add(-8 * 24 * time.Hour)
		}
		saveRow(t, f.repos.Bookmarks, row)
	}
	saveRow(t, f.repos.Bookmarks, seededBookmark(f.now, model.PurposeTool, "RAG tool"))
	list := parseWorkspaceResponse[[]service.BookmarkView](t, callWorkspace(f.router, http.MethodGet, "/api/bookmarks?q=rag&sort=updated_at&limit_per_group=1", ""), 200, 0)
	if len(list) != 2 || (list[0].Purpose == list[1].Purpose) {
		t.Errorf("per-group limit returned %+v", list)
	}
	filtered := parseWorkspaceResponse[[]service.BookmarkView](t, callWorkspace(f.router, http.MethodGet, "/api/bookmarks?purpose=reference&q=%E4%B8%AD%E6%96%87", ""), 200, 0)
	if len(filtered) != 1 || filtered[0].Summary != "最新的 AI 摘要" {
		t.Errorf("keyword filtering returned %+v", filtered)
	}
	grouped := parseWorkspaceResponse[service.BookmarkGroups](t, callWorkspace(f.router, http.MethodGet, "/api/bookmarks/groups", ""), 200, 0)
	if grouped.Stats != (service.BookmarkStats{GroupCount: 6, Total: 6, WeekNew: 4, AISummarizedPct: 67}) ||
		len(grouped.Groups) != 6 || grouped.Groups[2].Purpose != model.PurposeReference || grouped.Groups[2].Count != 5 ||
		len(grouped.Groups[2].Items) != 3 || grouped.Groups[2].AISummary != "最新的 AI 摘要" || grouped.Groups[0].Items == nil {
		t.Errorf("bookmark groups returned %+v", grouped)
	}
}

type digestMock func([]ai.BookmarkInput) (ai.DailyDigest, error)

func (m digestMock) DigestBookmarks(_ context.Context, items []ai.BookmarkInput) (ai.DailyDigest, error) {
	return m(items)
}

func TestBookmarkDigestUsesRecentItemsAndCachesTodaysResult(t *testing.T) {
	calls := 0
	f := newWorkspaceFixture(t, digestMock(func(input []ai.BookmarkInput) (ai.DailyDigest, error) {
		calls++
		if len(input) != 1 || input[0].Title != "本周收藏" {
			t.Errorf("digest input=%+v", input)
		}
		return ai.DailyDigest{Content: "先阅读本周资料", Highlights: []string{"回顾 RAG"}}, nil
	}))
	parseWorkspaceResponse[any](t, callWorkspace(f.router, http.MethodGet, "/api/bookmarks/daily-digest", ""), 404, 40401)
	saveRow(t, f.repos.Bookmarks, seededBookmark(f.now, model.PurposeLearn, "本周收藏"))
	saveRow(t, f.repos.Bookmarks, seededBookmark(f.now.Add(-8*24*time.Hour), model.PurposeTool, "旧收藏"))
	for range 2 {
		assertJSON(t, callWorkspace(f.router, http.MethodGet, "/api/bookmarks/daily-digest", ""),
			`{"code":0,"data":{"digest_date":"2026-12-26","content":"先阅读本周资料","highlights":["回顾 RAG"]},"msg":"ok"}`)
	}
	if calls != 1 {
		t.Errorf("digest generated %d times", calls)
	}
}

func TestBookmarkInvalidRequestsAndPublishFailureUseEnvelope(t *testing.T) {
	f := newWorkspaceFixture(t, nil)
	for _, test := range []struct{ method, path, body string }{
		{"GET", "/api/bookmarks?purpose=unknown", ""},
		{"GET", "/api/bookmarks?sort=created_at", ""},
		{"GET", "/api/bookmarks?limit_per_group=0", ""},
		{"POST", "/api/bookmarks", `{"url":"javascript:alert(1)"}`},
		{"POST", "/api/bookmarks", `{"url":"https://example.com:99999"}`},
		{"POST", "/api/bookmarks", `{"url":"https://example.com","source":"unknown"}`},
		{"POST", "/api/bookmarks", `{"url":"https://example.com"} {}`},
		{"PATCH", "/api/bookmarks/not-a-uuid", `{"title":"test"}`},
	} {
		parseWorkspaceResponse[any](t, callWorkspace(f.router, test.method, test.path, test.body), 400, 40001)
	}
	f.broker.err = errors.New("broker offline")
	const input = `{"url":"https://example.com/recover"}`
	parseWorkspaceResponse[any](t, callWorkspace(f.router, http.MethodPost, "/api/bookmarks", input), 503, 50301)
	rows, err := f.repos.Bookmarks.List(context.Background())
	if err != nil || len(rows) != 1 {
		t.Fatalf("persisted bookmarks=%+v, err=%v", rows, err)
	}
	f.broker.err = nil
	recovered := parseWorkspaceResponse[service.BookmarkView](t, callWorkspace(f.router, http.MethodPost, "/api/bookmarks", input), 200, 0)
	if rows[0].EnrichStatus != model.EnrichStatusFailed || recovered.EnrichStatus != model.EnrichStatusPending || recovered.ID != rows[0].ID || len(f.broker.tasks()) != 1 {
		t.Errorf("retried bookmark id=%s, publications=%d", recovered.ID, len(f.broker.tasks()))
	}
}

func seededBookmark(at time.Time, purpose model.Purpose, title string) model.Bookmark {
	id := uuid.New()
	return model.Bookmark{
		ID: id, URL: "https://example.com/" + id.String(), Domain: "example.com", Title: title, Purpose: purpose,
		Source: model.BookmarkSourceWeb, EnrichStatus: model.EnrichStatusReady, ScrapeStatus: model.ScrapeStatusSuccess,
		CreatedAt: at, UpdatedAt: at,
	}
}

func saveRow[T any](t *testing.T, repository interface {
	Create(context.Context, *T) error
}, row T) {
	t.Helper()
	if err := repository.Create(context.Background(), &row); err != nil {
		t.Fatal(err)
	}
}
