package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/toon-format/toon-go"
	"gopkg.in/yaml.v3"
)

const (
	fixtureNotifications = `{
  "success": true,
  "message": "Notifications 1-10/39",
  "result": [
    {
      "id": 28775123,
      "member_id": 373521,
      "for_member_id": 659766,
      "text": "<a href=\"/member/leena\" target=\"_blank\"><strong>leena</strong></a> 收藏了你发布的主题 › <a href=\"/t/1260087#reply2\" class=\"topic-link\">测试主题 &amp; 标题</a>",
      "payload": null,
      "payload_rendered": "",
      "created": 1795711531,
      "member": {"username": "leena"}
    },
    {
      "id": 28774034,
      "member_id": 45635,
      "for_member_id": 659766,
      "text": "<a href=\"/member/karlxu\" target=\"_blank\"><strong>karlxu</strong></a> 在主题里回复了你",
      "payload": "已 Star，请问支持吗？\n第二行",
      "payload_rendered": "<div class=\"markdown_body\"><p>已 Star，请问支持吗？</p></div>",
      "created": 1795689131,
      "member": {"username": "karlxu"}
    }
  ]
}`

	fixtureMember = `{
  "success": true,
  "result": {
    "avatar_large": "https://cdn.v2ex.com/avatar/dc5d/72a8/659766_large.png",
    "avatar_mini": "https://cdn.v2ex.com/avatar/dc5d/72a8/659766_mini.png",
    "avatar_normal": "https://cdn.v2ex.com/avatar/dc5d/72a8/659766_normal.png",
    "bio": null,
    "btc": "",
    "created": 1699008106,
    "github": "devcxl",
    "id": 659766,
    "last_modified": 1782702936,
    "location": null,
    "pro": 0,
    "pro_tier": 0,
    "psn": "",
    "tagline": null,
    "twitter": "",
    "url": "https://www.v2ex.com/u/devcxlcn",
    "username": "devcxlcn",
    "website": null
  }
}`

	fixtureToken = `{
  "success": true,
  "message": "Current token details",
  "result": {
    "created": 1798249834,
    "expiration": 2592000,
    "good_for_days": 30,
    "last_used": 1798250030,
    "scope": "everything",
    "token": "12345678-1234-1234-1234-123456789abc",
    "total_used": 1
  }
}`

	fixtureTokenCreated = `{
  "success": true,
  "message": "Token created",
  "result": {
    "token": "new-secret-token-1234567890"
  }
}`

	fixtureNode = `{
  "success": true,
  "message": "Node details found",
  "result": {
    "avatar": "https://cdn.v2ex.com/navatar/8613/985e/90_xxxlarge.png",
    "created": 1278683336,
    "footer": "",
    "founder_id": 0,
    "header": "这里讨论各种 Python 语言编程话题。",
    "id": 90,
    "last_modified": 1648339948,
    "name": "python",
    "title": "Python",
    "topics": 16299,
    "url": "https://www.v2ex.com/go/python"
  }
}`

	fixtureNodeTopics = `{
  "success": true,
  "message": "Node topics found",
  "pagination": {"pages": 815, "per_page": 20, "total": 16299},
  "result": [
    {
      "content": "第一页正文内容",
      "content_rendered": "<p>第一页正文内容</p>",
      "created": 1798174831,
      "id": 1267548,
      "last_modified": 1798174831,
      "last_reply_by": "julyclyde",
      "last_touched": 1798181044,
      "replies": 18,
      "stars": 0,
      "syntax": 1,
      "thanks": 1,
      "title": "dict 转 str 的时候怎么控制很细节的具体行为？",
      "url": "https://www.v2ex.com/t/1267548"
    },
    {
      "content": "第二页正文内容",
      "content_rendered": "<p>第二页正文内容</p>",
      "created": 1797566380,
      "id": 1265667,
      "last_modified": 1797566380,
      "last_reply_by": "agent00955",
      "last_touched": 1797586002,
      "replies": 7,
      "stars": 3,
      "syntax": 1,
      "thanks": 2,
      "title": "让 AI 写回测，少一行 shift(1)",
      "url": "https://www.v2ex.com/t/1265667"
    }
  ]
}`

	fixtureTopic = `{
  "success": true,
  "message": "Topic details found",
  "result": {
    "content": "Project Babel 2.0 is here.\r\n\r\n第二段。",
    "content_rendered": "<p>Project Babel 2.0 is here.</p><p>第二段。</p>",
    "created": 1272207387,
    "id": 1,
    "last_modified": 1495862399,
    "last_reply_by": "meetxie",
    "last_touched": 1752417936,
    "member": {
      "avatar": "https://cdn.v2ex.com/avatar/c4ca/4238/1_xxxlarge.png",
      "bio": "",
      "created": 1272203146,
      "github": "",
      "id": 1,
      "pro": 0,
      "pro_tier": 0,
      "url": "https://www.v2ex.com/member/Livid",
      "username": "Livid",
      "website": ""
    },
    "node": {
      "avatar": "https://cdn.v2ex.com/navatar/c4ca/4238/1_xxxlarge.png",
      "created": 1272206882,
      "footer": "",
      "founder_id": 0,
      "header": "",
      "id": 1,
      "last_modified": 1700044192,
      "name": "babel",
      "title": "Project Babel",
      "topics": 1123,
      "url": "https://www.v2ex.com/go/babel"
    },
    "replies": 178,
    "stars": 71,
    "supplements": [
      {
        "content": "补充说明内容",
        "content_rendered": "<p>补充说明内容</p>",
        "created": 1272290000,
        "id": 101,
        "syntax": 0
      }
    ],
    "syntax": 0,
    "thanks": 4,
    "title": "♥ Introducing Project Babel 2.0",
    "url": "https://www.v2ex.com/t/1"
  }
}`

	fixtureReplies = `{
  "success": true,
  "message": "Topic replies found",
  "pagination": {"pages": 9, "per_page": 20, "total": 178},
  "result": [
    {
      "content": "很高兴看到 v2ex 又回来了，等了你半天发第一贴了，憋死我了。\r\n\r\nnice work~",
      "content_rendered": "很高兴看到 v2ex 又回来了，等了你半天发第一贴了，憋死我了。<br /><br />nice work~",
      "created": 1272207477,
      "id": 1,
      "member": {
        "avatar": "https://cdn.v2ex.com/avatar/a87f/f679/4_large.png",
        "bio": "",
        "created": 1272207173,
        "github": "yuanhao",
        "id": 4,
        "pro": 0,
        "pro_tier": 0,
        "url": "https://www.v2ex.com/member/Jay",
        "username": "Jay",
        "website": "http://theboldapp.com"
      }
    },
    {
      "content": "回复第二楼",
      "content_rendered": "回复第二楼",
      "created": 1272207564,
      "id": 2,
      "member": {
        "avatar": "https://cdn.v2ex.com/avatar/c4ca/4238/1_xxxlarge.png",
        "bio": "",
        "created": 1272203146,
        "github": "",
        "id": 1,
        "pro": 0,
        "pro_tier": 0,
        "url": "https://www.v2ex.com/member/Livid",
        "username": "Livid",
        "website": ""
      }
    },
    {
      "content": "第三楼",
      "content_rendered": "第三楼",
      "created": 1272220126,
      "id": 34,
      "member": {
        "avatar": "https://cdn.v2ex.com/avatar/example.png",
        "bio": null,
        "created": 1272220000,
        "github": null,
        "id": 99,
        "pro": 0,
        "pro_tier": 0,
        "url": "https://www.v2ex.com/member/vayn",
        "username": "vayn",
        "website": null
      }
    }
  ]
}`

	fixtureNotificationDeleted = `{"success":true,"message":"Notification deleted"}`
	fixtureStickySuccess       = `{"success":true,"message":"Topic is now sticky for 1hr"}`
	fixtureBoostSuccess        = `{"success":true,"message":"Topic boosted to homepage"}`
)

