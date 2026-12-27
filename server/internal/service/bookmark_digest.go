package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/luo6667/fantasy-hub/server/internal/ai"
	"github.com/luo6667/fantasy-hub/server/internal/model"
	"github.com/luo6667/fantasy-hub/server/internal/repo"
)

func (s *BookmarkService) DailyDigest(ctx context.Context) (BookmarkDigest, error) {
	s.digestMu.Lock()
	defer s.digestMu.Unlock()

	now := s.now()
	today := now.Format(time.DateOnly)
	existing, err := s.digests.List(ctx)
	if err != nil {
		return BookmarkDigest{}, err
	}
	for _, digest := range existing {
		if digest.DigestDate.Format(time.DateOnly) == today {
			var highlights []string
			if len(digest.Highlights) != 0 {
				if err := json.Unmarshal(digest.Highlights, &highlights); err != nil {
					return BookmarkDigest{}, fmt.Errorf("decode saved bookmark highlights: %w", err)
				}
			}
			return BookmarkDigest{DigestDate: today, Content: digest.Content, Highlights: nonNilSlice(highlights)}, nil
		}
	}
	rows, err := s.rows.List(ctx)
	if err != nil {
		return BookmarkDigest{}, err
	}
	if len(rows) == 0 {
		return BookmarkDigest{}, repo.ErrNotFound
	}
	sortBookmarks(rows)
	cutoff := now.Add(-7 * 24 * time.Hour)
	recent := make([]model.Bookmark, 0, len(rows))
	for _, row := range rows {
		if !row.CreatedAt.Before(cutoff) {
			recent = append(recent, row)
		}
	}

	digest := localBookmarkDigest(recent)
	if s.digester != nil && len(recent) > 0 {
		input := make([]ai.BookmarkInput, 0, min(50, len(recent)))
		for _, row := range recent[:min(50, len(recent))] {
			content := row.Summary
			if strings.TrimSpace(content) == "" {
				content = row.ContentSnapshot
			}
			runes := []rune(content)
			input = append(input, ai.BookmarkInput{URL: row.URL, Title: bookmarkTitle(row.Title, row.Domain), Content: string(runes[:min(600, len(runes))])})
		}
		digest, err = s.digester.DigestBookmarks(ctx, input)
		if err != nil {
			return BookmarkDigest{}, fmt.Errorf("%w: bookmark digest: %w", ai.ErrUpstream, err)
		}
	}
	digest.Highlights = nonNilSlice(digest.Highlights)
	highlights, err := json.Marshal(digest.Highlights)
	if err != nil {
		return BookmarkDigest{}, err
	}
	year, month, day := now.Date()
	record := model.BookmarkDailyDigest{
		DigestDate: time.Date(year, month, day, 0, 0, 0, 0, time.UTC),
		Content:    digest.Content, Highlights: highlights, CreatedAt: now,
	}
	if err := s.digests.Create(ctx, &record); err != nil {
		return BookmarkDigest{}, err
	}
	return BookmarkDigest{DigestDate: today, Content: digest.Content, Highlights: digest.Highlights}, nil
}

func localBookmarkDigest(recent []model.Bookmark) ai.DailyDigest {
	if len(recent) == 0 {
		return ai.DailyDigest{Content: "过去 7 天没有新增收藏。可以从现有分组里回顾资料。", Highlights: []string{}}
	}
	purposes := make(map[model.Purpose]bool)
	highlights := make([]string, 0, 3)
	for _, row := range recent {
		purposes[row.Purpose] = true
		if len(highlights) < 3 {
			highlights = append(highlights, "回顾《"+bookmarkTitle(row.Title, row.Domain)+"》")
		}
	}
	return ai.DailyDigest{
		Content:    fmt.Sprintf("过去 7 天新增 %d 项收藏，分布在 %d 个用途。可以从最近收藏的资料开始回顾。", len(recent), len(purposes)),
		Highlights: highlights,
	}
}
