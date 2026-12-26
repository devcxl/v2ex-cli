package v2ex

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	DefaultBaseURL      = "https://www.v2ex.com/api/v2"
	DefaultTimeout      = 20 * time.Second
	maxResponseBodySize = 32 << 20
)

// RateLimit mirrors the X-Rate-Limit-* response headers.
type RateLimit struct {
	Limit     int   `json:"limit" yaml:"limit"`
	Remaining int   `json:"remaining" yaml:"remaining"`
	Reset     int64 `json:"reset" yaml:"reset"`
}

func (r RateLimit) Present() bool {
	return r.Limit != 0 || r.Reset != 0 || r.Remaining != 0
}

// Error is a structured client error. Code is stable and safe to branch on.
type Error struct {
	Code      string     `json:"code"`
	Message   string     `json:"message"`
	Status    int        `json:"status,omitempty"`
	RateLimit *RateLimit `json:"rate_limit,omitempty"`
}

func (e *Error) Error() string {
	return e.Message
}

// Request describes one API call. Path must start with a slash.
type Request struct {
	Method string
	Path   string
	Query  url.Values
	Body   any
}

type Response struct {
	StatusCode int
	Raw        []byte
	Envelope   Envelope
	RateLimit  RateLimit
}

type Client struct {
	BaseURL   string
	Token     string
	UserAgent string
	HTTP      *http.Client
}

// NormalizeBaseURL validates and normalizes the API base URL.
func NormalizeBaseURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return DefaultBaseURL, nil
	}
	if strings.ContainsAny(raw, " \t\r\n") {
		return "", errors.New("API 根地址不能包含空白字符")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("无效的 API 根地址: %v", err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", errors.New("API 根地址必须以 http:// 或 https:// 开头")
	}
	if u.Host == "" {
		return "", errors.New("API 根地址缺少主机名")
	}
	if u.Scheme == "http" && !isLoopbackHost(u.Hostname()) {
		return "", errors.New("API 根地址必须使用 https://（仅 localhost 或回环地址允许 http://）")
	}
	if u.User != nil {
		return "", errors.New("API 根地址不能包含用户名或密码")
	}
	if u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return "", errors.New("API 根地址不能包含查询参数或片段")
	}
	u.Path = strings.TrimRight(u.Path, "/")
	return u.String(), nil
}

func NewClient(baseURL, token, userAgent string, timeout time.Duration) (*Client, error) {
	base, err := NormalizeBaseURL(baseURL)
	if err != nil {
		return nil, err
	}
	token = strings.TrimSpace(token)
	if token == "" {
		return nil, ErrNoToken
	}
	if timeout <= 0 {
		return nil, errors.New("timeout must be positive")
	}
	if strings.TrimSpace(userAgent) == "" {
		userAgent = "v2ex-cli"
	}
	return &Client{
		BaseURL:   base,
		Token:     token,
		UserAgent: userAgent,
		HTTP:      &http.Client{Timeout: timeout},
	}, nil
}

func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// Do performs an API request and guarantees that the client token is redacted
// from any returned error message, even if an upstream server or proxy echoes
// it back.
func (c *Client) Do(ctx context.Context, spec Request) (*Response, error) {
	resp, err := c.do(ctx, spec)
	if err != nil {
		return nil, c.scrubError(err)
	}
	return resp, nil
}

func (c *Client) do(ctx context.Context, spec Request) (*Response, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if spec.Path == "" || !strings.HasPrefix(spec.Path, "/") {
		return nil, newError("invalid_request", "API 请求路径无效", 0, nil)
	}
	rawURL := c.BaseURL + spec.Path
	if len(spec.Query) > 0 {
		rawURL += "?" + spec.Query.Encode()
	}

	var body io.Reader
	hasBody := spec.Body != nil
	if hasBody {
		encoded, err := json.Marshal(spec.Body)
		if err != nil {
			return nil, newError("invalid_request", "无法编码请求体", 0, nil)
		}
		body = bytes.NewReader(encoded)
	}

	httpReq, err := http.NewRequestWithContext(ctx, spec.Method, rawURL, body)
	if err != nil {
		return nil, newError("invalid_request", "无法创建 HTTP 请求", 0, nil)
	}
	httpReq.Header.Set("Authorization", "Bearer "+c.Token)
	httpReq.Header.Set("Accept", "application/json")
	httpReq.Header.Set("User-Agent", c.UserAgent)
	if hasBody {
		httpReq.Header.Set("Content-Type", "application/json")
	}

	httpClient := c.HTTP
	if httpClient == nil {
		httpClient = &http.Client{Timeout: DefaultTimeout}
	}
	httpResp, err := httpClient.Do(httpReq)
	if err != nil {
		return nil, transportError(err)
	}
	defer httpResp.Body.Close()

	data, err := io.ReadAll(io.LimitReader(httpResp.Body, maxResponseBodySize+1))
	if err != nil {
		return nil, transportError(err)
	}
	rate := parseRateLimit(httpResp.Header)
	ratePtr := ratePointer(rate)
	status := httpResp.StatusCode
	ok := status >= 200 && status < 300

	if len(data) > maxResponseBodySize {
		return nil, invalidResponseError(status, ratePtr, "API 响应超过 %d MB 上限", maxResponseBodySize>>20)
	}

	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		// An empty body is only accepted as success for bodyless mutation
		// responses (204/205 on DELETE/POST). A 200 with no body is not proof
		// that the operation succeeded.
		if (status == http.StatusNoContent || status == http.StatusResetContent) &&
			(spec.Method == http.MethodDelete || spec.Method == http.MethodPost) {
			raw := []byte(`{"success":true,"message":"OK"}`)
			success := true
			return &Response{
				StatusCode: status,
				Raw:        raw,
				Envelope:   Envelope{Success: &success, Message: "OK"},
				RateLimit:  rate,
			}, nil
		}
		if ok {
			return nil, invalidResponseError(status, ratePtr, "API 返回了空响应体（HTTP %d）", status)
		}
		return nil, httpStatusError(status, nil, ratePtr)
	}

	if trimmed[0] != '{' {
		if !ok {
			return nil, httpStatusError(status, trimmed, ratePtr)
		}
		return nil, invalidResponseError(status, ratePtr, "API 返回了非 JSON 对象响应（HTTP %d）", status)
	}

	var env Envelope
	if err := json.Unmarshal(trimmed, &env); err != nil {
		if !ok {
			return nil, httpStatusError(status, trimmed, ratePtr)
		}
		return nil, invalidResponseError(status, ratePtr, "无法解析 API 返回的 JSON（HTTP %d）", status)
	}

	if !ok {
		msg := strings.TrimSpace(env.Message)
		if msg == "" {
			msg = httpStatusText(status)
		}
		return nil, newError(statusErrorCode(status), msg, status, ratePtr)
	}
	if env.Success == nil {
		return nil, invalidResponseError(status, ratePtr, "API 响应缺少 success 字段（HTTP %d）", status)
	}
	if !*env.Success {
		msg := strings.TrimSpace(env.Message)
		if msg == "" {
			msg = "API 请求失败"
		}
		return nil, newError("api_error", msg, status, ratePtr)
	}

	return &Response{StatusCode: status, Raw: append([]byte(nil), trimmed...), Envelope: env, RateLimit: rate}, nil
}

