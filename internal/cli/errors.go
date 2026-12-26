package cli

import (
	"errors"
	"fmt"
	"time"

	"github.com/devcxl/v2ex-cli/internal/v2ex"
)

type cliError struct {
	Code      string          `json:"code" yaml:"code"`
	Message   string          `json:"message" yaml:"message"`
	Status    int             `json:"status,omitempty" yaml:"status,omitempty"`
	RateLimit *v2ex.RateLimit `json:"rate_limit,omitempty" yaml:"rate_limit,omitempty"`
	Hint      string          `json:"hint,omitempty" yaml:"hint,omitempty"`
	// Usage errors exit with code 2 and are labelled as usage errors in table mode.
	Usage bool `json:"-" yaml:"-"`
}

func (e *cliError) Error() string {
	return e.Message
}

func (e *cliError) exitCode() int {
	if e.Usage {
		return 2
	}
	return 1
}

func usageError(code, message, hint string) *cliError {
	return &cliError{Code: code, Message: message, Hint: hint, Usage: true}
}

func apiErrorToCLI(err error, loc *time.Location) *cliError {
	var apiErr *v2ex.Error
	if !errors.As(err, &apiErr) {
		return &cliError{Code: "internal_error", Message: err.Error()}
	}
	out := &cliError{
		Code:    apiErr.Code,
		Message: apiErr.Message,
		Status:  apiErr.Status,
	}
	if apiErr.RateLimit != nil && apiErr.RateLimit.Present() {
		rate := *apiErr.RateLimit
		out.RateLimit = &rate
	}
	switch apiErr.Code {
	case "unauthorized":
		out.Hint = "请确认 V2EX_TOKEN 有效且未过期。"
	case "rate_limited":
		if out.RateLimit != nil && out.RateLimit.Reset > 0 {
			out.Hint = fmt.Sprintf("API 速率限制已用尽，将在 %s 重置。", formatTime(out.RateLimit.Reset, loc))
		} else {
			out.Hint = "API 速率限制已用尽，请稍后重试。"
		}
	case "timeout":
		out.Hint = "请检查网络连接或代理设置，也可以使用 --timeout 增加超时时间。"
	case "network_error":
		out.Hint = "请检查网络连接或代理设置，以及 --base-url 是否正确。"
	case "server_error":
		out.Hint = "V2EX 服务暂时不可用，请稍后重试。"
	case "invalid_response":
		out.Hint = "请稍后重试；若持续出现，请检查 --base-url 是否正确。"
	}
	return out
}

type errorEnvelope struct {
	Success bool      `json:"success" yaml:"success"`
	Error   *cliError `json:"error" yaml:"error"`
}
