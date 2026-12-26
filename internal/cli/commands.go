package cli

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"unicode"
)

func commandHint(key string) string {
	return fmt.Sprintf("运行 'v2ex %s --help' 查看用法。", key)
}

func parsePositiveInt(raw, label string) (int64, error) {
	if raw == "" {
		return 0, fmt.Errorf("%s 不能为空", label)
	}
	for _, r := range raw {
		if r < '0' || r > '9' {
			return 0, fmt.Errorf("%s 必须是正整数，收到 %q", label, raw)
		}
	}
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("%s 必须是正整数，收到 %q", label, raw)
	}
	return n, nil
}

const (
	maxPageNumber = 1<<31 - 1
	topicIDHint   = "topic_id 示例: 1"
)

func parseIDArg(raw, label, hint string) (int64, *cliError) {
	id, err := parsePositiveInt(raw, label)
	if err != nil {
		return 0, usageError("invalid_id", err.Error(), hint)
	}
	return id, nil
}

func (s *session) pageFlag() (int, *cliError) {
	raw := strings.TrimSpace(s.page)
	if raw == "" {
		return 0, usageError("invalid_page", "--page 不能为空；分页页码从 1 开始", "示例: --page 2")
	}
	n, err := parsePositiveInt(raw, "--page")
	if err != nil {
		return 0, usageError("invalid_page", err.Error()+"; 分页页码从 1 开始", "示例: --page 2")
	}
	if n > maxPageNumber {
		return 0, usageError("invalid_page", fmt.Sprintf("--page 值过大: %q", raw), "分页页码从 1 开始")
	}
	return int(n), nil
}

func pageQuery(page int) url.Values {
	return url.Values{"p": {strconv.Itoa(page)}}
}

func validateNodeName(name string) error {
	if name == "" {
		return fmt.Errorf("节点名不能为空")
	}
	if name == "." || name == ".." {
		return fmt.Errorf("无效的节点名: %q", name)
	}
	for _, r := range name {
		if r == '/' || r == '\\' || r == '?' || r == '#' || r == '%' || unicode.IsSpace(r) || unicode.IsControl(r) {
			return fmt.Errorf("无效的节点名: %q", name)
		}
	}
	return nil
}

func normalizeDuration(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "15min", "15m":
		return "15min", nil
	case "1hr", "1h":
		return "1hr", nil
	case "8hr", "8h":
		return "8hr", nil
	default:
		return "", fmt.Errorf("无效的置顶时长 %q；可选值: 15min（15 分钟）、1hr（1 小时）、8hr（8 小时）", raw)
	}
}

func normalizeScope(raw string) (string, error) {
	scope := strings.ToLower(strings.TrimSpace(raw))
	switch scope {
	case "everything", "regular":
		return scope, nil
	default:
		return "", fmt.Errorf("无效的 --scope 值 %q；可选值: everything、regular", raw)
	}
}

func parseExpiration(raw string) (int, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "30d", "2592000":
		return 2592000, nil
	case "60d", "5184000":
		return 5184000, nil
	case "90d", "7776000":
		return 7776000, nil
	case "180d", "15552000":
		return 15552000, nil
	default:
		return 0, fmt.Errorf("无效的 --expiration 值 %q；可选值: 30d、60d、90d、180d（或 2592000、5184000、7776000、15552000）", raw)
	}
}

func expirationLabel(seconds int) string {
	switch seconds {
	case 2592000:
		return "30 天"
	case 5184000:
		return "60 天"
	case 7776000:
		return "90 天"
	case 15552000:
		return "180 天"
	default:
		return fmt.Sprintf("%d 秒", seconds)
	}
}

type createTokenBody struct {
	Scope      string `json:"scope"`
	Expiration int    `json:"expiration"`
}

type apiCall struct {
	method        string
	path          string
	query         url.Values
	body          any
	maskToken     bool
	confirmPrompt string
}

