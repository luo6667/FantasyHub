package service

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"path"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/luo6667/fantasy-hub/server/internal/ai"
	"github.com/luo6667/fantasy-hub/server/internal/model"
	"github.com/luo6667/fantasy-hub/server/internal/mq"
	"github.com/luo6667/fantasy-hub/server/internal/repo"
	"github.com/luo6667/fantasy-hub/server/internal/scraper"
)

type KnowledgeService struct {
	repos          *repo.Repositories
	jobs           *JobDispatcher
	files          DocumentFiles
	embeddingModel string
	now            func() time.Time
	documentMu     sync.Mutex
	pages          PageFetcher
	feeds          FeedFetcher
}

func NewKnowledgeService(repos *repo.Repositories, jobs *JobDispatcher, files DocumentFiles, embeddingModel string, now func() time.Time) *KnowledgeService {
	return &KnowledgeService{repos: repos, jobs: jobs, files: files, embeddingModel: embeddingModel, now: now}
}

type KnowledgeDocument struct {
	ID            uuid.UUID        `json:"id"`
	Title         string           `json:"title"`
	SourceType    model.SourceType `json:"source_type"`
	SourceURL     string           `json:"source_url"`
	FileSizeBytes int64            `json:"file_size_bytes"`
	Status        model.DocStatus  `json:"status"`
	ChunkCount    int              `json:"chunk_count"`
	CardCount     int              `json:"card_count"`
	ErrorMsg      string           `json:"error_msg"`
	LastSyncedAt  *time.Time       `json:"last_synced_at"`
	CreatedAt     time.Time        `json:"created_at"`
	UpdatedAt     time.Time        `json:"updated_at"`
}

func documentView(row model.KBDocument) KnowledgeDocument {
	return KnowledgeDocument{
		ID: row.ID, Title: row.Title, SourceType: row.SourceType, SourceURL: row.SourceURL,
		FileSizeBytes: row.FileSizeBytes, Status: row.Status, ChunkCount: row.ChunkCount, CardCount: row.CardCount,
		ErrorMsg: row.ErrorMsg, LastSyncedAt: row.LastSyncedAt, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}
}

type DocumentQuery struct {
	SourceType model.SourceType
	Status     model.DocStatus
	Search     string
}

func (s *KnowledgeService) ListDocuments(ctx context.Context, query DocumentQuery) ([]KnowledgeDocument, error) {
	if query.SourceType != "" && !query.SourceType.Valid() || query.Status != "" && !query.Status.Valid() {
		return nil, fmt.Errorf("%w: invalid document filter", ErrInvalidInput)
	}
	docs, err := s.repos.Documents.List(ctx)
	if err != nil {
		return nil, err
	}
	slices.SortStableFunc(docs, func(a, b model.KBDocument) int { return b.UpdatedAt.Compare(a.UpdatedAt) })
	out := make([]KnowledgeDocument, 0)
	for _, doc := range docs {
		if (query.SourceType == "" || doc.SourceType == query.SourceType) &&
			(query.Status == "" || doc.Status == query.Status) && matchesQuery(query.Search, doc.Title, doc.SourceURL) {
			out = append(out, documentView(doc))
		}
	}
	return out, nil
}

type DocumentIngestTask struct {
	DocID  uuid.UUID  `json:"doc_id"`
	FeedID *uuid.UUID `json:"feed_id,omitempty"`
}

func (s *KnowledgeService) newDocument(id uuid.UUID, title string, source model.SourceType) model.KBDocument {
	now := s.now()
	return model.KBDocument{
		ID: id, Title: title, SourceType: source, Status: model.DocStatusPending,
		EmbeddingModel: s.embeddingModel, EmbeddingDim: ai.EmbeddingDimension, CreatedAt: now, UpdatedAt: now,
	}
}

