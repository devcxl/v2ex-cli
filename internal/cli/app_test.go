package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func requireErrorJSON(t *testing.T, stderr, wantCode string) map[string]any {
	t.Helper()
	doc := decodeJSONMap(t, stderr)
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

func TestHelpAndVersion(t *testing.T) {
	mock := newMockAPI(t, "test-token")
	h := newHarness(t, mock, "")

	t.Run("no args prints top help", func(t *testing.T) {
		code, stdout, stderr := h.run()
		if code != 0 || stderr != "" {
			t.Fatalf("code = %d, stderr = %q", code, stderr)
		}
		requireContains(t, stdout, "V2EX API 2.0", "notifications list", "topics set-sticky", "V2EX_TOKEN", ".env")
	})

	t.Run("help flag", func(t *testing.T) {
		code, stdout, stderr := h.run("--help")
		if code != 0 || stderr != "" || stdout == "" {
			t.Fatalf("code = %d, stderr = %q, stdout empty = %v", code, stderr, stdout == "")
		}
		requireContains(t, stdout, "全局选项", "退出码")
	})

	t.Run("leaf help", func(t *testing.T) {
		code, stdout, stderr := h.run("topics", "set-sticky", "--help")
		if code != 0 || stderr != "" {
			t.Fatalf("code = %d, stderr = %q", code, stderr)
		}
		requireContains(t, stdout, "置顶自己的主题", "POST topics/:topic_id/set-sticky", "--duration", "示例")
	})

	t.Run("group help", func(t *testing.T) {
		code, stdout, stderr := h.run("topics", "--help")
		if code != 0 || stderr != "" {
			t.Fatalf("code = %d, stderr = %q", code, stderr)
		}
		requireContains(t, stdout, "topics get", "topics replies", "topics boost")
	})

	t.Run("nodes topics help is leaf", func(t *testing.T) {
		code, stdout, stderr := h.run("nodes", "topics", "--help")
		if code != 0 || stderr != "" {
			t.Fatalf("code = %d, stderr = %q", code, stderr)
		}
		requireContains(t, stdout, "获取指定节点下的主题", "GET nodes/:node_name/topics")
	})

	t.Run("help command with extra positional", func(t *testing.T) {
		code, stdout, stderr := h.run("help", "notifications", "list", "ignored")
		if code != 0 || stderr != "" {
			t.Fatalf("code = %d, stderr = %q", code, stderr)
		}
		requireContains(t, stdout, "获取最新提醒", "GET notifications")
	})

	t.Run("help with flag first", func(t *testing.T) {
		code, stdout, stderr := h.run("--help", "nodes")
		if code != 0 || stderr != "" {
			t.Fatalf("code = %d, stderr = %q", code, stderr)
		}
		requireContains(t, stdout, "nodes get", "nodes topics")
	})

	t.Run("help member", func(t *testing.T) {
		code, stdout, stderr := h.run("help", "member")
		if code != 0 || stderr != "" {
			t.Fatalf("code = %d, stderr = %q", code, stderr)
		}
		requireContains(t, stdout, "GET member")
	})

	t.Run("help help", func(t *testing.T) {
		code, stdout, stderr := h.run("help", "help")
		if code != 0 || stderr != "" || !strings.Contains(stdout, "V2EX API 2.0") {
			t.Fatalf("code = %d, stderr = %q", code, stderr)
		}
	})

	t.Run("unknown help topic", func(t *testing.T) {
		code, stdout, stderr := h.run("help", "nope")
		if code != 2 || stdout != "" {
			t.Fatalf("code = %d, stdout = %q", code, stdout)
		}
		requireErrorJSON(t, stderr, "unknown_help_topic")
	})

	t.Run("flag version", func(t *testing.T) {
		code, stdout, stderr := h.run("--version")
		if code != 0 || stderr != "" || stdout != "v2ex test-version\n" {
			t.Fatalf("code = %d, stdout = %q, stderr = %q", code, stdout, stderr)
		}
	})

	t.Run("version command", func(t *testing.T) {
		// Non-TTY auto output is JSON.
		code, stdout, stderr := h.run("version")
		if code != 0 || stderr != "" {
			t.Fatalf("code = %d, stderr = %q", code, stderr)
		}
		requireJSONEqual(t, stdout, `{"version":"test-version"}`)

		// TTY auto output is the human-readable version line.
		h.app.StdoutIsTTY = true
		defer func() { h.app.StdoutIsTTY = false }()
		code, stdout, stderr = h.run("version")
		if code != 0 || stderr != "" || stdout != "v2ex test-version\n" {
			t.Fatalf("code = %d, stdout = %q, stderr = %q", code, stdout, stderr)
		}
	})

	t.Run("version command json", func(t *testing.T) {
		code, stdout, stderr := h.run("version", "--json")
		if code != 0 || stderr != "" {
			t.Fatalf("code = %d, stderr = %q", code, stderr)
		}
		requireJSONEqual(t, stdout, `{"version":"test-version"}`)

		code, stdout, stderr = h.run("version", "--json", "--compact")
		if code != 0 || stderr != "" || stdout != "{\"version\":\"test-version\"}\n" {
			t.Fatalf("code = %d, stdout = %q, stderr = %q", code, stdout, stderr)
		}
	})

	requireNoRequests(t, mock)
}

func TestReadCommandsJSON(t *testing.T) {
	mock := newMockAPI(t, "test-token")
	h := newHarness(t, mock, "test-token")

	tests := []struct {
		name        string
		args        []string
		wantMethod  string
		wantPath    string
		wantQuery   string
		wantFixture string
	}{
		{"notifications alias", []string{"notifications"}, "GET", "/api/v2/notifications", "p=1", fixtureNotifications},
		{"notifications list page", []string{"notifications", "list", "--page", "2"}, "GET", "/api/v2/notifications", "p=2", fixtureNotifications},
		{"notifications short flag", []string{"notifications", "-p2"}, "GET", "/api/v2/notifications", "p=2", fixtureNotifications},
		{"member", []string{"member"}, "GET", "/api/v2/member", "", fixtureMember},
		{"token alias", []string{"token"}, "GET", "/api/v2/token", "", fixtureToken},
		{"token show", []string{"token", "show"}, "GET", "/api/v2/token", "", fixtureToken},
		{"nodes get", []string{"nodes", "get", "python"}, "GET", "/api/v2/nodes/python", "", fixtureNode},
		{"nodes topics page", []string{"nodes", "topics", "python", "--page=2"}, "GET", "/api/v2/nodes/python/topics", "p=2", fixtureNodeTopics},
		{"topics get", []string{"topics", "get", "1"}, "GET", "/api/v2/topics/1", "", fixtureTopic},
		{"topics replies page", []string{"topics", "replies", "1", "--page", "2"}, "GET", "/api/v2/topics/1/replies", "p=2", fixtureReplies},
		{"flags before command", []string{"--format=json", "--page", "3", "notifications", "list"}, "GET", "/api/v2/notifications", "p=3", fixtureNotifications},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock.resetRequests()
			code, stdout, stderr := h.run(tt.args...)
			if code != 0 || stderr != "" {
				t.Fatalf("code = %d, stderr = %q", code, stderr)
			}
			requireJSONEqual(t, stdout, tt.wantFixture)

			req := requireSingleRequest(t, mock)
			if req.Method != tt.wantMethod {
				t.Errorf("method = %s, want %s", req.Method, tt.wantMethod)
			}
			if req.Path != tt.wantPath {
				t.Errorf("path = %s, want %s", req.Path, tt.wantPath)
			}
			if req.RawQuery != tt.wantQuery {
				t.Errorf("query = %q, want %q", req.RawQuery, tt.wantQuery)
			}
			if got := req.Header.Get("Authorization"); got != "Bearer test-token" {
				t.Errorf("Authorization = %q", got)
			}
			if got := req.Header.Get("Accept"); got != "application/json" {
				t.Errorf("Accept = %q", got)
			}
			if got := req.Header.Get("User-Agent"); got != "v2ex-cli/test-version" {
				t.Errorf("User-Agent = %q", got)
			}
		})
	}
}

