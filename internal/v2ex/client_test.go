package v2ex

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func testClient(t *testing.T, handler http.HandlerFunc, timeout time.Duration) *Client {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	client, err := NewClient(server.URL+"/api/v2", "test-token", "v2ex-cli/test", timeout)
	if err != nil {
		t.Fatalf("NewClient() error = %v", err)
	}
	return client
}

func TestDoSuccess(t *testing.T) {
	client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		if r.URL.Path != "/api/v2/nodes/python" {
			t.Errorf("path = %s", r.URL.Path)
		}
		if got := r.URL.Query().Get("p"); got != "2" {
			t.Errorf("p = %q, want 2", got)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer test-token" {
			t.Errorf("Authorization = %q", got)
		}
		if got := r.Header.Get("Accept"); got != "application/json" {
			t.Errorf("Accept = %q", got)
		}
		if got := r.Header.Get("User-Agent"); got != "v2ex-cli/test" {
			t.Errorf("User-Agent = %q", got)
		}
		if got := r.Header.Get("Content-Type"); got != "" {
			t.Errorf("unexpected Content-Type %q", got)
		}
		w.Header().Set("X-Rate-Limit-Limit", "600")
		w.Header().Set("X-Rate-Limit-Remaining", "599")
		w.Header().Set("X-Rate-Limit-Reset", "1798253599")
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_, _ = w.Write([]byte(`{"success":true,"message":"Node topics found","pagination":{"pages":815,"per_page":20,"total":16299},"result":[{"id":1,"title":"中文"}]}`))
	}, time.Second)

	resp, err := client.Do(context.Background(), Request{
		Method: http.MethodGet,
		Path:   "/nodes/python",
		Query:  url.Values{"p": {"2"}},
	})
	if err != nil {
		t.Fatalf("Do() error = %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Errorf("status = %d", resp.StatusCode)
	}
	if resp.Envelope.Success == nil || !*resp.Envelope.Success {
		t.Error("success was not parsed as true")
	}
	if resp.Envelope.Message != "Node topics found" {
		t.Errorf("message = %q", resp.Envelope.Message)
	}
	if resp.Envelope.Pagination == nil || resp.Envelope.Pagination.Pages != 815 || resp.Envelope.Pagination.Total != 16299 {
		t.Errorf("pagination = %+v", resp.Envelope.Pagination)
	}
	if resp.RateLimit != (RateLimit{Limit: 600, Remaining: 599, Reset: 1798253599}) {
		t.Errorf("rate limit = %+v", resp.RateLimit)
	}
	if !strings.Contains(string(resp.Raw), "中文") {
		t.Errorf("raw body = %s", resp.Raw)
	}
}

func TestDoJSONBody(t *testing.T) {
	client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s", r.Method)
		}
		if got := r.Header.Get("Content-Type"); got != "application/json" {
			t.Errorf("Content-Type = %q", got)
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode body: %v", err)
		}
		if body["scope"] != "regular" || body["expiration"] != float64(2592000) {
			t.Errorf("body = %#v", body)
		}
		_, _ = w.Write([]byte(`{"success":true,"message":"Token created","result":{"token":"new-token"}}`))
	}, time.Second)

	resp, err := client.Do(context.Background(), Request{
		Method: http.MethodPost,
		Path:   "/tokens",
		Body:   map[string]any{"scope": "regular", "expiration": 2592000},
	})
	if err != nil {
		t.Fatalf("Do() error = %v", err)
	}
	if !strings.Contains(string(resp.Envelope.Result), "new-token") {
		t.Errorf("result = %s", resp.Envelope.Result)
	}
}