type mockResponse struct {
	status  int
	body    string
	headers map[string]string
	delay   time.Duration
}

type recordedRequest struct {
	Method   string
	Path     string
	RawQuery string
	Header   http.Header
	Body     []byte
}

type mockAPI struct {
	t         *testing.T
	server    *httptest.Server
	authToken string

	mu       sync.Mutex
	routes   map[string]mockResponse
	requests []recordedRequest
}

func newMockAPI(t *testing.T, authToken string) *mockAPI {
	t.Helper()
	m := &mockAPI{
		t:         t,
		authToken: authToken,
		routes:    make(map[string]mockResponse),
	}
	m.server = httptest.NewServer(m)
	t.Cleanup(m.server.Close)

	m.setRoute("GET", "/api/v2/notifications", 200, fixtureNotifications, nil)
	m.setRoute("GET", "/api/v2/member", 200, fixtureMember, nil)
	m.setRoute("GET", "/api/v2/token", 200, fixtureToken, nil)
	m.setRoute("GET", "/api/v2/nodes/python", 200, fixtureNode, nil)
	m.setRoute("GET", "/api/v2/nodes/python/topics", 200, fixtureNodeTopics, nil)
	m.setRoute("GET", "/api/v2/topics/1", 200, fixtureTopic, nil)
	m.setRoute("GET", "/api/v2/topics/1/replies", 200, fixtureReplies, nil)
	m.setRoute("DELETE", "/api/v2/notifications/123456", 200, fixtureNotificationDeleted, nil)
	m.setRoute("POST", "/api/v2/topics/42/set-sticky", 200, fixtureStickySuccess, nil)
	m.setRoute("POST", "/api/v2/topics/7/boost", 200, fixtureBoostSuccess, nil)
	m.setRoute("POST", "/api/v2/tokens", 200, fixtureTokenCreated, nil)
	return m
}

