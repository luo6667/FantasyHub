package repo

import (
	"context"
	"math"
	"slices"
	"strings"
	"unicode"

	"github.com/google/uuid"
	"github.com/luo6667/fantasy-hub/server/internal/ai"
	"github.com/luo6667/fantasy-hub/server/internal/model"
	"github.com/pgvector/pgvector-go"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type MemoryKnowledgeRetriever struct {
	Repositories   *Repositories
	EmbeddingModel string
}

type scoredChunk struct {
	chunk ai.RetrievedChunk
	score float64
}

func (r MemoryKnowledgeRetriever) VectorSearch(ctx context.Context, vector []float32, selected []uuid.UUID, limit int) ([]ai.RetrievedChunk, error) {
	return r.search(ctx, selected, limit, func(chunk model.KBChunk) (float64, bool) {
		if r.EmbeddingModel != "" && chunk.EmbeddingModel != r.EmbeddingModel {
			return 0, false
		}
		return cosineSimilarity(vector, chunk.Embedding.Slice())
	})
}

func (r MemoryKnowledgeRetriever) KeywordSearch(ctx context.Context, question string, selected []uuid.UUID, limit int) ([]ai.RetrievedChunk, error) {
	needle := trigrams(question)
	return r.search(ctx, selected, limit, func(chunk model.KBChunk) (float64, bool) {
		candidate := trigrams(chunk.Content)
		common := 0
		for gram := range needle {
			if candidate[gram] {
				common++
			}
		}
		if common == 0 {
			return 0, false
		}
		return float64(common) / float64(len(needle)+len(candidate)-common), true
	})
}

func (r MemoryKnowledgeRetriever) search(ctx context.Context, selected []uuid.UUID, limit int, score func(model.KBChunk) (float64, bool)) ([]ai.RetrievedChunk, error) {
	result := make([]ai.RetrievedChunk, 0)
	if limit < 1 {
		return result, nil
	}
	docs, err := r.Repositories.Documents.List(ctx)
	if err != nil {
		return nil, err
	}
	ready := make(map[uuid.UUID]model.KBDocument)
	for _, doc := range docs {
		if doc.Status == model.DocStatusReady && (len(selected) == 0 || slices.Contains(selected, doc.ID)) {
			ready[doc.ID] = doc
		}
	}
	if len(ready) == 0 {
		return result, nil
	}
	rows, err := r.Repositories.Chunks.List(ctx)
	if err != nil {
		return nil, err
	}
	var ranked []scoredChunk
	for _, row := range rows {
		doc, exists := ready[row.DocID]
		if !exists || row.EmbeddingModel != doc.EmbeddingModel {
			continue
		}
		if value, ok := score(row); ok {
			ranked = append(ranked, scoredChunk{
				chunk: ai.RetrievedChunk{ChunkID: row.ID, DocID: doc.ID, DocTitle: doc.Title, HeadingPath: row.HeadingPath, PageNo: row.PageNo, Content: row.Content},
				score: value,
			})
		}
	}
	slices.SortStableFunc(ranked, func(a, b scoredChunk) int {
		if a.score > b.score {
			return -1
		}
		if a.score < b.score {
			return 1
		}
		return 0
	})
	for _, hit := range ranked[:min(limit, len(ranked))] {
		result = append(result, hit.chunk)
	}
	return result, nil
}

func cosineSimilarity(query, candidate []float32) (float64, bool) {
	if len(query) != len(candidate) || len(query) == 0 {
		return 0, false
	}
	var magnitudeQuery, magnitudeCandidate, dot float64
	for i, value := range query {
		a, b := float64(value), float64(candidate[i])
		magnitudeQuery += a * a
		magnitudeCandidate += b * b
		dot += a * b
	}
	if magnitudeQuery == 0 || magnitudeCandidate == 0 {
		return 0, false
	}
	result := dot / math.Sqrt(magnitudeQuery*magnitudeCandidate)
	return result, !math.IsNaN(result) && !math.IsInf(result, 0)
}

func trigrams(text string) map[string]bool {
	out := make(map[string]bool)
	text = strings.ToLower(text)
	for _, word := range strings.FieldsFunc(text, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		padded := []rune("  " + word + " ")
		for i := 0; i+3 <= len(padded); i++ {
			out[string(padded[i:i+3])] = true
		}
	}
	return out
}

type PostgresKnowledgeRetriever struct {
	DB             *gorm.DB
	EmbeddingModel string
}

var (
	_ ai.HybridRetriever = MemoryKnowledgeRetriever{}
	_ ai.HybridRetriever = PostgresKnowledgeRetriever{}
)

func (r PostgresKnowledgeRetriever) query(ctx context.Context, selected []uuid.UUID) *gorm.DB {
	query := r.DB.WithContext(ctx).Table("kb_chunks AS c").
		Select("c.id AS chunk_id, d.id AS doc_id, d.title AS doc_title, c.heading_path, c.page_no, c.content").
		Joins("JOIN kb_documents AS d ON d.id = c.doc_id AND d.embedding_model = c.embedding_model").
		Where("d.status = ?", model.DocStatusReady)
	if len(selected) > 0 {
		query = query.Where("c.doc_id IN ?", selected)
	}
	return query
}

func (r PostgresKnowledgeRetriever) VectorSearch(ctx context.Context, vector []float32, selected []uuid.UUID, limit int) ([]ai.RetrievedChunk, error) {
	result := make([]ai.RetrievedChunk, 0)
	if limit < 1 {
		return result, nil
	}
	q := r.query(ctx, selected)
	if r.EmbeddingModel != "" {
		q = q.Where("c.embedding_model = ?", r.EmbeddingModel)
	}
	err := q.Clauses(clause.OrderBy{Expression: clause.Expr{SQL: "c.embedding <=> ?", Vars: []any{pgvector.NewVector(vector)}}}).
		Limit(limit).Scan(&result).Error
	return result, err
}

func (r PostgresKnowledgeRetriever) KeywordSearch(ctx context.Context, question string, selected []uuid.UUID, limit int) ([]ai.RetrievedChunk, error) {
	result := make([]ai.RetrievedChunk, 0)
	if limit < 1 || strings.TrimSpace(question) == "" {
		return result, nil
	}
	literal := strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(question)
	err := r.query(ctx, selected).
		Where("(c.content % ? OR c.content ILIKE ? ESCAPE '!')", question, "%"+literal+"%").
		Clauses(clause.OrderBy{Expression: clause.Expr{SQL: "similarity(c.content, ?) DESC, c.id", Vars: []any{question}}}).
		Limit(limit).Scan(&result).Error
	return result, err
}
