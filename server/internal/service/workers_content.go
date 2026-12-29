package service

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/luo6667/fantasy-hub/server/internal/ai"
	"github.com/luo6667/fantasy-hub/server/internal/model"
	"github.com/luo6667/fantasy-hub/server/internal/mq"
	"github.com/luo6667/fantasy-hub/server/internal/repo"
	"github.com/luo6667/fantasy-hub/server/internal/scraper"
	"github.com/luo6667/fantasy-hub/server/internal/ws"
)

func (w Workers) enrichBookmark(ctx context.Context, message mq.Envelope) error {
	task, err := taskPayload[BookmarkEnrichTask](message)
	if err != nil {
		return err
	}
	if err := missingTaskID("bookmark", task.BookmarkID); err != nil {
		return err
	}
	row, err := w.Repos.Bookmarks.Get(ctx, task.BookmarkID)
	if err != nil {
		return retryUnlessMissing(err)
	}
	if row.EnrichStatus == model.EnrichStatusReady {
		return nil
	}
	if w.Pages == nil || w.AI == nil {
		return errors.New("bookmark enrichment requires web and AI clients")
	}
	if err := w.updateBookmark(ctx, row.ID, func(current *model.Bookmark) {
		current.EnrichStatus = model.EnrichStatusRunning
	}); err != nil {
		return retryUnlessMissing(err)
	}
	page, err := w.Pages.Fetch(ctx, row.URL, row.Title)
	if err != nil {
		return mq.Retryable(err)
	}
	content := strings.TrimSpace(task.SelectedText)
	if content == "" {
		content = page.Content
	}
	result, err := w.AI.EnrichBookmark(ctx, ai.BookmarkInput{URL: row.URL, Title: page.Title, Content: limitWorkerText(content, 16000)})
	if err != nil {
		return mq.Retryable(err)
	}
	err = w.updateBookmark(ctx, row.ID, func(current *model.Bookmark) {
		if current.Title == "" {
			current.Title = page.Title
		}
		current.Summary, current.ContentSnapshot = result.Summary, limitWorkerText(content, 100000)
		current.AISuggestedPurpose = &result.SuggestedPurpose
		if len(current.Tags) == 0 {
			current.Tags = nonNilSlice(result.Tags)
		}
		current.ScrapeStatus, current.EnrichStatus = page.Status, model.EnrichStatusReady
		current.ErrorMsg = ""
	})
	if err == nil {
		w.broadcast(ws.BookmarkReady, ws.BookmarkReadyData{BookmarkID: row.ID, Status: model.EnrichStatusReady})
	}
	return retryUnlessMissing(err)
}

func (w Workers) updateBookmark(ctx context.Context, id uuid.UUID, update func(*model.Bookmark)) error {
	return w.Repos.Transact(ctx, func(tx *repo.Repositories) error {
		row, err := tx.Bookmarks.Get(ctx, id)
		if err != nil {
			return err
		}
		update(&row)
		row.UpdatedAt = w.Now()
		return tx.Bookmarks.Update(ctx, row)
	})
}

func (w Workers) failBookmark(ctx context.Context, message mq.Envelope, _ error) error {
	task, err := taskPayload[BookmarkEnrichTask](message)
	if err != nil || task.BookmarkID == uuid.Nil {
		return nil
	}
	failed := false
	err = w.updateBookmark(ctx, task.BookmarkID, func(row *model.Bookmark) {
		if row.EnrichStatus != model.EnrichStatusReady {
			failed = true
			row.EnrichStatus, row.ErrorMsg = model.EnrichStatusFailed, "bookmark enrichment failed"
		}
	})
	if err == nil && failed {
		w.broadcast(ws.BookmarkReady, ws.BookmarkReadyData{BookmarkID: task.BookmarkID, Status: model.EnrichStatusFailed})
	}
	return retryUnlessMissing(err)
}

type extractTask struct {
	DocID uuid.UUID `json:"doc_id"`
}

func (w Workers) ingestDocument(ctx context.Context, message mq.Envelope) error {
	task, err := taskPayload[DocumentIngestTask](message)
	if err != nil {
		return err
	}
	if err := missingTaskID("document", task.DocID); err != nil {
		return err
	}
	doc, err := w.Repos.Documents.Get(ctx, task.DocID)
	if err != nil {
		return retryUnlessMissing(err)
	}
	if doc.Status != model.DocStatusReady {
		if w.Documents == nil || w.Vectors == nil {
			return errors.New("document ingestion requires document and embedding clients")
		}
		feed, err := w.sourceFeed(ctx, doc, task.FeedID)
		if err != nil {
			return retryUnlessMissing(err)
		}
		if err := w.setDocumentStatus(ctx, doc.ID, model.DocStatusParsing, ""); err != nil {
			return retryUnlessMissing(err)
		}
		loaded, err := w.Documents.LoadDocument(ctx, doc, feed)
		if errors.Is(err, scraper.ErrInvalidFeed) {
			return err
		}
		if err != nil {
			return mq.Retryable(err)
		}
		if strings.TrimSpace(loaded.Markdown) == "" {
			return errors.New("document has no indexable content")
		}
		if err := w.setDocumentStatus(ctx, doc.ID, model.DocStatusEmbedding, ""); err != nil {
			return retryUnlessMissing(err)
		}
		if w.Knowledge != nil {
			doc.EmbeddingModel = w.Knowledge.embeddingModel
		}
		chunks, err := ai.PrepareDocumentChunks(ctx, w.Vectors, doc.ID, doc.EmbeddingModel, loaded.Markdown)
		if err != nil {
			return mq.Retryable(err)
		}
		doc, err = w.saveDocumentIndex(ctx, doc.ID, loaded, chunks, feed)
		if err != nil {
			return retryUnlessMissing(err)
		}
		w.documentEvent(doc)
	}
	return w.enqueueOnce(ctx, mq.ReviewExtract, "review_extract:"+doc.ID.String()+":"+message.JobID.String(), extractTask{doc.ID})
}