func (m *mockAPI) setRoute(method, path string, status int, body string, headers map[string]string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.routes[method+" "+path] = mockResponse{status: status, body: body, headers: headers}
}

func (m *mockAPI) setRouteWithDelay(method, path string, status int, body string, delay time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.routes[method+" "+path] = mockResponse{status: status, body: body, delay: delay}
}

func (m *mockAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	record := recordedRequest{
		Method:   r.Method,
		Path:     r.URL.Path,
		RawQuery: r.URL.RawQuery,
		Header:   r.Header.Clone(),
		Body:     body,
	}

	m.mu.Lock()
	m.requests = append(m.requests, record)
	m.mu.Unlock()

	if m.authToken != "" && r.Header.Get("Authorization") != "Bearer "+m.authToken {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `{"success":false,"message":"Invalid token"}`)
		return
	}

	m.mu.Lock()
	route, ok := m.routes[r.Method+" "+r.URL.Path]
	m.mu.Unlock()
	if !ok {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusNotFound)
		_, _ = fmt.Fprintf(w, `{"success":false,"message":"mock route not found: %s %s"}`, r.Method, r.URL.Path)
		return
	}
	if route.delay > 0 {
		select {
		case <-time.After(route.delay):
		case <-r.Context().Done():
			return
		}
	}
	if _, hasType := route.headers["Content-Type"]; !hasType {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
	}
	for k, v := range route.headers {
		w.Header().Set(k, v)
	}
	w.WriteHeader(route.status)
	_, _ = io.WriteString(w, route.body)
}

func (m *mockAPI) requestsSnapshot() []recordedRequest {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]recordedRequest, len(m.requests))
	copy(out, m.requests)
	return out
}

func (m *mockAPI) resetRequests() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.requests = nil
}

func (m *mockAPI) baseURL() string {
	return m.server.URL + "/api/v2"
}

type harness struct {
	t      *testing.T
	app    *App
	mock   *mockAPI
	stdout bytes.Buffer
	stderr bytes.Buffer
}

func newHarness(t *testing.T, mock *mockAPI, envToken string) *harness {
	t.Helper()
	h := &harness{t: t, mock: mock}
	h.app = &App{
		Version: "test-version",
		Stdin:   strings.NewReader(""),
		Stdout:  &h.stdout,
		Stderr:  &h.stderr,
		Getenv: func(key string) string {
			if key == "V2EX_TOKEN" {
				return envToken
			}
			return ""
		},
		Dir:      t.TempDir(),
		Location: time.UTC,
	}
	return h
}

// run injects --base-url so tests never reach the real V2EX API.
func (h *harness) run(args ...string) (code int, stdout, stderr string) {
	h.t.Helper()
	full := append([]string{"--base-url", h.mock.baseURL()}, args...)
	return h.runRaw(full...)
}

func (h *harness) runRaw(args ...string) (code int, stdout, stderr string) {
	h.t.Helper()
	h.stdout.Reset()
	h.stderr.Reset()
	code = h.app.Run(args)
	return code, h.stdout.String(), h.stderr.String()
}

func decodeJSONMap(t *testing.T, s string) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal([]byte(s), &out); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, s)
	}
	return out
}

func decodeJSONExact(t *testing.T, s string) any {
	t.Helper()
	dec := json.NewDecoder(strings.NewReader(s))
	dec.UseNumber()
	var value any
	if err := dec.Decode(&value); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, s)
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		t.Fatalf("unexpected trailing JSON data\n%s", s)
	}
	return value
}

