package cli

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"unicode"
)

type commandSpec struct {
	key            string
	group          string
	args           string
	minArgs        int
	maxArgs        int
	allowedFlags   map[string]bool
	supportsSelect bool
}

var globalFlagNames = map[string]bool{
	"help":     true,
	"version":  true,
	"format":   true,
	"json":     true,
	"compact":  true,
	"select":   true,
	"timeout":  true,
	"base-url": true,
}

var (
	noLocalFlags   = map[string]bool{}
	pageFlags      = map[string]bool{"page": true}
	yesFlags       = map[string]bool{"yes": true}
	showTokenFlags = map[string]bool{"show-token": true}
	createFlags    = map[string]bool{"scope": true, "expiration": true, "yes": true}
	stickyFlags    = map[string]bool{"duration": true, "yes": true}
)

var commandSpecs = map[string]commandSpec{
	"notifications list":   {key: "notifications list", group: "notifications", minArgs: 0, maxArgs: 0, allowedFlags: pageFlags, supportsSelect: true},
	"notifications delete": {key: "notifications delete", group: "notifications", args: "<notification_id>", minArgs: 1, maxArgs: 1, allowedFlags: yesFlags},
	"member":               {key: "member", group: "member", minArgs: 0, maxArgs: 0, allowedFlags: noLocalFlags, supportsSelect: true},
	"token show":           {key: "token show", group: "token", minArgs: 0, maxArgs: 0, allowedFlags: showTokenFlags, supportsSelect: true},
	"token create":         {key: "token create", group: "token", minArgs: 0, maxArgs: 0, allowedFlags: createFlags},
	"nodes get":            {key: "nodes get", group: "nodes", args: "<node_name>", minArgs: 1, maxArgs: 1, allowedFlags: noLocalFlags, supportsSelect: true},
	"nodes topics":         {key: "nodes topics", group: "nodes", args: "<node_name>", minArgs: 1, maxArgs: 1, allowedFlags: pageFlags, supportsSelect: true},
	"topics get":           {key: "topics get", group: "topics", args: "<topic_id>", minArgs: 1, maxArgs: 1, allowedFlags: noLocalFlags, supportsSelect: true},
	"topics replies":       {key: "topics replies", group: "topics", args: "<topic_id>", minArgs: 1, maxArgs: 1, allowedFlags: pageFlags, supportsSelect: true},
	"topics set-sticky":    {key: "topics set-sticky", group: "topics", args: "<topic_id>", minArgs: 1, maxArgs: 1, allowedFlags: stickyFlags},
	"topics boost":         {key: "topics boost", group: "topics", args: "<topic_id>", minArgs: 1, maxArgs: 1, allowedFlags: yesFlags},
}

func hintForCommand(spec commandSpec) string {
	return fmt.Sprintf("运行 'v2ex %s --help' 查看用法。", spec.key)
}

func hintForGroup(group string) string {
	return fmt.Sprintf("运行 'v2ex %s --help' 查看用法。", group)
}