func (w Workers) sourceFeed(ctx context.Context, doc model.KBDocument, id *uuid.UUID) (*model.KBRSSFeed, error) {
	if doc.SourceType != model.SourceTypeRSS {
		return nil, nil
	}
	if id != nil {
		feed, err := w.Repos.RSSFeeds.Get(ctx, *id)
		if err != nil || feed.FeedURL != doc.SourceURL {
			if err == nil {
				err = repo.ErrNotFound
			}
			return nil, err
		}
		return &feed, nil
	}
	feeds, err := w.Repos.RSSFeeds.List(ctx)
	if err != nil {
		return nil, err
	}
	for _, feed := range feeds {
		if feed.FeedURL == doc.SourceURL {
			return &feed, nil
		}
	}
	return nil, nil
}

func (w Workers) saveDocumentIndex(ctx context.Context, id uuid.UUID, loaded LoadedDocument, chunks []model.KBChunk, feed *model.KBRSSFeed) (model.KBDocument, error) {
	var doc model.KBDocument
	err := w.Repos.Transact(ctx, func(tx *repo.Repositories) error {
		var err error
		doc, err = tx.Documents.Get(ctx, id)
		if err != nil {
			return err
		}
		for i := range chunks {
			chunks[i].ID = uuid.New()
			chunks[i].Metadata = json.RawMessage("{}")
		}
		oldChunks, err := tx.Chunks.ForDocument(ctx, id, nil, 0)
		if err != nil {
			return err
		}
		// Keep references to unchanged source sections across reindexing.
		type sourceKey struct {
			heading, content string
			page             int
		}
		key := func(c model.KBChunk) sourceKey {
			k := sourceKey{heading: c.HeadingPath, content: c.Content}
			if c.PageNo != nil {
				k.page = *c.PageNo
			}
			return k
		}
		existing := map[sourceKey][]uuid.UUID{}
		for _, old := range oldChunks {
			k := key(old)
			existing[k] = append(existing[k], old.ID)
		}
		for i := range chunks {
			k := key(chunks[i])
			if ids := existing[k]; len(ids) > 0 {
				chunks[i].ID = ids[0]
				existing[k] = ids[1:]
				chunks[i].CreatedAt = w.Now()
				if err := tx.Chunks.Update(ctx, chunks[i]); err != nil {
					return err
				}
			} else if err := tx.Chunks.Create(ctx, &chunks[i]); err != nil {
				return err
			}
		}
		for _, ids := range existing {
			for _, old := range ids {
				if err := tx.Chunks.Delete(ctx, old); err != nil {
					return err
				}
			}
		}
		cards, err := tx.ReviewCards.List(ctx)
		if err != nil {
			return err
		}
		count := 0
		for _, card := range cards {
			if card.DocID != id {
				continue
			}
			card, err := tx.ReviewCards.Get(ctx, card.ID)
			if err != nil {
				return err
			}
			count++
			if card.ChunkID == nil || slices.ContainsFunc(chunks, func(c model.KBChunk) bool { return c.ID == *card.ChunkID }) {
				continue
			}
			card.ChunkID = nil
			if err := tx.ReviewCards.Update(ctx, card); err != nil {
				return err
			}
		}
		now := w.Now()
		if feed != nil && loaded.Feed != nil {
			current, err := tx.RSSFeeds.Get(ctx, feed.ID)
			if err != nil {
				return err
			}
			current.LastFetchedAt = &now
			if !loaded.Feed.NotModified {
				current.ETag, current.LastModified = loaded.Feed.ETag, loaded.Feed.LastModified
				current.SiteURL, current.ItemCount = loaded.Feed.SiteURL, len(loaded.Feed.Entries)
			}
			if err := tx.RSSFeeds.Update(ctx, current); err != nil {
				return err
			}
		}
		doc.ContentMarkdown, doc.Status, doc.ErrorMsg = loaded.Markdown, model.DocStatusReady, ""
		if len(chunks) > 0 {
			doc.EmbeddingModel = chunks[0].EmbeddingModel
		}
		doc.ChunkCount, doc.CardCount = len(chunks), count
		doc.UpdatedAt, doc.LastSyncedAt = now, &now
		return tx.Documents.Update(ctx, doc)
	})
	return doc, err
}