func TestReadCommandsText(t *testing.T) {
	mock := newMockAPI(t, "test-token")
	h := newHarness(t, mock, "test-token")

	t.Run("notifications", func(t *testing.T) {
		code, stdout, stderr := h.run("notifications", "--format", "text")
		if code != 0 || stderr != "" {
			t.Fatalf("code = %d, stderr = %q", code, stderr)
		}
		requireContains(t, stdout,
			"Notifications 1-10/39",
			"#28775123 · "+formatTime(1795711531, time.UTC)+" · leena",
			"leena 收藏了你发布的主题 › 测试主题 & 标题",
			"#28774034 · "+formatTime(1795689131, time.UTC)+" · karlxu",
			"内容: 已 Star，请问支持吗？",
			"第二行",
		)
		requireNotContains(t, stdout, "<a href", "<strong>", "&amp;")
	})

	t.Run("member", func(t *testing.T) {
		code, stdout, stderr := h.run("member", "-f", "text")
		if code != 0 || stderr != "" {
			t.Fatalf("code = %d, stderr = %q", code, stderr)
		}
		requireContains(t, stdout,
			"devcxlcn（ID 659766）",
			"URL: https://www.v2ex.com/u/devcxlcn",
			"GitHub: devcxl",
			"创建时间: "+formatTime(1699008106, time.UTC),
			"PRO: 无",
		)
		requireNotContains(t, stdout, "简介:", "所在地:", "网站:")
	})

	t.Run("token show masks by default", func(t *testing.T) {
		fullToken := "12345678-1234-1234-1234-123456789abc"
		code, stdout, stderr := h.run("token", "--format", "text")
		if code != 0 || stderr != "" {
			t.Fatalf("code = %d, stderr = %q", code, stderr)
		}
		requireContains(t, stdout,
			"当前令牌",
			"Scope: everything",
			"创建时间: "+formatTime(1798249834, time.UTC),
			"有效期: 30 天",
			"到期时间: "+formatTime(1798249834+2592000, time.UTC),
			"剩余有效: 30 天",
			"最后使用: "+formatTime(1798250030, time.UTC),
			"使用次数: 1",
			"Token: 12345678…9abc（使用 --show-token 显示完整值）",
		)
		requireNotContains(t, stdout, fullToken)
	})

	t.Run("token show with show-token", func(t *testing.T) {
		code, stdout, stderr := h.run("token", "show", "--show-token", "--format", "text")
		if code != 0 || stderr != "" {
			t.Fatalf("code = %d, stderr = %q", code, stderr)
		}
		requireContains(t, stdout, "Token: 12345678-1234-1234-1234-123456789abc\n")
	})

	t.Run("node", func(t *testing.T) {
		code, stdout, stderr := h.run("nodes", "get", "python", "--format", "text")
		if code != 0 || stderr != "" {
			t.Fatalf("code = %d, stderr = %q", code, stderr)
		}
		requireContains(t, stdout,
			"Python（python）· 节点 #90",
			"URL: https://www.v2ex.com/go/python",
			"主题数: 16299",
			"节点说明: 这里讨论各种 Python 语言编程话题。",
			"头像: https://cdn.v2ex.com/navatar/8613/985e/90_xxxlarge.png",
		)
	})

	t.Run("node topics", func(t *testing.T) {
		code, stdout, stderr := h.run("nodes", "topics", "python", "--page", "2", "--format", "text")
		if code != 0 || stderr != "" {
			t.Fatalf("code = %d, stderr = %q", code, stderr)
		}
		requireContains(t, stdout,
			"节点 python 的主题 · 第 2/815 页 · 共 16299 条 · 每页 20 条",
			"1267548",
			"18",
			formatTime(1798181044, time.UTC),
			"dict 转 str 的时候怎么控制很细节的具体行为？",
			"1265667",
			"让 AI 写回测，少一行 shift(1)",
		)
	})

	t.Run("topic", func(t *testing.T) {
		code, stdout, stderr := h.run("topics", "get", "1", "--format", "text")
		if code != 0 || stderr != "" {
			t.Fatalf("code = %d, stderr = %q", code, stderr)
		}
		requireContains(t, stdout,
			"♥ Introducing Project Babel 2.0（主题 #1）",
			"URL: https://www.v2ex.com/t/1",
			"节点: Project Babel（babel）",
			"作者: Livid（ID 1）",
			"创建时间: "+formatTime(1272207387, time.UTC),
			"最后活动: "+formatTime(1752417936, time.UTC),
			"回复: 178 · 收藏: 71 · 感谢: 4",
			"最后回复: meetxie",
			"Project Babel 2.0 is here.",
			"第二段。",
			"--- 补充 #101（"+formatTime(1272290000, time.UTC)+"）---",
			"补充说明内容",
		)
		requireNotContains(t, stdout, "<p>", "\r")
	})

	t.Run("replies", func(t *testing.T) {
		code, stdout, stderr := h.run("topics", "replies", "1", "--format", "text")
		if code != 0 || stderr != "" {
			t.Fatalf("code = %d, stderr = %q", code, stderr)
		}
		requireContains(t, stdout,
			"主题 #1 的回复 · 第 1/9 页 · 共 178 条 · 每页 20 条",
			"#1 · Jay · "+formatTime(1272207477, time.UTC),
			"  很高兴看到 v2ex 又回来了，等了你半天发第一贴了，憋死我了。",
			"  nice work~",
			"#2 · Livid",
			"  回复第二楼",
			"#34 · vayn",
		)
		requireNotContains(t, stdout, "\r")
	})
}

