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
	case kindNotifications:
		text, err = renderNotifications(env, loc)
	case kindMember:
		text, err = renderMemberResult(env, loc)
	case kindTokenShow:
		text, err = renderTokenResult(env, loc, "当前令牌", out.showToken)
	case kindTokenCreate:
		text, err = renderTokenResult(env, loc, "新令牌已创建（请立即保存，之后可能无法再次完整查看）", true)
	case kindNode:
		text, err = renderNodeResult(env, loc)
	case kindNodeTopics:
		text, err = renderNodeTopics(env, call, loc)
	case kindTopic:
		text, err = renderTopicResult(env, loc)
	case kindReplies:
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

func decodeResult[T any](raw json.RawMessage, subject string) (T, error) {
	var value T
	if err := json.Unmarshal(raw, &value); err != nil {
		return value, fmt.Errorf("解析%s失败: %w", subject, err)
	}
	return value, nil
}

func apiMessage(env v2ex.Envelope) string {
	message := strings.TrimSpace(env.Message)
	if message == "" {
		return "操作成功"
	}
	return message
}

func renderMessage(env v2ex.Envelope) string {
	return apiMessage(env) + "\n"
}

func writeField(b *strings.Builder, label, value string) {
	if value != "" {
		fmt.Fprintf(b, "%s: %s\n", label, value)
	}
}

func writeTimeField(b *strings.Builder, label string, unix int64, loc *time.Location) {
	if unix > 0 {
		writeField(b, label, formatTime(unix, loc))
	}
}

func renderNotifications(env v2ex.Envelope, loc *time.Location) (string, error) {
	items, err := decodeResult[[]v2ex.Notification](env.Result, "提醒数据")
	if err != nil {
		return "", err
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
		writeNotificationPayload(&b, item.Payload)
	}
	return b.String(), nil
}

func writeNotificationPayload(b *strings.Builder, payload *string) {
	if payload == nil {
		return
	}
	text := strings.Trim(normalizeNewlines(*payload), "\n")
	if strings.TrimSpace(text) == "" {
		return
	}
	for i, line := range strings.Split(text, "\n") {
		line = strings.TrimRight(line, " \t")
		switch {
		case i == 0 && line == "":
			b.WriteString("  内容:\n")
		case i == 0:
			fmt.Fprintf(b, "  内容: %s\n", line)
		case line == "":
			b.WriteString("\n")
		default:
			fmt.Fprintf(b, "        %s\n", line)
		}
	}
}

func renderMemberResult(env v2ex.Envelope, loc *time.Location) (string, error) {
	member, err := decodeResult[v2ex.Member](env.Result, "会员数据")
	if err != nil {
		return "", err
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
	writeField(&b, "URL", m.URL)
	writeField(&b, "头像", firstNonEmpty(m.Avatar, m.AvatarNormal, m.AvatarLarge))
	writeField(&b, "简介", oneLine(textValue(m.Bio)))
	writeField(&b, "签名", oneLine(textValue(m.Tagline)))
	writeField(&b, "所在地", textValue(m.Location))
	writeField(&b, "网站", textValue(m.Website))
	writeField(&b, "GitHub", textValue(m.GitHub))
	writeField(&b, "Twitter", textValue(m.Twitter))
	writeField(&b, "PSN", textValue(m.PSN))
	writeField(&b, "BTC", textValue(m.BTC))
	writeTimeField(&b, "创建时间", m.Created, loc)
	writeTimeField(&b, "最后更新", m.LastModified, loc)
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
	node, err := decodeResult[v2ex.Node](env.Result, "节点数据")
	if err != nil {
		return "", err
	}
	var b strings.Builder
	title := strings.TrimSpace(node.Title)
	if title == "" {
		title = node.Name
	}
	fmt.Fprintf(&b, "%s（%s）· 节点 #%d\n", title, node.Name, node.ID)
	writeField(&b, "URL", node.URL)
	if node.Topics > 0 {
		fmt.Fprintf(&b, "主题数: %d\n", node.Topics)
	}
	writeTimeField(&b, "创建时间", node.Created, loc)
	writeTimeField(&b, "最后更新", node.LastModified, loc)
	writeField(&b, "节点说明", oneLine(node.Header))
	writeField(&b, "Footer", oneLine(node.Footer))
	writeField(&b, "头像", node.Avatar)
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
			return renderMessage(env), nil
		}
	}
	hasData := info.Scope != "" || info.Token != "" || info.Expiration != nil ||
		info.GoodForDays != nil || info.Created != nil || info.LastUsed != nil || info.TotalUsed != nil
	if !hasData {
		return renderMessage(env), nil
	}

	var b strings.Builder
	b.WriteString(title)
	b.WriteString("\n")
	writeField(&b, "Scope", info.Scope)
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
	topics, err := decodeResult[[]v2ex.Topic](env.Result, "主题列表")
	if err != nil {
		return "", err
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
		title := oneLine(topic.Title)
		if title == "" {
			title = "（无标题）"
		}
		fmt.Fprintf(tw, "%d\t%d\t%s\t%s\n", topic.ID, topic.Replies, formatTime(topicActivity(topic), loc), title)
	}
	if err := tw.Flush(); err != nil {
		return "", err
	}
	return b.String(), nil
}

func renderTopicResult(env v2ex.Envelope, loc *time.Location) (string, error) {
	topic, err := decodeResult[v2ex.Topic](env.Result, "主题数据")
	if err != nil {
		return "", err
	}
	var b strings.Builder
	title := oneLine(topic.Title)
	if title == "" {
		title = "（无标题）"
	}
	fmt.Fprintf(&b, "%s（主题 #%d）\n", title, topic.ID)
	writeField(&b, "URL", topic.URL)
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
	writeTimeField(&b, "创建时间", topic.Created, loc)
	if activity := topicActivity(topic); activity > 0 {
		writeField(&b, "最后活动", formatTime(activity, loc))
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
	replies, err := decodeResult[[]v2ex.Reply](env.Result, "回复列表")
	if err != nil {
		return "", err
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

// topicActivity returns the most recent activity timestamp available for a
// topic: last reply/activity, falling back to last modification and creation.
func topicActivity(topic v2ex.Topic) int64 {
	switch {
	case topic.LastTouched > 0:
		return topic.LastTouched
	case topic.LastModified > 0:
		return topic.LastModified
	default:
		return topic.Created
	}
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
