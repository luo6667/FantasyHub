package scraper_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/luo6667/fantasy-hub/server/internal/config"
	"github.com/luo6667/fantasy-hub/server/internal/model"
	"github.com/luo6667/fantasy-hub/server/internal/scraper"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(request *http.Request) (*http.Response, error) { return f(request) }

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

type fakeETags map[string]scraper.CachedGitHubResponse

func (c fakeETags) Get(_ context.Context, key string) (scraper.CachedGitHubResponse, bool, error) {
	entry, found := c[key]
	return entry, found, nil
}

func (c fakeETags) Set(_ context.Context, key string, entry scraper.CachedGitHubResponse) error {
	c[key] = entry
	return nil
}

func TestGitHubClientUsesTokenAndReplaysCachedBodyOn304(t *testing.T) {
	var calls int
	transport := roundTrip(func(req *http.Request) (*http.Response, error) {
		calls++
		if req.URL.Host != "api.github.com" || req.URL.Path != "/search/issues" ||
			req.URL.Query().Get("q") != "is:pr author:luo6667" || req.Header.Get("Authorization") != "Bearer github-test" {
			t.Errorf("unexpected GitHub request %s %v", req.URL, req.Header)
		}
		if calls == 1 {
			if req.Header.Get("If-None-Match") != "" {
				t.Error("first request unexpectedly conditional")
			}
			headers := http.Header{}
			headers.Set("ETag", `"version-1"`)
			return response(req, 200, `{"total_count":4}`, headers), nil
		}
		if req.Header.Get("If-None-Match") != `"version-1"` {
			t.Errorf("missing cached ETag: %v", req.Header)
		}
		return response(req, 304, "", nil), nil
	})
	client := scraper.NewGitHubClient("github-test", fakeETags{}, &http.Client{Transport: transport})
	for _, wantUnchanged := range []bool{false, true} {
		var out struct {
			Count int `json:"total_count"`
		}
		unchanged, err := client.GetJSON(context.Background(), "/search/issues",
			url.Values{"q": {"is:pr author:luo6667"}}, &out)
		if err != nil || unchanged != wantUnchanged || out.Count != 4 {
			t.Errorf("304=%v, body=%+v, err=%v", unchanged, out, err)
		}
	}
}

func TestGitHubClientSurfacesRateLimitWithoutCachingError(t *testing.T) {
	cache := fakeETags{}
	client := scraper.NewGitHubClient("test", cache, &http.Client{Transport: roundTrip(func(req *http.Request) (*http.Response, error) {
		return response(req, 429, `{"message":"rate limited"}`, http.Header{"Retry-After": {"12"}}), nil
	})})
	var out any
	_, err := client.GetJSON(context.Background(), "/search/issues", nil, &out)
	var failure *scraper.GitHubError
	if !errors.As(err, &failure) || failure.StatusCode != 429 || failure.RetryAfter != 12*time.Second || len(cache) != 0 {
		t.Errorf("rate limit error=%v cache=%v", err, cache)
	}
}