func TestMutationCommands(t *testing.T) {
	mock := newMockAPI(t, "test-token")
	h := newHarness(t, mock, "test-token")

	t.Run("delete notification json", func(t *testing.T) {
		mock.resetRequests()
		code, stdout, stderr := h.run("notifications", "delete", "123456", "--yes")
		if code != 0 || stderr != "" {
			t.Fatalf("code = %d, stderr = %q", code, stderr)
		}
		requireJSONEqual(t, stdout, fixtureNotificationDeleted)
		req := requireSingleRequest(t, mock)
		if req.Method != "DELETE" || req.Path != "/api/v2/notifications/123456" || req.RawQuery != "" {
			t.Errorf("request = %s %s?%s", req.Method, req.Path, req.RawQuery)
		}
		if len(req.Body) != 0 {
			t.Errorf("DELETE body = %q, want empty", req.Body)
		}
	})

	t.Run("delete notification text", func(t *testing.T) {
		mock.resetRequests()
		code, stdout, stderr := h.run("notifications", "delete", "123456", "--yes", "--format", "text")
		if code != 0 || stderr != "" || stdout != "Notification deleted\n" {
			t.Fatalf("code = %d, stdout = %q, stderr = %q", code, stdout, stderr)
		}
	})

	t.Run("delete requires yes in non-interactive mode", func(t *testing.T) {
		mock.resetRequests()
		code, stdout, stderr := h.run("notifications", "delete", "123456")
		if code != 2 || stdout != "" {
			t.Fatalf("code = %d, stdout = %q", code, stdout)
		}
		requireErrorJSON(t, stderr, "confirmation_required")
		requireNoRequests(t, mock)
	})

	t.Run("set sticky default duration", func(t *testing.T) {
		mock.resetRequests()
		code, stdout, stderr := h.run("topics", "set-sticky", "42", "--yes")
		if code != 0 || stderr != "" {
			t.Fatalf("code = %d, stderr = %q", code, stderr)
		}
		requireJSONEqual(t, stdout, fixtureStickySuccess)
		req := requireSingleRequest(t, mock)
		if req.Method != "POST" || req.Path != "/api/v2/topics/42/set-sticky" || req.RawQuery != "duration=15min" {
			t.Errorf("request = %s %s?%s", req.Method, req.Path, req.RawQuery)
		}
		if len(req.Body) != 0 {
			t.Errorf("POST body = %q, want empty", req.Body)
		}
	})

	t.Run("set sticky duration alias and text output", func(t *testing.T) {
		mock.resetRequests()
		code, stdout, stderr := h.run("topics", "set-sticky", "42", "--duration", "1h", "--yes", "--format", "text")
		if code != 0 || stderr != "" || stdout != "Topic is now sticky for 1hr\n" {
			t.Fatalf("code = %d, stdout = %q, stderr = %q", code, stdout, stderr)
		}
		req := requireSingleRequest(t, mock)
		if req.RawQuery != "duration=1hr" {
			t.Errorf("query = %q, want duration=1hr", req.RawQuery)
		}
	})

	t.Run("set sticky 8hr", func(t *testing.T) {
		mock.resetRequests()
		code, _, stderr := h.run("topics", "set-sticky", "42", "--duration=8hr", "--yes")
		if code != 0 || stderr != "" {
			t.Fatalf("code = %d, stderr = %q", code, stderr)
		}
		if req := requireSingleRequest(t, mock); req.RawQuery != "duration=8hr" {
			t.Errorf("query = %q, want duration=8hr", req.RawQuery)
		}
	})

	t.Run("boost", func(t *testing.T) {
		mock.resetRequests()
		code, stdout, stderr := h.run("topics", "boost", "7", "--yes", "--format", "text")
		if code != 0 || stderr != "" || stdout != "Topic boosted to homepage\n" {
			t.Fatalf("code = %d, stdout = %q, stderr = %q", code, stdout, stderr)
		}
		req := requireSingleRequest(t, mock)
		if req.Method != "POST" || req.Path != "/api/v2/topics/7/boost" || req.RawQuery != "" {
			t.Errorf("request = %s %s?%s", req.Method, req.Path, req.RawQuery)
		}
		if len(req.Body) != 0 {
			t.Errorf("POST body = %q, want empty", req.Body)
		}
	})

	t.Run("token create json", func(t *testing.T) {
		mock.resetRequests()
		code, stdout, stderr := h.run("token", "create", "--scope", "regular", "--expiration", "60d", "--yes")
		if code != 0 || stderr != "" {
			t.Fatalf("code = %d, stderr = %q", code, stderr)
		}
		requireJSONEqual(t, stdout, fixtureTokenCreated)
		req := requireSingleRequest(t, mock)
		if req.Method != "POST" || req.Path != "/api/v2/tokens" {
			t.Errorf("request = %s %s", req.Method, req.Path)
		}
		if got := req.Header.Get("Content-Type"); got != "application/json" {
			t.Errorf("Content-Type = %q", got)
		}
		var body map[string]any
		if err := json.Unmarshal(req.Body, &body); err != nil {
			t.Fatalf("request body is not JSON: %v (%q)", err, req.Body)
		}
		if body["scope"] != "regular" || body["expiration"] != float64(5184000) {
			t.Errorf("body = %#v", body)
		}
	})

	t.Run("token create text with raw seconds", func(t *testing.T) {
		mock.resetRequests()
		code, stdout, stderr := h.run("token", "create", "--scope", "everything", "--expiration", "15552000", "--yes", "--format", "text")
		if code != 0 || stderr != "" {
			t.Fatalf("code = %d, stderr = %q", code, stderr)
		}
		requireContains(t, stdout,
			"新令牌已创建（请立即保存，之后可能无法再次完整查看）",
			"Token: new-secret-token-1234567890",
		)
		req := requireSingleRequest(t, mock)
		var body map[string]any
		if err := json.Unmarshal(req.Body, &body); err != nil {
			t.Fatalf("request body is not JSON: %v (%q)", err, req.Body)
		}
		if body["scope"] != "everything" || body["expiration"] != float64(15552000) {
			t.Errorf("body = %#v", body)
		}
	})

	t.Run("token create requires flags", func(t *testing.T) {
		mock.resetRequests()
		code, stdout, stderr := h.run("token", "create", "--expiration", "30d", "--yes")
		if code != 2 || stdout != "" {
			t.Fatalf("code = %d, stdout = %q", code, stdout)
		}
		requireErrorJSON(t, stderr, "missing_required_flag")
		requireNoRequests(t, mock)

		code, stdout, stderr = h.run("token", "create", "--scope", "regular", "--yes")
		if code != 2 || stdout != "" {
			t.Fatalf("code = %d, stdout = %q", code, stdout)
		}
		requireErrorJSON(t, stderr, "missing_required_flag")
		requireNoRequests(t, mock)
	})
}

func TestInteractiveConfirmation(t *testing.T) {
	mock := newMockAPI(t, "test-token")
	h := newHarness(t, mock, "test-token")
	h.app.StdoutIsTTY = true
	h.app.StdinIsTTY = true

	t.Run("confirm y", func(t *testing.T) {
		mock.resetRequests()
		h.app.Stdin = strings.NewReader("y\n")
		code, stdout, stderr := h.run("notifications", "delete", "123456")
		if code != 0 || stdout != "Notification deleted\n" {
			t.Fatalf("code = %d, stdout = %q, stderr = %q", code, stdout, stderr)
		}
		requireContains(t, stderr, "确认删除提醒 #123456？此操作不可撤销。 [y/N] ")
		requireSingleRequest(t, mock)
	})

	t.Run("confirm uppercase without newline", func(t *testing.T) {
		mock.resetRequests()
		h.app.Stdin = strings.NewReader("YES")
		code, stdout, stderr := h.run("notifications", "delete", "123456")
		if code != 0 || stdout != "Notification deleted\n" {
			t.Fatalf("code = %d, stdout = %q, stderr = %q", code, stdout, stderr)
		}
		requireSingleRequest(t, mock)
	})

	t.Run("confirm no", func(t *testing.T) {
		mock.resetRequests()
		h.app.Stdin = strings.NewReader("n\n")
		code, stdout, stderr := h.run("notifications", "delete", "123456")
		if code != 1 || stdout != "" {
			t.Fatalf("code = %d, stdout = %q", code, stdout)
		}
		requireContains(t, stderr, "确认删除提醒 #123456？此操作不可撤销。 [y/N] ", "错误: 操作已取消")
		requireNoRequests(t, mock)
	})

	t.Run("confirm EOF", func(t *testing.T) {
		mock.resetRequests()
		h.app.Stdin = strings.NewReader("")
		code, stdout, stderr := h.run("notifications", "delete", "123456")
		if code != 1 || stdout != "" {
			t.Fatalf("code = %d, stdout = %q", code, stdout)
		}
		requireContains(t, stderr, "未收到确认输入")
		requireNoRequests(t, mock)
	})

	t.Run("json output never prompts", func(t *testing.T) {
		mock.resetRequests()
		h.app.Stdin = strings.NewReader("y\n")
		code, stdout, stderr := h.run("notifications", "delete", "123456", "--json")
		if code != 2 || stdout != "" {
			t.Fatalf("code = %d, stdout = %q", code, stdout)
		}
		requireErrorJSON(t, stderr, "confirmation_required")
		requireNotContains(t, stderr, "[y/N]")
		requireNoRequests(t, mock)
	})

	t.Run("boost prompt explains cost", func(t *testing.T) {
		mock.resetRequests()
		h.app.Stdin = strings.NewReader("y\n")
		code, stdout, stderr := h.run("topics", "boost", "7")
		if code != 0 || stdout != "Topic boosted to homepage\n" {
			t.Fatalf("code = %d, stdout = %q, stderr = %q", code, stdout, stderr)
		}
		requireContains(t, stderr, "确认将主题 #7 放置到首页？", "100 铜币", "[y/N]")
		requireSingleRequest(t, mock)
	})

	t.Run("yes skips prompt", func(t *testing.T) {
		mock.resetRequests()
		h.app.Stdin = strings.NewReader("")
		code, stdout, stderr := h.run("topics", "boost", "7", "--yes")
		if code != 0 || stdout != "Topic boosted to homepage\n" || stderr != "" {
			t.Fatalf("code = %d, stdout = %q, stderr = %q", code, stdout, stderr)
		}
		requireSingleRequest(t, mock)
	})
}

