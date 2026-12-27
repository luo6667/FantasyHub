package service

import (
	"context"
	"math"
	"slices"
	"strings"
	"unicode"

	"github.com/google/uuid"
	"github.com/luo6667/fantasy-hub/server/internal/model"
)

type KnowledgeStats struct {
	QuestionCount    int              `json:"question_count"`
	CitedDocCount    int              `json:"cited_doc_count"`
	AvgLatencyMS     int              `json:"avg_latency_ms"`
	RelatedKeywords  []string         `json:"related_keywords"`
	RelatedDocuments []SearchDocument `json:"related_documents"`
}

func (s *KnowledgeService) Stats(ctx context.Context, id uuid.UUID) (KnowledgeStats, error) {
	out := KnowledgeStats{RelatedKeywords: []string{}, RelatedDocuments: []SearchDocument{}}
	if id == uuid.Nil {
		conversations, err := s.ListConversations(ctx)
		if err != nil {
			return out, err
		}
		if len(conversations) > 0 {
			id = conversations[0].ID
		}
	} else if _, err := s.repos.Conversations.Get(ctx, id); err != nil {
		return out, err
	}
	usage := make(map[uuid.UUID]int)
	keywords := make(map[string]int)
	if id != uuid.Nil {
		messages, err := conversationMessages(ctx, s.repos, id)
		if err != nil {
			return out, err
		}
		var totalLatency float64
		answers := 0
		for _, message := range messages {
			if message.Role == model.MessageRoleUser {
				out.QuestionCount++
				countKeywords(keywords, message.Content)
				continue
			}
			if message.Role != model.MessageRoleAssistant {
				continue
			}
			answers++
			totalLatency += float64(max(0, message.LatencyMS))
			for _, citation := range message.Citations {
				if citation.DocID != uuid.Nil {
					usage[citation.DocID]++
				}
				countKeywords(keywords, citation.HeadingPath+" "+citation.DocTitle)
			}
		}
		out.CitedDocCount = len(usage)
		if answers > 0 {
			out.AvgLatencyMS = int(math.Round(totalLatency / float64(answers)))
		}
	}
	for term := range keywords {
		out.RelatedKeywords = append(out.RelatedKeywords, term)
	}
	slices.SortFunc(out.RelatedKeywords, func(a, b string) int {
		if diff := keywords[b] - keywords[a]; diff != 0 {
			return diff
		}
		return strings.Compare(a, b)
	})
	out.RelatedKeywords = out.RelatedKeywords[:min(8, len(out.RelatedKeywords))]

	docs, err := s.repos.Documents.List(ctx)
	if err != nil {
		return out, err
	}
	slices.SortStableFunc(docs, func(a, b model.KBDocument) int {
		if diff := usage[b.ID] - usage[a.ID]; diff != 0 {
			return diff
		}
		return b.UpdatedAt.Compare(a.UpdatedAt)
	})
	for _, doc := range docs {
		if doc.Status == model.DocStatusReady {
			out.RelatedDocuments = append(out.RelatedDocuments, SearchDocument{ID: doc.ID, Title: doc.Title, SourceType: doc.SourceType})
			if len(out.RelatedDocuments) == 3 {
				break
			}
		}
	}
	return out, nil
}

func countKeywords(terms map[string]int, text string) {
	text = strings.ToLower(text)
	for _, word := range strings.FieldsFunc(text, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}) {
		if n := len([]rune(word)); n >= 2 && n <= 20 {
			terms[word]++
		}
	}
}
