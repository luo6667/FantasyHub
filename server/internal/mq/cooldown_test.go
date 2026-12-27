package mq

import (
	"github.com/luo6667/fantasy-hub/server/internal/scraper"
	"testing"
	"time"
)

func TestGitHubCooldown(t *testing.T) {
	spec, _ := specFor(PRSync)
	key, ttl := retryRoute(spec, 1, Retryable(&scraper.GitHubError{RetryAfter: time.Hour}))
	if key != "pr.sync.cooldown" || ttl != "3600001" {
		t.Fatal(key, ttl)
	}
	key, ttl = retryRoute(spec, 1, Retryable(&scraper.GitHubError{RetryAfter: time.Second}))
	if key != "pr.sync.retry.1" || ttl != "" {
		t.Fatal(key, ttl)
	}
}