func TestDoErrors(t *testing.T) {
	tests := []struct {
		name        string
		status      int
		contentType string
		body        string
		headers     map[string]string
		wantCode    string
		wantMsg     string
		wantRate    *RateLimit
	}{
		{
			name:        "unauthorized json",
			status:      http.StatusUnauthorized,
			contentType: "application/json",
			body:        `{"success":false,"message":"Invalid token"}`,
			headers:     map[string]string{"X-Rate-Limit-Limit": "600", "X-Rate-Limit-Remaining": "599", "X-Rate-Limit-Reset": "100"},
			wantCode:    "unauthorized",
			wantMsg:     "Invalid token",
			wantRate:    &RateLimit{Limit: 600, Remaining: 599, Reset: 100},
		},
		{
			name:        "forbidden json",
			status:      http.StatusForbidden,
			contentType: "application/json",
			body:        `{"success":false,"message":"You do not have permission to sticky this topic","result":null}`,
			wantCode:    "forbidden",
			wantMsg:     "You do not have permission to sticky this topic",
		},
		{
			name:        "not found json",
			status:      http.StatusNotFound,
			contentType: "application/json",
			body:        `{"success":false,"message":"Notification not found"}`,
			wantCode:    "not_found",
			wantMsg:     "Notification not found",
		},
		{
			name:        "not found html",
			status:      http.StatusNotFound,
			contentType: "text/html",
			body:        `<!DOCTYPE html><html><head><title>V2EX &gt; 404 Object Not Found</title></head><body>nope</body></html>`,
			wantCode:    "not_found",
			wantMsg:     "V2EX > 404 Object Not Found",
		},
		{
			name:        "bad request json",
			status:      http.StatusBadRequest,
			contentType: "application/json",
			body:        `{"success":false,"message":"Page number exceeds upper limit: 815","result":[]}`,
			wantCode:    "bad_request",
			wantMsg:     "Page number exceeds upper limit: 815",
		},
		{
			name:        "rate limited",
			status:      http.StatusTooManyRequests,
			contentType: "application/json",
			body:        `{"success":false,"message":"Rate limit exceeded"}`,
			headers:     map[string]string{"X-Rate-Limit-Limit": "600", "X-Rate-Limit-Remaining": "0", "X-Rate-Limit-Reset": "123"},
			wantCode:    "rate_limited",
			wantMsg:     "Rate limit exceeded",
			wantRate:    &RateLimit{Limit: 600, Remaining: 0, Reset: 123},
		},
		{
			name:        "server error empty body",
			status:      http.StatusInternalServerError,
			contentType: "text/plain",
			body:        "",
			wantCode:    "server_error",
			wantMsg:     "HTTP 500 Internal Server Error",
		},
		{
			name:        "bad gateway html",
			status:      http.StatusBadGateway,
			contentType: "text/html",
			body:        `<html><head><title>Bad gateway</title></head></html>`,
			wantCode:    "server_error",
			wantMsg:     "Bad gateway",
		},
		{
			name:        "success false with http 200",
			status:      http.StatusOK,
			contentType: "application/json",
			body:        `{"success":false,"message":"Token expired"}`,
			wantCode:    "api_error",
			wantMsg:     "Token expired",
		},
		{
			name:        "success missing with http 200",
			status:      http.StatusOK,
			contentType: "application/json",
			body:        `{"message":"maybe"}`,
			wantCode:    "invalid_response",
		},
		{
			name:        "empty object with http 200",
			status:      http.StatusOK,
			contentType: "application/json",
			body:        `{}`,
			wantCode:    "invalid_response",
		},
		{
			name:        "empty body with http 200",
			status:      http.StatusOK,
			contentType: "application/json",
			body:        ``,
			wantCode:    "invalid_response",
		},
		{
			name:        "empty body with 204 on GET",
			status:      http.StatusNoContent,
			contentType: "application/json",
			body:        ``,
			wantCode:    "invalid_response",
		},
		{
			name:        "html with http 200",
			status:      http.StatusOK,
			contentType: "text/html",
			body:        `<html><body>challenge</body></html>`,
			wantCode:    "invalid_response",
		},
		{
			name:        "malformed json with http 200",
			status:      http.StatusOK,
			contentType: "application/json",
			body:        `{"success": true,`,
			wantCode:    "invalid_response",
		},
		{
			name:        "json array with http 200",
			status:      http.StatusOK,
			contentType: "application/json",
			body:        `[1,2,3]`,
			wantCode:    "invalid_response",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
				for k, v := range tt.headers {
					w.Header().Set(k, v)
				}
				w.Header().Set("Content-Type", tt.contentType)
				w.WriteHeader(tt.status)
				_, _ = w.Write([]byte(tt.body))
			}, time.Second)

			_, err := client.Do(context.Background(), Request{Method: http.MethodGet, Path: "/test"})
			if err == nil {
				t.Fatal("Do() error = nil, want API error")
			}
			var apiErr *Error
			if !errors.As(err, &apiErr) {
				t.Fatalf("error type = %T, want *Error", err)
			}
			if apiErr.Code != tt.wantCode {
				t.Errorf("code = %q, want %q", apiErr.Code, tt.wantCode)
			}
			if apiErr.Status != tt.status {
				t.Errorf("status = %d, want %d", apiErr.Status, tt.status)
			}
			if tt.wantMsg != "" && apiErr.Message != tt.wantMsg {
				t.Errorf("message = %q, want %q", apiErr.Message, tt.wantMsg)
			}
			if tt.wantRate == nil {
				if apiErr.RateLimit != nil {
					t.Errorf("rate limit = %+v, want nil", apiErr.RateLimit)
				}
			} else if apiErr.RateLimit == nil || *apiErr.RateLimit != *tt.wantRate {
				t.Errorf("rate limit = %+v, want %+v", apiErr.RateLimit, tt.wantRate)
			}
			if strings.Contains(apiErr.Message, "test-token") {
				t.Error("error message leaked the token")
			}
		})
	}
}

