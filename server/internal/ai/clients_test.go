package ai_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/cloudwego/eino/schema"
	"github.com/luo6667/fantasy-hub/server/internal/ai"
	"github.com/luo6667/fantasy-hub/server/internal/config"
)

type aiTransport func(*http.Request) (*http.Response, error)

func (f aiTransport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func aiJSON(req *http.Request, body string) *http.Response {
	return &http.Response{StatusCode: http.StatusOK, Request: req, Body: io.NopCloser(strings.NewReader(body)),
		Header: http.Header{"Content-Type": {"application/json"}}}
}

func TestEinoClientsUseConfiguredEndpointsAndBatch1024DimensionalEmbeddings(t *testing.T) {
	var batches []int
	client := &http.Client{Transport: aiTransport(func(req *http.Request) (*http.Response, error) {
		switch req.URL.String() {
		case "https://models.example/v1/chat/completions":
			if req.Header.Get("Authorization") != "Bearer chat-key" {
				t.Errorf("BYOK authorization=%q", req.Header.Get("Authorization"))
			}
			return aiJSON(req, `{"choices":[{"message":{"role":"assistant","content":"ok"},"finish_reason":"stop","index":0}]}`), nil
		case "http://127.0.0.1:11434/v1/embeddings":
			var input struct {
				Input      []string `json:"input"`
				Model      string   `json:"model"`
				Dimensions *int     `json:"dimensions"`
			}
			if err := json.NewDecoder(req.Body).Decode(&input); err != nil {
				t.Fatal(err)
			}
			if input.Model != "bge-m3" || input.Dimensions != nil {
				t.Errorf("embedding request=%+v", input)
			}
			batches = append(batches, len(input.Input))
			rows := make([]map[string]any, len(input.Input))
			for i, value := range input.Input {
				dimension := 1024
				if value == "bad dimensions" {
					dimension = 3
				}
				vector := make([]float64, dimension)
				vector[0] = float64(i + 1)
				rows[i] = map[string]any{"index": i, "embedding": vector}
			}
			slices.Reverse(rows)
			body, err := json.Marshal(map[string]any{"data": rows})
			if err != nil {
				t.Fatal(err)
			}
			return aiJSON(req, string(body)), nil
		default:
			return nil, fmt.Errorf("unexpected endpoint: %s", req.URL)
		}
	})}
	clients, err := ai.NewClients(context.Background(), config.AI{
		Chat: config.AIModel{Endpoint: config.Endpoint{BaseURL: "https://models.example/v1/", APIKey: "chat-key"}, Model: "chat-test"},
		Embedding: config.Embedding{AIModel: config.AIModel{
			Endpoint: config.Endpoint{BaseURL: "http://127.0.0.1:11434/v1", APIKey: "ollama"}, Model: "bge-m3",
		}, Dimension: 1024},
	}, client)
	if err != nil {
		t.Fatal(err)
	}
	message, err := clients.Chat.Generate(context.Background(), []*schema.Message{schema.UserMessage("hi")})
	if err != nil || message.Content != "ok" {
		t.Fatalf("chat=%+v, err=%v", message, err)
	}
	input := make([]string, 33)
	for i := range input {
		input[i] = fmt.Sprintf("chunk-%d", i)
	}
	vectors, err := clients.Vectors.Embed(context.Background(), input)
	if err != nil || len(vectors) != 33 || !slices.Equal(batches, []int{16, 16, 1}) {
		t.Fatalf("vectors=%d, batches=%v, err=%v", len(vectors), batches, err)
	}
	if len(vectors[15]) != 1024 || vectors[15][0] != 16 || vectors[16][0] != 1 || clients.Rerank != nil {
		t.Error("incorrect dimension, batch order or optional reranker")
	}
	if _, err := clients.Vectors.Embed(context.Background(), []string{"bad dimensions"}); !errors.Is(err, ai.ErrUpstream) {
		t.Errorf("dimension validation returned %v", err)
	}
}

func TestHTTPRerankerUsesCompatiblePayloadAndRanksIndices(t *testing.T) {
	client := &http.Client{Transport: aiTransport(func(req *http.Request) (*http.Response, error) {
		var body struct {
			Model string `json:"model"`
			TopN  int    `json:"top_n"`
		}
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if req.URL.Path != "/v1/rerank" || req.Header.Get("Authorization") != "Bearer rerank-key" ||
			body.Model != "bge-reranker-v2-m3" || body.TopN != 2 {
			t.Errorf("rerank request %s, %v, %+v", req.URL, req.Header, body)
		}
		return aiJSON(req, `{"results":[{"index":0,"relevance_score":0.1},{"index":1,"relevance_score":0.9}]}`), nil
	})}
	ranker, err := ai.NewHTTPReranker(config.AIModel{
		Endpoint: config.Endpoint{BaseURL: "https://rerank.example/v1", APIKey: "rerank-key"}, Model: "bge-reranker-v2-m3",
	}, client)
	if err != nil {
		t.Fatal(err)
	}
	hits, err := ranker.Rerank(context.Background(), "question", []string{"weak", "strong"}, 2)
	if err != nil || !slices.Equal(hits, []ai.RerankHit{{Index: 1, Score: 0.9}, {Index: 0, Score: 0.1}}) {
		t.Errorf("rerank hits=%+v, err=%v", hits, err)
	}
}
