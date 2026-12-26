package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"
)

func renderTable(doc any, out outputOptions) string {
	envelope, ok := doc.(map[string]any)
	if !ok {
		return tableCell(doc) + "\n"
	}

	result, hasResult := envelope["result"]
	if !hasResult || result == nil {
		if _, isEnvelope := envelope["success"]; !isEnvelope && len(envelope) > 0 {
			return renderTableObject(envelope, out)
		}
		if message, ok := envelope["message"].(string); ok && strings.TrimSpace(message) != "" {
			return sanitizeTerminalText(strings.TrimSpace(message)) + "\n"
		}
		if hasResult && result == nil {
			return "null\n"
		}
		return ""
	}

	switch typed := result.(type) {
	case []any:
		return renderTableList(typed, out)
	case map[string]any:
		return renderTableObject(typed, out)
	default:
		return tableCell(typed) + "\n"
	}
}

func renderTableList(items []any, out outputOptions) string {
	if len(items) == 0 {
		return "（无数据）\n"
	}

	columns := out.selectors
	headers := append([]string(nil), columns...)
	if len(columns) == 0 {
		keySet := make(map[string]bool)
		allMaps := true
		for _, item := range items {
			object, ok := item.(map[string]any)
			if !ok {
				allMaps = false
				break
			}
			for key := range object {
				keySet[key] = true
			}
		}
		if allMaps {
			columns = make([]string, 0, len(keySet))
			for key := range keySet {
				columns = append(columns, key)
			}
			sort.Strings(columns)
			headers = append([]string(nil), columns...)
		} else {
			headers = []string{"值"}
		}
	}

	var b strings.Builder
	tw := tabwriter.NewWriter(&b, 0, 0, 2, ' ', 0)
	if len(columns) == 0 {
		fmt.Fprintln(tw, "值")
		for _, item := range items {
			fmt.Fprintln(tw, tableCell(item))
		}
		_ = tw.Flush()
		return b.String()
	}

	fmt.Fprintln(tw, strings.Join(headers, "\t"))
	for _, item := range items {
		object, ok := item.(map[string]any)
		cells := make([]string, len(columns))
		for i, column := range columns {
			if !ok {
				cells[i] = "-"
				continue
			}
			value, exists := lookupPath(object, strings.Split(column, "."))
			if !exists {
				cells[i] = "-"
				continue
			}
			cells[i] = tableCell(value)
		}
		fmt.Fprintln(tw, strings.Join(cells, "\t"))
	}
	_ = tw.Flush()
	return b.String()
}

func renderTableObject(object map[string]any, out outputOptions) string {
	rows := make([][2]string, 0, len(object))
	if len(out.selectors) > 0 {
		for _, selector := range out.selectors {
			value, ok := lookupPath(object, strings.Split(selector, "."))
			if !ok {
				rows = append(rows, [2]string{selector, "-"})
				continue
			}
			rows = append(rows, [2]string{selector, tableCell(value)})
		}
	} else {
		keys := make([]string, 0, len(object))
		for key := range object {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			rows = append(rows, [2]string{key, tableCell(object[key])})
		}
	}

	var b strings.Builder
	tw := tabwriter.NewWriter(&b, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "字段\t值")
	for _, row := range rows {
		fmt.Fprintln(tw, row[0]+"\t"+row[1])
	}
	_ = tw.Flush()
	return b.String()
}

func tableCell(value any) string {
	switch typed := value.(type) {
	case nil:
		return "-"
	case string:
		return sanitizeTableCell(typed)
	case bool:
		return strconv.FormatBool(typed)
	case json.Number:
		return typed.String()
	case int:
		return strconv.Itoa(typed)
	case int64:
		return strconv.FormatInt(typed, 10)
	case uint64:
		return strconv.FormatUint(typed, 10)
	case float64:
		return strconv.FormatFloat(typed, 'f', -1, 64)
	case map[string]any, []any:
		var buf bytes.Buffer
		enc := json.NewEncoder(&buf)
		enc.SetEscapeHTML(false)
		if err := enc.Encode(typed); err != nil {
			return fmt.Sprint(typed)
		}
		return sanitizeTableCell(strings.TrimSpace(buf.String()))
	default:
		return sanitizeTableCell(fmt.Sprint(typed))
	}
}

func sanitizeTableCell(s string) string {
	s = sanitizeTerminalText(s)
	s = strings.ReplaceAll(s, "\n", "\\n")
	s = strings.ReplaceAll(s, "\t", " ")
	return s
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

func maskToken(token string) string {
	if len(token) <= 12 {
		return "************"
	}
	return token[:8] + "…" + token[len(token)-4:]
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