func (s *KnowledgeService) Upload(ctx context.Context, filename string, input io.Reader) (KnowledgeDocument, error) {
	name := strings.TrimSpace(path.Base(strings.ReplaceAll(filename, "\\", "/")))
	reader := bufio.NewReader(input)
	var source model.SourceType
	switch strings.ToLower(path.Ext(name)) {
	case ".md", ".markdown":
		source = model.SourceTypeMarkdown
	case ".pdf":
		source = model.SourceTypePDF
		prefix, _ := reader.Peek(5)
		if !bytes.Equal(prefix, []byte("%PDF-")) {
			return KnowledgeDocument{}, fmt.Errorf("%w: invalid PDF header", ErrInvalidInput)
		}
	default:
		return KnowledgeDocument{}, fmt.Errorf("%w: expected a Markdown or PDF file", ErrInvalidInput)
	}
	id, err := uuid.NewRandom()
	if err != nil {
		return KnowledgeDocument{}, err
	}
	filePath, size, err := s.files.Save(ctx, id, source, reader)
	if err != nil {
		return KnowledgeDocument{}, err
	}
	if size == 0 || size > MaxDocumentBytes {
		return KnowledgeDocument{}, errors.Join(fmt.Errorf("%w: invalid upload size", ErrInvalidInput), s.files.Remove(filePath))
	}
	doc := s.newDocument(id, name, source)
	doc.FilePath, doc.FileSizeBytes = filePath, size
	s.documentMu.Lock()
	defer s.documentMu.Unlock()
	if err := s.repos.Documents.Create(ctx, &doc); err != nil {
		return KnowledgeDocument{}, errors.Join(err, s.files.Remove(filePath))
	}
	return documentView(doc), s.enqueueIngest(ctx, doc.ID, nil)
}

func (s *KnowledgeService) SetImportSources(pages PageFetcher, feeds FeedFetcher) {
	s.pages, s.feeds = pages, feeds
}

type WebInput struct {
	URL   string `json:"url"`
	Title string `json:"title"`
}

func (s *KnowledgeService) AddWeb(ctx context.Context, input WebInput) (KnowledgeDocument, error) {
	address, host, err := canonicalBookmarkURL(input.URL)
	if err != nil {
		return KnowledgeDocument{}, fmt.Errorf("%w: 请输入有效的 HTTP 或 HTTPS 网页链接", ErrInvalidInput)
	}
	if s.pages == nil {
		return KnowledgeDocument{}, fmt.Errorf("%w: 请使用 -workers 启动后端", ErrInvalidInput)
	}
	address.Fragment, address.RawFragment = "", ""
	page, err := s.pages.Fetch(ctx, address.String(), "")
	if err != nil || strings.TrimSpace(page.Content) == "" {
		return KnowledgeDocument{}, fmt.Errorf("%w: 未能提取正文，请检查链接是否为可公开访问的文章", ErrInvalidInput)
	}
	title := strings.TrimSpace(input.Title)
	if title == "" {
		title = bookmarkTitle(page.Title, host)
	}
	doc := s.newDocument(uuid.New(), title, model.SourceTypeWeb)
	doc.SourceURL = address.String()
	doc.ContentMarkdown = "# " + title + "\n\n" + page.Content
	doc.FileSizeBytes = int64(len(doc.ContentMarkdown))
	if err := s.repos.Documents.Create(ctx, &doc); err != nil {
		return KnowledgeDocument{}, err
	}
	return documentView(doc), s.enqueueIngest(ctx, doc.ID, nil)
}

const invalidFeedMessage = "请输入 RSS 或 Atom 订阅地址。导入文章请切换到「网页链接」。"

type RSSInput struct {
	FeedURL string `json:"feed_url"`
	Title   string `json:"title"`
}

type RSSFeed struct {
	ID            uuid.UUID           `json:"id"`
	FeedURL       string              `json:"feed_url"`
	Title         string              `json:"title"`
	ItemCount     int                 `json:"item_count"`
	Status        model.RSSFeedStatus `json:"status"`
	LastFetchedAt *time.Time          `json:"last_fetched_at"`
}

