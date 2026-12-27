package repo_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/luo6667/fantasy-hub/server/internal/model"
	"github.com/luo6667/fantasy-hub/server/internal/repo"
	"github.com/pgvector/pgvector-go"
)

func TestMemoryRepositoryCRUD(t *testing.T) {
	ctx := context.Background()
	bookmarks := repo.NewMemory().Bookmarks
	bookmark := model.Bookmark{URL: "https://example.org", Tags: []string{"Go"}}

	if err := bookmarks.Create(ctx, &bookmark); err != nil {
		t.Fatal(err)
	}
	if bookmark.ID == uuid.Nil {
		t.Fatal("Create did not assign an ID")
	}
	if err := bookmarks.Create(ctx, &bookmark); !errors.Is(err, repo.ErrConflict) {
		t.Fatalf("duplicate ID returned %v, want ErrConflict", err)
	}
	bookmark.Tags[0] = "changed outside repository"
	got, err := bookmarks.Get(ctx, bookmark.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Tags) != 1 || got.Tags[0] != "Go" {
		t.Fatalf("stored tags = %v, want [Go]", got.Tags)
	}

	got.Title = "Updated"
	if err := bookmarks.Update(ctx, got); err != nil {
		t.Fatal(err)
	}
	results, err := bookmarks.List(ctx)
	if err != nil || len(results) != 1 || results[0].Title != "Updated" {
		t.Fatalf("List = %+v, %v, want the updated record", results, err)
	}
	if err := bookmarks.Delete(ctx, bookmark.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := bookmarks.Get(ctx, bookmark.ID); !errors.Is(err, repo.ErrNotFound) {
		t.Fatalf("deleted ID returned %v, want ErrNotFound", err)
	}
	if err := bookmarks.Update(ctx, got); !errors.Is(err, repo.ErrNotFound) {
		t.Fatalf("Update of deleted ID returned %v, want ErrNotFound", err)
	}
}

func TestMemoryChunkKeepsIndependentSnapshots(t *testing.T) {
	ctx := context.Background()
	chunks := repo.NewMemory().Chunks
	values := make([]float32, 1024)
	values[0] = 1.25
	page := 4
	chunk := model.KBChunk{
		DocID:     uuid.New(),
		PageNo:    &page,
		Embedding: pgvector.NewVector(values),
		Metadata:  json.RawMessage(`{"source":"pdf"}`),
	}
	if err := chunks.Create(ctx, &chunk); err != nil {
		t.Fatal(err)
	}
	got, err := chunks.Get(ctx, chunk.ID)
	if err != nil {
		t.Fatal(err)
	}
	got.Embedding.Slice()[0] = -7
	*got.PageNo = 99
	got.Metadata[0] = ' '
	again, err := chunks.Get(ctx, chunk.ID)
	if err != nil {
		t.Fatal(err)
	}
	if v := again.Embedding.Slice(); len(v) != 1024 || v[0] != 1.25 {
		t.Fatal("stored embedding changed after reading it")
	}
	if again.PageNo == nil || *again.PageNo != 4 || string(again.Metadata) != `{"source":"pdf"}` {
		t.Fatalf("stored page/metadata changed after reading: %+v / %s", again.PageNo, again.Metadata)
	}
}

func TestMemoryHonorsCancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	jobs := repo.NewMemory().JobRuns
	run := model.JobRun{ID: uuid.New(), JobType: "pr.sync", Status: model.JobStatusQueued}
	if err := jobs.Create(ctx, &run); !errors.Is(err, context.Canceled) {
		t.Fatalf("Create with cancelled context returned %v", err)
	}
	if _, err := jobs.Get(context.Background(), run.ID); !errors.Is(err, repo.ErrNotFound) {
		t.Fatalf("cancelled Create persisted a record: %v", err)
	}
}
