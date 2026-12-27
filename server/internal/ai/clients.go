package ai

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"strings"
	"time"

	openaiembed "github.com/cloudwego/eino-ext/components/embedding/openai"
	openaichat "github.com/cloudwego/eino-ext/components/model/openai"
	"github.com/cloudwego/eino/components/embedding"
	einomodel "github.com/cloudwego/eino/components/model"
	"github.com/luo6667/fantasy-hub/server/internal/config"
)

const (
	EmbeddingDimension = 1024
	embeddingBatchSize = 16
)

var ErrUpstream = errors.New("AI upstream failed")

type Clients struct {
	Chat    einomodel.BaseChatModel
	Vectors Vectorizer
	Rerank  Reranker
}

type Vectorizer interface {
	Embed(ctx context.Context, texts []string) ([][]float32, error)
}

func NewClients(ctx context.Context, cfg config.AI, httpClient *http.Client) (Clients, error) {
	chatURL, err := validateModelEndpoint(cfg.Chat)
	if err != nil {
		return Clients{}, fmt.Errorf("chat configuration: %w", err)
	}
	embedURL, err := validateModelEndpoint(cfg.Embedding.AIModel)
	if err != nil {
		return Clients{}, fmt.Errorf("embedding configuration: %w", err)
	}
	if cfg.Embedding.Dimension != EmbeddingDimension {
		return Clients{}, fmt.Errorf("embedding dimension must be %d", EmbeddingDimension)
	}
	chat, err := openaichat.NewChatModel(ctx, &openaichat.ChatModelConfig{
		BaseURL: chatURL, APIKey: cfg.Chat.APIKey, Model: cfg.Chat.Model,
		Timeout: 90 * time.Second, HTTPClient: httpClient,
	})
	if err != nil {
		return Clients{}, fmt.Errorf("create Eino chat model: %w", err)
	}
	// bge-m3 always returns 1024 dimensions. The OpenAI dimensions option
	// is model-specific and is left unset for Ollama.
	embedder, err := openaiembed.NewEmbedder(ctx, &openaiembed.EmbeddingConfig{
		BaseURL: embedURL, APIKey: cfg.Embedding.APIKey, Model: cfg.Embedding.Model,
		HTTPClient: embeddingHTTPClient(httpClient),
	})
	if err != nil {
		return Clients{}, fmt.Errorf("create Eino embedder: %w", err)
	}
	clients := Clients{Chat: chat, Vectors: Embeddings{Model: embedder}}
	if strings.TrimSpace(cfg.Rerank.BaseURL) != "" {
		reranker, err := NewHTTPReranker(cfg.Rerank, httpClient)
		if err != nil {
			return Clients{}, err
		}
		clients.Rerank = reranker
	}
	return clients, nil
}

func validateModelEndpoint(cfg config.AIModel) (string, error) {
	endpoint, err := url.Parse(strings.TrimSpace(cfg.BaseURL))
	if err != nil || endpoint.Hostname() == "" || endpoint.User != nil ||
		(endpoint.Scheme != "http" && endpoint.Scheme != "https") || endpoint.Fragment != "" || endpoint.RawQuery != "" {
		return "", errors.New("expected an HTTP(S) endpoint URL without credentials, query or fragment")
	}
	if strings.TrimSpace(cfg.Model) == "" {
		return "", errors.New("model name is required")
	}
	return strings.TrimRight(endpoint.String(), "/"), nil
}

type Embeddings struct {
	Model embedding.Embedder
}

func (e Embeddings) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	if e.Model == nil {
		return nil, errors.New("embedding model is required")
	}
	out := make([][]float32, 0, len(texts))
	for start := 0; start < len(texts); start += embeddingBatchSize {
		batch := texts[start:min(start+embeddingBatchSize, len(texts))]
		vectors, err := e.Model.EmbedStrings(ctx, batch)
		if err != nil {
			return nil, fmt.Errorf("%w: embedding: %w", ErrUpstream, err)
		}
		if len(vectors) != len(batch) {
			return nil, fmt.Errorf("%w: expected %d embeddings, received %d", ErrUpstream, len(batch), len(vectors))
		}
		for _, vector := range vectors {
			if len(vector) != EmbeddingDimension {
				return nil, fmt.Errorf("%w: expected %d embedding dimensions, received %d", ErrUpstream, EmbeddingDimension, len(vector))
			}
			values := make([]float32, len(vector))
			for i, value := range vector {
				if math.IsNaN(value) || math.Abs(value) > math.MaxFloat32 {
					return nil, fmt.Errorf("%w: non-finite embedding value", ErrUpstream)
				}
				values[i] = float32(value)
			}
			out = append(out, values)
		}
	}
	return out, nil
}
