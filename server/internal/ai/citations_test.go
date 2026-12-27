package ai_test

import (
	"testing"

	"github.com/luo6667/fantasy-hub/server/internal/ai"
	"github.com/luo6667/fantasy-hub/server/internal/model"
)

func TestVerifyCitationsCountsOccurrencesAgainstRetrievedNumbers(t *testing.T) {
	citations := []model.Citation{{Num: 1}, {Num: 3}}
	got := ai.VerifyCitations("正确 [1][3]，重复 [1]。缺失 [2]，越界 [0][999999999999999999999999]，普通文本 [注]。", citations)
	if got.CitationTotal != 6 || got.CitationVerified != 3 {
		t.Errorf("verification = %+v, want 3 of 6 citations verified", got)
	}
}

func TestVerifyCitationsHandlesEmptyAnswerOrRecall(t *testing.T) {
	if got := ai.VerifyCitations("没有引用", []model.Citation{{Num: 1}}); got.CitationTotal != 0 || got.CitationVerified != 0 {
		t.Errorf("answer without citations produced %+v", got)
	}
	if got := ai.VerifyCitations("未召回 [1]", nil); got.CitationTotal != 1 || got.CitationVerified != 0 {
		t.Errorf("empty recall produced %+v, want 0 of 1 verified", got)
	}
}
