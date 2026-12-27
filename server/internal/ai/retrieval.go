package ai

import (
	"bytes"
	"cmp"
	"slices"

	"github.com/google/uuid"
)

const (
	rrfRankConstant = 60
	recallLimit     = 20
	fusedLimit      = 12
)

type FusedChunk struct {
	ChunkID uuid.UUID
	Score   float64
}

// FuseRRF sums reciprocal ranks from the vector and keyword lists, ordered
// from best to worst. Only the first appearance in each source contributes.
func FuseRRF(vector, keyword []uuid.UUID) []FusedChunk {
	scores := make(map[uuid.UUID]float64)
	for _, ranked := range [][]uuid.UUID{vector, keyword} {
		seen := make(map[uuid.UUID]struct{})
		for index, id := range ranked[:min(recallLimit, len(ranked))] {
			if _, duplicate := seen[id]; duplicate || id == uuid.Nil {
				continue
			}
			seen[id] = struct{}{}
			scores[id] += 1 / float64(rrfRankConstant+index+1)
		}
	}

	hits := make([]FusedChunk, 0, len(scores))
	for id, score := range scores {
		hits = append(hits, FusedChunk{ChunkID: id, Score: score})
	}
	slices.SortFunc(hits, func(a, b FusedChunk) int {
		if scoreOrder := cmp.Compare(b.Score, a.Score); scoreOrder != 0 {
			return scoreOrder
		}
		return bytes.Compare(a.ChunkID[:], b.ChunkID[:])
	})
	return hits[:min(fusedLimit, len(hits))]
}
