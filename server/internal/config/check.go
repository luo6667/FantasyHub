package config

import (
	"errors"
	"fmt"
	"net"
	"net/mail"
	"net/url"
	"regexp"
	"strings"

	amqp "github.com/rabbitmq/amqp091-go"
)

var githubLogin = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9-]{0,38}$`)

// Check validates settings without opening connections or starting workers.
func (c Config) Check() error {
	var problems []error
	if strings.TrimSpace(c.Postgres.Host) == "" || c.Postgres.Database == "" || c.Postgres.User == "" {
		problems = append(problems, errors.New("DB_HOST, DB_NAME and DB_USER are required for PostgreSQL"))
	}
	switch c.Postgres.SSLMode {
	case "disable", "allow", "prefer", "require", "verify-ca", "verify-full":
	default:
		problems = append(problems, errors.New("DB_SSLMODE is invalid"))
	}
	if host, port, err := net.SplitHostPort(c.Redis.Address); err != nil || host == "" || port == "" {
		problems = append(problems, errors.New("REDIS_ADDR must be host:port"))
	}
	if parsed, err := amqp.ParseURI(c.RabbitMQURL); err != nil || parsed.Host == "" ||
		(!strings.HasPrefix(c.RabbitMQURL, "amqp://") && !strings.HasPrefix(c.RabbitMQURL, "amqps://")) {
		problems = append(problems, errors.New("RABBITMQ_URL must be an AMQP(S) URL"))
	}
	for _, endpoint := range []struct{ name, address string }{
		{"AI_CHAT_BASE_URL", c.AI.Chat.BaseURL}, {"AI_EMBED_BASE_URL", c.AI.Embedding.BaseURL},
		{"AI_RERANK_BASE_URL", c.AI.Rerank.BaseURL}, {"PARSER_SERVICE_URL", c.ParserServiceURL},
		{"JINA_READER_BASE_URL", c.JinaReader.BaseURL},
	} {
		if endpoint.address == "" && endpoint.name != "AI_CHAT_BASE_URL" && endpoint.name != "AI_EMBED_BASE_URL" {
			continue
		}
		parsed, err := url.Parse(endpoint.address)
		if err != nil || parsed.Hostname() == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") ||
			parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
			problems = append(problems, fmt.Errorf("%s must be an HTTP(S) endpoint", endpoint.name))
		}
	}
	if strings.TrimSpace(c.AI.Chat.Model) == "" || strings.TrimSpace(c.AI.Embedding.Model) == "" ||
		c.AI.Rerank.BaseURL != "" && strings.TrimSpace(c.AI.Rerank.Model) == "" {
		problems = append(problems, errors.New("enabled AI endpoints require model names"))
	}
	if c.GitHub.Username != "" && !githubLogin.MatchString(c.GitHub.Username) {
		problems = append(problems, errors.New("GITHUB_USERNAME is invalid"))
	}
	if strings.TrimSpace(c.SMTP.Host) != "" {
		_, fromErr := mail.ParseAddress(c.SMTP.From)
		recipients, toErr := mail.ParseAddressList(c.SMTP.To)
		if fromErr != nil || toErr != nil || len(recipients) == 0 {
			problems = append(problems, errors.New("enabled SMTP requires valid SMTP_FROM and SMTP_TO addresses"))
		}
		if c.SMTP.Password != "" && c.SMTP.User == "" {
			problems = append(problems, errors.New("SMTP_PASS requires SMTP_USER"))
		}
	}
	return errors.Join(problems...)
}
