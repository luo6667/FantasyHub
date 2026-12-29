package scraper

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"golang.org/x/net/html"
	"golang.org/x/net/html/charset"
)

var ErrInvalidFeed = errors.New("response is not an RSS or Atom feed")

type FeedEntry struct {
	Title       string
	URL         string
	Text        string
	PublishedAt time.Time
}

type Feed struct {
	Title        string
	SiteURL      string
	Entries      []FeedEntry
	ETag         string
	LastModified string
	NotModified  bool
}

type FeedClient struct{ client *http.Client }

func NewFeedClient(client *http.Client) FeedClient {
	if client == nil {
		client = publicHTTPClient(12 * time.Second)
	}
	return FeedClient{client: client}
}

func (c FeedClient) FetchFeed(ctx context.Context, address, etag, lastModified string) (Feed, error) {
	source, err := parseWebURL(address)
	if err != nil {
		return Feed{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, source.String(), nil)
	if err != nil {
		return Feed{}, err
	}
	req.Header.Set("User-Agent", "FantasyHub/1.0")
	req.Header.Set("Accept", "application/atom+xml, application/rss+xml, application/xml, text/xml")
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}
	if lastModified != "" {
		req.Header.Set("If-Modified-Since", lastModified)
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return Feed{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotModified {
		return Feed{NotModified: true, ETag: etag, LastModified: lastModified}, nil
	}
	if resp.StatusCode != http.StatusOK {
		return Feed{}, fmt.Errorf("feed HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxPageBytes+1))
	if err != nil || len(body) > maxPageBytes {
		return Feed{}, errors.New("feed response exceeds the read limit or failed")
	}
	if resp.Request != nil {
		source = resp.Request.URL
	}
	feed, err := parseFeed(source, body)
	feed.ETag, feed.LastModified = resp.Header.Get("ETag"), resp.Header.Get("Last-Modified")
	return feed, err
}

type feedLink struct {
	Rel  string `xml:"rel,attr"`
	Href string `xml:"href,attr"`
	Text string `xml:",chardata"`
}

type xmlEntry struct {
	Title       string     `xml:"title"`
	Links       []feedLink `xml:"link"`
	Description string     `xml:"description"`
	Summary     string     `xml:"summary"`
	Content     string     `xml:"content"`
	Encoded     string     `xml:"encoded"`
	Published   string     `xml:"published"`
	Updated     string     `xml:"updated"`
	PubDate     string     `xml:"pubDate"`
}

func parseFeed(base *url.URL, data []byte) (Feed, error) {
	decoder := xml.NewDecoder(bytes.NewReader(data))
	decoder.CharsetReader = charset.NewReaderLabel
	var parsed struct {
		Root     xml.Name
		Title    string     `xml:"title"`
		Links    []feedLink `xml:"link"`
		Entries  []xmlEntry `xml:"entry"`
		RDFItems []xmlEntry `xml:"item"`
		Channel  struct {
			Title   string     `xml:"title"`
			Links   []feedLink `xml:"link"`
			Entries []xmlEntry `xml:"item"`
		} `xml:"channel"`
	}
	// XMLName is decoded by wrapping the fields in an explicit start tag.
	for {
		token, err := decoder.Token()
		if err != nil {
			return Feed{}, fmt.Errorf("%w: %w", ErrInvalidFeed, err)
		}
		if start, ok := token.(xml.StartElement); ok {
			parsed.Root = start.Name
			if err := decoder.DecodeElement(&parsed, &start); err != nil {
				return Feed{}, fmt.Errorf("%w: %w", ErrInvalidFeed, err)
			}
			break
		}
	}

	title, links, entries := parsed.Title, parsed.Links, parsed.Entries
	switch parsed.Root.Local {
	case "rss":
		title, links, entries = parsed.Channel.Title, parsed.Channel.Links, parsed.Channel.Entries
	case "RDF":
		title, links, entries = parsed.Channel.Title, parsed.Channel.Links, parsed.RDFItems
	case "feed":
	default:
		return Feed{}, ErrInvalidFeed
	}
	out := Feed{Title: plainHTML(title), SiteURL: feedURL(base, links), Entries: make([]FeedEntry, 0, len(entries))}
	for _, entry := range entries {
		content := firstText(entry.Encoded, entry.Content, entry.Description, entry.Summary)
		out.Entries = append(out.Entries, FeedEntry{
			Title: plainHTML(entry.Title), URL: feedURL(base, entry.Links), Text: plainHTML(content),
			PublishedAt: parseFeedDate(firstText(entry.Published, entry.PubDate, entry.Updated)),
		})
	}
	return out, nil
}

func feedURL(base *url.URL, links []feedLink) string {
	for _, link := range links {
		if link.Rel != "" && link.Rel != "alternate" {
			continue
		}
		raw := firstText(link.Href, link.Text)
		if raw == "" {
			continue
		}
		if resolved, err := base.Parse(raw); err == nil {
			if safe, err := parseWebURL(resolved.String()); err == nil {
				return safe.String()
			}
		}
	}
	return ""
}

func firstText(values ...string) string {
	for _, value := range values {
		if value = strings.TrimSpace(value); value != "" {
			return value
		}
	}
	return ""
}

func parseFeedDate(value string) time.Time {
	for _, layout := range []string{time.RFC3339, time.RFC1123Z, time.RFC1123, time.RFC822Z, "Mon, 2 Jan 2006 15:04:05 -0700", time.DateOnly} {
		if parsed, err := time.Parse(layout, value); err == nil {
			return parsed
		}
	}
	return time.Time{}
}

func plainHTML(value string) string {
	if !strings.ContainsAny(value, "<&") {
		return strings.TrimSpace(value)
	}
	node, err := html.Parse(strings.NewReader(value))
	if err != nil {
		return strings.TrimSpace(value)
	}
	return nodeText(node)
}

func nodeText(n *html.Node) string {
	var pieces []string
	var visit func(*html.Node)
	visit = func(current *html.Node) {
		if current.Type == html.ElementNode && (current.Data == "script" || current.Data == "style") {
			return
		}
		if current.Type == html.TextNode {
			pieces = append(pieces, strings.Fields(current.Data)...)
		}
		for child := current.FirstChild; child != nil; child = child.NextSibling {
			visit(child)
		}
	}
	visit(n)
	return strings.Join(pieces, " ")
}
