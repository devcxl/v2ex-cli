package cli

import (
	"encoding/json"
	"fmt"
	"html"
	"regexp"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/devcxl/v2ex-cli/internal/v2ex"
)

func renderText(resp *v2ex.Response, call *apiCall, out outputOptions, loc *time.Location) (string, error) {
	env := resp.Envelope
	var text string
	var err error
	switch call.kind {
	case "notifications":
		text, err = renderNotifications(env, loc)
	case "member":
		text, err = renderMemberResult(env, loc)
	case "token show":
		text, err = renderTokenResult(env, loc, "当前令牌", out.showToken)
	case "token create":
		text, err = renderTokenResult(env, loc, "新令牌已创建（请立即保存，之后可能无法再次完整查看）", true)
	case "node":
		text, err = renderNodeResult(env, loc)
	case "node topics":
		text, err = renderNodeTopics(env, call, loc)
	case "topic":
		text, err = renderTopicResult(env, loc)
	case "replies":
		text, err = renderReplies(env, call, loc)
	default:
		text = renderMessage(env)
	}
	if err != nil {
		return "", err
	}
	// External content (topics, replies, notifications, profiles) is rendered
	// to a human terminal, so strip terminal control and bidi-override runes.
	// JSON output never passes through this function.
	return sanitizeTerminalText(text), nil
}

func renderMessage(env v2ex.Envelope) string {
	message := strings.TrimSpace(env.Message)
	if message == "" {
		message = "操作成功"
	}
	return message + "\n"
}

func renderNotifications(env v2ex.Envelope, loc *time.Location) (string, error) {
	var items []v2ex.Notification
	if err := json.Unmarshal(env.Result, &items); err != nil {
		return "", fmt.Errorf("解析提醒数据失败: %w", err)
	}
	var b strings.Builder
	header := strings.TrimSpace(env.Message)
	if header == "" {
		header = fmt.Sprintf("提醒列表（%d 条）", len(items))
	}
	b.WriteString(header)
	b.WriteString("\n")
	if len(items) == 0 {
		b.WriteString("\n没有提醒。\n")
		return b.String(), nil
	}
	for _, item := range items {
		b.WriteString("\n")
		username := strings.TrimSpace(item.Member.Username)
		if username == "" {
			username = fmt.Sprintf("会员 #%d", item.MemberID)
		}
		fmt.Fprintf(&b, "#%d · %s · %s\n", item.ID, formatTime(item.Created, loc), username)
		text := oneLine(stripHTML(item.Text))
		if text == "" {
			text = "（无正文）"
		}
		fmt.Fprintf(&b, "  %s\n", text)
		if item.Payload != nil {
			payload := normalizeNewlines(*item.Payload)
			payload = strings.Trim(payload, "\n")
			if strings.TrimSpace(payload) != "" {
				for j, line := range strings.Split(payload, "\n") {
					line = strings.TrimRight(line, " \t")
					if j == 0 {
						if line == "" {
							b.WriteString("  内容:\n")
						} else {
							fmt.Fprintf(&b, "  内容: %s\n", line)
						}
					} else if line == "" {
						b.WriteString("\n")
					} else {
						fmt.Fprintf(&b, "        %s\n", line)
					}
				}
			}
		}
	}
	return b.String(), nil
}

func renderMemberResult(env v2ex.Envelope, loc *time.Location) (string, error) {
	var member v2ex.Member
	if err := json.Unmarshal(env.Result, &member); err != nil {
		return "", fmt.Errorf("解析会员数据失败: %w", err)
	}
	return renderMember(member, loc), nil
}

