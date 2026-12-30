package repo_test

import (
	"bytes"
	"context"
	"errors"
	"log"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/luo6667/fantasy-hub/server/internal/model"
	"github.com/luo6667/fantasy-hub/server/internal/repo"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestPostgresRepositoryUpdateUsesIDAndPersistsZeroValues(t *testing.T) {
	var sqlLog bytes.Buffer
	db, err := gorm.Open(postgres.Open("postgres://test:test@invalid.invalid/test"), &gorm.Config{
		DryRun: true, DisableAutomaticPing: true, SkipDefaultTransaction: true,
		Logger: logger.New(log.New(&sqlLog, "", 0), logger.Config{LogLevel: logger.Info}),
	})
	if err != nil {
		t.Fatal(err)
	}
	id := uuid.New()
	repositories := repo.NewPostgres(db)
	row := model.Bookmark{ID: id, Title: "", Tags: []string{}}
	if err := repositories.Bookmarks.Update(context.Background(), row); !errors.Is(err, repo.ErrNotFound) {
		t.Fatalf("dry-run update returned %v", err)
	}
	sql := sqlLog.String()
	if !strings.Contains(sql, `UPDATE "bookmarks" SET`) ||
		!strings.Contains(sql, `"title"=''`) ||
		!strings.Contains(sql, `WHERE "id" = '`+id.String()+`'`) ||
		strings.Contains(sql, `SET "id"=`) {
		t.Fatalf("unexpected bookmark update query: %s", sql)
	}
}
