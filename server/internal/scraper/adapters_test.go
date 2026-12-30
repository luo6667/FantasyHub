package scraper_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/luo6667/fantasy-hub/server/internal/config"
	"github.com/luo6667/fantasy-hub/server/internal/model"
	"github.com/luo6667/fantasy-hub/server/internal/scraper"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(request *http.Request) (*http.Response, error) { return f(request) }

func TestWeeklyReportProxyOnlyConnectsToReportSources(t *testing.T) {
	connections := make(chan string, 2)
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		connections <- req.Method + " " + req.Host
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer proxy.Close()
	client, err := scraper.NewWeeklyReportHTTPClient(proxy.URL)
	if err != nil {
		t.Fatal(err)
	}
	_, err = scraper.NewTrendingClient(client).Trending(context.Background(), scraper.TrendingWeek)
	if err == nil {
		t.Fatal("expected the test proxy to reject the tunnel")
	}
	select {
	case target := <-connections:
		if target != "CONNECT github.com:443" {
			t.Fatalf("unexpected proxy target %q", target)
		}
	default:
		t.Fatal("weekly Trending request bypassed the configured proxy")
	}
	_, err = scraper.NewFeedClient(client).FetchFeed(context.Background(), "https://example.org/rss", "", "")
	if err == nil || !strings.Contains(err.Error(), "unexpected weekly report source") {
		t.Fatalf("unexpected result for an unapproved source: %v", err)
	}
	select {
	case target := <-connections:
		t.Fatalf("unapproved source reached the proxy: %q", target)
	default:
	}
}

func response(req *http.Request, status int, content string, headers http.Header) *http.Response {
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(content)), Header: headers, Request: req}
}

func TestWebScraperExtractsTheArticle(t *testing.T) {
	want := "The main article contains useful implementation notes"
	client := &http.Client{Transport: roundTrip(func(req *http.Request) (*http.Response, error) {
		html := "<html><head><title>Engineering Notes</title></head><body><nav>Unrelated navigation</nav>" +
			"<main><article><h1>Engineering Notes</h1><p>" + strings.Repeat(want+" about indexing and citations. ", 8) +
			"</p></article></main></body></html>"
		return response(req, 200, html, http.Header{"Content-Type": {"text/html; charset=utf-8"}}), nil
	})}
	web, err := scraper.NewWebScraper(config.Endpoint{}, client)
	if err != nil {
		t.Fatal(err)
	}
	got, err := web.Fetch(context.Background(), "https://example.com/guide", "")
	if err != nil || got.Status != model.ScrapeStatusSuccess || got.Title != "Engineering Notes" ||
		!strings.Contains(got.Content, want) || strings.Contains(got.Content, "Unrelated navigation") {
		t.Errorf("scraped page=%+v, err=%v", got, err)
	}
}

func TestWebScraperDegradesOnBlockOrTimeoutAndPreservesMetadata(t *testing.T) {
	const address = "https://example.com/guide?q=go"
	for _, test := range []struct {
		name     string
		timeout  bool
		fallback string
	}{
		{"blocked with fallback", false, "# 正文\nJina 恢复内容"},
		{"both fetches fail", true, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			calls := 0
			client := &http.Client{Transport: roundTrip(func(req *http.Request) (*http.Response, error) {
				calls++
				if req.URL.Host == "example.com" {
					if _, set := req.Context().Deadline(); !set {
						t.Error("direct fetch has no deadline")
					}
					if test.timeout {
						return nil, context.DeadlineExceeded
					}
					return response(req, 403, "blocked", nil), nil
				}
				if req.URL.String() != "https://reader.example/"+address || req.Header.Get("Authorization") != "Bearer reader-key" {
					t.Errorf("fallback request=%s, headers=%v", req.URL, req.Header)
				}
				if test.fallback == "" {
					return response(req, 503, "offline", nil), nil
				}
				return response(req, 200, test.fallback, nil), nil
			})}
			web, err := scraper.NewWebScraper(config.Endpoint{BaseURL: "https://reader.example/", APIKey: "reader-key"}, client)
			if err != nil {
				t.Fatal(err)
			}
			got, err := web.Fetch(context.Background(), address, "原始标题")
			if err != nil || calls != 2 || got.Status != model.ScrapeStatusDegraded || got.URL != address ||
				got.Title != "原始标题" || got.Content != test.fallback {
				t.Errorf("degraded page=%+v, calls=%d, err=%v", got, calls, err)
			}
		})
	}
}
