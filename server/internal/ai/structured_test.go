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
	enrich := structuredReply("```json\n{\"summary\":\"索引说明\",\"tags\":[\"Go\"],\"suggested_purpose\":\"reference\"}\n```")
	if got, err := enrich.EnrichBookmark(ctx, ai.BookmarkInput{Content: "source"}); err != nil || got.SuggestedPurpose != model.PurposeReference {
		t.Fatalf("bookmark result=%+v, err=%v", got, err)
	}
	badPurpose := structuredReply(`{"summary":"摘要","tags":[],"suggested_purpose":"other"}`)
	if _, err := badPurpose.EnrichBookmark(ctx, ai.BookmarkInput{}); !errors.Is(err, ai.ErrUpstream) {
		t.Errorf("invalid purpose returned %v", err)
	}
	digest := structuredReply(`{"content":"回顾收藏","highlights":["阅读文档"]}`)
	if got, err := digest.DigestBookmarks(ctx, nil); err != nil || len(got.Highlights) != 1 {
		t.Errorf("digest result=%+v, err=%v", got, err)
	}
	missingField := structuredReply(`{"content":"摘要"}`)
	if _, err := missingField.DigestBookmarks(ctx, nil); !errors.Is(err, ai.ErrUpstream) {
		t.Errorf("missing highlights returned %v", err)
	}
	card := `{"question":"为什么？","answer":"依据正文。","hint":"索引","difficulty":"easy","source_index":0,"heading_path":"文档","tags":[]}`
	cards := structuredReply(`{"cards":[` + strings.Repeat(card+",", 4) + card + "]}")
	if got, err := cards.ExtractCards(ctx, nil); err != nil || len(got.Cards) != 5 || got.Cards[0].Difficulty != model.DifficultyEasy {
		t.Errorf("cards result=%+v, err=%v", got, err)
	}
	if _, err := structuredReply(`{"cards":[`+card+"]}").ExtractCards(ctx, nil); !errors.Is(err, ai.ErrUpstream) {
		t.Errorf("one card returned %v", err)
	}
	report := structuredReply(`{"ai_summary":"摘要","repo_comments":[{"name":"owner/repo","ai_comment":"点评"}],"ai_opinions_summary":"观点","recommendations":[{"title":"资料","url":"https://example.com","reason":"相关","tags":[]}]}`)
	if got, err := report.SummarizeWeek(ctx, nil); err != nil || len(got.Recommendations) != 1 || got.RepoComments[0].Name != "owner/repo" {
		t.Errorf("report result=%+v, err=%v", got, err)
	}
}

func TestJudgeUsesOriginalSourceAndCountsCitationsLocally(t *testing.T) {
	structured := ai.Structured{Model: fakeChat{generate: func(messages []*schema.Message) (*schema.Message, error) {
		if len(messages) != 2 || !strings.Contains(messages[0].Content, "JSON Schema") ||
			!strings.Contains(messages[1].Content, "完整切片原文") || !strings.Contains(messages[1].Content, "来源呢？") {
			t.Errorf("unexpected judge prompt: %+v", messages)
		}
		return schema.AssistantMessage(`{"score":92,"consistency":"warning","warnings":[{"claim":"补充定义","severity":"info"}],"summary":"基本一致"}`, nil), nil
	}}}
	result, err := structured.JudgeAnswer(context.Background(), ai.ReviewInput{
		Question: "来源呢？", Answer: "结论[1] 有疑问[8]。",
		Sources: []ai.ReviewSource{{Citation: model.Citation{Num: 1}, Content: "完整切片原文"}},
	})
	if err != nil || result.Score != 92 || result.CitationTotal != 2 || result.CitationVerified != 1 ||
		result.Consistency != "warning" || len(result.Warnings) != 1 {
		t.Errorf("review=%+v, err=%v", result, err)
	}
	invalid := structuredReply(`{"score":101,"consistency":"pass","warnings":[],"summary":"ok"}`)
	if _, err := invalid.JudgeAnswer(context.Background(), ai.ReviewInput{}); !errors.Is(err, ai.ErrUpstream) {
		t.Errorf("invalid judge score returned %v", err)
	}
}
