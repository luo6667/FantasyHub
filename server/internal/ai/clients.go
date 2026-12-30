package ai

import (
	"context"
	"errors"
	"fmt"
	openaichat "github.com/cloudwego/eino-ext/components/model/openai"
	"github.com/luo6667/fantasy-hub/server/internal/config"
	"net/http"
	"net/url"
	"strings"
	"time"
)

var ErrUpstream = errors.New("AI upstream failed")

func NewChatModel(ctx context.Context, cfg config.AIModel, httpClient *http.Client) (*openaichat.ChatModel, error) {
	endpoint, err := validateModelEndpoint(cfg)
	if err != nil {
		return nil, fmt.Errorf("chat configuration: %w", err)
	}
	return openaichat.NewChatModel(ctx, &openaichat.ChatModelConfig{BaseURL: endpoint, APIKey: cfg.APIKey, Model: cfg.Model, Timeout: 90 * time.Second, HTTPClient: httpClient})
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
