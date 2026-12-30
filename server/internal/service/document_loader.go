package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/luo6667/fantasy-hub/server/internal/model"
)

type DocumentLoader interface {
	LoadDocument(context.Context, model.ReviewDocument) (string, error)
}

type LocalDocumentLoader struct {
	ParserURL string
	HTTP      *http.Client
}

func (l LocalDocumentLoader) LoadDocument(ctx context.Context, doc model.ReviewDocument) (string, error) {
	file, err := os.Open(doc.FilePath)
	if err != nil {
		return "", err
	}
	defer file.Close()
	switch doc.SourceType {
	case model.SourceTypeMarkdown:
		body, err := readDocument(file)
		return string(body), err
	case model.SourceTypePDF:
		return l.parsePDF(ctx, doc, file)
	default:
		return "", errors.New("unsupported review document type")
	}
}

func readDocument(input io.Reader) ([]byte, error) {
	body, err := io.ReadAll(io.LimitReader(input, MaxDocumentBytes+1))
	if err != nil {
		return nil, err
	}
	if len(body) > MaxDocumentBytes {
		return nil, errors.New("document exceeds 32 MiB")
	}
	return body, nil
}

func (l LocalDocumentLoader) parsePDF(ctx context.Context, doc model.ReviewDocument, file io.Reader) (string, error) {
	if l.ParserURL == "" {
		return "", errors.New("PDF parser is unavailable")
	}
	content, err := readDocument(file)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(l.ParserURL, "/")+"/parse", bytes.NewReader(content))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/pdf")
	client := l.HTTP
	if client == nil {
		client = &http.Client{Timeout: 90 * time.Second}
	}
	response, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return "", fmt.Errorf("PDF 解析失败（HTTP %d）", response.StatusCode)
	}
	data, err := readDocument(response.Body)
	if err != nil {
		return "", err
	}
	var result struct {
		Markdown string          `json:"markdown"`
		Pages    json.RawMessage `json:"pages"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return "", err
	}
	if !strings.Contains(result.Markdown, "<!-- page") {
		var pages []struct {
			PageNo   int    `json:"page_no"`
			Markdown string `json:"markdown"`
		}
		if err := json.Unmarshal(result.Pages, &pages); err == nil && len(pages) > 0 {
			var withPages strings.Builder
			for _, page := range pages {
				if page.PageNo < 1 || strings.TrimSpace(page.Markdown) == "" {
					return result.Markdown, nil
				}
				fmt.Fprintf(&withPages, "<!-- page: %d -->\n%s\n\n", page.PageNo, page.Markdown)
			}
			return withPages.String(), nil
		}
	}
	return result.Markdown, nil
}
