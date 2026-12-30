package repo

import (
	"context"
	_ "embed"
	"fmt"

	"gorm.io/gorm"
)

//go:embed bookmark_categories.sql
var bookmarkCategoryMigration string

func MigrateBookmarks(ctx context.Context, db *gorm.DB) error {
	if err := db.WithContext(ctx).Exec(bookmarkCategoryMigration).Error; err != nil {
		return fmt.Errorf("migrate bookmarks: %w", err)
	}
	return nil
}