func resolveCommand(positionals []string) (commandSpec, []string, *cliError) {
	first := positionals[0]
	unknownGroup := func(group string, valid string) (commandSpec, []string, *cliError) {
		return commandSpec{}, nil, usageError("unknown_subcommand",
			fmt.Sprintf("未知子命令: %q；%q 支持: %s", group+" "+positionals[1], group, valid),
			hintForGroup(group))
	}

	switch first {
	case "notifications":
		if len(positionals) == 1 {
			return commandSpecs["notifications list"], nil, nil
		}
		switch positionals[1] {
		case "list":
			return commandSpecs["notifications list"], positionals[2:], nil
		case "delete":
			return commandSpecs["notifications delete"], positionals[2:], nil
		default:
			return unknownGroup("notifications", "list, delete")
		}
	case "token":
		if len(positionals) == 1 {
			return commandSpecs["token show"], nil, nil
		}
		switch positionals[1] {
		case "show":
			return commandSpecs["token show"], positionals[2:], nil
		case "create":
			return commandSpecs["token create"], positionals[2:], nil
		default:
			return unknownGroup("token", "show, create")
		}
	case "member":
		return commandSpecs["member"], positionals[1:], nil
	case "nodes":
		if len(positionals) == 1 {
			return commandSpec{}, nil, usageError("missing_subcommand", `缺少子命令: "nodes" 需要 get 或 topics`, hintForGroup("nodes"))
		}
		switch positionals[1] {
		case "get":
			return commandSpecs["nodes get"], positionals[2:], nil
		case "topics":
			return commandSpecs["nodes topics"], positionals[2:], nil
		default:
			return unknownGroup("nodes", "get, topics")
		}
	case "topics":
		if len(positionals) == 1 {
			return commandSpec{}, nil, usageError("missing_subcommand", `缺少子命令: "topics" 需要 get、replies、set-sticky 或 boost`, hintForGroup("topics"))
		}
		switch positionals[1] {
		case "get":
			return commandSpecs["topics get"], positionals[2:], nil
		case "replies":
			return commandSpecs["topics replies"], positionals[2:], nil
		case "set-sticky":
			return commandSpecs["topics set-sticky"], positionals[2:], nil
		case "boost":
			return commandSpecs["topics boost"], positionals[2:], nil
		default:
			return unknownGroup("topics", "get, replies, set-sticky, boost")
		}
	default:
		return commandSpec{}, nil, usageError("unknown_command",
			fmt.Sprintf("未知命令: %q", first),
			"运行 'v2ex --help' 查看全部命令。")
	}
}

func validateFlags(p *parsedArgs, spec commandSpec) error {
	for name := range p.set {
		if globalFlagNames[name] {
			continue
		}
		if spec.allowedFlags[name] {
			continue
		}
		return fmt.Errorf("选项 --%s 不适用于命令 %q", name, spec.key)
	}
	if p.isSet("select") && !spec.supportsSelect {
		return fmt.Errorf("选项 --select 不适用于命令 %q（仅支持返回数据的查询命令）", spec.key)
	}
	return nil
}

