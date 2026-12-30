package repo

import (
	"context"
	_ "embed"

	"gorm.io/gorm"
)

//go:embed review_documents.sql
var reviewDocumentsSQL string

// MigrateReviewDocuments replaces the obsolete demo data once, independently
// of the container image used for subsequent starts.
func MigrateReviewDocuments(ctx context.Context, db *gorm.DB) error {
	return db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT pg_advisory_xact_lock(60263827)").Error; err != nil {
			return err
		}
		if !tx.Migrator().HasTable("review_documents") {
			return tx.Exec(reviewDocumentsSQL).Error
		}
		return tx.Exec("ALTER TABLE review_documents ADD COLUMN IF NOT EXISTS categories JSONB NOT NULL DEFAULT '[]'::jsonb").Error
	})
}
