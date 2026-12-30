package repo

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/luo6667/fantasy-hub/server/internal/model"
)

var (
	ErrNotFound      = errors.New("record not found")
	ErrConflict      = errors.New("record already exists")
	ErrInvalidRecord = errors.New("invalid record")
)

// Repository is the common row-level contract for persistence adapters.
// Create sets a missing ID on success. Update replaces an existing row.
// List returns rows in ascending UUID order, including an empty slice when empty.
type Repository[T any] interface {
	Create(context.Context, *T) error
	Get(context.Context, uuid.UUID) (T, error)
	List(context.Context) ([]T, error)
	Update(context.Context, T) error
	Delete(context.Context, uuid.UUID) error
}

type ChunkRepository interface {
	Repository[model.ReviewChunk]
	// ForDocument returns ordered source passages. An optional
	// index restricts the result to the source and its immediate neighbours.
	ForDocument(context.Context, uuid.UUID, *int, int) ([]model.ReviewChunk, error)
}
type Repositories struct {
	// Transact runs a repository operation atomically. Use the supplied
	// repositories for all reads and writes within the callback.
	Transact func(context.Context, func(*Repositories) error) error

	Bookmarks            Repository[model.Bookmark]
	BookmarkCategories   Repository[model.BookmarkCategory]
	BookmarkTags         Repository[model.BookmarkTag]
	EnsureBookmarkTags   func(context.Context, []string) error
	Documents            Repository[model.ReviewDocument]
	DeleteReviewDocument func(context.Context, uuid.UUID) (model.ReviewDocument, error)
	Chunks               ChunkRepository
	Reports              Repository[model.WeeklyReport]
	PullRequests         Repository[model.GitHubPR]
	ReviewCards          Repository[model.ReviewCard]
	ReviewSummaryPage    func(context.Context, string, bool, int, int) (ReviewSummaryPage, error)
	DeleteReviewCard     func(context.Context, uuid.UUID) error
	ReviewLogs           Repository[model.ReviewLog]
	JobRuns              Repository[model.JobRun]
}