func checkArgCount(spec commandSpec, args []string) *cliError {
	if len(args) < spec.minArgs {
		return usageError("missing_argument",
			fmt.Sprintf("缺少参数: %s 需要 %s", spec.key, spec.args), "")
	}
	if len(args) > spec.maxArgs {
		if spec.maxArgs == 0 {
			return usageError("unexpected_argument",
				fmt.Sprintf("命令 %q 不接受位置参数，但收到 %q", spec.key, strings.Join(args, " ")), "")
		}
		return usageError("unexpected_argument",
			fmt.Sprintf("参数过多: %q 之后还有多余的参数 %q", spec.key, strings.Join(args[spec.maxArgs:], " ")), "")
	}
	return nil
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

func parsePageFlag(p *parsedArgs) (int, *cliError) {
	raw, ok := p.stringValue("page")
	if !ok {
		return 1, nil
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

// renderKind selects the text renderer for a command's response.
type renderKind string

const (
	kindNotifications renderKind = "notifications"
	kindMessage       renderKind = "message"
	kindMember        renderKind = "member"
	kindTokenShow     renderKind = "token show"
	kindTokenCreate   renderKind = "token create"
	kindNode          renderKind = "node"
	kindNodeTopics    renderKind = "node topics"
	kindTopic         renderKind = "topic"
	kindReplies       renderKind = "replies"
)

type apiCall struct {
	method        string
	path          string
	query         url.Values
	body          any
	kind          renderKind
	page          int
	subject       string
	confirmPrompt string
}

func prepareCall(spec commandSpec, args []string, p *parsedArgs) (*apiCall, *cliError) {
	switch spec.key {
	case "notifications list":
		page, err := parsePageFlag(p)
		if err != nil {
			return nil, err
		}
		return &apiCall{
			method: "GET",
			path:   "/notifications",
			query:  pageQuery(page),
			kind:   kindNotifications,
			page:   page,
		}, nil

	case "notifications delete":
		id, err := parseIDArg(args[0], "<notification_id>", "notification_id 示例: 123456")
		if err != nil {
			return nil, err
		}
		return &apiCall{
			method:        "DELETE",
			path:          fmt.Sprintf("/notifications/%d", id),
			kind:          kindMessage,
			confirmPrompt: fmt.Sprintf("确认删除提醒 #%d？此操作不可撤销。", id),
		}, nil

	case "member":
		return &apiCall{method: "GET", path: "/member", kind: kindMember}, nil

	case "token show":
		return &apiCall{method: "GET", path: "/token", kind: kindTokenShow}, nil

	case "token create":
		rawScope, ok := p.stringValue("scope")
		if !ok {
			return nil, usageError("missing_required_flag", "缺少必需选项 --scope；可选值: everything、regular", hintForCommand(spec))
		}
		scope, err := normalizeScope(rawScope)
		if err != nil {
			return nil, usageError("invalid_scope", err.Error(), hintForCommand(spec))
		}
		rawExpiration, ok := p.stringValue("expiration")
		if !ok {
			return nil, usageError("missing_required_flag", "缺少必需选项 --expiration；可选值: 30d、60d、90d、180d", hintForCommand(spec))
		}
		expiration, err := parseExpiration(rawExpiration)
		if err != nil {
			return nil, usageError("invalid_expiration", err.Error(), hintForCommand(spec))
		}
		return &apiCall{
			method: "POST",
			path:   "/tokens",
			body:   createTokenBody{Scope: scope, Expiration: expiration},
			kind:   kindTokenCreate,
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
			kind:   kindNode,
		}, nil

	case "nodes topics":
		name := args[0]
		if err := validateNodeName(name); err != nil {
			return nil, usageError("invalid_node_name", err.Error(), "节点名示例: python")
		}
		page, err := parsePageFlag(p)
		if err != nil {
			return nil, err
		}
		return &apiCall{
			method:  "GET",
			path:    "/nodes/" + url.PathEscape(name) + "/topics",
			query:   pageQuery(page),
			kind:    kindNodeTopics,
			page:    page,
			subject: name,
		}, nil

	case "topics get":
		id, err := parseIDArg(args[0], "<topic_id>", topicIDHint)
		if err != nil {
			return nil, err
		}
		return &apiCall{method: "GET", path: fmt.Sprintf("/topics/%d", id), kind: kindTopic}, nil

	case "topics replies":
		id, err := parseIDArg(args[0], "<topic_id>", topicIDHint)
		if err != nil {
			return nil, err
		}
		page, pageErr := parsePageFlag(p)
		if pageErr != nil {
			return nil, pageErr
		}
		return &apiCall{
			method:  "GET",
			path:    fmt.Sprintf("/topics/%d/replies", id),
			query:   pageQuery(page),
			kind:    kindReplies,
			page:    page,
			subject: strconv.FormatInt(id, 10),
		}, nil

	case "topics set-sticky":
		id, err := parseIDArg(args[0], "<topic_id>", topicIDHint)
		if err != nil {
			return nil, err
		}
		duration := "15min"
		if raw, ok := p.stringValue("duration"); ok {
			normalized, durErr := normalizeDuration(raw)
			if durErr != nil {
				return nil, usageError("invalid_duration", durErr.Error(), hintForCommand(spec))
			}
			duration = normalized
		}
		return &apiCall{
			method:        "POST",
			path:          fmt.Sprintf("/topics/%d/set-sticky", id),
			query:         url.Values{"duration": {duration}},
			kind:          kindMessage,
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
			kind:          kindMessage,
			confirmPrompt: fmt.Sprintf("确认将主题 #%d 放置到首页？仅主题作者本人可操作，费用为 100 铜币起（较早的主题费用更高）。", id),
		}, nil
	}
	return nil, &cliError{Code: "internal_error", Message: "未实现的命令: " + spec.key}
}
