package service

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/luo6667/fantasy-hub/server/internal/ai"
	"github.com/luo6667/fantasy-hub/server/internal/model"
	"github.com/luo6667/fantasy-hub/server/internal/mq"
	"github.com/luo6667/fantasy-hub/server/internal/repo"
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
		current.ContentSnapshot = limitWorkerText(content, 100000)
		current.AISuggestedPurpose = &result.SuggestedPurpose
		if len(current.Tags) == 0 {
			current.Tags = normalizeTags(result.Tags)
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
		oldTags := row.Tags
		update(&row)
		if !slices.Equal(row.Tags, oldTags) {
			if err := tx.EnsureBookmarkTags(ctx, row.Tags); err != nil {
				return err
			}
		}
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

func limitWorkerText(value string, maxRunes int) string {
	runes := []rune(value)
	return string(runes[:min(maxRunes, len(runes))])
}