func (w Workers) setDocumentStatus(ctx context.Context, id uuid.UUID, status model.DocStatus, detail string) error {
	var doc model.KBDocument
	changed := false
	err := w.Repos.Transact(ctx, func(tx *repo.Repositories) error {
		var err error
		doc, err = tx.Documents.Get(ctx, id)
		if err != nil || doc.Status == model.DocStatusReady {
			return err
		}
		doc.Status, doc.ErrorMsg, doc.UpdatedAt = status, detail, w.Now()
		changed = true
		return tx.Documents.Update(ctx, doc)
	})
	if err == nil && changed {
		w.documentEvent(doc)
	}
	return err
}

func (w Workers) documentEvent(doc model.KBDocument) {
	w.broadcast(ws.KBDocStatus, struct {
		ID         uuid.UUID       `json:"doc_id"`
		Status     model.DocStatus `json:"status"`
		ChunkCount int             `json:"chunk_count"`
	}{doc.ID, doc.Status, doc.ChunkCount})
}

func (w Workers) failDocument(ctx context.Context, message mq.Envelope, cause error) error {
	task, err := taskPayload[DocumentIngestTask](message)
	if err != nil || task.DocID == uuid.Nil {
		return nil
	}
	detail := "document ingestion failed"
	if errors.Is(cause, scraper.ErrInvalidFeed) {
		detail = invalidFeedMessage
	}
	return retryUnlessMissing(w.setDocumentStatus(ctx, task.DocID, model.DocStatusFailed, detail))
}

func (w Workers) extractCards(ctx context.Context, message mq.Envelope) error {
	task, err := taskPayload[extractTask](message)
	if err != nil {
		return err
	}
	if err := missingTaskID("review extraction", task.DocID); err != nil {
		return err
	}
	doc, err := w.Repos.Documents.Get(ctx, task.DocID)
	if err != nil {
		return retryUnlessMissing(err)
	}
	if doc.Status != model.DocStatusReady {
		return nil
	}
	if w.AI == nil {
		return errors.New("review extraction requires an AI client")
	}
	chunks, err := w.Repos.Chunks.ForDocument(ctx, doc.ID, nil, 24)
	if err != nil {
		return mq.Retryable(err)
	}
	input := make([]ai.StudySource, 0, len(chunks))
	for _, chunk := range chunks {
		input = append(input, ai.StudySource{SourceIndex: len(input), HeadingPath: chunk.HeadingPath, Content: limitWorkerText(chunk.Content, 1200)})
	}
	if len(input) == 0 {
		return nil
	}
	extracted, err := w.AI.ExtractCards(ctx, input)
	if err != nil {
		return mq.Retryable(err)
	}
	for _, card := range extracted.Cards {
		if card.SourceIndex < 0 || card.SourceIndex >= len(input) || card.HeadingPath != input[card.SourceIndex].HeadingPath {
			return mq.Retryable(errors.New("invalid review card source"))
		}
	}
	committed := false
	err = w.Repos.Transact(ctx, func(tx *repo.Repositories) error {
		current, err := tx.Documents.Get(ctx, doc.ID)
		if err != nil || current.Status != model.DocStatusReady || !current.UpdatedAt.Equal(doc.UpdatedAt) {
			return err
		}
		cards, err := tx.ReviewCards.List(ctx)
		if err != nil {
			return err
		}
		seen := make(map[string]bool)
		count := 0
		for _, card := range cards {
			if card.DocID == doc.ID {
				count++
				seen[card.HeadingPath+"\x00"+strings.ToLower(strings.TrimSpace(card.Question))] = true
			}
		}
		now := w.Now()
		for _, result := range extracted.Cards {
			key := result.HeadingPath + "\x00" + strings.ToLower(strings.TrimSpace(result.Question))
			if count >= 15 || seen[key] || !result.Difficulty.Valid() || strings.TrimSpace(result.Question) == "" || strings.TrimSpace(result.Answer) == "" {
				continue
			}
			card := model.ReviewCard{
				DocID: doc.ID, ChunkID: &chunks[result.SourceIndex].ID, HeadingPath: result.HeadingPath,
				Question: result.Question, Answer: result.Answer, Hint: result.Hint, Difficulty: result.Difficulty,
				Tags: nonNilSlice(result.Tags), MasteryState: model.MasteryStateNew, EaseFactor: 2.5,
				NextReviewAt: now, CreatedAt: now, UpdatedAt: now,
			}
			if err := tx.ReviewCards.Create(ctx, &card); err != nil {
				return err
			}
			seen[key] = true
			count++
		}
		current.CardCount, current.UpdatedAt = count, now
		committed = true
		return tx.Documents.Update(ctx, current)
	})
	if err == nil && committed {
		w.broadcast(ws.CardsReady, map[string]uuid.UUID{"doc_id": doc.ID})
	}
	return retryUnlessMissing(err)
}

func limitWorkerText(value string, maxRunes int) string {
	runes := []rune(value)
	return string(runes[:min(maxRunes, len(runes))])
}
