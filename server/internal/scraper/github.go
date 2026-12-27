package scraper

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type CachedGitHubResponse struct {
	ETag string
	Body []byte
}

// ETagCache stores the validator and its matching response together.
type ETagCache interface {
	Get(ctx context.Context, key string) (CachedGitHubResponse, bool, error)
	Set(ctx context.Context, key string, response CachedGitHubResponse) error
}

type GitHubClient struct {
	client *http.Client
	token  string
	cache  ETagCache
}

const githubAPI = "https://api.github.com"

func NewGitHubClient(token string, cache ETagCache, client *http.Client) *GitHubClient {
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	restricted := *client
	restricted.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 10 || req.URL.Scheme != "https" || !strings.EqualFold(req.URL.Host, "api.github.com") {
			return http.ErrUseLastResponse
		}
		if client.CheckRedirect != nil {
			return client.CheckRedirect(req, via)
		}
		return nil
	}
	return &GitHubClient{client: &restricted, token: token, cache: cache}
}

type GitHubError struct {
	StatusCode int
	RetryAfter time.Duration
}

func (e *GitHubError) RetryDelay() time.Duration { return e.RetryAfter }
func (e *GitHubError) Error() string             { return fmt.Sprintf("GitHub API returned HTTP %d", e.StatusCode) }

// GetJSON decodes the response into out. When GitHub returns 304, it decodes
// the cached representation and returns notModified=true.
func (g *GitHubClient) GetJSON(ctx context.Context, path string, params url.Values, out any) (notModified bool, err error) {
	relative, err := url.Parse(path)
	if err != nil || relative.Host != "" || relative.IsAbs() || !strings.HasPrefix(relative.Path, "/") ||
		strings.HasPrefix(path, "//") || relative.RawQuery != "" || relative.Fragment != "" {
		return false, errors.New("GitHub request requires an API path and separate query parameters")
	}
	relative.RawQuery = params.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, githubAPI+relative.String(), nil)
	if err != nil {
		return false, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "FantasyHub/1.0")
	if g.token != "" {
		req.Header.Set("Authorization", "Bearer "+g.token)
	}
	// Credentials scope the cache without exposing the token in cache keys.
	key := g.cacheKey(req.URL.String())
	var cached CachedGitHubResponse
	if g.cache != nil {
		entry, ok, err := g.cache.Get(ctx, key)
		if err == nil && ok && entry.ETag != "" && json.Valid(entry.Body) {
			cached = entry
			req.Header.Set("If-None-Match", cached.ETag)
		}
	}
	response, err := g.client.Do(req)
	if err != nil {
		return false, fmt.Errorf("request GitHub API: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusNotModified {
		if cached.ETag == "" {
			return false, errors.New("GitHub returned 304 without a cached response")
		}
		return true, json.Unmarshal(cached.Body, out)
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return false, &GitHubError{StatusCode: response.StatusCode, RetryAfter: retryAfter(response.Header)}
	}
	const maxBody = 4 << 20
	body, err := io.ReadAll(io.LimitReader(response.Body, maxBody+1))
	if err != nil {
		return false, fmt.Errorf("read GitHub API response: %w", err)
	}
	if len(body) > maxBody {
		return false, errors.New("GitHub API response exceeds size limit")
	}
	if err := json.Unmarshal(body, out); err != nil {
		return false, fmt.Errorf("decode GitHub API response: %w", err)
	}
	if g.cache != nil {
		_ = g.cache.Set(ctx, key, CachedGitHubResponse{ETag: response.Header.Get("ETag"), Body: body})
	}
	return false, nil
}

func (g *GitHubClient) CachedJSON(ctx context.Context, path string, out any) bool {
	if g.cache == nil {
		return false
	}
	entry, ok, err := g.cache.Get(ctx, g.cacheKey(githubAPI+path))
	return err == nil && ok && json.Unmarshal(entry.Body, out) == nil
}

func (g *GitHubClient) cacheKey(address string) string {
	return fmt.Sprintf("github:etag:%x", sha256.Sum256([]byte(g.token+"\x00"+address)))
}

func retryAfter(headers http.Header) time.Duration {
	now := time.Now()
	if value := headers.Get("Retry-After"); value != "" {
		if seconds, err := strconv.ParseInt(value, 10, 32); err == nil && seconds >= 0 {
			return time.Duration(seconds) * time.Second
		}
		if at, err := http.ParseTime(value); err == nil {
			return max(0, at.Sub(now))
		}
	}
	if headers.Get("X-RateLimit-Remaining") == "0" {
		if epoch, err := strconv.ParseInt(headers.Get("X-RateLimit-Reset"), 10, 64); err == nil {
			return max(0, time.Unix(epoch, 0).Sub(now))
		}
	}
	return 0
}
