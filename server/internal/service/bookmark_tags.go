package service

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/luo6667/fantasy-hub/server/internal/model"
	"github.com/luo6667/fantasy-hub/server/internal/repo"
)

type BookmarkTagView struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

func normalizeTags(input []string) []string {
	tags := make([]string, 0, len(input))
	for _, raw := range input {
		name := strings.TrimSpace(raw)
		if name != "" && !slices.Contains(tags, name) {
			tags = append(tags, name)
		}
	}
	return tags
}

func (s *BookmarkService) Tags(ctx context.Context) ([]BookmarkTagView, error) {
	catalog, err := s.repos.BookmarkTags.List(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := s.rows.List(ctx)
	if err != nil {
		return nil, err
	}
	counts := make(map[string]int, len(catalog))
	for _, tag := range catalog {
		counts[tag.Name] = 0
	}
	for _, row := range rows {
		for _, name := range normalizeTags(row.Tags) {
			counts[name]++
		}
	}
	tags := make([]BookmarkTagView, 0, len(counts))
	for name, count := range counts {
		tags = append(tags, BookmarkTagView{Name: name, Count: count})
	}
	slices.SortFunc(tags, func(a, b BookmarkTagView) int { return strings.Compare(a.Name, b.Name) })
	return tags, nil
}

func (s *BookmarkService) SaveTag(ctx context.Context, previous, name string) error {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 80 {
		return fmt.Errorf("%w: 标签名称须为 1 到 80 个字符", ErrInvalidInput)
	}
	return s.changeTag(ctx, strings.TrimSpace(previous), name)
}

func (s *BookmarkService) DeleteTag(ctx context.Context, name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("%w: 请选择标签", ErrInvalidInput)
	}
	return s.changeTag(ctx, name, "")
}

func (s *BookmarkService) changeTag(ctx context.Context, previous, name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.repos.Transact(ctx, func(tx *repo.Repositories) error {
		catalog, err := tx.BookmarkTags.List(ctx)
		if err != nil {
			return err
		}
		catalogByName := make(map[string]model.BookmarkTag, len(catalog))
		for _, tag := range catalog {
			catalogByName[tag.Name] = tag
		}
		rows, err := tx.Bookmarks.List(ctx)
		if err != nil {
			return err
		}
		old, stored := catalogByName[previous]
		exists := stored
		_, nameTaken := catalogByName[name]
		for _, row := range rows {
			tags := normalizeTags(row.Tags)
			exists = exists || slices.Contains(tags, previous)
			nameTaken = nameTaken || slices.Contains(tags, name)
		}
		if previous != "" && !exists {
			return repo.ErrNotFound
		}
		if name != "" && name != previous && nameTaken {
			return fmt.Errorf("%w: 标签名称已存在", ErrInvalidInput)
		}
		if previous != "" && previous == name {
			return nil
		}
		for _, row := range rows {
			if !slices.Contains(normalizeTags(row.Tags), previous) {
				continue
			}
			// Read the latest row under lock so enrichment updates are preserved.
			current, err := tx.Bookmarks.Get(ctx, row.ID)
			if err != nil {
				return err
			}
			for i, tag := range current.Tags {
				if strings.TrimSpace(tag) == previous {
					current.Tags[i] = name
				}
			}
			current.Tags = normalizeTags(current.Tags)
			if err := tx.Bookmarks.Update(ctx, current); err != nil {
				return err
			}
		}
		if stored {
			if err := tx.BookmarkTags.Delete(ctx, old.ID); err != nil {
				return err
			}
		}
		if name != "" {
			return tx.BookmarkTags.Create(ctx, &model.BookmarkTag{Name: name})
		}
		return nil
	})
}
