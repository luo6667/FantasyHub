package ai_test

import (
	"math"
	"testing"

	"github.com/google/uuid"
	"github.com/luo6667/fantasy-hub/server/internal/ai"
)

func TestFuseRRFUsesOneBasedRanksAndOneContributionPerSource(t *testing.T) {
	a, b, c := chunkID(1), chunkID(2), chunkID(3)
	got := ai.FuseRRF([]uuid.UUID{a, a, b}, []uuid.UUID{b, c})
	want := []ai.FusedChunk{
		{ChunkID: b, Score: 1.0/63 + 1.0/61},
		{ChunkID: a, Score: 1.0 / 61},
		{ChunkID: c, Score: 1.0 / 62},
	}
	if len(got) != len(want) {
		t.Fatalf("RRF produced %d hits, want %d", len(got), len(want))
	}
	for i, expected := range want {
		if got[i].ChunkID != expected.ChunkID || math.Abs(got[i].Score-expected.Score) > 1e-12 {
			t.Errorf("hit %d = %+v, want %+v", i, got[i], expected)
		}
	}
}

func TestFuseRRFLimitsRecallAndBreaksTiesByChunkID(t *testing.T) {
	vector := make([]uuid.UUID, 21)
	for i := range vector {
		vector[i] = chunkID(byte(i + 1))
	}
	keyword := []uuid.UUID{chunkID(21), chunkID(20)}
	got := ai.FuseRRF(vector, keyword)
	if len(got) != 12 {
		t.Fatalf("RRF produced %d hits, want 12", len(got))
	}
	if got[0].ChunkID != chunkID(20) || got[1].ChunkID != chunkID(1) || got[2].ChunkID != chunkID(21) {
		t.Fatalf("top three RRF hits = %+v, want 20, 1, 21", got[:3])
	}
	if math.Abs(got[2].Score-1.0/61) > 1e-12 {
		t.Errorf("21st vector hit contributed a score: %+v", got[2])
	}
	if got := ai.FuseRRF(nil, nil); len(got) != 0 {
		t.Errorf("empty recall produced %+v", got)
	}
}

func chunkID(n byte) uuid.UUID {
	return uuid.UUID{15: n}
}