func TestOutputModesAndSelect(t *testing.T) {
	mock := newMockAPI(t, "test-token")
	h := newHarness(t, mock, "test-token")

	t.Run("TTY auto is text", func(t *testing.T) {
		h.app.StdoutIsTTY = true
		defer func() { h.app.StdoutIsTTY = false }()
		code, stdout, stderr := h.run("member")
		if code != 0 || stderr != "" {
			t.Fatalf("code = %d, stderr = %q", code, stderr)
		}
		requireContains(t, stdout, "devcxlcn（ID 659766）")
		requireNotContains(t, stdout, `"success"`)
	})

	t.Run("json flag overrides TTY", func(t *testing.T) {
		h.app.StdoutIsTTY = true
		defer func() { h.app.StdoutIsTTY = false }()
		code, stdout, stderr := h.run("member", "--json")
		if code != 0 || stderr != "" {
			t.Fatalf("code = %d, stderr = %q", code, stderr)
		}
		requireJSONEqual(t, stdout, fixtureMember)
	})

	t.Run("select on TTY implies JSON", func(t *testing.T) {
		h.app.StdoutIsTTY = true
		defer func() { h.app.StdoutIsTTY = false }()
		code, stdout, stderr := h.run("member", "--select", "id,username")
		if code != 0 || stderr != "" {
			t.Fatalf("code = %d, stderr = %q", code, stderr)
		}
		doc := decodeJSONMap(t, stdout)
		result, _ := doc["result"].(map[string]any)
		if len(result) != 2 || result["id"] != float64(659766) || result["username"] != "devcxlcn" {
			t.Fatalf("result = %#v", result)
		}
	})

	t.Run("compact on TTY implies JSON", func(t *testing.T) {
		h.app.StdoutIsTTY = true
		defer func() { h.app.StdoutIsTTY = false }()
		code, stdout, stderr := h.run("member", "--compact")
		if code != 0 || stderr != "" {
			t.Fatalf("code = %d, stderr = %q", code, stderr)
		}
		if strings.Count(strings.TrimSuffix(stdout, "\n"), "\n") != 0 {
			t.Fatalf("compact output is not one line: %q", stdout)
		}
		requireJSONEqual(t, stdout, fixtureMember)
	})

	t.Run("select list nested", func(t *testing.T) {
		code, stdout, stderr := h.run("topics", "replies", "1", "--select", "id,member.username,content")
		if code != 0 || stderr != "" {
			t.Fatalf("code = %d, stderr = %q", code, stderr)
		}
		doc := decodeJSONMap(t, stdout)
		results, _ := doc["result"].([]any)
		if len(results) != 3 {
			t.Fatalf("result length = %d", len(results))
		}
		for _, raw := range results {
			item := raw.(map[string]any)
			if len(item) != 3 {
				t.Errorf("item keys = %#v, want 3 keys", item)
			}
			if _, ok := item["content_rendered"]; ok {
				t.Error("content_rendered should be omitted")
			}
			if _, ok := item["id"]; !ok {
				t.Error("id missing")
			}
			member, ok := item["member"].(map[string]any)
			if !ok || len(member) != 1 || member["username"] == nil {
				t.Errorf("member = %#v", item["member"])
			}
			if _, ok := item["content"]; !ok {
				t.Error("content missing")
			}
		}
		requireContains(t, stdout, `"pagination"`, `"message": "Topic replies found"`)
	})

	t.Run("select single nested", func(t *testing.T) {
		code, stdout, stderr := h.run("topics", "get", "1", "--select", "node.title,node.name,member.username,id")
		if code != 0 || stderr != "" {
			t.Fatalf("code = %d, stderr = %q", code, stderr)
		}
		doc := decodeJSONMap(t, stdout)
		result := doc["result"].(map[string]any)
		keys := sortedKeys(result)
		if strings.Join(keys, ",") != "id,member,node" {
			t.Errorf("top-level keys = %v", keys)
		}
		if len(result["node"].(map[string]any)) != 2 {
			t.Errorf("node = %#v", result["node"])
		}
		if len(result["member"].(map[string]any)) != 1 {
			t.Errorf("member = %#v", result["member"])
		}
	})

	t.Run("select overlapping parent and child", func(t *testing.T) {
		code, stdout, stderr := h.run("topics", "get", "1", "--select", "member,member.username,id")
		if code != 0 || stderr != "" {
			t.Fatalf("code = %d, stderr = %q", code, stderr)
		}
		doc := decodeJSONMap(t, stdout)
		result := doc["result"].(map[string]any)
		member, ok := result["member"].(map[string]any)
		if !ok || member["username"] != "Livid" || member["url"] == nil {
			t.Errorf("member = %#v", result["member"])
		}
		if result["id"] != float64(1) {
			t.Errorf("id = %v", result["id"])
		}
	})

	t.Run("select no match", func(t *testing.T) {
		mock.resetRequests()
		code, stdout, stderr := h.run("member", "--select", "does_not_exist")
		if code != 1 || stdout != "" {
			t.Fatalf("code = %d, stdout = %q", code, stdout)
		}
		requireErrorJSON(t, stderr, "select_no_match")
		requireSingleRequest(t, mock)
	})

	t.Run("compact JSON", func(t *testing.T) {
		code, stdout, stderr := h.run("member", "--compact")
		if code != 0 || stderr != "" {
			t.Fatalf("code = %d, stderr = %q", code, stderr)
		}
		if !strings.HasSuffix(stdout, "\n") || strings.Count(strings.TrimSuffix(stdout, "\n"), "\n") != 0 {
			t.Fatalf("compact output is not one line: %q", stdout)
		}
		requireJSONEqual(t, stdout, fixtureMember)
	})

	t.Run("json false with text format", func(t *testing.T) {
		code, stdout, stderr := h.run("member", "--json=false", "--format", "text")
		if code != 0 || stderr != "" || !strings.Contains(stdout, "devcxlcn（ID 659766）") {
			t.Fatalf("code = %d, stdout = %q, stderr = %q", code, stdout, stderr)
		}
	})

	t.Run("output option conflicts", func(t *testing.T) {
		cases := []struct {
			name     string
			args     []string
			wantCode string
		}{
			{"json and text format", []string{"member", "--json", "--format", "text"}, "option_conflict"},
			{"select and text format", []string{"member", "--format", "text", "--select", "id"}, "option_conflict"},
			{"compact and text format", []string{"member", "--format", "text", "--compact"}, "option_conflict"},
			{"invalid format", []string{"member", "--format", "yaml"}, "invalid_format"},
			{"empty format", []string{"member", "--format="}, "invalid_format"},
			{"invalid select empty segment", []string{"member", "--select", "id,,title"}, "invalid_select"},
			{"invalid select dot", []string{"member", "--select", "member..username"}, "invalid_select"},
			{"invalid select char", []string{"member", "--select", "id;drop"}, "invalid_select"},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				mock.resetRequests()
				code, stdout, stderr := h.run(tc.args...)
				if code != 2 || stdout != "" {
					t.Fatalf("code = %d, stdout = %q, stderr = %q", code, stdout, stderr)
				}
				// Some conflicts fail during output resolution, which falls back
				// to the default (JSON for non-TTY) when rendering the error.
				if strings.HasPrefix(stderr, "{") {
					requireErrorJSON(t, stderr, tc.wantCode)
				} else if !strings.Contains(stderr, "用法错误") {
					t.Errorf("stderr is neither JSON nor a usage error: %q", stderr)
				}
				requireNoRequests(t, mock)
			})
		}
	})
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	for i := 0; i < len(keys); i++ {
		for j := i + 1; j < len(keys); j++ {
			if keys[j] < keys[i] {
				keys[i], keys[j] = keys[j], keys[i]
			}
		}
	}
	return keys
}