func (s *KnowledgeService) AddRSS(ctx context.Context, input RSSInput) (RSSFeed, error) {
	address, host, err := canonicalBookmarkURL(input.FeedURL)
	if err != nil {
		return RSSFeed{}, fmt.Errorf("%w: expected an HTTP(S) feed URL", ErrInvalidInput)
	}
	address.Fragment, address.RawFragment = "", ""
	feedURL := address.String()
	if s.feeds == nil {
		return RSSFeed{}, fmt.Errorf("%w: 请使用 -workers 启动后端", ErrInvalidInput)
	}
	if _, err := s.feeds.FetchFeed(ctx, feedURL, "", ""); err != nil {
		if errors.Is(err, scraper.ErrInvalidFeed) {
			return RSSFeed{}, fmt.Errorf("%w: %s", ErrInvalidInput, invalidFeedMessage)
		}
		return RSSFeed{}, fmt.Errorf("%w: 无法读取订阅源，请检查链接或稍后重试", ErrInvalidInput)
	}
	s.documentMu.Lock()
	defer s.documentMu.Unlock()

	var feed model.KBRSSFeed
	var doc model.KBDocument
	if err := s.repos.Transact(ctx, func(tx *repo.Repositories) error {
		feeds, err := tx.RSSFeeds.List(ctx)
		if err != nil {
			return err
		}
		for _, row := range feeds {
			if row.FeedURL == feedURL {
				feed = row
				break
			}
		}
		if feed.ID == uuid.Nil {
			feed = model.KBRSSFeed{
				FeedURL: feedURL, Title: bookmarkTitle(input.Title, host), Status: model.RSSFeedStatusActive, CreatedAt: s.now(),
			}
			if err := tx.RSSFeeds.Create(ctx, &feed); err != nil {
				return err
			}
		}
		docs, err := tx.Documents.List(ctx)
		if err != nil {
			return err
		}
		for _, row := range docs {
			if row.SourceType == model.SourceTypeRSS && row.SourceURL == feedURL {
				doc = row
				return nil
			}
		}
		doc = s.newDocument(uuid.Nil, feed.Title, model.SourceTypeRSS)
		doc.SourceURL = feedURL
		return tx.Documents.Create(ctx, &doc)
	}); err != nil {
		return RSSFeed{}, err
	}
	out := RSSFeed{feed.ID, feed.FeedURL, feed.Title, feed.ItemCount, feed.Status, feed.LastFetchedAt}
	if feed.Status == model.RSSFeedStatusPaused || (doc.Status != model.DocStatusPending && doc.ErrorMsg != publishErrorText) {
		return out, nil
	}
	return out, s.enqueueIngest(ctx, doc.ID, &feed.ID)
}

func (s *KnowledgeService) enqueueIngest(ctx context.Context, id uuid.UUID, feedID *uuid.UUID) error {
	_, err := s.jobs.Enqueue(ctx, mq.KBIngest, ingestKey(id), DocumentIngestTask{DocID: id, FeedID: feedID})
	if err == nil {
		return nil
	}
	cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	return errors.Join(err, s.repos.Transact(cleanup, func(tx *repo.Repositories) error {
		doc, e := tx.Documents.Get(cleanup, id)
		if e != nil || doc.Status != model.DocStatusPending {
			return e
		}
		doc.Status, doc.ErrorMsg = model.DocStatusFailed, publishErrorText
		return tx.Documents.Update(cleanup, doc)
	}))
}

func ingestKey(id uuid.UUID) string { return "kb_ingest:" + id.String() }

func (s *KnowledgeService) Reindex(ctx context.Context, id uuid.UUID) error {
	s.documentMu.Lock()
	defer s.documentMu.Unlock()
	doc, err := s.repos.Documents.Get(ctx, id)
	if err != nil {
		return err
	}
	active, err := s.jobs.Active(ctx, mq.KBIngest, ingestKey(id))
	if err != nil || active {
		return err
	}
	var feedID *uuid.UUID
	if doc.SourceType == model.SourceTypeRSS {
		feeds, err := s.repos.RSSFeeds.List(ctx)
		if err != nil {
			return err
		}
		for _, feed := range feeds {
			if feed.FeedURL == doc.SourceURL {
				feedID = &feed.ID
				break
			}
		}
	}
	doc.Status, doc.ErrorMsg, doc.UpdatedAt = model.DocStatusPending, "", s.now()
	if err := s.repos.Documents.Update(ctx, doc); err != nil {
		return err
	}
	return s.enqueueIngest(ctx, id, feedID)
}

