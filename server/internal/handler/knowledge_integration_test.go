package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/luo6667/fantasy-hub/server/internal/model"
	"github.com/luo6667/fantasy-hub/server/internal/mq"
	"github.com/luo6667/fantasy-hub/server/internal/repo"
	"github.com/luo6667/fantasy-hub/server/internal/scraper"
	"github.com/luo6667/fantasy-hub/server/internal/service"
)

func uploadRequest(t *testing.T, router http.Handler, name, content string) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	file, err := form.CreateFormFile("file", name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write([]byte(content)); err != nil {
		t.Fatal(err)
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/kb/documents/upload", &body)
	req.Header.Set("Content-Type", form.FormDataContentType())
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func TestKnowledgeUploadRSSAndReindexQueueJobs(t *testing.T) {
	f := newKnowledgeFixture(t, nil)
	ctx := context.Background()
	for _, test := range []struct {
		name, content string
		source        model.SourceType
	}{
		{"guide.MD", "# RAG\n正文", model.SourceTypeMarkdown},
		{"paper.pdf", "%PDF-1.7\ncontents", model.SourceTypePDF},
	} {
		document := parseWorkspaceResponse[service.KnowledgeDocument](t, uploadRequest(t, f.router, test.name, test.content), 200, 0)
		if document.ID == uuid.Nil || document.Title != test.name || document.SourceType != test.source ||
			document.FileSizeBytes != int64(len(test.content)) || document.Status != model.DocStatusPending {
			t.Errorf("uploaded document=%+v", document)
		}
		row, err := f.repos.Documents.Get(ctx, document.ID)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(row.FilePath, f.uploadDir) || string(readUploadedFile(t, row.FilePath)) != test.content || row.EmbeddingDim != 1024 {
			t.Errorf("stored upload=%+v", row)
		}
	}
	parseWorkspaceResponse[any](t, uploadRequest(t, f.router, "wrong.pdf", "not a PDF"), 400, 40001)
	parseWorkspaceResponse[any](t, uploadRequest(t, f.router, "empty.md", ""), 400, 40001)
	parseWorkspaceResponse[any](t, uploadRequest(t, f.router, "exec.exe", "arbitrary"), 400, 40001)

	f.service.SetImportSources(importFixture{}, importFixture{})
	const feedInput = `{"feed_url":"https://Example.com/feed.xml#top","title":"Source RSS"}`
	feed := parseWorkspaceResponse[service.RSSFeed](t, callWorkspace(f.router, http.MethodPost, "/api/kb/rss", feedInput), 200, 0)
	if feed.ID == uuid.Nil || feed.FeedURL != "https://example.com/feed.xml" || feed.Status != model.RSSFeedStatusActive ||
		feed.Title != "Source RSS" || feed.ItemCount != 0 || feed.LastFetchedAt != nil {
		t.Errorf("RSS feed=%+v", feed)
	}
	again := parseWorkspaceResponse[service.RSSFeed](t, callWorkspace(f.router, http.MethodPost, "/api/kb/rss", feedInput), 200, 0)
	if again.ID != feed.ID {
		t.Errorf("RSS subscription was duplicated: %+v / %+v", feed, again)
	}
	docs := parseWorkspaceResponse[[]service.KnowledgeDocument](t,
		callWorkspace(f.router, http.MethodGet, "/api/kb/documents?source_type=rss&status=pending&q=source", ""), 200, 0)
	if len(docs) != 1 || docs[0].SourceURL != feed.FeedURL {
		t.Fatalf("RSS document filter=%+v", docs)
	}
	tasks := f.broker.tasks()
	if len(tasks) != 3 || tasks[2].EventType != mq.KBIngest || tasks[2].DedupeKey != "kb_ingest:"+docs[0].ID.String() {
		t.Fatalf("unexpected ingest publications: %+v", tasks)
	}
	var ingest service.DocumentIngestTask
	if err := json.Unmarshal(tasks[2].Payload, &ingest); err != nil || ingest.DocID != docs[0].ID ||
		ingest.FeedID == nil || *ingest.FeedID != feed.ID {
		t.Errorf("RSS ingest payload=%s, err=%v", tasks[2].Payload, err)
	}

	reindex := "/api/kb/documents/" + docs[0].ID.String() + "/reindex"
	assertJSON(t, callWorkspace(f.router, http.MethodPost, reindex, ""), `{"code":0,"data":{"status":"queued"},"msg":"ok"}`)
	if len(f.broker.tasks()) != 3 {
		t.Error("reindex duplicated an active ingest")
	}
	job, err := f.repos.JobRuns.Get(ctx, tasks[2].JobID)
	if err != nil {
		t.Fatal(err)
	}
	job.Status = model.JobStatusSucceeded
	if err := f.repos.JobRuns.Update(ctx, job); err != nil {
		t.Fatal(err)
	}
	assertJSON(t, callWorkspace(f.router, http.MethodPost, reindex, ""), `{"code":0,"data":{"status":"queued"},"msg":"ok"}`)
	if len(f.broker.tasks()) != 4 {
		t.Error("reindex did not publish a fresh ingest")
	}
}

func TestKnowledgeChunkContextAndDocumentDeletionCascade(t *testing.T) {
	f := newKnowledgeFixture(t, nil)
	ctx := context.Background()
	doc := parseWorkspaceResponse[service.KnowledgeDocument](t, uploadRequest(t, f.router, "guide.md", "# RAG"), 200, 0)
	before, target, after := uuid.New(), uuid.New(), uuid.New()
	page := 4
	saveRow(t, f.repos.Chunks, model.KBChunk{ID: before, DocID: doc.ID, ChunkIndex: 0, Content: "前段"})
	saveRow(t, f.repos.Chunks, model.KBChunk{ID: target, DocID: doc.ID, ChunkIndex: 1, Content: "正文", HeadingPath: "索引", PageNo: &page})
	saveRow(t, f.repos.Chunks, model.KBChunk{ID: after, DocID: doc.ID, ChunkIndex: 2, Content: "后段"})
	row, err := f.repos.Documents.Get(ctx, doc.ID)
	if err != nil {
		t.Fatal(err)
	}
	conversationID, cardID, logID := uuid.New(), uuid.New(), uuid.New()
	saveRow(t, f.repos.Conversations, model.KBConversation{ID: conversationID, SelectedDocIDs: []uuid.UUID{doc.ID}})
	saveRow(t, f.repos.ReviewCards, model.ReviewCard{ID: cardID, DocID: doc.ID, ChunkID: &target})
	saveRow(t, f.repos.ReviewLogs, model.ReviewLog{ID: logID, CardID: cardID})
	chunkPath := "/api/kb/chunks/" + target.String()
	located := parseWorkspaceResponse[service.KnowledgeChunk](t, callWorkspace(f.router, http.MethodGet, chunkPath, ""), 200, 0)
	if located.DocID != doc.ID || located.DocTitle != "guide.md" || located.HeadingPath != "索引" || located.PageNo == nil ||
		*located.PageNo != 4 || located.PreviousContext != "前段" || located.NextContext != "后段" || located.Content != "正文" {
		t.Errorf("chunk context=%+v", located)
	}
	assertJSON(t, callWorkspace(f.router, http.MethodDelete, "/api/kb/documents/"+doc.ID.String(), ""), `{"code":0,"data":null,"msg":"ok"}`)
	parseWorkspaceResponse[any](t, callWorkspace(f.router, http.MethodGet, chunkPath, ""), 404, 40401)
	if _, err := f.repos.ReviewLogs.Get(ctx, logID); !errors.Is(err, repo.ErrNotFound) {
		t.Errorf("review log was not deleted: %v", err)
	}
	if _, err := f.repos.ReviewCards.Get(ctx, cardID); !errors.Is(err, repo.ErrNotFound) {
		t.Errorf("review card was not deleted: %v", err)
	}
	if _, err := os.Stat(row.FilePath); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("upload file remained: %v", err)
	}
	conv, err := f.repos.Conversations.Get(ctx, conversationID)
	if err != nil || len(conv.SelectedDocIDs) != 0 {
		t.Errorf("conversation still references deleted document: %+v %v", conv, err)
	}
}

func TestKnowledgeConversationShareNotesFeedbackReviewAndStats(t *testing.T) {
	f := newKnowledgeFixture(t, nil)
	docID := uuid.New()
	saveRow(t, f.repos.Documents, model.KBDocument{ID: docID, Title: "RAG Handbook", Status: model.DocStatusReady, SourceType: model.SourceTypeMarkdown})
	conv := parseWorkspaceResponse[service.Conversation](t, callWorkspace(f.router, http.MethodPost, "/api/kb/conversations",
		`{"title":"演示","selected_doc_ids":["`+docID.String()+`","`+docID.String()+`"]}`), 200, 0)
	if conv.ID == uuid.Nil || !slices.Equal(conv.SelectedDocIDs, []uuid.UUID{docID}) {
		t.Fatalf("conversation=%+v", conv)
	}
	base := "/api/kb/conversations/" + conv.ID.String()
	patched := parseWorkspaceResponse[service.Conversation](t, callWorkspace(f.router, http.MethodPatch, base, `{"title":"会话"}`), 200, 0)
	detail := parseWorkspaceResponse[service.Conversation](t, callWorkspace(f.router, http.MethodGet, base, ""), 200, 0)
	list := parseWorkspaceResponse[[]service.Conversation](t, callWorkspace(f.router, http.MethodGet, "/api/kb/conversations", ""), 200, 0)
	if patched.Title != "会话" || detail.ID != conv.ID || len(list) != 1 || list[0].Title != "会话" {
		t.Errorf("conversation details=%+v %+v %+v", patched, detail, list)
	}
	questionID, answerID := uuid.New(), uuid.New()
	saveRow(t, f.repos.Messages, model.KBMessage{
		ID: questionID, ConversationID: conv.ID, Role: model.MessageRoleUser, Content: "<script>问题</script>", CreatedAt: f.now,
	})
	saveRow(t, f.repos.Messages, model.KBMessage{
		ID: answerID, ConversationID: conv.ID, Role: model.MessageRoleAssistant, Content: "有依据 [1]", LatencyMS: 150,
		CreatedAt: f.now.Add(time.Second), Citations: []model.Citation{{Num: 1, DocID: docID, DocTitle: "RAG Handbook"}},
		ReviewStatus: model.AnswerReviewStatusReady,
		ReviewResult: json.RawMessage(`{"score":88,"citation_total":1,"citation_verified":1,"consistency":"pass","warnings":[],"summary":"准确"}`),
	})
	messages := parseWorkspaceResponse[[]service.ConversationMessage](t, callWorkspace(f.router, http.MethodGet, base+"/messages", ""), 200, 0)
	if len(messages) != 2 || messages[0].ID != questionID || messages[0].Citations == nil || messages[0].ReviewResult != nil ||
		messages[1].ReviewResult == nil || messages[1].ReviewResult.Score != 88 {
		t.Errorf("messages=%+v", messages)
	}
	messagePath := "/api/kb/messages/" + answerID.String()
	note := parseWorkspaceResponse[service.ConversationMessage](t, callWorkspace(f.router, http.MethodPost, messagePath+"/save-note", ""), 200, 0)
	vote := parseWorkspaceResponse[service.ConversationMessage](t, callWorkspace(f.router, http.MethodPost, messagePath+"/feedback", `{"feedback":"up"}`), 200, 0)
	clear := parseWorkspaceResponse[service.ConversationMessage](t, callWorkspace(f.router, http.MethodPost, messagePath+"/feedback", `{"feedback":""}`), 200, 0)
	reviewed := parseWorkspaceResponse[service.ConversationMessage](t, callWorkspace(f.router, http.MethodPost, messagePath+"/review-action", `{"action":"approve"}`), 200, 0)
	needsEdit := parseWorkspaceResponse[service.ConversationMessage](t, callWorkspace(f.router, http.MethodPost, messagePath+"/review-action", `{"action":"needs_edit"}`), 200, 0)
	if !note.IsSavedNote || vote.Feedback != model.MessageFeedbackUp || clear.Feedback != "" ||
		reviewed.ReviewStatus != model.AnswerReviewStatusApproved || needsEdit.ReviewStatus != model.AnswerReviewStatusNeedsEdit {
		t.Errorf("unexpected note, feedback or review state")
	}
	parseWorkspaceResponse[any](t, callWorkspace(f.router, http.MethodPost, messagePath+"/feedback", `{}`), 400, 40001)
	stats := parseWorkspaceResponse[service.KnowledgeStats](t, callWorkspace(f.router, http.MethodGet,
		"/api/kb/stats?conversation_id="+conv.ID.String(), ""), 200, 0)
	if stats.QuestionCount != 1 || stats.CitedDocCount != 1 || stats.AvgLatencyMS != 150 ||
		len(stats.RelatedDocuments) != 1 || stats.RelatedDocuments[0].ID != docID || !slices.Contains(stats.RelatedKeywords, "rag") {
		t.Errorf("knowledge stats=%+v", stats)
	}

	type shareResult struct {
		Token string `json:"share_token"`
		URL   string `json:"url"`
	}
	link := parseWorkspaceResponse[shareResult](t, callWorkspace(f.router, http.MethodPost, base+"/share", ""), 200, 0)
	second := parseWorkspaceResponse[shareResult](t, callWorkspace(f.router, http.MethodPost, base+"/share", ""), 200, 0)
	parsed, err := url.Parse(link.URL)
	if err != nil || link.Token == "" || link != second || parsed.Path != "/kb/share/"+link.Token {
		t.Fatalf("share link=%+v, repeat=%+v, err=%v", link, second, err)
	}
	page := callWorkspace(f.router, http.MethodGet, parsed.Path, "")
	if page.Code != 200 || !strings.Contains(page.Body.String(), "有依据 [1]") ||
		!strings.Contains(page.Body.String(), "&lt;script&gt;问题&lt;/script&gt;") || strings.Contains(page.Body.String(), "<script>") {
		t.Errorf("invalid read-only share response: %s", page.Body.String())
	}
	assertJSON(t, callWorkspace(f.router, http.MethodDelete, base, ""), `{"code":0,"data":null,"msg":"ok"}`)
	parseWorkspaceResponse[any](t, callWorkspace(f.router, http.MethodGet, parsed.Path, ""), 404, 40401)
	if _, err := f.repos.Messages.Get(context.Background(), answerID); !errors.Is(err, repo.ErrNotFound) {
		t.Errorf("deleted conversation left a message: %v", err)
	}
}

func TestFailedPublicationAllowsDocumentRetry(t *testing.T) {
	f := newKnowledgeFixture(t, nil)
	f.broker.err = errors.New("offline")
	parseWorkspaceResponse[any](t, uploadRequest(t, f.router, "notes.md", "hello"), 503, 50301)
	rows, err := f.repos.Documents.List(context.Background())
	if err != nil || len(rows) != 1 || rows[0].Status != model.DocStatusFailed {
		t.Fatalf("documents: %v %v", rows, err)
	}
	f.broker.err = nil
	parseWorkspaceResponse[any](t, callWorkspace(f.router, http.MethodPost, "/api/kb/documents/"+rows[0].ID.String()+"/reindex", ""), 200, 0)
	if len(f.broker.tasks()) != 1 {
		t.Fatal("expected retry")
	}
}

type importFixture struct{}

func (importFixture) FetchFeed(_ context.Context, address, _, _ string) (scraper.Feed, error) {
	if strings.HasSuffix(address, "/article") {
		return scraper.Feed{}, scraper.ErrInvalidFeed
	}
	return scraper.Feed{Title: "Feed"}, nil
}

func (importFixture) Fetch(context.Context, string, string) (scraper.Page, error) {
	return scraper.Page{Title: "Article", Content: "Article text"}, nil
}

func TestWebImportAndInvalidFeed(t *testing.T) {
	f := newKnowledgeFixture(t, nil)
	f.service.SetImportSources(importFixture{}, importFixture{})
	rec := callWorkspace(f.router, http.MethodPost, "/api/kb/rss", `{"feed_url":"https://example.com/article"}`)
	if rec.Code != 400 || !strings.Contains(rec.Body.String(), "网页链接") {
		t.Fatalf("invalid feed: %s", rec.Body.String())
	}
	docs, err := f.repos.Documents.List(context.Background())
	if err != nil || len(docs) != 0 {
		t.Fatalf("unexpected documents %v: %v", docs, err)
	}
	rec = callWorkspace(f.router, http.MethodPost, "/api/kb/web", `{"url":"https://example.com/article#top"}`)
	doc := parseWorkspaceResponse[service.KnowledgeDocument](t, rec, 200, 0)
	if doc.SourceType != model.SourceTypeWeb || doc.Title != "Article" || doc.SourceURL != "https://example.com/article" {
		t.Fatalf("web document: %+v", doc)
	}
	row, err := f.repos.Documents.Get(context.Background(), doc.ID)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := (service.LocalDocumentLoader{}).LoadDocument(context.Background(), row, nil)
	if err != nil || !strings.Contains(loaded.Markdown, "Article text") {
		t.Fatalf("snapshot: %+v %v", loaded, err)
	}
}
