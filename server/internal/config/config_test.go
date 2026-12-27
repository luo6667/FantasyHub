package config_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/luo6667/fantasy-hub/server/internal/config"
)

func TestLoadDotEnvWithProcessOverride(t *testing.T) {
	t.Setenv("SERVER_PORT", "8181")
	for _, key := range []string{"CORS_ORIGINS", "AI_EMBED_MODEL", "AI_EMBED_DIM"} {
		t.Setenv(key, "")
		if err := os.Unsetenv(key); err != nil {
			t.Fatal(err)
		}
	}
	missing := filepath.Join(t.TempDir(), ".env")
	dotenv := filepath.Join(t.TempDir(), ".env")
	content := "SERVER_PORT=9090\nCORS_ORIGINS='http://localhost:5173, http://127.0.0.1:5173'\n"
	if err := os.WriteFile(dotenv, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}

	cfg, err := config.Load(missing, dotenv)
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.Server.Address(); got != "127.0.0.1:8181" {
		t.Errorf("address = %s, want 127.0.0.1:8181 from the process environment", got)
	}
	if got := strings.Join(cfg.Server.CORSOrigins, ","); got != "http://localhost:5173,http://127.0.0.1:5173" {
		t.Errorf("origins = %q, want both origins from the dotenv file", got)
	}
	if cfg.AI.Embedding.Model != "bge-m3" || cfg.AI.Embedding.Dimension != 1024 {
		t.Errorf("embedding defaults = %s / %d, want bge-m3 / 1024", cfg.AI.Embedding.Model, cfg.AI.Embedding.Dimension)
	}
}

func TestLoadRejectsInvalidServerPort(t *testing.T) {
	t.Setenv("SERVER_PORT", "65536")
	_, err := config.Load()
	if err == nil || !strings.Contains(err.Error(), "SERVER_PORT") {
		t.Fatalf("expected an error identifying SERVER_PORT, got %v", err)
	}
}
