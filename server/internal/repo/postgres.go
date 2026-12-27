package repo

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"

	"github.com/google/uuid"
	"github.com/luo6667/fantasy-hub/server/internal/config"
	"github.com/luo6667/fantasy-hub/server/internal/model"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func OpenPostgres(ctx context.Context, cfg config.Postgres) (*gorm.DB, *sql.DB, error) {
	dsn := url.URL{
		Scheme: "postgres", Host: net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port)),
		Path: "/" + cfg.Database, User: url.UserPassword(cfg.User, cfg.Password),
		RawQuery: url.Values{"sslmode": {cfg.SSLMode}, "connect_timeout": {"5"}}.Encode(),
	}
	db, err := gorm.Open(postgres.Open(dsn.String()), &gorm.Config{DisableAutomaticPing: true, TranslateError: true})
	if err != nil {
		return nil, nil, errors.New("initialize PostgreSQL driver")
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil, nil, fmt.Errorf("open PostgreSQL pool: %w", err)
	}
	if err := sqlDB.PingContext(ctx); err != nil {
		_ = sqlDB.Close()
		return nil, nil, errors.New("PostgreSQL is unavailable or rejected the connection")
	}
	return db, sqlDB, nil
}

func NewPostgres(db *gorm.DB) *Repositories {
	return postgresRepositories(db, false)
}

func postgresRepositories(db *gorm.DB, inTransaction bool) *Repositories {
	return &Repositories{
		Transact: func(ctx context.Context, work func(*Repositories) error) error {
			return db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
				return work(postgresRepositories(tx, true))
			})
		},
		Bookmarks:       postgresRows[model.Bookmark]{db, inTransaction},
		BookmarkDigests: postgresRows[model.BookmarkDailyDigest]{db, inTransaction},
		Documents:       postgresRows[model.KBDocument]{db, inTransaction},
		RSSFeeds:        postgresRows[model.KBRSSFeed]{db, inTransaction},
		Chunks:          postgresChunks{postgresRows[model.KBChunk]{db, inTransaction}},
		Conversations:   postgresRows[model.KBConversation]{db, inTransaction},
		Messages:        postgresRows[model.KBMessage]{db, inTransaction},
		Reports:         postgresRows[model.WeeklyReport]{db, inTransaction},
		PullRequests:    postgresRows[model.GitHubPR]{db, inTransaction},
		ReviewCards:     postgresRows[model.ReviewCard]{db, inTransaction},
		ReviewLogs:      postgresRows[model.ReviewLog]{db, inTransaction},
		JobRuns:         postgresRows[model.JobRun]{db, inTransaction},
	}
}

type postgresRows[T any] struct {
	db        *gorm.DB
	lockOnGet bool
}

func (r postgresRows[T]) Create(ctx context.Context, row *T) error {
	if row == nil {
		return ErrInvalidRecord
	}
	return translateDBError(r.db.WithContext(ctx).Omit(clause.Associations).Create(row).Error)
}

func (r postgresRows[T]) Get(ctx context.Context, id uuid.UUID) (T, error) {
	var row T
	query := r.db.WithContext(ctx).Where("id = ?", id)
	if r.lockOnGet {
		query = query.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	err := query.Take(&row).Error
	return row, translateDBError(err)
}

func (r postgresRows[T]) List(ctx context.Context) ([]T, error) {
	rows := make([]T, 0)
	err := r.db.WithContext(ctx).Order("id ASC").Find(&rows).Error
	return rows, translateDBError(err)
}

func (r postgresRows[T]) Update(ctx context.Context, row T) error {
	res := r.db.WithContext(ctx).Model(&row).Select("*").Omit("ID", clause.Associations).UpdateColumns(&row)
	return changedRow(res)
}

func (r postgresRows[T]) Delete(ctx context.Context, id uuid.UUID) error {
	return changedRow(r.db.WithContext(ctx).Where("id = ?", id).Delete(new(T)))
}

func changedRow(res *gorm.DB) error {
	if res.Error != nil {
		return translateDBError(res.Error)
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

func translateDBError(err error) error {
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		return ErrNotFound
	case errors.Is(err, gorm.ErrDuplicatedKey):
		return ErrConflict
	default:
		return err
	}
}

type postgresChunks struct{ postgresRows[model.KBChunk] }

func (r postgresChunks) ForDocument(ctx context.Context, id uuid.UUID, index *int, limit int) ([]model.KBChunk, error) {
	var rows []model.KBChunk
	q := r.db.WithContext(ctx).Select("id,doc_id,chunk_index,heading_path,page_no,content").Where("doc_id = ?", id).Order("chunk_index ASC")
	if index != nil {
		q = q.Where("chunk_index BETWEEN ? AND ?", *index-1, *index+1)
	}
	if limit > 0 {
		q = q.Limit(limit)
	}
	err := q.Find(&rows).Error
	return rows, err
}
