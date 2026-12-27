package repo

import (
	"bytes"
	"context"
	"encoding/json"
	"maps"
	"slices"
	"sync"

	"github.com/google/uuid"
	"github.com/luo6667/fantasy-hub/server/internal/model"
)

// NewMemory creates isolated stores with atomic transactions. The row
// repositories preserve values and enforce ID uniqueness.
func NewMemory() *Repositories {
	return (&memoryDatabase{tables: make(map[string]map[uuid.UUID][]byte)}).repositories()
}

type memoryDatabase struct {
	mu     sync.RWMutex
	tables map[string]map[uuid.UUID][]byte
}

func (db *memoryDatabase) repositories() *Repositories {
	return &Repositories{
		Transact:        db.transact,
		Bookmarks:       newMemoryTable(db, "Bookmarks", func(row *model.Bookmark) *uuid.UUID { return &row.ID }),
		BookmarkDigests: newMemoryTable(db, "BookmarkDigests", func(row *model.BookmarkDailyDigest) *uuid.UUID { return &row.ID }),
		Documents:       newMemoryTable(db, "Documents", func(row *model.KBDocument) *uuid.UUID { return &row.ID }),
		RSSFeeds:        newMemoryTable(db, "RSSFeeds", func(row *model.KBRSSFeed) *uuid.UUID { return &row.ID }),
		Chunks:          memoryChunks{newMemoryTable(db, "Chunks", func(row *model.KBChunk) *uuid.UUID { return &row.ID })},
		Conversations:   newMemoryTable(db, "Conversations", func(row *model.KBConversation) *uuid.UUID { return &row.ID }),
		Messages:        newMemoryTable(db, "Messages", func(row *model.KBMessage) *uuid.UUID { return &row.ID }),
		Reports:         newMemoryTable(db, "Reports", func(row *model.WeeklyReport) *uuid.UUID { return &row.ID }),
		PullRequests:    newMemoryTable(db, "PullRequests", func(row *model.GitHubPR) *uuid.UUID { return &row.ID }),
		ReviewCards:     newMemoryTable(db, "ReviewCards", func(row *model.ReviewCard) *uuid.UUID { return &row.ID }),
		ReviewLogs:      newMemoryTable(db, "ReviewLogs", func(row *model.ReviewLog) *uuid.UUID { return &row.ID }),
		JobRuns:         newMemoryTable(db, "JobRuns", func(row *model.JobRun) *uuid.UUID { return &row.ID }),
	}
}

func (db *memoryDatabase) transact(ctx context.Context, work func(*Repositories) error) error {
	db.mu.Lock()
	defer db.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	staged := &memoryDatabase{tables: cloneTables(db.tables)}
	if err := work(staged.repositories()); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	staged.mu.RLock()
	db.tables = cloneTables(staged.tables)
	staged.mu.RUnlock()
	return nil
}

func cloneTables(tables map[string]map[uuid.UUID][]byte) map[string]map[uuid.UUID][]byte {
	cloned := make(map[string]map[uuid.UUID][]byte, len(tables))
	for name, rows := range tables {
		// Encoded row bytes are immutable.
		cloned[name] = maps.Clone(rows)
	}
	return cloned
}

type memoryTable[T any] struct {
	db   *memoryDatabase
	name string
	id   func(*T) *uuid.UUID
}

func newMemoryTable[T any](db *memoryDatabase, name string, id func(*T) *uuid.UUID) Repository[T] {
	if db.tables[name] == nil {
		db.tables[name] = make(map[uuid.UUID][]byte)
	}
	return &memoryTable[T]{db: db, name: name, id: id}
}

func (m *memoryTable[T]) Create(ctx context.Context, record *T) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if record == nil {
		return ErrInvalidRecord
	}
	row := *record
	id := *m.id(&row)
	if id == uuid.Nil {
		var err error
		id, err = uuid.NewRandom()
		if err != nil {
			return err
		}
		*m.id(&row) = id
	}
	data, err := json.Marshal(row)
	if err != nil {
		return err
	}

	m.db.mu.Lock()
	defer m.db.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	rows := m.db.tables[m.name]
	if _, exists := rows[id]; exists {
		return ErrConflict
	}
	rows[id] = data
	*m.id(record) = id
	return nil
}

func (m *memoryTable[T]) Get(ctx context.Context, id uuid.UUID) (T, error) {
	var row T
	if err := ctx.Err(); err != nil {
		return row, err
	}

	m.db.mu.RLock()
	data, exists := m.db.tables[m.name][id]
	m.db.mu.RUnlock()
	if !exists {
		return row, ErrNotFound
	}
	err := json.Unmarshal(data, &row)
	return row, err
}

func (m *memoryTable[T]) List(ctx context.Context) ([]T, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	m.db.mu.RLock()
	defer m.db.mu.RUnlock()
	table := m.db.tables[m.name]
	ids := make([]uuid.UUID, 0, len(table))
	for id := range table {
		ids = append(ids, id)
	}
	slices.SortFunc(ids, func(a, b uuid.UUID) int { return bytes.Compare(a[:], b[:]) })

	rows := make([]T, 0, len(ids))
	for _, id := range ids {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		var row T
		if err := json.Unmarshal(table[id], &row); err != nil {
			return nil, err
		}
		rows = append(rows, row)
	}
	return rows, nil
}

func (m *memoryTable[T]) Update(ctx context.Context, row T) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	id := *m.id(&row)
	data, err := json.Marshal(row)
	if err != nil {
		return err
	}

	m.db.mu.Lock()
	defer m.db.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	rows := m.db.tables[m.name]
	if _, exists := rows[id]; !exists {
		return ErrNotFound
	}
	rows[id] = data
	return nil
}

func (m *memoryTable[T]) Delete(ctx context.Context, id uuid.UUID) error {
	m.db.mu.Lock()
	defer m.db.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	rows := m.db.tables[m.name]
	if _, exists := rows[id]; !exists {
		return ErrNotFound
	}
	delete(rows, id)
	return nil
}

type memoryChunks struct{ Repository[model.KBChunk] }

func (r memoryChunks) ForDocument(ctx context.Context, id uuid.UUID, index *int, limit int) ([]model.KBChunk, error) {
	rows, err := r.List(ctx)
	if err != nil {
		return nil, err
	}
	rows = slices.DeleteFunc(rows, func(c model.KBChunk) bool {
		return c.DocID != id || index != nil && (c.ChunkIndex < *index-1 || c.ChunkIndex > *index+1)
	})
	slices.SortFunc(rows, func(a, b model.KBChunk) int { return a.ChunkIndex - b.ChunkIndex })
	if limit > 0 && len(rows) > limit {
		rows = rows[:limit]
	}
	return rows, nil
}
