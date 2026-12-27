package config

import (
	"errors"
	"fmt"
	"math"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

type Config struct {
	Server           Server
	Postgres         Postgres
	Redis            Redis
	RabbitMQURL      string
	ParserServiceURL string
	AI               AI
	JinaReader       Endpoint
	GitHub           GitHub
	SMTP             SMTP
}

type Server struct {
	Environment string
	Port        int
	CORSOrigins []string
}

func (s Server) Address() string {
	return net.JoinHostPort("127.0.0.1", strconv.Itoa(s.Port))
}

type Postgres struct {
	Host     string
	Port     int
	User     string
	Password string
	Database string
	SSLMode  string
}

type Redis struct {
	Address  string
	Password string
	DB       int
}

type Endpoint struct {
	BaseURL string
	APIKey  string
}

type AIModel struct {
	Endpoint
	Model string
}

type Embedding struct {
	AIModel
	Dimension int
}

type AI struct {
	Chat      AIModel
	Embedding Embedding
	Rerank    AIModel
}

type GitHub struct {
	Username           string
	Token              string
	PRSyncStaleMinutes int
}

type SMTP struct {
	Host     string
	Port     int
	User     string
	Password string
	From     string
	To       string
}

// Load reads the first existing dotenv file in paths. Process variables
// override file values, including when the process sets an empty string.
func Load(paths ...string) (Config, error) {
	fileValues, err := readDotEnv(paths)
	if err != nil {
		return Config{}, err
	}
	value := func(key, fallback string) string {
		if v, ok := os.LookupEnv(key); ok {
			return v
		}
		if v, ok := fileValues[key]; ok {
			return v
		}
		return fallback
	}

	cfg := Config{
		Server: Server{
			Environment: value("APP_ENV", "dev"),
		},
		Postgres: Postgres{
			Host:     value("DB_HOST", "127.0.0.1"),
			User:     value("DB_USER", "fantasy"),
			Password: value("DB_PASSWORD", ""),
			Database: value("DB_NAME", "fantasy_hub"),
			SSLMode:  value("DB_SSLMODE", "disable"),
		},
		Redis: Redis{
			Address:  value("REDIS_ADDR", "127.0.0.1:6379"),
			Password: value("REDIS_PASSWORD", ""),
		},
		RabbitMQURL:      value("RABBITMQ_URL", "amqp://guest:guest@127.0.0.1:5672/"),
		ParserServiceURL: value("PARSER_SERVICE_URL", "http://127.0.0.1:8001"),
		AI: AI{
			Chat: AIModel{
				Endpoint: Endpoint{
					BaseURL: value("AI_CHAT_BASE_URL", "https://api.openai.com/v1"),
					APIKey:  value("AI_CHAT_API_KEY", ""),
				},
				Model: value("AI_CHAT_MODEL", "gpt-4o-mini"),
			},
			Embedding: Embedding{
				AIModel: AIModel{
					Endpoint: Endpoint{
						BaseURL: value("AI_EMBED_BASE_URL", "http://127.0.0.1:11434/v1"),
						APIKey:  value("AI_EMBED_API_KEY", "ollama"),
					},
					Model: value("AI_EMBED_MODEL", "bge-m3"),
				},
			},
			Rerank: AIModel{
				Endpoint: Endpoint{
					BaseURL: value("AI_RERANK_BASE_URL", ""),
					APIKey:  value("AI_RERANK_API_KEY", ""),
				},
				Model: value("AI_RERANK_MODEL", ""),
			},
		},
		JinaReader: Endpoint{
			BaseURL: value("JINA_READER_BASE_URL", "https://r.jina.ai/"),
			APIKey:  value("JINA_READER_API_KEY", ""),
		},
		GitHub: GitHub{
			Username: value("GITHUB_USERNAME", "luo6667"),
			Token:    value("GITHUB_TOKEN", ""),
		},
		SMTP: SMTP{
			Host:     value("SMTP_HOST", ""),
			User:     value("SMTP_USER", ""),
			Password: value("SMTP_PASS", ""),
			From:     value("SMTP_FROM", ""),
			To:       value("SMTP_TO", ""),
		},
	}

	for _, setting := range []struct {
		key      string
		fallback string
		min, max int
		target   *int
	}{
		{"SERVER_PORT", "8080", 1, 65535, &cfg.Server.Port},
		{"DB_PORT", "5432", 1, 65535, &cfg.Postgres.Port},
		{"REDIS_DB", "0", 0, math.MaxInt32, &cfg.Redis.DB},
		{"AI_EMBED_DIM", "1024", 1024, 1024, &cfg.AI.Embedding.Dimension},
		{"PR_SYNC_STALE_MINUTES", "15", 1, int(math.MaxInt64 / int64(time.Minute)), &cfg.GitHub.PRSyncStaleMinutes},
		{"SMTP_PORT", "465", 1, 65535, &cfg.SMTP.Port},
	} {
		n, err := strconv.Atoi(strings.TrimSpace(value(setting.key, setting.fallback)))
		if err != nil || n < setting.min || n > setting.max {
			if setting.min == setting.max {
				return Config{}, fmt.Errorf("%s must be %d", setting.key, setting.min)
			}
			return Config{}, fmt.Errorf("%s must be an integer between %d and %d", setting.key, setting.min, setting.max)
		}
		*setting.target = n
	}

	for _, entry := range strings.Split(value("CORS_ORIGINS", "http://localhost:5173"), ",") {
		origin := strings.TrimSpace(entry)
		if origin == "" {
			continue
		}
		parsed, err := url.Parse(origin)
		if err != nil || parsed.Hostname() == "" || strings.Contains(origin, "*") ||
			(parsed.Scheme != "http" && parsed.Scheme != "https" && parsed.Scheme != "chrome-extension") ||
			origin != parsed.Scheme+"://"+parsed.Host {
			return Config{}, errors.New("CORS_ORIGINS must contain comma-separated origins without paths or wildcards")
		}
		cfg.Server.CORSOrigins = append(cfg.Server.CORSOrigins, origin)
	}
	return cfg, nil
}

func readDotEnv(paths []string) (map[string]string, error) {
	for _, path := range paths {
		values, err := godotenv.Read(path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			var pathErr *os.PathError
			if errors.As(err, &pathErr) {
				return nil, fmt.Errorf("read dotenv: %w", pathErr)
			}
			return nil, fmt.Errorf("invalid dotenv file: %s", path)
		}
		return values, nil
	}
	return nil, nil
}