func renderMember(m v2ex.Member, loc *time.Location) string {
	var b strings.Builder
	name := strings.TrimSpace(m.Username)
	if name == "" {
		name = "（未知用户）"
	}
	fmt.Fprintf(&b, "%s（ID %d）\n", name, m.ID)
	if m.URL != "" {
		fmt.Fprintf(&b, "URL: %s\n", m.URL)
	}
	if avatar := firstNonEmpty(m.Avatar, m.AvatarNormal, m.AvatarLarge); avatar != "" {
		fmt.Fprintf(&b, "头像: %s\n", avatar)
	}
	if v := textValue(m.Bio); v != "" {
		fmt.Fprintf(&b, "简介: %s\n", oneLine(v))
	}
	if v := textValue(m.Tagline); v != "" {
		fmt.Fprintf(&b, "签名: %s\n", oneLine(v))
	}
	if v := textValue(m.Location); v != "" {
		fmt.Fprintf(&b, "所在地: %s\n", v)
	}
	if v := textValue(m.Website); v != "" {
		fmt.Fprintf(&b, "网站: %s\n", v)
	}
	if v := textValue(m.GitHub); v != "" {
		fmt.Fprintf(&b, "GitHub: %s\n", v)
	}
	if v := textValue(m.Twitter); v != "" {
		fmt.Fprintf(&b, "Twitter: %s\n", v)
	}
	if v := textValue(m.PSN); v != "" {
		fmt.Fprintf(&b, "PSN: %s\n", v)
	}
	if v := textValue(m.BTC); v != "" {
		fmt.Fprintf(&b, "BTC: %s\n", v)
	}
	if m.Created > 0 {
		fmt.Fprintf(&b, "创建时间: %s\n", formatTime(m.Created, loc))
	}
	if m.LastModified > 0 {
		fmt.Fprintf(&b, "最后更新: %s\n", formatTime(m.LastModified, loc))
	}
	switch {
	case m.Pro > 0:
		fmt.Fprintf(&b, "PRO: tier %d（到期时间 %s）\n", m.ProTier, formatTime(m.Pro, loc))
	case m.ProTier > 0:
		fmt.Fprintf(&b, "PRO: tier %d\n", m.ProTier)
	default:
		b.WriteString("PRO: 无\n")
	}
	return b.String()
}

func renderNodeResult(env v2ex.Envelope, loc *time.Location) (string, error) {
	var node v2ex.Node
	if err := json.Unmarshal(env.Result, &node); err != nil {
		return "", fmt.Errorf("解析节点数据失败: %w", err)
	}
	var b strings.Builder
	title := strings.TrimSpace(node.Title)
	if title == "" {
		title = node.Name
	}
	fmt.Fprintf(&b, "%s（%s）· 节点 #%d\n", title, node.Name, node.ID)
	if node.URL != "" {
		fmt.Fprintf(&b, "URL: %s\n", node.URL)
	}
	if node.Topics > 0 {
		fmt.Fprintf(&b, "主题数: %d\n", node.Topics)
	}
	if node.Created > 0 {
		fmt.Fprintf(&b, "创建时间: %s\n", formatTime(node.Created, loc))
	}
	if node.LastModified > 0 {
		fmt.Fprintf(&b, "最后更新: %s\n", formatTime(node.LastModified, loc))
	}
	if header := strings.TrimSpace(node.Header); header != "" {
		fmt.Fprintf(&b, "节点说明: %s\n", oneLine(header))
	}
	if footer := strings.TrimSpace(node.Footer); footer != "" {
		fmt.Fprintf(&b, "Footer: %s\n", oneLine(footer))
	}
	if node.Avatar != "" {
		fmt.Fprintf(&b, "头像: %s\n", node.Avatar)
	}
	if node.FounderID > 0 {
		fmt.Fprintf(&b, "创建者 ID: %d\n", node.FounderID)
	}
	return b.String(), nil
}

func renderTokenResult(env v2ex.Envelope, loc *time.Location, title string, reveal bool) (string, error) {
	info := v2ex.TokenInfo{}
	if len(env.Result) > 0 && string(env.Result) != "null" {
		if err := json.Unmarshal(env.Result, &info); err != nil {
			// token create may return a scalar or an unexpected shape; fall back
			// to the API message rather than failing the whole command.
			message := strings.TrimSpace(env.Message)
			if message == "" {
				message = "操作成功"
			}
			return message + "\n", nil
		}
	}
	hasData := info.Scope != "" || info.Token != "" || info.Expiration != nil ||
		info.GoodForDays != nil || info.Created != nil || info.LastUsed != nil || info.TotalUsed != nil
	if !hasData {
		message := strings.TrimSpace(env.Message)
		if message == "" {
			message = "操作成功"
		}
		return message + "\n", nil
	}

	var b strings.Builder
	b.WriteString(title)
	b.WriteString("\n")
	if info.Scope != "" {
		fmt.Fprintf(&b, "Scope: %s\n", info.Scope)
	}
	if info.Created != nil && *info.Created > 0 {
		fmt.Fprintf(&b, "创建时间: %s\n", formatTime(*info.Created, loc))
	}
	if info.Expiration != nil && *info.Expiration > 0 {
		fmt.Fprintf(&b, "有效期: %s\n", durationLabel(*info.Expiration))
		if info.Created != nil && *info.Created > 0 {
			fmt.Fprintf(&b, "到期时间: %s\n", formatTime(*info.Created+*info.Expiration, loc))
		}
	}
	if info.GoodForDays != nil {
		fmt.Fprintf(&b, "剩余有效: %d 天\n", *info.GoodForDays)
	}
	if info.LastUsed != nil {
		if *info.LastUsed > 0 {
			fmt.Fprintf(&b, "最后使用: %s\n", formatTime(*info.LastUsed, loc))
		} else {
			b.WriteString("最后使用: 从未使用\n")
		}
	}
	if info.TotalUsed != nil {
		fmt.Fprintf(&b, "使用次数: %d\n", *info.TotalUsed)
	}
	if info.Token != "" {
		if reveal {
			fmt.Fprintf(&b, "Token: %s\n", info.Token)
		} else {
			fmt.Fprintf(&b, "Token: %s（使用 --show-token 显示完整值）\n", maskToken(info.Token))
		}
	}
	return b.String(), nil
}

