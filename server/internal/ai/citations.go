package ai

import (
	"regexp"
	"strconv"

	"github.com/luo6667/fantasy-hub/server/internal/model"
)

var numberedCitation = regexp.MustCompile(`\[([0-9]+)\]`)

type CitationVerification struct {
	CitationTotal    int `json:"citation_total"`
	CitationVerified int `json:"citation_verified"`
}

// VerifyCitations counts each citation occurrence, including repeated numbers.
func VerifyCitations(answer string, citations []model.Citation) CitationVerification {
	available := make(map[int]struct{}, len(citations))
	for _, citation := range citations {
		if citation.Num > 0 {
			available[citation.Num] = struct{}{}
		}
	}

	matches := numberedCitation.FindAllStringSubmatch(answer, -1)
	result := CitationVerification{CitationTotal: len(matches)}
	for _, match := range matches {
		number, err := strconv.Atoi(match[1])
		if err != nil {
			continue
		}
		if _, ok := available[number]; ok {
			result.CitationVerified++
		}
	}
	return result
}
