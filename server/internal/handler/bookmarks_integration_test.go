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
	"github.com/luo6667/fantasy-hub/server/internal/model"
	"github.com/luo6667/fantasy-hub/server/internal/mq"
	"github.com/luo6667/fantasy-hub/server/internal/service"
)

func TestBookmarkCRUDPublishesAndDeduplicatesEnrichment(t *testing.T) {
	f := newWorkspaceFixture(t)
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
	duplicateResponse := callWorkspace(f.router, http.MethodPost, "/api/bookmarks", `{"url":"https://example.com/guide#other","purpose":"reference"}`)
	duplicate := parseWorkspaceResponse[service.BookmarkView](t, duplicateResponse, 200, 0)
	if duplicate.ID != created.ID || len(f.broker.tasks()) != 1 {
		t.Errorf("duplicate id=%s, publications=%d", duplicate.ID, len(f.broker.tasks()))
	}
	var fields apiResult[map[string]json.RawMessage]
	if err := json.Unmarshal(duplicateResponse.Body.Bytes(), &fields); err != nil || len(fields.Data) != 14 {
		t.Fatalf("bookmark response fields=%v, err=%v", fields.Data, err)
	}
	for _, field := range []string{"id", "url", "title", "domain", "purpose", "ai_suggested_purpose",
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
	const tagsPath = "/api/bookmarks/tags"
	tags := parseWorkspaceResponse[[]service.BookmarkTagView](t, callWorkspace(f.router, http.MethodGet, tagsPath, ""), 200, 0)
	if !slices.Equal(tags, []service.BookmarkTagView{{Name: "Go", Count: 1}, {Name: "RAG", Count: 1}}) {
		t.Fatalf("tags = %+v", tags)
	}
	parseWorkspaceResponse[any](t, callWorkspace(f.router, http.MethodPost, tagsPath, `{"name":"编排"}`), 200, 0)
	parseWorkspaceResponse[any](t, callWorkspace(f.router, http.MethodPost, tagsPath, `{"previous":"Go","name":"Golang"}`), 200, 0)
	parseWorkspaceResponse[any](t, callWorkspace(f.router, http.MethodDelete, tagsPath+"?name=RAG", ""), 200, 0)
	updated, err := f.repos.Bookmarks.Get(ctx, created.ID)
	if err != nil || !slices.Equal(updated.Tags, []string{"Golang"}) {
		t.Fatalf("updated tags = %+v, error: %v", updated.Tags, err)
	}
	parseWorkspaceResponse[any](t, callWorkspace(f.router, http.MethodPost, path+"/re-enrich", ""), 404, 40401)
	assertJSON(t, callWorkspace(f.router, http.MethodDelete, path, ""), `{"code":0,"data":null,"msg":"ok"}`)
	parseWorkspaceResponse[any](t, callWorkspace(f.router, http.MethodPatch, path, `{"title":"gone"}`), 404, 40401)
}

func TestBookmarkListsAndGroupsUseContractFiltersAndCounts(t *testing.T) {
	f := newWorkspaceFixture(t)
	for i := range 5 {
		row := seededBookmark(f.now.Add(-time.Duration(i)*time.Hour), model.PurposeReference, "RAG reference")
		if i == 0 {
			row.Tags = []string{"中文"}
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
	if len(filtered) != 1 || !slices.Contains(filtered[0].Tags, "中文") {
		t.Errorf("keyword filtering returned %+v", filtered)
	}
	grouped := parseWorkspaceResponse[service.BookmarkGroups](t, callWorkspace(f.router, http.MethodGet, "/api/bookmarks/groups", ""), 200, 0)
	if grouped.Stats != (service.BookmarkStats{GroupCount: 6, Total: 6, WeekNew: 4}) ||
		len(grouped.Groups) != 6 || grouped.Groups[2].Purpose != model.PurposeReference || grouped.Groups[2].Count != 5 ||
		len(grouped.Groups[2].Items) != 3 || grouped.Groups[0].Items == nil {
		t.Errorf("bookmark groups returned %+v", grouped)
	}
}

func TestBookmarkCategoryLifecycle(t *testing.T) {
	f := newWorkspaceFixture(t)
	const groupsPath = "/api/bookmarks/groups"
	parseWorkspaceResponse[any](t, callWorkspace(f.router, http.MethodPost, "/api/bookmarks", `{"url":"https://example.com/no-category"}`), 400, 40001)
	category := parseWorkspaceResponse[model.BookmarkCategory](t, callWorkspace(f.router, http.MethodPost, groupsPath,
		`{"name":"数据库","icon":"database"}`), 200, 0)
	categoryPath := groupsPath + "/" + string(category.Purpose)
	parseWorkspaceResponse[model.BookmarkCategory](t, callWorkspace(f.router, http.MethodPatch, categoryPath,
		`{"name":"后端","icon":"backend"}`), 200, 0)
	groups := parseWorkspaceResponse[service.BookmarkGroups](t, callWorkspace(f.router, http.MethodGet, groupsPath, ""), 200, 0)
	if len(groups.Groups) != 7 || groups.Groups[6].Purpose != category.Purpose || groups.Groups[6].Name != "后端" || groups.Groups[6].Icon != "backend" {
		t.Fatalf("updated groups = %+v", groups.Groups)
	}
	order := []model.Purpose{category.Purpose, "learn", "use", "reference", "interview", "inspire", "tool"}
	orderBody, err := json.Marshal(map[string][]model.Purpose{"order": order})
	if err != nil {
		t.Fatal(err)
	}
	parseWorkspaceResponse[any](t, callWorkspace(f.router, http.MethodPatch, groupsPath+"/order", string(orderBody)), 200, 0)
	ordered := parseWorkspaceResponse[service.BookmarkGroups](t, callWorkspace(f.router, http.MethodGet, groupsPath, ""), 200, 0)
	for i, group := range ordered.Groups {
		if group.Purpose != order[i] {
			t.Fatalf("order at %d: %s", i, group.Purpose)
		}
	}
	saved := parseWorkspaceResponse[service.BookmarkView](t, callWorkspace(f.router, http.MethodPost, "/api/bookmarks",
		`{"url":"https://example.com/backend","purpose":"`+string(category.Purpose)+`"}`), 200, 0)
	parseWorkspaceResponse[any](t, callWorkspace(f.router, http.MethodDelete, categoryPath, ""), 400, 40001)
	parseWorkspaceResponse[any](t, callWorkspace(f.router, http.MethodDelete, categoryPath+"?target=unknown", ""), 400, 40001)
	parseWorkspaceResponse[any](t, callWorkspace(f.router, http.MethodDelete, categoryPath+"?target=learn", ""), 200, 0)
	items := parseWorkspaceResponse[[]service.BookmarkView](t, callWorkspace(f.router, http.MethodGet, "/api/bookmarks?purpose=learn", ""), 200, 0)
	if len(items) != 1 || items[0].ID != saved.ID || items[0].Purpose != model.PurposeLearn {
		t.Fatalf("migrated bookmarks = %+v", items)
	}
	after := parseWorkspaceResponse[service.BookmarkGroups](t, callWorkspace(f.router, http.MethodGet, groupsPath, ""), 200, 0)
	if len(after.Groups) != 6 || after.Stats.Total != 1 {
		t.Fatalf("groups after migration = %+v", after)
	}
}

func TestBookmarkInvalidRequestsAndPublishFailureUseEnvelope(t *testing.T) {
	f := newWorkspaceFixture(t)
	for _, test := range []struct{ method, path, body string }{
		{"GET", "/api/bookmarks?purpose=unknown", ""},
		{"GET", "/api/bookmarks?sort=created_at", ""},
		{"GET", "/api/bookmarks?limit_per_group=0", ""},
		{"POST", "/api/bookmarks", `{"url":"javascript:alert(1)"}`},
		{"POST", "/api/bookmarks", `{"url":"https://example.com:99999"}`},
		{"POST", "/api/bookmarks", `{"url":"https://example.com","purpose":"learn","source":"unknown"}`},
		{"POST", "/api/bookmarks", `{"url":"https://example.com"} {}`},
		{"PATCH", "/api/bookmarks/not-a-uuid", `{"title":"test"}`},
	} {
		parseWorkspaceResponse[any](t, callWorkspace(f.router, test.method, test.path, test.body), 400, 40001)
	}
	f.broker.err = errors.New("broker offline")
	const input = `{"url":"https://example.com/recover","purpose":"learn"}`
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