func renderNodeTopics(env v2ex.Envelope, call *apiCall, loc *time.Location) (string, error) {
	var topics []v2ex.Topic
	if err := json.Unmarshal(env.Result, &topics); err != nil {
		return "", fmt.Errorf("解析主题列表失败: %w", err)
	}
	prefix := "主题列表"
	if call.subject != "" {
		prefix = fmt.Sprintf("节点 %s 的主题", call.subject)
	}
	var b strings.Builder
	b.WriteString(paginationHeader(prefix, call.page, env.Pagination))
	if len(topics) == 0 {
		b.WriteString("\n（本页没有主题）\n")
		return b.String(), nil
	}
	b.WriteString("\n")
	tw := tabwriter.NewWriter(&b, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\t回复\t最后活动\t标题")
	for _, topic := range topics {
		activity := topic.LastTouched
		if activity == 0 {
			activity = topic.LastModified
		}
		if activity == 0 {
			activity = topic.Created
		}
		title := oneLine(topic.Title)
		if title == "" {
			title = "（无标题）"
		}
		fmt.Fprintf(tw, "%d\t%d\t%s\t%s\n", topic.ID, topic.Replies, formatTime(activity, loc), title)
	}
	if err := tw.Flush(); err != nil {
		return "", err
	}
	return b.String(), nil
}

func renderTopicResult(env v2ex.Envelope, loc *time.Location) (string, error) {
	var topic v2ex.Topic
	if err := json.Unmarshal(env.Result, &topic); err != nil {
		return "", fmt.Errorf("解析主题数据失败: %w", err)
	}
	var b strings.Builder
	title := oneLine(topic.Title)
	if title == "" {
		title = "（无标题）"
	}
	fmt.Fprintf(&b, "%s（主题 #%d）\n", title, topic.ID)
	if topic.URL != "" {
		fmt.Fprintf(&b, "URL: %s\n", topic.URL)
	}
	if topic.Node != nil {
		nodeTitle := strings.TrimSpace(topic.Node.Title)
		if nodeTitle == "" {
			nodeTitle = topic.Node.Name
		}
		fmt.Fprintf(&b, "节点: %s（%s）\n", nodeTitle, topic.Node.Name)
	}
	if topic.Member != nil {
		author := strings.TrimSpace(topic.Member.Username)
		if author == "" {
			author = "（未知用户）"
		}
		fmt.Fprintf(&b, "作者: %s（ID %d）\n", author, topic.Member.ID)
	}
	if topic.Created > 0 {
		fmt.Fprintf(&b, "创建时间: %s\n", formatTime(topic.Created, loc))
	}
	activity := topic.LastTouched
	if activity == 0 {
		activity = topic.LastModified
	}
	if activity == 0 {
		activity = topic.Created
	}
	if activity > 0 {
		fmt.Fprintf(&b, "最后活动: %s\n", formatTime(activity, loc))
	}
	fmt.Fprintf(&b, "回复: %d · 收藏: %d · 感谢: %d\n", topic.Replies, topic.Stars, topic.Thanks)
	if lastReply := strings.TrimSpace(topic.LastReplyBy); lastReply != "" {
		fmt.Fprintf(&b, "最后回复: %s\n", lastReply)
	}

	content := strings.Trim(normalizeNewlines(topic.Content), "\n")
	if strings.TrimSpace(content) == "" {
		b.WriteString("\n（无正文）\n")
	} else {
		b.WriteString("\n")
		b.WriteString(strings.TrimRight(content, " \t"))
		b.WriteString("\n")
	}
	for _, supplement := range topic.Supplements {
		b.WriteString("\n")
		if supplement.ID > 0 {
			fmt.Fprintf(&b, "--- 补充 #%d（%s）---\n\n", supplement.ID, formatTime(supplement.Created, loc))
		} else {
			fmt.Fprintf(&b, "--- 补充（%s）---\n\n", formatTime(supplement.Created, loc))
		}
		body := strings.Trim(normalizeNewlines(supplement.Content), "\n")
		if strings.TrimSpace(body) == "" {
			b.WriteString("（无内容）\n")
		} else {
			b.WriteString(strings.TrimRight(body, " \t"))
			b.WriteString("\n")
		}
	}
	return b.String(), nil
}

func renderReplies(env v2ex.Envelope, call *apiCall, loc *time.Location) (string, error) {
	var replies []v2ex.Reply
	if err := json.Unmarshal(env.Result, &replies); err != nil {
		return "", fmt.Errorf("解析回复列表失败: %w", err)
	}
	prefix := "回复列表"
	if call.subject != "" {
		prefix = fmt.Sprintf("主题 #%s 的回复", call.subject)
	}
	var b strings.Builder
	b.WriteString(paginationHeader(prefix, call.page, env.Pagination))
	if len(replies) == 0 {
		b.WriteString("\n（本页没有回复）\n")
		return b.String(), nil
	}
	for _, reply := range replies {
		b.WriteString("\n")
		username := strings.TrimSpace(reply.Member.Username)
		if username == "" {
			username = fmt.Sprintf("会员 #%d", reply.Member.ID)
		}
		fmt.Fprintf(&b, "#%d · %s · %s\n", reply.ID, username, formatTime(reply.Created, loc))
		b.WriteString(indentBlock(reply.Content, "  "))
	}
	return b.String(), nil
}

func paginationHeader(prefix string, page int, pagination *v2ex.Pagination) string {
	parts := []string{prefix}
	if page > 0 {
		if pagination != nil && pagination.Pages > 0 {
			parts = append(parts, fmt.Sprintf("第 %d/%d 页", page, pagination.Pages))
		} else {
			parts = append(parts, fmt.Sprintf("第 %d 页", page))
		}
	} else if pagination != nil && pagination.Pages > 0 {
		parts = append(parts, fmt.Sprintf("共 %d 页", pagination.Pages))
	}
	if pagination != nil {
		if pagination.Total > 0 {
			parts = append(parts, fmt.Sprintf("共 %d 条", pagination.Total))
		}
		if pagination.PerPage > 0 {
			parts = append(parts, fmt.Sprintf("每页 %d 条", pagination.PerPage))
		}
	}
	return strings.Join(parts, " · ") + "\n"
}

func indentBlock(text, prefix string) string {
	text = strings.Trim(normalizeNewlines(text), "\n")
	if strings.TrimSpace(text) == "" {
		return prefix + "（无内容）\n"
	}
	var b strings.Builder
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimRight(line, " \t")
		if line == "" {
			b.WriteString("\n")
			continue
		}
		b.WriteString(prefix)
		b.WriteString(line)
		b.WriteString("\n")
	}
	return b.String()
}

