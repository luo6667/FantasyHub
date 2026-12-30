package ai

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strings"

	openai "github.com/meguminnnnnnnnn/go-openai"
)

// ModelCallError exposes a safe diagnosis without echoing an API response or credentials.
type ModelCallError struct {
	Kind    string
	Status  int
	Message string
}

func (e *ModelCallError) Error() string { return e.Message }
func (e *ModelCallError) Unwrap() error { return ErrUpstream }

func SafeModelCallError(err error) error {
	var safe *ModelCallError
	if errors.As(err, &safe) {
		return safe
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		if errors.Is(err, context.Canceled) {
			return context.Canceled
		}
		return context.DeadlineExceeded
	}
	var apiError *openai.APIError
	var requestError *openai.RequestError
	var networkError net.Error
	switch {
	case errors.As(err, &apiError):
		return providerFailure(apiError.HTTPStatusCode, apiError.Message)
	case errors.As(err, &requestError):
		return providerFailure(requestError.HTTPStatusCode, "")
	case errors.As(err, &networkError) && networkError.Timeout():
		return &ModelCallError{Kind: "timeout", Message: "模型服务连接或响应超时，请稍后重试。"}
	case errors.As(err, &networkError):
		return &ModelCallError{Kind: "network", Message: "无法连接当前模型服务，请检查网络和 API 地址。"}
	default:
		return &ModelCallError{Kind: "response", Message: "模型服务未返回可用回答，请在模型配置中测试连接。"}
	}
}

func providerFailure(status int, message string) *ModelCallError {
	message = strings.ToLower(message)
	switch {
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return &ModelCallError{"access", status, "模型服务拒绝授权，请在模型配置中检查 API Key 和访问权限。"}
	case status == http.StatusPaymentRequired || strings.Contains(message, "insufficient_quota"):
		return &ModelCallError{"quota", status, "模型服务额度不足，请检查账户余额或配额。"}
	case status == http.StatusTooManyRequests:
		return &ModelCallError{"rate_limit", status, "模型服务请求过于频繁或配额已用完，请稍后重试。"}
	case status == http.StatusNotFound:
		return &ModelCallError{"model_not_found", status, "找不到当前模型或接口，请在模型配置中检查 API 地址和模型名称。"}
	case strings.Contains(message, "context length") || strings.Contains(message, "context_length") ||
		strings.Contains(message, "maximum context") || strings.Contains(message, "上下文长度"):
		return &ModelCallError{"context_limit", status, "请求超出了模型实际支持的上下文长度。请先压缩上下文，或减少本轮输入。"}
	case strings.Contains(message, "reasoning_content"):
		return &ModelCallError{"reasoning_history", status, "当前模型要求请求携带历史思考字段，尚无法接续这段会话。"}
	case status >= 500:
		return &ModelCallError{"provider_unavailable", status, "模型服务暂时不可用，请稍后重试。"}
	case status >= 400:
		return &ModelCallError{"rejected", status, "模型服务拒绝了此次请求，请在模型配置中测试当前模型。"}
	default:
		return &ModelCallError{"response", status, "模型服务未返回可用回答，请在模型配置中测试连接。"}
	}
}
