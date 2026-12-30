package repo_test

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/luo6667/fantasy-hub/server/internal/model"
	"github.com/luo6667/fantasy-hub/server/internal/repo"
	"github.com/luo6667/fantasy-hub/server/internal/service"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestPostgresListPagesAndReviewRounds(t *testing.T) {
	dsn := os.Getenv("ZSK_PAGINATION_TEST_DSN")
	if dsn == "" {
		t.Skip("ZSK_PAGINATION_TEST_DSN is unset")
	}
	ctx := context.Background()
	db := testPaginationDatabase(t, dsn)
	exec := func(sql string, args ...any) { t.Helper(); requirePageQuery(t, db.Exec(sql, args...).Error) }
	exec(`INSERT INTO review_documents (id, title, categories, source_type, file_path, file_size_bytes, status, updated_at)
		SELECT lpad(to_hex(n), 32, '0')::uuid, 'Source ' || n,
		    CASE WHEN n % 2 = 0 THEN '["backend"]'::jsonb ELSE '["frontend"]'::jsonb END,
		    'markdown', 'fixture.md', 32, 'ready', now() - n * interval '1 minute'
		FROM generate_series(1, 50) n`)
	exec(`INSERT INTO review_chunks (id, doc_id, chunk_index, content)
		SELECT lpad(to_hex(n+3000), 32, '0')::uuid, lpad(to_hex(50), 32, '0')::uuid, n, 'passage'
		FROM generate_series(0, 1) n`)
	exec(`INSERT INTO review_cards (id, doc_id, chunk_id, question, answer, mastery_state, next_review_at)
		SELECT lpad(to_hex(n+1000), 32, '0')::uuid, lpad(to_hex(1+(n-1)/20), 32, '0')::uuid,
		    CASE WHEN n >= 981 THEN lpad(to_hex(3000+(n%2)), 32, '0')::uuid END,
		    CASE WHEN n = 1000 THEN 'last question %_ literal' ELSE 'Question ' || n END, 'Answer ' || n,
		    CASE WHEN n % 2 = 0 THEN 'learning' ELSE 'new' END, now() - interval '1 day'
		FROM generate_series(1,1000) n`)
	exec(`INSERT INTO bookmarks (url, url_hash, purpose, title, tags, updated_at)
		SELECT 'https://example.com/' || n, encode(digest('https://example.com/' || n, 'sha256'), 'hex'),
		    'reference', 'Bookmark ' || n, to_jsonb(ARRAY['common', 'tag-' || n]), now() - n * interval '1 minute'
		FROM generate_series(1,80) n`)
	exec(`INSERT INTO bookmark_tags (name) VALUES ('unused')`)
	exec(`INSERT INTO weekly_reports (issue_key, issue_no, period_start, period_end, status, trending_repos, recommendations)
		SELECT '2026-W' || lpad(n::text, 2, '0'), n, '2026-01-01', '2026-01-07', 'ready',
		'[{"name":"First","lang":"Go","delta_stars":100,"tags":["misc"]},{"name":"Last %_","lang":"Rust","delta_stars":30,"tags":["AI agent"]}]',
		'[{"title":"Saved %_","url":"https://example.com/80"}]'
		FROM generate_series(1,10) n`)

	repositories := repo.NewPostgres(db)
	pages := repositories.Pages
	txTime := time.Now()
	page := repo.PageRequest{Number: 1, Size: 16}
	doc := uuid.MustParse("00000000-0000-0000-0000-000000000032")
	last := uuid.MustParse("00000000-0000-0000-0000-0000000007d0")

	t.Run("database pages, focus and literal search", func(t *testing.T) {
		bookmarks, err := pages.BookmarkPage(ctx, "reference", 0, page)
		requirePageQuery(t, err)
		if bookmarks.Total != 80 || len(bookmarks.Items) != 16 || bookmarks.Items[0].Title != "Bookmark 1" {
			t.Fatalf("unexpected bookmarks: %+v", bookmarks)
		}
		preview, err := pages.BookmarkPreviews(ctx, "", "", 3)
		requirePageQuery(t, err)
		if len(preview) != 3 {
			t.Fatalf("preview items: %d", len(preview))
		}
		tags, err := pages.BookmarkTagPage(ctx, repo.PageRequest{Number: 1, Size: 16, Search: "tag-80"})
		requirePageQuery(t, err)
		if tags.Total != 1 || tags.Items[0].Count != 1 {
			t.Fatalf("unexpected tags: %+v", tags)
		}

		sources, err := pages.ReviewSources(ctx, repo.ReviewSelection{Filter: "learning", Categories: []string{"backend"}, Search: "%_", Now: txTime}, page)
		requirePageQuery(t, err)
		if sources.Total != 1 || sources.Items[0].ID != doc || sources.Items[0].LearningCount != 10 ||
			!slices.Equal(sources.Items[0].Categories, []string{"backend"}) {
			t.Fatalf("unexpected sources: %+v", sources)
		}
		sources, err = pages.ReviewSources(ctx, repo.ReviewSelection{Now: txTime}, repo.PageRequest{Number: 1, Size: 16, Focus: doc.String()})
		requirePageQuery(t, err)
		if sources.Total != 50 || sources.Page != 4 || len(sources.Items) != 2 || sources.Items[1].ID != doc {
			t.Fatalf("unexpected source focus: %+v", sources)
		}
		detail, err := pages.ReviewSource(ctx, doc, txTime)
		requirePageQuery(t, err)
		if detail.CardCount != 20 || detail.DueCount != 20 {
			t.Fatalf("unexpected detail: %+v", detail)
		}
		points, err := pages.ReviewPoints(ctx, doc, page)
		requirePageQuery(t, err)
		if points.Total != 20 || points.Items[0].ID != uuid.MustParse("00000000-0000-0000-0000-0000000007be") {
			t.Fatalf("unexpected points order: %+v", points)
		}
		summary, err := repositories.ReviewSummaryPage(ctx, "%_", true, 1, 16)
		requirePageQuery(t, err)
		if summary.Total != 1 || summary.Items[0].ID != last || summary.Items[0].SourceTitle != "Source 50" {
			t.Fatalf("unexpected summary: %+v", summary)
		}
		stats, err := pages.ReviewStats(ctx, txTime, txTime.Add(-time.Hour), txTime.Add(time.Hour))
		requirePageQuery(t, err)
		if len(stats.States) != 2 || stats.States[0].Total != 500 {
			t.Fatalf("unexpected stats: %+v", stats)
		}

		reports := service.NewReportService(repositories, nil, nil, time.Now)
		archive, _, err := reports.Page(ctx, repo.PageRequest{Number: 1, Size: 2, Search: "10"})
		requirePageQuery(t, err)
		if archive.Total != 1 || archive.Items[0].IssueNo != 10 {
			t.Fatalf("unexpected archive: %+v", archive)
		}
		compact, _, err := reports.GetCompact(ctx, "2026-W10")
		requirePageQuery(t, err)
		if !compact.HasAIProjects || !slices.Equal(compact.ProjectLanguages, []string{"Go", "Rust"}) ||
			len(compact.TrendingRepos) != 0 || len(compact.Recommendations) != 0 {
			t.Fatalf("unexpected compact report: %+v", compact)
		}
		trends, _, err := reports.TrendPage(ctx, "2026-W10", "ai", repo.PageRequest{Number: 1, Size: 1, Search: "%_"})
		requirePageQuery(t, err)
		if trends.Total != 1 || trends.Items[0].Rank != 2 || trends.Items[0].Item.Name != "Last %_" {
			t.Fatalf("unexpected trends: %+v", trends)
		}
		recommendations, _, err := reports.RecommendationPage(ctx, "2026-W10", repo.PageRequest{Number: 9, Size: 1, Search: "%_"})
		requirePageQuery(t, err)
		if recommendations.Page != 1 || recommendations.Total != 1 || !recommendations.Items[0].IsBookmarked {
			t.Fatalf("unexpected recommendations: %+v", recommendations)
		}
	})

	t.Run("all cards across cursor batches and transactional rating", func(t *testing.T) {
		reviews := service.NewReviewService(repositories, time.Now)
		selection := repo.ReviewSelection{Filter: "all"}
		collect := func(order string) (service.ReviewRoundView, []uuid.UUID) {
			t.Helper()
			cursor := repo.ReviewRoundCursor{Limit: 16}
			first, err := reviews.Round(ctx, selection, cursor, order)
			requirePageQuery(t, err)
			if first.Total != 1000 || len(first.Items) != 16 || first.Before || !first.After {
				t.Fatalf("unexpected first batch: %+v", first)
			}
			cursor.RoundID = first.RoundID
			seen := make(map[uuid.UUID]bool)
			var ids []uuid.UUID
			for result := first; ; {
				for _, item := range result.Items {
					if seen[item.ID] || item.Position != len(ids)+1 {
						t.Fatalf("invalid cursor position: %+v", item)
					}
					seen[item.ID] = true
					ids = append(ids, item.ID)
				}
				if !result.After {
					break
				}
				cursor.Position = result.Items[len(result.Items)-1].Position
				result, err = reviews.Round(ctx, selection, cursor, order)
				requirePageQuery(t, err)
			}
			if len(ids) != 1000 {
				t.Fatalf("got %d cards", len(ids))
			}
			return first, ids
		}
		_, normal := collect("normal")
		first, random := collect("random")
		_, other := collect("random")
		if normal[len(normal)-1] != last || slices.Equal(normal, random) || slices.Equal(random, other) {
			t.Fatal("random or normal order is incorrect")
		}
		search, err := reviews.Round(ctx, repo.ReviewSelection{Search: "%_", Categories: []string{"backend"}}, repo.ReviewRoundCursor{Limit: 16}, "random")
		requirePageQuery(t, err)
		if search.Total != 1 || search.Items[0].ID != last || search.Items[0].SourceTitle != "Source 50" {
			t.Fatalf("unexpected search: %+v", search)
		}
		exec("INSERT INTO review_cards (doc_id, question, answer) VALUES (?, 'new between rounds', 'new')", doc)
		fresh, err := reviews.Round(ctx, selection, repo.ReviewRoundCursor{Limit: 16}, "normal")
		requirePageQuery(t, err)
		if fresh.Total != 1001 {
			t.Fatalf("new round has %d cards", fresh.Total)
		}
		_, err = reviews.RateInRound(ctx, random[0], model.ReviewRatingVague, first.RoundID)
		requirePageQuery(t, err)
		if _, err = reviews.RateInRound(ctx, random[0], model.ReviewRatingVague, first.RoundID); err != repo.ErrConflict {
			t.Fatalf("expected duplicate grade conflict, got %v", err)
		}
		requirePageQuery(t, reviews.DeleteCard(ctx, random[1]))
		batch, err := reviews.Round(ctx, selection, repo.ReviewRoundCursor{RoundID: first.RoundID, Position: 20, Limit: 16, Backward: true}, "random")
		requirePageQuery(t, err)
		if batch.Total != 998 || batch.Available != 1000 || batch.Completed != 1 || batch.Items[0].ID != random[3] || batch.Items[15].ID != random[18] {
			t.Fatalf("unexpected backwards cursor: %+v", batch)
		}
		stats, err := reviews.Stats(ctx)
		requirePageQuery(t, err)
		if stats.TodayProgress.ReviewedCount != 1 || len(stats.RecentReviews) != 1 || len(stats.ForgettingCurve) != 6 {
			t.Fatalf("unexpected review dashboard: %+v", stats)
		}
	})

	for _, query := range []string{
		`SELECT id, question FROM review_cards WHERE question ILIKE '%literal%' ORDER BY review_count DESC, id LIMIT 16`,
		`SELECT card_id FROM review_round_entries WHERE round_id = (SELECT id FROM review_rounds LIMIT 1)
		  AND NOT consumed AND position > 975 ORDER BY position LIMIT 16`,
		`SELECT id FROM review_documents d WHERE EXISTS (SELECT 1 FROM review_cards c WHERE c.doc_id = d.id AND
		  c.mastery_state = 'learning' AND c.question ILIKE '%literal%') ORDER BY updated_at DESC, id LIMIT 16`,
	} {
		var explain []string
		requirePageQuery(t, db.Raw("EXPLAIN (ANALYZE, BUFFERS) "+query).Scan(&explain).Error)
		t.Log(strings.Join(explain, "\n"))
	}
}

func testPaginationDatabase(t *testing.T, dsn string) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	requirePageQuery(t, err)
	pool, err := db.DB()
	requirePageQuery(t, err)
	t.Cleanup(func() { _ = pool.Close() })
	tx := db.Begin()
	requirePageQuery(t, tx.Error)
	t.Cleanup(func() { _ = tx.Rollback().Error })
	schema := fmt.Sprintf("paging_%s", strings.ReplaceAll(uuid.NewString(), "-", ""))
	requirePageQuery(t, tx.Exec("CREATE SCHEMA "+schema).Error)
	requirePageQuery(t, tx.Exec("SET LOCAL search_path TO "+schema+", public").Error)
	raw, err := os.ReadFile("../../../deploy/postgres/init.sql")
	requirePageQuery(t, err)
	sql := strings.Replace(string(raw), "BEGIN;", "", 1)
	sql = strings.TrimSuffix(strings.TrimSpace(sql), "COMMIT;")
	requirePageQuery(t, tx.Exec(sql).Error)
	requirePageQuery(t, repo.MigrateReviewDocuments(context.Background(), tx))
	return tx
}

func requirePageQuery(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