func formatTime(unix int64, loc *time.Location) string {
	if unix <= 0 {
		return "-"
	}
	if loc == nil {
		loc = time.Local
	}
	return time.Unix(unix, 0).In(loc).Format("2006-01-02 15:04")
}

func textValue(p *string) string {
	if p == nil {
		return ""
	}
	return strings.TrimSpace(*p)
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value = strings.TrimSpace(value); value != "" {
			return value
		}
	}
	return ""
}

func durationLabel(seconds int64) string {
	const day = int64(24 * 60 * 60)
	if seconds > 0 && seconds%day == 0 {
		return fmt.Sprintf("%d 天", seconds/day)
	}
	return fmt.Sprintf("%d 秒", seconds)
}

func maskToken(token string) string {
	if len(token) <= 12 {
		return "************"
	}
	return token[:8] + "…" + token[len(token)-4:]
}

func normalizeNewlines(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\r", "\n")
}

// sanitizeTerminalText removes control characters that could drive terminal
// escape sequences, plus Unicode bidi override controls. Normal newlines and
// tabs are preserved.
func sanitizeTerminalText(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch {
		case r == '\n' || r == '\t':
			b.WriteRune(r)
		case r == '\r':
			continue
		case r < 0x20 || r == 0x7f || (r >= 0x80 && r <= 0x9f):
			continue
		case r == 0x061c || r == 0x200e || r == 0x200f ||
			(r >= 0x202a && r <= 0x202e) || (r >= 0x2066 && r <= 0x2069):
			continue
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

var (
	brTagPattern    = regexp.MustCompile(`(?i)<br\s*/?>`)
	blockTagPattern = regexp.MustCompile(`(?i)</(?:p|div|li|blockquote|tr|h[1-6])>`)
	anyTagPattern   = regexp.MustCompile(`(?s)<[^>]*>`)
)

func stripHTML(s string) string {
	s = brTagPattern.ReplaceAllString(s, "\n")
	s = blockTagPattern.ReplaceAllString(s, "\n")
	s = anyTagPattern.ReplaceAllString(s, "")
	return html.UnescapeString(s)
}

func oneLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}
