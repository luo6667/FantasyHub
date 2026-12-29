package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/luo6667/fantasy-hub/server/internal/model"
	"github.com/luo6667/fantasy-hub/server/internal/scraper"
)

type FeedFetcher interface {
	FetchFeed(context.Context, string, string, string) (scraper.Feed, error)
}

type LoadedDocument struct {
	Markdown string
	Feed     *scraper.Feed
}

type DocumentLoader interface {
	LoadDocument(context.Context, model.KBDocument, *model.KBRSSFeed) (LoadedDocument, error)
}

type LocalDocumentLoader struct {
	ParserURL string
	HTTP      *http.Client
	Feeds     FeedFetcher
}

func (l LocalDocumentLoader) LoadDocument(ctx context.Context, doc model.KBDocument, feed *model.KBRSSFeed) (LoadedDocument, error) {
	if doc.SourceType == model.SourceTypeRSS {
		return l.loadRSS(ctx, doc, feed)
	}
	if doc.FilePath == "" && (doc.SourceType == model.SourceTypeMarkdown || doc.SourceType == model.SourceTypeWeb) && doc.ContentMarkdown != "" {
		return LoadedDocument{Markdown: doc.ContentMarkdown}, nil
	}
	if doc.FilePath == "" {
		return LoadedDocument{}, errors.New("document upload path is missing")
	}
	file, err := os.Open(doc.FilePath)
	if err != nil {
		return LoadedDocument{}, err
	}
	defer file.Close()
	switch doc.SourceType {
	case model.SourceTypeMarkdown:
		body, err := readDocument(file)
		return LoadedDocument{Markdown: string(body)}, err
	case model.SourceTypePDF:
		markdown, err := l.parsePDF(ctx, doc, file)
		return LoadedDocument{Markdown: markdown}, err
	default:
		return LoadedDocument{}, errors.New("unsupported document type")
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

func (l LocalDocumentLoader) parsePDF(ctx context.Context, doc model.KBDocument, file io.Reader) (string, error) {
	if l.ParserURL == "" {
		return "", errors.New("PDF parser is unavailable")
	}
	content, err := readDocument(file)
	if err != nil {
		return "", err
	}
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", doc.ID.String()+".pdf")
	if err != nil {
		return "", err
	}
	if _, err := part.Write(content); err != nil {
		return "", err
	}
	if err := writer.Close(); err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(l.ParserURL, "/")+"/parse", &body)
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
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
		return "", fmt.Errorf("PDF parser HTTP %d", response.StatusCode)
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

func (l LocalDocumentLoader) loadRSS(ctx context.Context, doc model.KBDocument, feed *model.KBRSSFeed) (LoadedDocument, error) {
	if l.Feeds == nil {
		return LoadedDocument{}, errors.New("RSS fetcher is unavailable")
	}
	var etag, modified string
	if feed != nil && doc.ContentMarkdown != "" {
		etag, modified = feed.ETag, feed.LastModified
	}
	result, err := l.Feeds.FetchFeed(ctx, doc.SourceURL, etag, modified)
	if err != nil {
		return LoadedDocument{}, err
	}
	if result.NotModified {
		return LoadedDocument{Markdown: doc.ContentMarkdown, Feed: &result}, nil
	}
	var markdown strings.Builder
	title := result.Title
	if title == "" {
		title = doc.Title
	}
	fmt.Fprintf(&markdown, "# %s\n\n", title)
	for _, entry := range result.Entries[:min(50, len(result.Entries))] {
		fmt.Fprintf(&markdown, "## %s\n\n", entry.Title)
		if entry.URL != "" {
			fmt.Fprintf(&markdown, "来源：%s\n\n", entry.URL)
		}
		runes := []rune(entry.Text)
		markdown.WriteString(string(runes[:min(8000, len(runes))]))
		markdown.WriteString("\n\n")
	}
	return LoadedDocument{Markdown: markdown.String(), Feed: &result}, nil
}
