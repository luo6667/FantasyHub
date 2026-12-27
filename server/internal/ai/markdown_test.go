package ai_test

import (
	"context"
	"strings"
	"testing"

	"github.com/cloudwego/eino/schema"
	"github.com/google/uuid"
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

func TestMarkdownTransformerAndIndexRowsPreserveSourceCoordinates(t *testing.T) {
	const markdown = "# Search\n<!-- page: 3 -->\n## Index\n正文\n"
	docID := uuid.New()
	metadata := map[string]any{"source": "pdf"}
	docs, err := (ai.MarkdownTransformer{}).Transform(context.Background(),
		[]*schema.Document{{ID: docID.String(), Content: markdown, MetaData: metadata}})
	if err != nil || len(docs) != 2 {
		t.Fatalf("transformed documents=%v, err=%v", docs, err)
	}
	if got := docs[1].MetaData; got["heading_path"] != "Search > Index" || got["page_no"] != 3 ||
		got["doc_id"] != docID.String() || got["source"] != "pdf" || len(metadata) != 1 {
		t.Errorf("source metadata=%+v, original=%+v", got, metadata)
	}
	rows, err := ai.PrepareDocumentChunks(context.Background(), fakeVectors{}, docID, "bge-m3", markdown)
	if err != nil || len(rows) != 2 {
		t.Fatalf("index rows=%d, err=%v", len(rows), err)
	}
	if row := rows[1]; row.DocID != docID || row.ChunkIndex != 1 || row.HeadingPath != "Search > Index" ||
		row.PageNo == nil || *row.PageNo != 3 || row.Content != "## Index\n正文\n" ||
		row.EmbeddingModel != "bge-m3" || len(row.Embedding.Slice()) != 1024 {
		t.Errorf("incorrect prepared index row: %+v", row)
	}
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