func TestAPIErrors(t *testing.T) {
	t.Run("json 404 includes status and rate limit", func(t *testing.T) {
		mock := newMockAPI(t, "test-token")
		mock.setRoute("GET", "/api/v2/member", 404, `{"success":false,"message":"Notification not found"}`, map[string]string{
			"X-Rate-Limit-Limit":     "600",
			"X-Rate-Limit-Remaining": "0",
			"X-Rate-Limit-Reset":     "1798254211",
		})
		h := newHarness(t, mock, "test-token")
		code, stdout, stderr := h.run("member")
		if code != 1 || stdout != "" {
			t.Fatalf("code = %d, stdout = %q", code, stdout)
		}
		errObj := requireErrorJSON(t, stderr, "not_found")
		if errObj["status"] != float64(404) || errObj["message"] != "Notification not found" {
			t.Errorf("error = %#v", errObj)
		}
		rate, ok := errObj["rate_limit"].(map[string]any)
		if !ok || rate["limit"] != float64(600) || rate["remaining"] != float64(0) || rate["reset"] != float64(1798254211) {
			t.Errorf("rate_limit = %#v", errObj["rate_limit"])
		}
		if _, hasHint := errObj["hint"]; hasHint {
			t.Errorf("unexpected hint: %#v", errObj["hint"])
		}
	})

	t.Run("text 404", func(t *testing.T) {
		mock := newMockAPI(t, "test-token")
		mock.setRoute("GET", "/api/v2/member", 404, `{"success":false,"message":"Notification not found"}`, nil)
		h := newHarness(t, mock, "test-token")
		code, stdout, stderr := h.run("member", "--format", "text")
		if code != 1 || stdout != "" || stderr != "错误: Notification not found\n" {
			t.Fatalf("code = %d, stdout = %q, stderr = %q", code, stdout, stderr)
		}
	})

	t.Run("unauthorized", func(t *testing.T) {
		mock := newMockAPI(t, "other-token")
		h := newHarness(t, mock, "test-token")
		code, stdout, stderr := h.run("member")
		if code != 1 || stdout != "" {
			t.Fatalf("code = %d, stdout = %q", code, stdout)
		}
		errObj := requireErrorJSON(t, stderr, "unauthorized")
		if errObj["status"] != float64(401) {
			t.Errorf("status = %v", errObj["status"])
		}
		hint, _ := errObj["hint"].(string)
		if !strings.Contains(hint, "V2EX_TOKEN") {
			t.Errorf("hint = %q", hint)
		}
	})

	t.Run("rate limited", func(t *testing.T) {
		mock := newMockAPI(t, "test-token")
		mock.setRoute("GET", "/api/v2/member", 429, `{"success":false,"message":"Too many requests"}`, map[string]string{
			"X-Rate-Limit-Limit":     "600",
			"X-Rate-Limit-Remaining": "0",
			"X-Rate-Limit-Reset":     "1798254211",
		})
		h := newHarness(t, mock, "test-token")
		code, stdout, stderr := h.run("member", "--format", "text")
		if code != 1 || stdout != "" {
			t.Fatalf("code = %d, stdout = %q", code, stdout)
		}
		requireContains(t, stderr, "错误: Too many requests", "速率限制已用尽", formatTime(1798254211, time.UTC))
	})

	t.Run("rate limited json", func(t *testing.T) {
		mock := newMockAPI(t, "test-token")
		mock.setRoute("GET", "/api/v2/member", 429, `{"success":false,"message":"Too many requests"}`, map[string]string{
			"X-Rate-Limit-Limit":     "600",
			"X-Rate-Limit-Remaining": "0",
			"X-Rate-Limit-Reset":     "1798254211",
		})
		h := newHarness(t, mock, "test-token")
		code, stdout, stderr := h.run("member")
		if code != 1 || stdout != "" {
			t.Fatalf("code = %d, stdout = %q", code, stdout)
		}
		errObj := requireErrorJSON(t, stderr, "rate_limited")
		hint, _ := errObj["hint"].(string)
		if !strings.Contains(hint, formatTime(1798254211, time.UTC)) {
			t.Errorf("hint = %q", hint)
		}
		if rate, _ := errObj["rate_limit"].(map[string]any); rate["remaining"] != float64(0) {
			t.Errorf("rate_limit = %#v", errObj["rate_limit"])
		}
	})

	t.Run("server error", func(t *testing.T) {
		mock := newMockAPI(t, "test-token")
		mock.setRoute("GET", "/api/v2/member", 500, `{"success":false,"message":"Server exploded"}`, nil)
		h := newHarness(t, mock, "test-token")
		code, stdout, stderr := h.run("member")
		if code != 1 || stdout != "" {
			t.Fatalf("code = %d, stdout = %q", code, stdout)
		}
		errObj := requireErrorJSON(t, stderr, "server_error")
		if hint, _ := errObj["hint"].(string); !strings.Contains(hint, "稍后重试") {
			t.Errorf("hint = %q", hint)
		}
	})

	t.Run("success false with http 200", func(t *testing.T) {
		mock := newMockAPI(t, "test-token")
		mock.setRoute("GET", "/api/v2/member", 200, `{"success":false,"message":"Token expired"}`, nil)
		h := newHarness(t, mock, "test-token")
		code, stdout, stderr := h.run("member")
		if code != 1 || stdout != "" {
			t.Fatalf("code = %d, stdout = %q", code, stdout)
		}
		errObj := requireErrorJSON(t, stderr, "api_error")
		if errObj["message"] != "Token expired" {
			t.Errorf("message = %v", errObj["message"])
		}
	})

	t.Run("html 404 from node lookup", func(t *testing.T) {
		mock := newMockAPI(t, "test-token")
		mock.setRoute("GET", "/api/v2/nodes/missing", 404,
			`<!DOCTYPE html><html><head><title>V2EX &gt; 404 Object Not Found</title></head><body>no</body></html>`,
			map[string]string{"Content-Type": "text/html; charset=utf-8"})
		h := newHarness(t, mock, "test-token")
		code, stdout, stderr := h.run("nodes", "get", "missing")
		if code != 1 || stdout != "" {
			t.Fatalf("code = %d, stdout = %q", code, stdout)
		}
		errObj := requireErrorJSON(t, stderr, "not_found")
		if errObj["message"] != "V2EX > 404 Object Not Found" {
			t.Errorf("message = %v", errObj["message"])
		}
	})

	t.Run("timeout", func(t *testing.T) {
		mock := newMockAPI(t, "test-token")
		mock.setRouteWithDelay("GET", "/api/v2/member", 200, fixtureMember, 250*time.Millisecond)
		h := newHarness(t, mock, "test-token")
		code, stdout, stderr := h.run("member", "--timeout", "30ms")
		if code != 1 || stdout != "" {
			t.Fatalf("code = %d, stdout = %q", code, stdout)
		}
		errObj := requireErrorJSON(t, stderr, "timeout")
		if hint, _ := errObj["hint"].(string); !strings.Contains(hint, "--timeout") {
			t.Errorf("hint = %q", hint)
		}
	})

	t.Run("invalid base url", func(t *testing.T) {
		mock := newMockAPI(t, "test-token")
		h := newHarness(t, mock, "test-token")
		code, stdout, stderr := h.runRaw("--base-url", "ftp://example.com/api/v2", "member")
		if code != 2 || stdout != "" {
			t.Fatalf("code = %d, stdout = %q", code, stdout)
		}
		requireErrorJSON(t, stderr, "invalid_base_url")
		requireNoRequests(t, mock)
	})
}