func TestDoEmptySuccess(t *testing.T) {
	client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}, time.Second)

	resp, err := client.Do(context.Background(), Request{Method: http.MethodDelete, Path: "/notifications/1"})
	if err != nil {
		t.Fatalf("Do() error = %v", err)
	}
	if string(resp.Raw) != `{"success":true,"message":"OK"}` {
		t.Errorf("raw = %s", resp.Raw)
	}
	if resp.Envelope.Success == nil || !*resp.Envelope.Success || resp.Envelope.Message != "OK" {
		t.Errorf("envelope = %+v", resp.Envelope)
	}
}

func TestDoTimeout(t *testing.T) {
	client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(300 * time.Millisecond):
		case <-r.Context().Done():
		}
	}, 30*time.Millisecond)

	_, err := client.Do(context.Background(), Request{Method: http.MethodGet, Path: "/slow"})
	if err == nil {
		t.Fatal("Do() error = nil, want timeout")
	}
	var apiErr *Error
	if !errors.As(err, &apiErr) || apiErr.Code != "timeout" {
		t.Fatalf("error = %#v, want timeout", err)
	}
}

func TestDoNetworkError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	server.Close()
	client, err := NewClient(server.URL+"/api/v2", "test-token", "v2ex-cli/test", time.Second)
	if err != nil {
		t.Fatalf("NewClient() error = %v", err)
	}
	_, err = client.Do(context.Background(), Request{Method: http.MethodGet, Path: "/member"})
	if err == nil {
		t.Fatal("Do() error = nil, want network error")
	}
	var apiErr *Error
	if !errors.As(err, &apiErr) || apiErr.Code != "network_error" {
		t.Fatalf("error = %#v, want network_error", err)
	}
	if strings.Contains(apiErr.Message, "test-token") {
		t.Error("error message leaked the token")
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestDoRedactsTokenFromErrors(t *testing.T) {
	t.Run("json error echoes token", func(t *testing.T) {
		client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"success":false,"message":"bad token test-token rejected"}`))
		}, time.Second)
		_, err := client.Do(context.Background(), Request{Method: http.MethodGet, Path: "/member"})
		var apiErr *Error
		if !errors.As(err, &apiErr) {
			t.Fatalf("error = %#v, want *Error", err)
		}
		if apiErr.Message != "bad token [REDACTED] rejected" {
			t.Errorf("message = %q", apiErr.Message)
		}
		if strings.Contains(apiErr.Message, "test-token") {
			t.Error("error message leaked the token")
		}
	})

	t.Run("html title echoes token", func(t *testing.T) {
		client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`<html><head><title>token test-token not found</title></head></html>`))
		}, time.Second)
		_, err := client.Do(context.Background(), Request{Method: http.MethodGet, Path: "/missing"})
		var apiErr *Error
		if !errors.As(err, &apiErr) {
			t.Fatalf("error = %#v, want *Error", err)
		}
		if strings.Contains(apiErr.Message, "test-token") || !strings.Contains(apiErr.Message, "[REDACTED]") {
			t.Errorf("message = %q, want redacted token", apiErr.Message)
		}
	})

	t.Run("network error echoes escaped token", func(t *testing.T) {
		const token = "tok en"
		client, err := NewClient("http://127.0.0.1:1/api/v2", token, "v2ex-cli/test", time.Second)
		if err != nil {
			t.Fatalf("NewClient() error = %v", err)
		}
		client.HTTP.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return nil, errors.New("proxy rejected credentials " + url.QueryEscape(client.Token) + " / " + client.Token)
		})
		_, err = client.Do(context.Background(), Request{Method: http.MethodGet, Path: "/member"})
		var apiErr *Error
		if !errors.As(err, &apiErr) || apiErr.Code != "network_error" {
			t.Fatalf("error = %#v, want network_error", err)
		}
		if strings.Contains(apiErr.Message, token) || strings.Contains(apiErr.Message, url.QueryEscape(token)) {
			t.Errorf("message = %q leaked token variants", apiErr.Message)
		}
		if !strings.Contains(apiErr.Message, "[REDACTED]") {
			t.Errorf("message = %q, want [REDACTED]", apiErr.Message)
		}
	})
}

func TestNormalizeBaseURL(t *testing.T) {
	valid := map[string]string{
		"":                                    DefaultBaseURL,
		"https://www.v2ex.com/api/v2/":        "https://www.v2ex.com/api/v2",
		"https://www.v2ex.com/api/v2///":      "https://www.v2ex.com/api/v2",
		"http://127.0.0.1:8080/api/v2/":       "http://127.0.0.1:8080/api/v2",
		"http://localhost:8080/api/v2":        "http://localhost:8080/api/v2",
		"http://[::1]:8080/api/v2":            "http://[::1]:8080/api/v2",
		"https://example.test/custom/prefix/": "https://example.test/custom/prefix",
		"  https://www.v2ex.com/api/v2  ":     "https://www.v2ex.com/api/v2",
	}
	for input, want := range valid {
		got, err := NormalizeBaseURL(input)
		if err != nil {
			t.Errorf("NormalizeBaseURL(%q) error = %v", input, err)
			continue
		}
		if got != want {
			t.Errorf("NormalizeBaseURL(%q) = %q, want %q", input, got, want)
		}
	}

	invalid := []string{
		"ftp://www.v2ex.com/api/v2",
		"www.v2ex.com/api/v2",
		"https://",
		"https://www.v2ex.com/api/v2?x=1",
		"https://www.v2ex.com/api/v2#frag",
		"https://user:pass@www.v2ex.com/api/v2",
		"https://www.v2ex.com/api v2",
		"http://www.v2ex.com/api/v2",
		"http://192.168.1.10/api/v2",
		"http://localhost.example.com/api/v2",
	}
	for _, input := range invalid {
		if got, err := NormalizeBaseURL(input); err == nil {
			t.Errorf("NormalizeBaseURL(%q) = %q, want error", input, got)
		}
	}
}

func TestResolveToken(t *testing.T) {
	noEnv := func(string) string { return "" }
	envWith := func(key string) string {
		if key == "V2EX_TOKEN" {
			return "env-token"
		}
		return ""
	}

	t.Run("environment wins", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("V2EX_TOKEN=file-token\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		got, err := ResolveToken(envWith, dir)
		if err != nil || got != "env-token" {
			t.Fatalf("ResolveToken() = %q, %v; want env-token", got, err)
		}
	})

	dotenvCases := []struct {
		name    string
		content string
		want    string
	}{
		{"plain", "V2EX_TOKEN=file-token\n", "file-token"},
		{"double quotes", "V2EX_TOKEN=\"file-token\"\n", "file-token"},
		{"single quotes", "V2EX_TOKEN='file-token'\n", "file-token"},
		{"export prefix", "export V2EX_TOKEN=file-token\n", "file-token"},
		{"export quoted", "export V2EX_TOKEN=\"file-token\"\r\n", "file-token"},
		{"comment and whitespace", "# comment\nOTHER=x\n  V2EX_TOKEN = file-token # inline\n", "file-token"},
		{"unquoted hash inside", "V2EX_TOKEN=file#token\n", "file#token"},
		{"empty value with comment", "V2EX_TOKEN=   # comment\n", ""},
		{"hash comment as empty value", "V2EX_TOKEN=# comment\n", ""},
		{"whitespace only value", "V2EX_TOKEN=   \n", ""},
		{"quoted value trimmed by resolver", "V2EX_TOKEN=\"  file-token  \"\n", "file-token"},
		{"bom", "\ufeffV2EX_TOKEN=file-token\n", "file-token"},
		{"escaped quote", "V2EX_TOKEN=\"file\\\"token\"\n", "file\"token"},
		{"other key only", "OTHER=value\n# V2EX_TOKEN=file-token\n", ""},
	}
	for _, tt := range dotenvCases {
		t.Run("dotenv "+tt.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, ".env"), []byte(tt.content), 0o600); err != nil {
				t.Fatal(err)
			}
			got, err := ResolveToken(noEnv, dir)
			if tt.want == "" {
				if !errors.Is(err, ErrNoToken) {
					t.Fatalf("ResolveToken() = %q, %v; want ErrNoToken", got, err)
				}
				return
			}
			if err != nil || got != tt.want {
				t.Fatalf("ResolveToken() = %q, %v; want %q", got, err, tt.want)
			}
		})
	}

	t.Run("missing", func(t *testing.T) {
		got, err := ResolveToken(noEnv, t.TempDir())
		if !errors.Is(err, ErrNoToken) || got != "" {
			t.Fatalf("ResolveToken() = %q, %v; want ErrNoToken", got, err)
		}
	})

	t.Run("empty env falls back to file", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("V2EX_TOKEN=file-token"), 0o600); err != nil {
			t.Fatal(err)
		}
		got, err := ResolveToken(func(key string) string {
			if key == "V2EX_TOKEN" {
				return "   "
			}
			return ""
		}, dir)
		if err != nil || got != "file-token" {
			t.Fatalf("ResolveToken() = %q, %v; want file-token", got, err)
		}
	})
}
