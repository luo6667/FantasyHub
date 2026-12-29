package model_test

import (
	"testing"

	"github.com/luo6667/fantasy-hub/server/internal/model"
)

func TestAPIEnums(t *testing.T) {
	tests := []struct {
		name   string
		valid  []string
		bad    string
		accept func(string) bool
	}{
		{"purpose", []string{"learn", "use", "reference", "interview", "inspire", "tool"}, "learning",
			func(s string) bool { return model.Purpose(s).Valid() }},
		{"doc_status", []string{"pending", "parsing", "embedding", "ready", "failed"}, "indexed",
			func(s string) bool { return model.DocStatus(s).Valid() }},
		{"source_type", []string{"markdown", "pdf", "rss", "web"}, "md",
			func(s string) bool { return model.SourceType(s).Valid() }},
		{"review_rating", []string{"forgot", "vague", "remembered"}, "remember",
			func(s string) bool { return model.ReviewRating(s).Valid() }},
		{"mastery_state", []string{"new", "learning", "fading", "mastered"}, "ready",
			func(s string) bool { return model.MasteryState(s).Valid() }},
		{"pr_filter", []string{"all", "pending_review", "has_feedback", "ci_failed", "merged"}, "open",
			func(s string) bool { return model.PRFilter(s).Valid() }},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			for _, value := range test.valid {
				if !test.accept(value) {
					t.Errorf("rejected documented value %q", value)
				}
			}
			for _, value := range []string{"", "UNKNOWN", " " + test.valid[0], test.bad} {
				if test.accept(value) {
					t.Errorf("accepted unsupported value %q", value)
				}
			}
		})
	}
}
