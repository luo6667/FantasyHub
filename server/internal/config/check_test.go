package config_test

import (
	"strings"
	"testing"

	"github.com/luo6667/fantasy-hub/server/internal/config"
)

func TestCheckConfigValidatesWithoutConnecting(t *testing.T) {
	cfg := config.Config{
		Postgres:    config.Postgres{Host: "not-present.invalid", Port: 5432, User: "local", Database: "fh", SSLMode: "disable"},
		Redis:       config.Redis{Address: "not-present.invalid:6379"},
		RabbitMQURL: "amqp://user:example@not-present.invalid:5672/",
		AI: config.AI{
			Chat: config.AIModel{Endpoint: config.Endpoint{BaseURL: "https://not-present.invalid"}, Model: "chat"},
			Embedding: config.Embedding{
				AIModel:   config.AIModel{Endpoint: config.Endpoint{BaseURL: "http://not-present.invalid"}, Model: "bge-m3"},
				Dimension: 1024,
			},
		},
	}
	if err := cfg.Check(); err != nil {
		t.Fatal(err)
	}
	cfg.RabbitMQURL = "http://user:do-not-print@not-present.invalid:5672/"
	cfg.SMTP = config.SMTP{Host: "not-present.invalid"}
	err := cfg.Check()
	if err == nil || !strings.Contains(err.Error(), "RABBITMQ_URL") || !strings.Contains(err.Error(), "SMTP_FROM") ||
		strings.Contains(err.Error(), "do-not-print") {
		t.Fatalf("unexpected diagnostics: %v", err)
	}
}
