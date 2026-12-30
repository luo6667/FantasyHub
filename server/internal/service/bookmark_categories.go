package service

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/luo6667/fantasy-hub/server/internal/model"
	"github.com/luo6667/fantasy-hub/server/internal/repo"
)

var bookmarkIcons = []string{"book", "rocket", "bookmark", "briefcase", "lightbulb", "wrench", "frontend", "backend", "database", "robot", "calendar", "star", "folder"}

type BookmarkCategoryInput struct {
	Name string `json:"name"`
	Icon string `json:"icon"`
}

type BookmarkCategoryView struct {
	Purpose model.Purpose `json:"purpose"`
	Name    string        `json:"name"`
	Icon    string        `json:"icon"`
}

func bookmarkCategoryView(category model.BookmarkCategory) BookmarkCategoryView {
	return BookmarkCategoryView{Purpose: category.Purpose, Name: category.Name, Icon: category.Icon}
}

func bookmarkCategories(ctx context.Context, repos *repo.Repositories) ([]model.BookmarkCategory, error) {
	categories, err := repos.BookmarkCategories.List(ctx)
	slices.SortStableFunc(categories, func(a, b model.BookmarkCategory) int {
		return a.Position - b.Position
	})
	return categories, err
}

func findBookmarkCategory(ctx context.Context, repos *repo.Repositories, purpose model.Purpose) (model.BookmarkCategory, error) {
	categories, err := repos.BookmarkCategories.List(ctx)
	if err != nil {
		return model.BookmarkCategory{}, err
	}
	for _, category := range categories {
		if category.Purpose == purpose {
			return category, nil
		}
	}
	return model.BookmarkCategory{}, fmt.Errorf("%w: select an existing bookmark category", ErrInvalidInput)
}

func (s *BookmarkService) SaveCategory(ctx context.Context, purpose model.Purpose, input BookmarkCategoryInput) (BookmarkCategoryView, error) {
	name := strings.TrimSpace(input.Name)
	if name == "" || utf8.RuneCountInString(name) > 40 || !slices.Contains(bookmarkIcons, input.Icon) {
		return BookmarkCategoryView{}, fmt.Errorf("%w: invalid category name or icon", ErrInvalidInput)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var category model.BookmarkCategory
	err := s.repos.Transact(ctx, func(tx *repo.Repositories) error {
		categories, err := bookmarkCategories(ctx, tx)
		if err != nil {
			return err
		}
		for _, item := range categories {
			if item.Purpose == purpose {
				category = item
			} else if strings.EqualFold(item.Name, name) {
				return fmt.Errorf("%w: category name already exists", ErrInvalidInput)
			}
		}
		category.Name, category.Icon = name, input.Icon
		if purpose != "" {
			if category.ID == uuid.Nil {
				return repo.ErrNotFound
			}
			return tx.BookmarkCategories.Update(ctx, category)
		}
		category.ID = uuid.New()
		category.Purpose = model.Purpose(category.ID.String())
		if len(categories) > 0 {
			category.Position = categories[len(categories)-1].Position + 1
		}
		return tx.BookmarkCategories.Create(ctx, &category)
	})
	return bookmarkCategoryView(category), err
}

func (s *BookmarkService) OrderCategories(ctx context.Context, order []model.Purpose) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.repos.Transact(ctx, func(tx *repo.Repositories) error {
		categories, err := tx.BookmarkCategories.List(ctx)
		if err != nil {
			return err
		}
		byPurpose := make(map[model.Purpose]model.BookmarkCategory, len(categories))
		for _, category := range categories {
			byPurpose[category.Purpose] = category
		}
		if len(order) != len(categories) {
			return fmt.Errorf("%w: order must include all categories", ErrInvalidInput)
		}
		for position, purpose := range order {
			category, ok := byPurpose[purpose]
			if !ok {
				return fmt.Errorf("%w: invalid category order", ErrInvalidInput)
			}
			delete(byPurpose, purpose)
			category.Position = position
			if err := tx.BookmarkCategories.Update(ctx, category); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *BookmarkService) DeleteCategory(ctx context.Context, purpose, target model.Purpose) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.repos.Transact(ctx, func(tx *repo.Repositories) error {
		category, err := findBookmarkCategory(ctx, tx, purpose)
		if err != nil {
			return err
		}
		categories, err := tx.BookmarkCategories.List(ctx)
		if err != nil {
			return err
		}
		if len(categories) < 2 || purpose == target {
			return fmt.Errorf("%w: keep at least one category and choose a different destination", ErrInvalidInput)
		}
		if target != "" {
			if _, err := findBookmarkCategory(ctx, tx, target); err != nil {
				return err
			}
		}
		rows, err := tx.Bookmarks.List(ctx)
		if err != nil {
			return err
		}
		for _, row := range rows {
			if row.Purpose != purpose {
				continue
			}
			if target == "" {
				return fmt.Errorf("%w: choose a destination for the bookmarks", ErrInvalidInput)
			}
			current, err := tx.Bookmarks.Get(ctx, row.ID)
			if err != nil {
				return err
			}
			current.Purpose = target
			if err := tx.Bookmarks.Update(ctx, current); err != nil {
				return err
			}
		}
		return tx.BookmarkCategories.Delete(ctx, category.ID)
	})
}