func TestAuthResolution(t *testing.T) {
	t.Run("missing token", func(t *testing.T) {
		mock := newMockAPI(t, "test-token")
		h := newHarness(t, mock, "")
		code, stdout, stderr := h.run("member")
		if code != 1 || stdout != "" {
			t.Fatalf("code = %d, stdout = %q", code, stdout)
		}
		errObj := requireErrorJSON(t, stderr, "auth_missing")
		if hint, _ := errObj["hint"].(string); !strings.Contains(hint, "V2EX_TOKEN") {
			t.Errorf("hint = %q", hint)
		}
		requireNoRequests(t, mock)

		code, stdout, stderr = h.run("member", "--format", "text")
		if code != 1 || stdout != "" {
			t.Fatalf("code = %d, stdout = %q", code, stdout)
		}
		requireContains(t, stderr, "错误: 缺少 V2EX_TOKEN")
		requireNoRequests(t, mock)
	})

	t.Run("confirmation requirement precedes auth check", func(t *testing.T) {
		mock := newMockAPI(t, "test-token")
		h := newHarness(t, mock, "")
		code, stdout, stderr := h.run("notifications", "delete", "123456")
		if code != 2 || stdout != "" {
			t.Fatalf("code = %d, stdout = %q", code, stdout)
		}
		requireErrorJSON(t, stderr, "confirmation_required")
		requireNoRequests(t, mock)

		// Interactive text mode still checks credentials before prompting.
		h.app.StdoutIsTTY = true
		h.app.StdinIsTTY = true
		h.app.Stdin = strings.NewReader("y\n")
		code, stdout, stderr = h.run("notifications", "delete", "123456")
		if code != 1 || stdout != "" {
			t.Fatalf("code = %d, stdout = %q, stderr = %q", code, stdout, stderr)
		}
		if !strings.Contains(stderr, "缺少 V2EX_TOKEN") {
			t.Errorf("stderr = %q, want auth_missing message", stderr)
		}
		requireNotContains(t, stderr, "[y/N]")
		requireNoRequests(t, mock)
	})

	t.Run("dotenv file is used", func(t *testing.T) {
		const fileToken = "dotenv-token-xyz"
		mock := newMockAPI(t, fileToken)
		h := newHarness(t, mock, "")
		content := "# local credentials\nexport V2EX_TOKEN=\"dotenv-token-xyz\"\n"
		if err := os.WriteFile(filepath.Join(h.app.Dir, ".env"), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		code, stdout, stderr := h.run("member")
		if code != 0 || stderr != "" {
			t.Fatalf("code = %d, stderr = %q", code, stderr)
		}
		requireJSONEqual(t, stdout, fixtureMember)
		req := requireSingleRequest(t, mock)
		if got := req.Header.Get("Authorization"); got != "Bearer "+fileToken {
			t.Errorf("Authorization = %q", got)
		}
		requireNotContains(t, stdout+stderr, fileToken)
	})

	t.Run("environment wins over dotenv", func(t *testing.T) {
		const envToken = "env-token-abc"
		mock := newMockAPI(t, envToken)
		h := newHarness(t, mock, envToken)
		content := "V2EX_TOKEN=file-token-should-not-be-used\n"
		if err := os.WriteFile(filepath.Join(h.app.Dir, ".env"), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		code, stdout, stderr := h.run("member")
		if code != 0 || stderr != "" {
			t.Fatalf("code = %d, stderr = %q", code, stderr)
		}
		requireJSONEqual(t, stdout, fixtureMember)
		req := requireSingleRequest(t, mock)
		if got := req.Header.Get("Authorization"); got != "Bearer "+envToken {
			t.Errorf("Authorization = %q", got)
		}
	})

	t.Run("token is not leaked in verbose errors", func(t *testing.T) {
		const secret = "super-secret-token-value"
		mock := newMockAPI(t, "different-token")
		h := newHarness(t, mock, secret)
		code, stdout, stderr := h.run("member")
		if code != 1 || stdout != "" {
			t.Fatalf("code = %d, stdout = %q", code, stdout)
		}
		requireErrorJSON(t, stderr, "unauthorized")
		requireNotContains(t, stdout+stderr, secret)
	})

	t.Run("token echoed by API error is redacted", func(t *testing.T) {
		const secret = "echoed-secret-token-value"
		mock := newMockAPI(t, secret)
		mock.setRoute("GET", "/api/v2/member", 401, `{"success":false,"message":"bad token echoed-secret-token-value"}`+"\n", nil)
		h := newHarness(t, mock, secret)
		code, stdout, stderr := h.run("member")
		if code != 1 || stdout != "" {
			t.Fatalf("code = %d, stdout = %q", code, stdout)
		}
		errObj := requireErrorJSON(t, stderr, "unauthorized")
		message, _ := errObj["message"].(string)
		if !strings.Contains(message, "[REDACTED]") || strings.Contains(message, secret) {
			t.Errorf("message = %q, want redacted token", message)
		}
		requireNotContains(t, stdout+stderr, secret)
	})
}

func TestValidationErrors(t *testing.T) {
	mock := newMockAPI(t, "test-token")
	h := newHarness(t, mock, "test-token")

	tests := []struct {
		name     string
		args     []string
		wantCode string
	}{
		{"unknown long flag", []string{"member", "--bogus"}, "invalid_usage"},
		{"unknown short flag", []string{"member", "-z"}, "invalid_usage"},
		{"flag missing value", []string{"member", "--format"}, "invalid_usage"},
		{"unknown command", []string{"bogus"}, "unknown_command"},
		{"nodes missing subcommand", []string{"nodes"}, "missing_subcommand"},
		{"nodes unknown subcommand", []string{"nodes", "nope"}, "unknown_subcommand"},
		{"topics missing subcommand", []string{"topics"}, "missing_subcommand"},
		{"topics unknown subcommand", []string{"topics", "nope"}, "unknown_subcommand"},
		{"notifications unknown subcommand", []string{"notifications", "nope"}, "unknown_subcommand"},
		{"token unknown subcommand", []string{"token", "nope"}, "unknown_subcommand"},
		{"missing argument", []string{"topics", "get"}, "missing_argument"},
		{"extra argument on member", []string{"member", "extra"}, "unexpected_argument"},
		{"extra argument on topics get", []string{"topics", "get", "1", "2"}, "unexpected_argument"},
		{"extra argument on token create", []string{"token", "create", "extra", "--scope", "regular", "--expiration", "30d"}, "unexpected_argument"},
		{"invalid topic id", []string{"topics", "get", "abc"}, "invalid_id"},
		{"zero topic id", []string{"topics", "get", "0"}, "invalid_id"},
		{"zero notification id", []string{"notifications", "delete", "0"}, "invalid_id"},
		{"negative topic id after dashdash", []string{"topics", "get", "--", "-5"}, "invalid_id"},
		{"huge topic id", []string{"topics", "get", "999999999999999999999999"}, "invalid_id"},
		{"zero page", []string{"nodes", "topics", "python", "--page", "0"}, "invalid_page"},
		{"alpha page", []string{"topics", "replies", "1", "-p", "abc"}, "invalid_page"},
		{"negative page equals form", []string{"notifications", "--page=-1"}, "invalid_page"},
		{"negative page separate form", []string{"notifications", "--page", "-1"}, "invalid_usage"},
		{"flag value looks like help", []string{"topics", "boost", "7", "--yes", "--select", "--help"}, "invalid_usage"},
		{"format value looks like help", []string{"topics", "boost", "7", "--yes", "--format", "--help"}, "invalid_usage"},
		{"select value starts with hyphen", []string{"member", "--select=-help"}, "invalid_select"},
		{"select on boost", []string{"topics", "boost", "7", "--yes", "--select", "id"}, "flag_not_allowed"},
		{"select on notification delete", []string{"notifications", "delete", "123456", "--yes", "--select", "id"}, "flag_not_allowed"},
		{"select on token create", []string{"token", "create", "--scope", "regular", "--expiration", "30d", "--yes", "--select", "token"}, "flag_not_allowed"},
		{"select on version", []string{"version", "--select", "version"}, "flag_not_allowed"},
		{"explicit empty base url", []string{"--base-url=", "member"}, "invalid_base_url"},
		{"cleartext remote base url", []string{"--base-url", "http://www.v2ex.com/api/v2", "member"}, "invalid_base_url"},
		{"empty node name", []string{"nodes", "get", ""}, "invalid_node_name"},
		{"node name slash", []string{"nodes", "get", "a/b"}, "invalid_node_name"},
		{"node name dotdot", []string{"nodes", "get", ".."}, "invalid_node_name"},
		{"node name whitespace", []string{"nodes", "topics", "py thon"}, "invalid_node_name"},
		{"flag page on member", []string{"member", "--page", "2"}, "flag_not_allowed"},
		{"flag yes on member", []string{"member", "--yes"}, "flag_not_allowed"},
		{"flag duration on topics get", []string{"topics", "get", "1", "--duration", "1hr"}, "flag_not_allowed"},
		{"flag show-token on member", []string{"member", "--show-token"}, "flag_not_allowed"},
		{"flag yes on nodes get", []string{"nodes", "get", "python", "--yes"}, "flag_not_allowed"},
		{"scope on token show", []string{"token", "show", "--scope", "everything"}, "flag_not_allowed"},
		{"invalid scope", []string{"token", "create", "--scope", "admin", "--expiration", "30d", "--yes"}, "invalid_scope"},
		{"invalid expiration", []string{"token", "create", "--scope", "regular", "--expiration", "31d", "--yes"}, "invalid_expiration"},
		{"invalid duration", []string{"topics", "set-sticky", "42", "--duration", "2h", "--yes"}, "invalid_duration"},
		{"version extra argument", []string{"version", "extra"}, "unexpected_argument"},
		{"version invalid flag", []string{"version", "--page", "2"}, "flag_not_allowed"},
		{"help unknown topic", []string{"help", "nope"}, "unknown_help_topic"},
		{"timeout invalid", []string{"member", "--timeout", "0s"}, "invalid_timeout"},
		{"timeout not duration", []string{"member", "--timeout", "soon"}, "invalid_timeout"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock.resetRequests()
			code, stdout, stderr := h.run(tt.args...)
			if code != 2 {
				t.Fatalf("code = %d, want 2; stdout = %q, stderr = %q", code, stdout, stderr)
			}
			if stdout != "" {
				t.Errorf("stdout = %q, want empty", stdout)
			}
			if !strings.HasPrefix(stderr, "{") {
				t.Fatalf("expected JSON error on stderr, got %q", stderr)
			}
			requireErrorJSON(t, stderr, tt.wantCode)
			requireNoRequests(t, mock)
		})
	}

	t.Run("text mode parse error", func(t *testing.T) {
		code, stdout, stderr := h.run("member", "--format", "text", "--bogus")
		if code != 2 || stdout != "" {
			t.Fatalf("code = %d, stdout = %q", code, stdout)
		}
		requireContains(t, stderr, "用法错误: 未知选项: --bogus", "提示:")
	})

	t.Run("missing argument hint points to command help", func(t *testing.T) {
		code, _, stderr := h.run("topics", "get")
		if code != 2 {
			t.Fatalf("code = %d", code)
		}
		errObj := requireErrorJSON(t, stderr, "missing_argument")
		if hint, _ := errObj["hint"].(string); !strings.Contains(hint, "v2ex topics get --help") {
			t.Errorf("hint = %q", hint)
		}
	})
}

func TestUnicodeAndEscapedPaths(t *testing.T) {
	mock := newMockAPI(t, "test-token")
	nodeName := "测试节点"
	// The test server matches on the decoded URL path; the client must have
	// percent-encoded the Unicode node name on the wire.
	mock.setRoute("GET", "/api/v2/nodes/"+nodeName, 200, `{"success":true,"result":{"name":"测试节点","title":"测试节点"}}`, nil)
	h := newHarness(t, mock, "test-token")

	code, stdout, stderr := h.run("nodes", "get", nodeName)
	if code != 0 || stderr != "" {
		t.Fatalf("code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, `"name": "测试节点"`) {
		t.Errorf("stdout = %q", stdout)
	}
	req := requireSingleRequest(t, mock)
	if req.Path != "/api/v2/nodes/"+nodeName {
		t.Errorf("path = %q", req.Path)
	}
}

func TestOutputConflictErrorFormatting(t *testing.T) {
	t.Run("explicit text format keeps human-readable errors", func(t *testing.T) {
		mock := newMockAPI(t, "test-token")
		h := newHarness(t, mock, "test-token")
		code, stdout, stderr := h.run("member", "--format", "text", "--select", "id")
		if code != 2 || stdout != "" {
			t.Fatalf("code = %d, stdout = %q", code, stdout)
		}
		requireContains(t, stderr, "用法错误:", "只适用于 JSON 输出")
		requireNoRequests(t, mock)
	})

	t.Run("explicit json on TTY keeps structured error", func(t *testing.T) {
		mock := newMockAPI(t, "test-token")
		h := newHarness(t, mock, "test-token")
		h.app.StdoutIsTTY = true
		code, stdout, stderr := h.run("member", "--json", "--select", "id,,username")
		if code != 2 || stdout != "" {
			t.Fatalf("code = %d, stdout = %q", code, stdout)
		}
		requireErrorJSON(t, stderr, "invalid_select")
		requireNoRequests(t, mock)
	})

	t.Run("compact is preserved in TTY json errors", func(t *testing.T) {
		mock := newMockAPI(t, "test-token")
		h := newHarness(t, mock, "test-token")
		h.app.StdoutIsTTY = true
		code, stdout, stderr := h.run("member", "--json", "--compact", "--select", "id,,username")
		if code != 2 || stdout != "" {
			t.Fatalf("code = %d, stdout = %q", code, stdout)
		}
		requireErrorJSON(t, stderr, "invalid_select")
		if strings.Count(strings.TrimSuffix(stderr, "\n"), "\n") != 0 {
			t.Errorf("compact error is not one line: %q", stderr)
		}
		requireNoRequests(t, mock)
	})
}

func TestParseErrorsRespectOutputIntent(t *testing.T) {
	mock := newMockAPI(t, "test-token")
	h := newHarness(t, mock, "test-token")
	h.app.StdoutIsTTY = true

	code, stdout, stderr := h.run("member", "--json", "--bogus")
	if code != 2 || stdout != "" {
		t.Fatalf("code = %d, stdout = %q, stderr = %q", code, stdout, stderr)
	}
	requireErrorJSON(t, stderr, "invalid_usage")

	// --compact=true must survive a parse error and produce one-line JSON.
	code, stdout, stderr = h.run("member", "--json", "--compact=true", "--bogus")
	if code != 2 || stdout != "" {
		t.Fatalf("code = %d, stdout = %q, stderr = %q", code, stdout, stderr)
	}
	requireErrorJSON(t, stderr, "invalid_usage")
	if strings.Count(strings.TrimSuffix(stderr, "\n"), "\n") != 0 {
		t.Errorf("compact parse error is not one line: %q", stderr)
	}

	// Explicit --json=false leaves the error in text mode on a TTY.
	code, stdout, stderr = h.run("member", "--json=false", "--format", "text", "--bogus")
	if code != 2 || stdout != "" {
		t.Fatalf("code = %d, stdout = %q, stderr = %q", code, stdout, stderr)
	}
	requireContains(t, stderr, "用法错误: 未知选项: --bogus")
	requireNoRequests(t, mock)
}

func TestSelectStrictResultShapes(t *testing.T) {
	mock := newMockAPI(t, "test-token")
	mock.setRoute("GET", "/api/v2/nodes/nullnode", 200, `{"success":true,"result":null}`, nil)
	mock.setRoute("GET", "/api/v2/nodes/scalarnode", 200, `{"success":true,"result":"scalar"}`, nil)
	h := newHarness(t, mock, "test-token")

	for _, name := range []string{"nullnode", "scalarnode"} {
		t.Run(name, func(t *testing.T) {
			code, stdout, stderr := h.run("nodes", "get", name, "--select", "id")
			if code != 1 || stdout != "" {
				t.Fatalf("code = %d, stdout = %q", code, stdout)
			}
			requireErrorJSON(t, stderr, "select_no_match")
		})
	}

	doc := map[string]any{"success": true, "result": []any{}}
	if _, matched := projectResult(doc, []string{"id"}); !matched {
		t.Error("an empty result array should be accepted by --select")
	}
}

func TestJSONPreservesUnknownFieldsAndLargeIntegers(t *testing.T) {
	const fixture = `{"success":true,"message":"ok","extra_top":"keep","result":{"id":9007199254740993,"unknown_field":{"nested":12345678901234567890},"username":"bigu"}}`
	mock := newMockAPI(t, "test-token")
	mock.setRoute("GET", "/api/v2/member", 200, fixture, nil)
	h := newHarness(t, mock, "test-token")

	code, stdout, stderr := h.run("member")
	if code != 0 || stderr != "" {
		t.Fatalf("code = %d, stderr = %q", code, stderr)
	}
	requireJSONEqual(t, stdout, fixture)
	requireContains(t, stdout, "9007199254740993", "12345678901234567890", "extra_top", "unknown_field")

	code, stdout, stderr = h.run("member", "--select", "id,unknown_field", "--compact")
	if code != 0 || stderr != "" {
		t.Fatalf("code = %d, stderr = %q", code, stderr)
	}
	requireJSONEqual(t, stdout, `{"success":true,"message":"ok","extra_top":"keep","result":{"id":9007199254740993,"unknown_field":{"nested":12345678901234567890}}}`)
}

func TestTextOutputStripsTerminalControls(t *testing.T) {
	mock := newMockAPI(t, "test-token")
	topic := `{"success":true,"result":{"id":9,"title":"标题\u001b[31m红色\u001b]0;owned\u0007","content":"正文\u001b[2J\u009b31m 清除\u202e反向\n第二行\ttab","url":"https://www.v2ex.com/t/9","created":1272207387,"replies":0,"stars":0,"thanks":0}}`
	mock.setRoute("GET", "/api/v2/topics/9", 200, topic, nil)
	h := newHarness(t, mock, "test-token")

	code, stdout, stderr := h.run("topics", "get", "9", "--format", "text")
	if code != 0 || stderr != "" {
		t.Fatalf("code = %d, stderr = %q", code, stderr)
	}
	requireContains(t, stdout, "标题[31m红色", "正文[2J31m 清除", "反向", "第二行\ttab")
	for _, forbidden := range []string{"\x1b", "\x07", "\u009b", "\u202e"} {
		if strings.ContainsRune(stdout, []rune(forbidden)[0]) {
			t.Errorf("text output still contains forbidden control rune %q", forbidden)
		}
	}
}

func TestPlanHelpers(t *testing.T) {
	if got := expirationLabel(2592000); got != "30 天" {
		t.Errorf("expirationLabel = %q", got)
	}
	if got := sanitizeTerminalText("a\x1b[31mb\x07c\u009bd\nline\ttab\r\u202eend"); got != "a[31mbcd\nline\ttabend" {
		t.Errorf("sanitizeTerminalText = %q", got)
	}
	if got := maskToken("12345678-1234-1234-1234-123456789abc"); got != "12345678…9abc" {
		t.Errorf("maskToken = %q", got)
	}
	if got := maskToken("short"); got != "************" {
		t.Errorf("maskToken(short) = %q", got)
	}
	if got := oneLine(stripHTML("<p>你好<br/>世界 &amp; <b>朋友</b></p>")); got != "你好 世界 & 朋友" {
		t.Errorf("stripHTML = %q", got)
	}
	if got := durationLabel(2592000); got != "30 天" {
		t.Errorf("durationLabel = %q", got)
	}
	if got := durationLabel(90); got != "90 秒" {
		t.Errorf("durationLabel(90) = %q", got)
	}
}