func newError(code, message string, status int, rate *RateLimit) *Error {
	return &Error{Code: code, Message: message, Status: status, RateLimit: rate}
}

func invalidResponseError(status int, rate *RateLimit, format string, args ...any) *Error {
	return newError("invalid_response", fmt.Sprintf(format, args...), status, rate)
}

func httpStatusText(status int) string {
	return strings.TrimSpace(fmt.Sprintf("HTTP %d %s", status, http.StatusText(status)))
}

func httpStatusError(status int, body []byte, rate *RateLimit) *Error {
	message := extractHTMLTitle(body)
	if message == "" {
		message = httpStatusText(status)
	}
	return newError(statusErrorCode(status), message, status, rate)
}

func (c *Client) scrubError(err error) error {
	var apiErr *Error
	if errors.As(err, &apiErr) {
		clone := *apiErr
		clone.Message = redactSecrets(clone.Message, c.Token)
		return &clone
	}
	return errors.New(redactSecrets(err.Error(), c.Token))
}

func redactSecrets(message, token string) string {
	if message == "" || token == "" {
		return message
	}
	seen := make(map[string]bool)
	for _, secret := range []string{token, url.QueryEscape(token), url.PathEscape(token)} {
		if secret == "" || seen[secret] {
			continue
		}
		seen[secret] = true
		message = strings.ReplaceAll(message, secret, "[REDACTED]")
	}
	return message
}

func transportError(err error) *Error {
	if errors.Is(err, context.DeadlineExceeded) {
		return newError("timeout", "请求 V2EX API 超时: "+err.Error(), 0, nil)
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return newError("timeout", "请求 V2EX API 超时: "+err.Error(), 0, nil)
	}
	if errors.Is(err, context.Canceled) {
		return newError("network_error", "请求 V2EX API 已取消: "+err.Error(), 0, nil)
	}
	return newError("network_error", "请求 V2EX API 失败: "+err.Error(), 0, nil)
}

func statusErrorCode(status int) string {
	switch status {
	case http.StatusBadRequest:
		return "bad_request"
	case http.StatusUnauthorized:
		return "unauthorized"
	case http.StatusForbidden:
		return "forbidden"
	case http.StatusNotFound:
		return "not_found"
	case http.StatusMethodNotAllowed:
		return "method_not_allowed"
	case http.StatusTooManyRequests:
		return "rate_limited"
	}
	if status >= 500 {
		return "server_error"
	}
	return "api_error"
}

func parseRateLimit(h http.Header) RateLimit {
	var rate RateLimit
	if v := strings.TrimSpace(h.Get("X-Rate-Limit-Limit")); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			rate.Limit = n
		}
	}
	if v := strings.TrimSpace(h.Get("X-Rate-Limit-Remaining")); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			rate.Remaining = n
		}
	}
	if v := strings.TrimSpace(h.Get("X-Rate-Limit-Reset")); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil {
			rate.Reset = n
		}
	}
	return rate
}

func ratePointer(rate RateLimit) *RateLimit {
	if !rate.Present() {
		return nil
	}
	copy := rate
	return &copy
}

var htmlTitlePattern = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)

func extractHTMLTitle(data []byte) string {
	match := htmlTitlePattern.FindSubmatch(data)
	if len(match) < 2 {
		return ""
	}
	title := html.UnescapeString(strings.Join(strings.Fields(string(match[1])), " "))
	if utf8.RuneCountInString(title) > 200 {
		runes := []rune(title)
		title = string(runes[:200]) + "…"
	}
	return title
}