func (s *KnowledgeService) DeleteDocument(ctx context.Context, id uuid.UUID) error {
	s.documentMu.Lock()
	defer s.documentMu.Unlock()
	var filePath string
	err := s.repos.Transact(ctx, func(tx *repo.Repositories) error {
		doc, err := tx.Documents.Get(ctx, id)
		if err != nil {
			return err
		}
		filePath = doc.FilePath
		if err := removeDocumentIndex(ctx, tx, id); err != nil {
			return err
		}
		conversations, err := tx.Conversations.List(ctx)
		if err != nil {
			return err
		}
		for _, conv := range conversations {
			if slices.Contains(conv.SelectedDocIDs, id) {
				conv.SelectedDocIDs = slices.DeleteFunc(conv.SelectedDocIDs, func(value uuid.UUID) bool { return value == id })
				if err := tx.Conversations.Update(ctx, conv); err != nil {
					return err
				}
			}
		}
		return tx.Documents.Delete(ctx, id)
	})
	if err != nil {
		return err
	}
	if filePath != "" {
		if err := s.files.Remove(filePath); err != nil {
			log.Printf("remove upload for deleted document %s: %v", id, err)
		}
	}
	return nil
}

func removeDocumentIndex(ctx context.Context, tx *repo.Repositories, docID uuid.UUID) error {
	chunks, err := tx.Chunks.ForDocument(ctx, docID, nil, 0)
	if err != nil {
		return err
	}
	cards, err := tx.ReviewCards.List(ctx)
	if err != nil {
		return err
	}
	logs, err := tx.ReviewLogs.List(ctx)
	if err != nil {
		return err
	}
	chunkIDs, cardIDs := make(map[uuid.UUID]bool), make(map[uuid.UUID]bool)
	for _, chunk := range chunks {
		if chunk.DocID == docID {
			chunkIDs[chunk.ID] = true
		}
	}
	for _, card := range cards {
		if card.DocID == docID {
			cardIDs[card.ID] = true
		}
	}
	for _, entry := range logs {
		if cardIDs[entry.CardID] {
			if err := tx.ReviewLogs.Delete(ctx, entry.ID); err != nil {
				return err
			}
		}
	}
	for _, card := range cards {
		if cardIDs[card.ID] {
			if err := tx.ReviewCards.Delete(ctx, card.ID); err != nil {
				return err
			}
		} else if card.ChunkID != nil && chunkIDs[*card.ChunkID] {
			card.ChunkID = nil
			if err := tx.ReviewCards.Update(ctx, card); err != nil {
				return err
			}
		}
	}
	for id := range chunkIDs {
		if err := tx.Chunks.Delete(ctx, id); err != nil {
			return err
		}
	}
	return nil
}

type KnowledgeChunk struct {
	ChunkID         uuid.UUID `json:"chunk_id"`
	DocID           uuid.UUID `json:"doc_id"`
	DocTitle        string    `json:"doc_title"`
	HeadingPath     string    `json:"heading_path"`
	PageNo          *int      `json:"page_no"`
	Content         string    `json:"content"`
	PreviousContext string    `json:"previous_context"`
	NextContext     string    `json:"next_context"`
}

func (s *KnowledgeService) Chunk(ctx context.Context, id uuid.UUID) (KnowledgeChunk, error) {
	chunk, err := s.repos.Chunks.Get(ctx, id)
	if err != nil {
		return KnowledgeChunk{}, err
	}
	doc, err := s.repos.Documents.Get(ctx, chunk.DocID)
	if err != nil {
		return KnowledgeChunk{}, err
	}
	rows, err := s.repos.Chunks.ForDocument(ctx, chunk.DocID, &chunk.ChunkIndex, 0)
	if err != nil {
		return KnowledgeChunk{}, err
	}
	var before, after *model.KBChunk
	for _, row := range rows {
		if row.DocID != chunk.DocID {
			continue
		}
		if row.ChunkIndex < chunk.ChunkIndex && (before == nil || row.ChunkIndex > before.ChunkIndex) {
			before = &row
		}
		if row.ChunkIndex > chunk.ChunkIndex && (after == nil || row.ChunkIndex < after.ChunkIndex) {
			after = &row
		}
	}
	out := KnowledgeChunk{ChunkID: chunk.ID, DocID: doc.ID, DocTitle: doc.Title, HeadingPath: chunk.HeadingPath,
		PageNo: chunk.PageNo, Content: chunk.Content}
	if before != nil {
		text := []rune(before.Content)
		out.PreviousContext = string(text[max(0, len(text)-240):])
	}
	if after != nil {
		text := []rune(after.Content)
		out.NextContext = string(text[:min(240, len(text))])
	}
	return out, nil
}
