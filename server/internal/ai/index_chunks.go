package ai

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/luo6667/fantasy-hub/server/internal/model"
	"github.com/pgvector/pgvector-go"
)

// PrepareDocumentChunks returns rows ready for a transactional index update.
func PrepareDocumentChunks(ctx context.Context, vectors Vectorizer, docID uuid.UUID, embeddingModel, markdown string) ([]model.KBChunk, error) {
	if vectors == nil || docID == uuid.Nil || strings.TrimSpace(embeddingModel) == "" {
		return nil, errors.New("indexing requires a document ID and an embedding model")
	}
	split := SplitMarkdown(markdown)
	rows := make([]model.KBChunk, 0, len(split))
	if len(split) == 0 {
		return rows, nil
	}
	texts := make([]string, len(split))
	for i, chunk := range split {
		texts[i] = chunk.Content
	}
	embeddings, err := vectors.Embed(ctx, texts)
	if err != nil {
		return nil, err
	}
	if len(embeddings) != len(split) {
		return nil, fmt.Errorf("%w: one vector per chunk is required", ErrUpstream)
	}
	for i, chunk := range split {
		if len(embeddings[i]) != EmbeddingDimension {
			return nil, fmt.Errorf("%w: invalid document embedding dimension", ErrUpstream)
		}
		rows = append(rows, model.KBChunk{
			DocID: docID, ChunkIndex: i, HeadingPath: chunk.HeadingPath, PageNo: chunk.PageNo,
			Content: chunk.Content, TokenCount: chunk.TokenCount, EmbeddingModel: embeddingModel,
			Embedding: pgvector.NewVector(embeddings[i]),
		})
	}
	return rows, nil
}
