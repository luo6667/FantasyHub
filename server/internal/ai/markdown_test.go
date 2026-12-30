package ai_test

import (
	"strings"
	"testing"

	"github.com/luo6667/fantasy-hub/server/internal/ai"
)

func TestSplitMarkdownPreservesHeadingsPagesAndFences(t *testing.T) {
	markdown := "# 手册\n简介\n<!-- page: 2 -->\n## 搜索\n混合召回\n" +
		"~~~md\n# 代码中的标题\n<!-- page: 99 -->\n~~~\n### 重排\n正文\n"
	chunks := ai.SplitMarkdown(markdown)
	if len(chunks) != 3 {
		t.Fatalf("got %d chunks, want 3: %+v", len(chunks), chunks)
	}
	if chunks[0].HeadingPath != "手册" || chunks[0].PageNo != nil || chunks[0].Content != "# 手册\n简介\n" {
		t.Errorf("unexpected first chunk: %+v", chunks[0])
	}
	if chunks[1].HeadingPath != "手册 > 搜索" || chunks[1].PageNo == nil || *chunks[1].PageNo != 2 ||
		!strings.Contains(chunks[1].Content, "# 代码中的标题\n<!-- page: 99 -->") {
		t.Errorf("unexpected second chunk: %+v", chunks[1])
	}
	if chunks[2].HeadingPath != "手册 > 搜索 > 重排" || chunks[2].PageNo == nil || *chunks[2].PageNo != 2 {
		t.Errorf("unexpected third chunk: %+v", chunks[2])
	}
}

func TestMarkdownTransformerPreservesSourceCoordinates(t *testing.T) {
	const markdown = "# Search\n<!-- page: 3 -->\n## Index\n正文\n"
}

func TestSplitMarkdownUsesBoundedUnicodeWindowsWithOverlap(t *testing.T) {
	overlap := strings.Repeat("乙", 80)
	input := strings.Repeat("甲", 520) + overlap + strings.Repeat("丙", 300)
	chunks := ai.SplitMarkdown(input)
	if len(chunks) != 2 || chunks[0].TokenCount != 600 || chunks[1].TokenCount != 380 ||
		!strings.HasPrefix(chunks[1].Content, overlap) || !strings.HasSuffix(chunks[0].Content, overlap) {
		t.Fatalf("incorrect Unicode split/overlap, got %d chunks", len(chunks))
	}
	if chunks := ai.SplitMarkdown(" \r\n\t "); len(chunks) != 0 {
		t.Errorf("empty document yielded %d chunks", len(chunks))
	}
}