func (s *session) prepareCall(key string, args []string) (*apiCall, *cliError) {
	hint := commandHint(key)
	switch key {
	case "notifications list":
		page, err := s.pageFlag()
		if err != nil {
			return nil, err
		}
		return &apiCall{
			method: "GET",
			path:   "/notifications",
			query:  pageQuery(page),
		}, nil

	case "notifications delete":
		id, err := parseIDArg(args[0], "<notification_id>", "notification_id 示例: 123456")
		if err != nil {
			return nil, err
		}
		return &apiCall{
			method:        "DELETE",
			path:          fmt.Sprintf("/notifications/%d", id),
			confirmPrompt: fmt.Sprintf("确认删除提醒 #%d？此操作不可撤销。", id),
		}, nil

	case "member":
		return &apiCall{method: "GET", path: "/member"}, nil

	case "token show":
		return &apiCall{method: "GET", path: "/token", maskToken: true}, nil

	case "token create":
		if !flagChanged(s.cmd, "scope") {
			return nil, usageError("missing_required_flag", "缺少必需选项 --scope；可选值: everything、regular", hint)
		}
		scope, err := normalizeScope(s.scope)
		if err != nil {
			return nil, usageError("invalid_scope", err.Error(), hint)
		}
		if !flagChanged(s.cmd, "expiration") {
			return nil, usageError("missing_required_flag", "缺少必需选项 --expiration；可选值: 30d、60d、90d、180d", hint)
		}
		expiration, err := parseExpiration(s.expiration)
		if err != nil {
			return nil, usageError("invalid_expiration", err.Error(), hint)
		}
		return &apiCall{
			method: "POST",
			path:   "/tokens",
			body:   createTokenBody{Scope: scope, Expiration: expiration},
			confirmPrompt: fmt.Sprintf("确认创建新令牌（scope=%s，有效期 %s）？请妥善保存返回的令牌。",
				scope, expirationLabel(expiration)),
		}, nil

	case "nodes get":
		name := args[0]
		if err := validateNodeName(name); err != nil {
			return nil, usageError("invalid_node_name", err.Error(), "节点名示例: python")
		}
		return &apiCall{
			method: "GET",
			path:   "/nodes/" + url.PathEscape(name),
		}, nil

	case "nodes topics":
		name := args[0]
		if err := validateNodeName(name); err != nil {
			return nil, usageError("invalid_node_name", err.Error(), "节点名示例: python")
		}
		page, err := s.pageFlag()
		if err != nil {
			return nil, err
		}
		return &apiCall{
			method: "GET",
			path:   "/nodes/" + url.PathEscape(name) + "/topics",
			query:  pageQuery(page),
		}, nil

	case "topics get":
		id, err := parseIDArg(args[0], "<topic_id>", topicIDHint)
		if err != nil {
			return nil, err
		}
		return &apiCall{method: "GET", path: fmt.Sprintf("/topics/%d", id)}, nil

	case "topics replies":
		id, err := parseIDArg(args[0], "<topic_id>", topicIDHint)
		if err != nil {
			return nil, err
		}
		page, pageErr := s.pageFlag()
		if pageErr != nil {
			return nil, pageErr
		}
		return &apiCall{
			method: "GET",
			path:   fmt.Sprintf("/topics/%d/replies", id),
			query:  pageQuery(page),
		}, nil

	case "topics set-sticky":
		id, err := parseIDArg(args[0], "<topic_id>", topicIDHint)
		if err != nil {
			return nil, err
		}
		duration := "15min"
		if flagChanged(s.cmd, "duration") {
			normalized, durErr := normalizeDuration(s.duration)
			if durErr != nil {
				return nil, usageError("invalid_duration", durErr.Error(), hint)
			}
			duration = normalized
		}
		return &apiCall{
			method:        "POST",
			path:          fmt.Sprintf("/topics/%d/set-sticky", id),
			query:         url.Values{"duration": {duration}},
			confirmPrompt: fmt.Sprintf("确认置顶主题 #%d（时长 %s）？", id, duration),
		}, nil

	case "topics boost":
		id, err := parseIDArg(args[0], "<topic_id>", topicIDHint)
		if err != nil {
			return nil, err
		}
		return &apiCall{
			method:        "POST",
			path:          fmt.Sprintf("/topics/%d/boost", id),
			confirmPrompt: fmt.Sprintf("确认将主题 #%d 放置到首页？仅主题作者本人可操作，费用为 100 铜币起（较早的主题费用更高）。", id),
		}, nil
	}
	return nil, &cliError{Code: "internal_error", Message: "未实现的命令: " + key}
}
