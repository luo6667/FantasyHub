package ai_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	einomodel "github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
	"github.com/luo6667/fantasy-hub/server/internal/ai"
	"github.com/luo6667/fantasy-hub/server/internal/model"
)

type fakeChat struct {
	generate func([]*schema.Message) (*schema.Message, error)
	stream   func(context.Context, []*schema.Message) (*schema.StreamReader[*schema.Message], error)
}

func (f fakeChat) Generate(_ context.Context, messages []*schema.Message, _ ...einomodel.Option) (*schema.Message, error) {
	if f.generate == nil {
		return nil, errors.New("unexpected Generate")
	}
	return f.generate(messages)
}

func (f fakeChat) Stream(ctx context.Context, messages []*schema.Message, _ ...einomodel.Option) (*schema.StreamReader[*schema.Message], error) {
	if f.stream == nil {
		return nil, errors.New("unexpected Stream")
	}
	return f.stream(ctx, messages)
}

func structuredReply(content string) ai.Structured {
	return ai.Structured{Model: fakeChat{generate: func(_ []*schema.Message) (*schema.Message, error) {
		return schema.AssistantMessage(content, nil), nil
	}}}
}

func TestStructuredTasksValidateOutputs(t *testing.T) {
	ctx := context.Background()
	enrich := structuredReply("```json\n{\"tags\":[\"Go\"],\"suggested_purpose\":\"reference\"}\n```")
	if got, err := enrich.EnrichBookmark(ctx, ai.BookmarkInput{Content: "source"}); err != nil || got.SuggestedPurpose != model.PurposeReference {
		t.Fatalf("bookmark result=%+v, err=%v", got, err)
	}
	badPurpose := structuredReply(`{"tags":[],"suggested_purpose":"other"}`)
	if _, err := badPurpose.EnrichBookmark(ctx, ai.BookmarkInput{}); !errors.Is(err, ai.ErrUpstream) {
		t.Errorf("invalid purpose returned %v", err)
	}
	card := `{"question":"为什么？","answer":"依据正文。","hint":"索引","difficulty":"easy","source_index":0,"heading_path":"文档","tags":[]}`
	cards := structuredReply(`{"cards":[` + strings.Repeat(card+",", 4) + card + "]}")
	if got, err := cards.ExtractCards(ctx, nil); err != nil || len(got.Cards) != 5 || got.Cards[0].Difficulty != model.DifficultyEasy {
		t.Errorf("cards result=%+v, err=%v", got, err)
	}
	if got, err := structuredReply(`{"cards":[`+card+"]}").ExtractCards(ctx, nil); err != nil || len(got.Cards) != 1 {
		t.Errorf("single knowledge point result=%+v, err=%v", got, err)
	}

	report := structuredReply(`{"ai_summary":"摘要","repo_comments":[{"name":"owner/repo","ai_comment":"点评"}],"ai_opinions_summary":"观点","recommendations":[{"title":"资料","url":"https://example.com","reason":"相关","tags":[]}]}`)
	if got, err := report.SummarizeWeek(ctx, nil); err != nil || len(got.Recommendations) != 1 || got.RepoComments[0].Name != "owner/repo" {
		t.Errorf("report result=%+v, err=%v", got, err)
	}
}
