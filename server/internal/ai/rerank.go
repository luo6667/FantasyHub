package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/luo6667/fantasy-hub/server/internal/config"
)

type RerankHit struct {
	Index int
	Score float64
}

type Reranker interface {
	Rerank(ctx context.Context, question string, documents []string, limit int) ([]RerankHit, error)
}

type HTTPReranker struct {
	endpoint string
	model    string
	apiKey   string
	client   *http.Client
}

func NewHTTPReranker(cfg config.AIModel, client *http.Client) (*HTTPReranker, error) {
	endpoint, err := validateModelEndpoint(cfg)
	if err != nil {
		return nil, fmt.Errorf("rerank configuration: %w", err)
	}
	// Accept the complete endpoint, an API base such as /v1, or a bare host.
	remainder := strings.SplitN(endpoint, "://", 2)[1]
	if !strings.Contains(remainder, "/") {
		endpoint += "/v1"
	}
	if !strings.HasSuffix(endpoint, "/rerank") {
		endpoint += "/rerank"
	}
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	return &HTTPReranker{endpoint: endpoint, model: cfg.Model, apiKey: cfg.APIKey, client: client}, nil
}

func (r *HTTPReranker) Rerank(ctx context.Context, question string, documents []string, limit int) ([]RerankHit, error) {
	if len(documents) == 0 || limit <= 0 {
		return []RerankHit{}, nil
	}
	body, err := json.Marshal(struct {
		Model     string   `json:"model"`
		Query     string   `json:"query"`
		Documents []string `json:"documents"`
		TopN      int      `json:"top_n"`
	}{r.model, question, documents, min(limit, len(documents))})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if r.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+r.apiKey)
	}
	resp, err := r.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: rerank: %w", ErrUpstream, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("%w: rerank HTTP %d", ErrUpstream, resp.StatusCode)
	}
	const maxBody = 1 << 20
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil || len(data) > maxBody {
		return nil, fmt.Errorf("%w: could not read rerank response", ErrUpstream)
	}
	var decoded struct {
		Results []struct {
			Index *int     `json:"index"`
			Score *float64 `json:"relevance_score"`
		} `json:"results"`
	}
	if err := json.Unmarshal(data, &decoded); err != nil {
		return nil, fmt.Errorf("%w: invalid rerank response: %w", ErrUpstream, err)
	}
	hits := make([]RerankHit, 0, len(decoded.Results))
	for _, hit := range decoded.Results {
		if hit.Index == nil || hit.Score == nil {
			return nil, fmt.Errorf("%w: incomplete rerank result", ErrUpstream)
		}
		hits = append(hits, RerankHit{Index: *hit.Index, Score: *hit.Score})
	}
	return normalizeRerankHits(hits, len(documents), limit)
}

func normalizeRerankHits(hits []RerankHit, candidates, limit int) ([]RerankHit, error) {
	if len(hits) == 0 {
		return nil, fmt.Errorf("%w: reranker returned no results", ErrUpstream)
	}
	seen := make(map[int]bool, len(hits))
	for _, hit := range hits {
		if hit.Index < 0 || hit.Index >= candidates || seen[hit.Index] || math.IsNaN(hit.Score) || math.IsInf(hit.Score, 0) {
			return nil, fmt.Errorf("%w: invalid rerank result index or score", ErrUpstream)
		}
		seen[hit.Index] = true
	}
	ranked := slices.Clone(hits)
	slices.SortStableFunc(ranked, func(a, b RerankHit) int {
		if a.Score > b.Score {
			return -1
		}
		if a.Score < b.Score {
			return 1
		}
		return a.Index - b.Index
	})
	return ranked[:min(limit, len(ranked))], nil
}