func requireJSONEqual(t *testing.T, got, want string) {
	t.Helper()
	gotValue := decodeJSONExact(t, got)
	wantValue := decodeJSONExact(t, want)
	if !reflect.DeepEqual(gotValue, wantValue) {
		t.Fatalf("JSON mismatch\n got: %s\nwant: %s", got, want)
	}
}

func requireContains(t *testing.T, text string, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if !strings.Contains(text, part) {
			t.Errorf("output does not contain %q\n--- output ---\n%s", part, text)
		}
	}
}

func requireNotContains(t *testing.T, text string, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if strings.Contains(text, part) {
			t.Errorf("output unexpectedly contains %q\n--- output ---\n%s", part, text)
		}
	}
}

func requireNoRequests(t *testing.T, mock *mockAPI) {
	t.Helper()
	if requests := mock.requestsSnapshot(); len(requests) != 0 {
		t.Fatalf("expected no requests, got %d: %+v", len(requests), requests)
	}
}

func requireSingleRequest(t *testing.T, mock *mockAPI) recordedRequest {
	t.Helper()
	requests := mock.requestsSnapshot()
	if len(requests) != 1 {
		t.Fatalf("expected 1 request, got %d: %+v", len(requests), requests)
	}
	return requests[0]
}

func requireErrorEnvelope(t *testing.T, stderr, format, wantCode string) map[string]any {
	t.Helper()
	var doc map[string]any
	switch format {
	case "json":
		doc = decodeJSONMap(t, stderr)
	case "yaml":
		if err := yaml.Unmarshal([]byte(stderr), &doc); err != nil {
			t.Fatalf("invalid YAML error output: %v\n%s", err, stderr)
		}
	case "toon":
		if err := toon.UnmarshalString(stderr, &doc); err != nil {
			t.Fatalf("invalid TOON error output: %v\n%s", err, stderr)
		}
	default:
		t.Fatalf("unsupported error format %q", format)
	}
	if doc["success"] != false {
		t.Errorf("success = %v, want false", doc["success"])
	}
	errorObject, ok := doc["error"].(map[string]any)
	if !ok {
		t.Fatalf("error field missing or not an object: %#v", doc)
	}
	if errorObject["code"] != wantCode {
		t.Errorf("error.code = %v, want %q", errorObject["code"], wantCode)
	}
	return errorObject
}

func requireTOONEqual(t *testing.T, got, want string) {
	t.Helper()
	var gotValue any
	if err := toon.UnmarshalString(got, &gotValue); err != nil {
		t.Fatalf("invalid TOON: %v\n%s", err, got)
	}
	var wantValue any
	if err := json.Unmarshal([]byte(want), &wantValue); err != nil {
		t.Fatalf("invalid want JSON: %v", err)
	}
	if !reflect.DeepEqual(gotValue, wantValue) {
		t.Fatalf("TOON mismatch\n got: %s\nwant: %s", got, want)
	}
}

func requireYAMLEqual(t *testing.T, got, want string) {
	t.Helper()
	var gotValue any
	if err := yaml.Unmarshal([]byte(got), &gotValue); err != nil {
		t.Fatalf("invalid YAML: %v\n%s", err, got)
	}
	var wantValue any
	if err := yaml.Unmarshal([]byte(want), &wantValue); err != nil {
		t.Fatalf("invalid want JSON: %v", err)
	}
	if !reflect.DeepEqual(gotValue, wantValue) {
		t.Fatalf("YAML mismatch\n got: %s\nwant: %s", got, want)
	}
}

func requireErrorAny(t *testing.T, stderr, wantCode string) map[string]any {
	t.Helper()
	trimmed := strings.TrimSpace(stderr)
	var doc map[string]any
	if strings.HasPrefix(trimmed, "{") {
		doc = decodeJSONMap(t, stderr)
	} else {
		if err := yaml.Unmarshal([]byte(stderr), &doc); err != nil {
			t.Fatalf("invalid structured error output: %v\n%s", err, stderr)
		}
	}
	if doc["success"] != false {
		t.Errorf("success = %v, want false", doc["success"])
	}
	errorObject, ok := doc["error"].(map[string]any)
	if !ok {
		t.Fatalf("error field missing or not an object: %#v\n%s", doc, stderr)
	}
	if errorObject["code"] != wantCode {
		t.Errorf("error.code = %v, want %q", errorObject["code"], wantCode)
	}
	return errorObject
}

func toonUnmarshalInto(s string, v any) error {
	return toon.UnmarshalString(s, v)
}
