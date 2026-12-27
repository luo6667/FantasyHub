package ai

import (
	"context"
	"fmt"
	"maps"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/cloudwego/eino/components/document"
	"github.com/cloudwego/eino/schema"
)

const (
	chunkTarget  = 600
	chunkMinimum = 500
	chunkMaximum = 700
	chunkOverlap = 80
)

var (
	atxHeading = regexp.MustCompile(`^ {0,3}(#{1,3})(?:[ \t]+(.*)|$)`)
	atxClosing = regexp.MustCompile(`[ \t]+#+[ \t]*$`)
	pageMarker = regexp.MustCompile(`(?i)^\s*<!--\s*page(?:\s*[:=]\s*|\s+)([0-9]+)\s*-->\s*$`)
)

type MarkdownChunk struct {
	Content     string
	HeadingPath string
	PageNo      *int
	TokenCount  int
}

// SplitMarkdown preserves source slices and keeps overlap within each
// heading/page section. PDF converters can mark pages with <!-- page: N -->.
func SplitMarkdown(markdown string) []MarkdownChunk {
	chunks := make([]MarkdownChunk, 0)
	var headings [3]string
	var page *int
	var fence byte
	var fenceLength int
	lines := strings.SplitAfter(markdown, "\n")
	var content strings.Builder
	flush := func() {
		chunks = appendSection(chunks, content.String(), headingPath(headings), page)
		content.Reset()
	}
	for i := 0; i < len(lines); i++ {
		line := strings.TrimRight(lines[i], "\r\n")
		marker, count, tail := markdownFence(line)
		if fence != 0 {
			if marker == fence && count >= fenceLength && strings.TrimSpace(tail) == "" {
				fence = 0
			}
			content.WriteString(lines[i])
			continue
		}
		if marker != 0 {
			fence, fenceLength = marker, count
			content.WriteString(lines[i])
			continue
		}
		if match := pageMarker.FindStringSubmatch(line); match != nil {
			if n, err := strconv.Atoi(match[1]); err == nil && n > 0 {
				flush()
				page = &n
				continue
			}
		}

		if match := atxHeading.FindStringSubmatch(line); match != nil {
			flush()
			setHeading(&headings, len(match[1]), strings.TrimSpace(atxClosing.ReplaceAllString(match[2], "")))
		} else if i+1 < len(lines) && (content.Len() == 0 || strings.TrimSpace(lines[i-1]) == "") {
			if level := setextLevel(line, lines[i+1]); level != 0 {
				flush()
				setHeading(&headings, level, strings.TrimSpace(line))
				content.WriteString(lines[i])
				i++
			}
		}
		content.WriteString(lines[i])
	}
	flush()
	return chunks
}

func markdownFence(line string) (byte, int, string) {
	const backtick = '`'
	trimmed := strings.TrimLeft(line, " ")
	if len(line)-len(trimmed) > 3 || len(trimmed) < 3 || (trimmed[0] != backtick && trimmed[0] != '~') {
		return 0, 0, ""
	}
	marker := trimmed[0]
	n := 1
	for n < len(trimmed) && trimmed[n] == marker {
		n++
	}
	if n < 3 || (marker == backtick && strings.ContainsRune(trimmed[n:], backtick)) {
		return 0, 0, ""
	}
	return marker, n, trimmed[n:]
}

func setextLevel(line, underline string) int {
	title := strings.TrimLeft(line, " ")
	rule := strings.TrimSpace(underline)
	if len(line)-len(title) > 3 || title == "" || strings.ContainsRune("#>-*+|[", rune(title[0])) || rule == "" {
		return 0
	}
	if strings.Trim(rule, "=") == "" {
		return 1
	}
	if strings.Trim(rule, "-") == "" {
		return 2
	}
	return 0
}

func setHeading(headings *[3]string, level int, title string) {
	headings[level-1] = title
	clear(headings[level:])
}

func headingPath(headings [3]string) string {
	path := make([]string, 0, len(headings))
	for _, heading := range headings {
		if heading != "" {
			path = append(path, heading)
		}
	}
	return strings.Join(path, " > ")
}

func appendSection(chunks []MarkdownChunk, content, heading string, page *int) []MarkdownChunk {
	tokens := approximateTokenStarts(content)
	for start := 0; start < len(tokens); {
		end := len(tokens)
		if end-start > chunkMaximum {
			end = start + chunkTarget
			for boundary := end; boundary >= start+chunkMinimum; boundary-- {
				if strings.ContainsRune(content[tokens[boundary-1]:tokens[boundary]], '\n') {
					end = boundary
					break
				}
			}
		}
		left, right := tokens[start], len(content)
		if start == 0 {
			left = 0
		}
		if end < len(tokens) {
			right = tokens[end]
		}
		chunk := MarkdownChunk{Content: content[left:right], HeadingPath: heading, TokenCount: end - start}
		if page != nil {
			number := *page
			chunk.PageNo = &number
		}
		chunks = append(chunks, chunk)
		if end == len(tokens) {
			break
		}
		start = end - chunkOverlap
	}
	return chunks
}

// Approximate ASCII word runs as one token per four bytes and count other
// non-space runes individually. Offsets always fall on UTF-8 boundaries.
func approximateTokenStarts(text string) []int {
	var starts []int
	for i := 0; i < len(text); {
		r, width := utf8.DecodeRuneInString(text[i:])
		if !unicode.IsSpace(r) {
			starts = append(starts, i)
		}
		if asciiWordByte(text[i]) {
			for width < 4 && i+width < len(text) && asciiWordByte(text[i+width]) {
				width++
			}
		}
		i += width
	}
	return starts
}

func asciiWordByte(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9'
}

type MarkdownTransformer struct{}

var _ document.Transformer = MarkdownTransformer{}

func (MarkdownTransformer) Transform(ctx context.Context, docs []*schema.Document, _ ...document.TransformerOption) ([]*schema.Document, error) {
	chunks := make([]*schema.Document, 0)
	for _, doc := range docs {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if doc == nil {
			return nil, fmt.Errorf("Markdown transformer received a nil document")
		}
		for index, chunk := range SplitMarkdown(doc.Content) {
			metadata := make(map[string]any, len(doc.MetaData)+5)
			maps.Copy(metadata, doc.MetaData)
			metadata["doc_id"] = doc.ID
			metadata["chunk_index"] = index
			metadata["heading_path"] = chunk.HeadingPath
			metadata["token_count"] = chunk.TokenCount
			if chunk.PageNo != nil {
				metadata["page_no"] = *chunk.PageNo
			} else {
				delete(metadata, "page_no")
			}
			chunks = append(chunks, &schema.Document{ID: fmt.Sprintf("%s:%d", doc.ID, index), Content: chunk.Content, MetaData: metadata})
		}
	}
	return chunks, nil
}
