package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode"

	"github.com/devcxl/v2ex-cli/internal/v2ex"
	"github.com/spf13/cobra"
	"github.com/toon-format/toon-go"
	"gopkg.in/yaml.v3"
)

type outputOptions struct {
	format    string // "toon", "json", "yaml" or "table"
	compact   bool
	selectors []string
	showToken bool
}

const supportsSelectAnnotation = "supportsSelect"

var supportsSelectAnnotations = map[string]string{supportsSelectAnnotation: "true"}

func validFormat(format string) bool {
	switch format {
	case "toon", "json", "yaml", "table":
		return true
	default:
		return false
	}
}

func flagChanged(cmd *cobra.Command, name string) bool {
	if f := cmd.Flags().Lookup(name); f != nil {
		return f.Changed
	}
	if f := cmd.InheritedFlags().Lookup(name); f != nil {
		return f.Changed
	}
	if f := cmd.PersistentFlags().Lookup(name); f != nil {
		return f.Changed
	}
	return false
}

func (s *session) resolveOutput(cmd *cobra.Command) (outputOptions, error) {
	formatSet := flagChanged(cmd, "format")
	pref := strings.ToLower(strings.TrimSpace(s.format))
	if !formatSet {
		pref = "toon"
	}

	if flagChanged(cmd, "json") && s.jsonFlag {
		if formatSet && pref != "json" {
			return outputOptions{}, usageError("option_conflict",
				fmt.Sprintf("选项冲突: --json 不能与 --format %s 同时使用", s.format),
				"只保留其中一个选项，或使用 --format toon。")
		}
		pref = "json"
	}

	if !validFormat(pref) {
		return outputOptions{}, usageError("invalid_format",
			fmt.Sprintf("无效的 --format 值 %q；可选值: toon、json、yaml、table", s.format),
			"默认使用 toon；需要完整 JSON 时使用 --format json。")
	}

	compact := flagChanged(cmd, "compact") && s.compact
	if compact {
		if formatSet && pref != "json" {
			return outputOptions{}, usageError("option_conflict",
				"--compact 只适用于 JSON 输出，不能与 --format "+s.format+" 同时使用",
				"去掉 --format，或移除 --compact。")
		}
		pref = "json"
	}

	var selectors []string
	if flagChanged(cmd, "select") {
		parsed, err := parseSelectors(s.selectFlag)
		if err != nil {
			return outputOptions{}, usageError("invalid_select", err.Error(),
				"示例: --select id,title,member.username")
		}
		selectors = parsed
	}
	if len(selectors) > 0 && cmd.Annotations[supportsSelectAnnotation] != "true" {
		key := strings.TrimPrefix(cmd.CommandPath(), "v2ex ")
		return outputOptions{}, usageError("flag_not_allowed",
			fmt.Sprintf("选项 --select 不适用于命令 %q（仅支持返回数据的查询命令）", key),
			fmt.Sprintf("运行 'v2ex %s --help' 查看用法。", key))
	}

	return outputOptions{
		format:    pref,
		compact:   compact,
		selectors: selectors,
		showToken: s.showToken,
	}, nil
}

func parseSelectors(raw string) ([]string, error) {
	parts := strings.Split(raw, ",")
	selectors := make([]string, 0, len(parts))
	seen := make(map[string]bool, len(parts))
	for _, part := range parts {
		selector := strings.TrimSpace(part)
		if selector == "" {
			return nil, fmt.Errorf("无效的 --select 值 %q: 字段列表中存在空项", raw)
		}
		segments := strings.Split(selector, ".")
		for _, segment := range segments {
			if segment == "" {
				return nil, fmt.Errorf("无效的 --select 字段 %q: 点号路径的每一段都不能为空", selector)
			}
			for i, r := range segment {
				if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' && r != '-' {
					return nil, fmt.Errorf("无效的 --select 字段 %q: 只允许用点号分隔的字段名", selector)
				}
				if i == 0 && r == '-' {
					return nil, fmt.Errorf("无效的 --select 字段 %q: 字段名不能以 - 开头", selector)
				}
			}
		}
		if !seen[selector] {
			seen[selector] = true
			selectors = append(selectors, selector)
		}
	}
	if len(selectors) == 0 {
		return nil, fmt.Errorf("--select 至少需要一个字段")
	}
	return selectors, nil
}

// detectOutputIntent scans raw arguments for output-related flags. It is used
// only when parsing or command resolution fails before options are validated.
func (a *App) detectOutputIntent(args []string) outputOptions {
	pref := "toon"
	formatSet := false
	jsonTrue := false
	compact := false

	setFormat := func(raw string) {
		formatSet = true
		if v := strings.ToLower(strings.TrimSpace(raw)); validFormat(v) {
			pref = v
		} else {
			pref = "toon"
		}
	}

	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			break
		}
		switch {
		case arg == "--json":
			jsonTrue = true
		case strings.HasPrefix(arg, "--json="):
			if v, err := strconv.ParseBool(strings.TrimPrefix(arg, "--json=")); err == nil && v {
				jsonTrue = true
			}
		case arg == "--compact":
			compact = true
		case strings.HasPrefix(arg, "--compact="):
			if v, err := strconv.ParseBool(strings.TrimPrefix(arg, "--compact=")); err == nil {
				compact = v
			}
		case arg == "--select":
			i++
		case strings.HasPrefix(arg, "--select="):
		case arg == "--format" || arg == "-f":
			if i+1 < len(args) {
				i++
				setFormat(args[i])
			}
		case strings.HasPrefix(arg, "--format="):
			setFormat(strings.TrimPrefix(arg, "--format="))
		case strings.HasPrefix(arg, "-f="):
			setFormat(strings.TrimPrefix(arg, "-f="))
		case strings.HasPrefix(arg, "-f") && len(arg) > 2:
			setFormat(strings.TrimPrefix(arg[2:], "="))
		}
	}
	if jsonTrue {
		pref = "json"
	} else if compact && !formatSet {
		pref = "json"
	}
	return outputOptions{format: pref, compact: compact && pref == "json"}
}

func decodeJSONDoc(raw []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var doc any
	if err := dec.Decode(&doc); err != nil {
		return nil, err
	}
	return doc, nil
}

// normalizeForEncoding converts json.Number into native int/uint/float values
// so TOON and YAML encoders keep integer precision and emit real numbers.
func normalizeForEncoding(value any) any {
	switch typed := value.(type) {
	case json.Number:
		s := typed.String()
		if !strings.ContainsAny(s, ".eE") {
			if i, err := strconv.ParseInt(s, 10, 64); err == nil {
				return i
			}
			if u, err := strconv.ParseUint(s, 10, 64); err == nil {
				return u
			}
		}
		if f, err := strconv.ParseFloat(s, 64); err == nil {
			return f
		}
		return s
	case map[string]any:
		out := make(map[string]any, len(typed))
		for k, v := range typed {
			out[k] = normalizeForEncoding(v)
		}
		return out
	case []any:
		out := make([]any, len(typed))
		for i, v := range typed {
			out[i] = normalizeForEncoding(v)
		}
		return out
	default:
		return value
	}
}

func encodeJSON(w io.Writer, value any, compact bool) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if !compact {
		enc.SetIndent("", "  ")
	}
	if err := enc.Encode(value); err != nil {
		return err
	}
	_, err := w.Write(buf.Bytes())
	return err
}

func (a *App) encodeStructured(w io.Writer, out outputOptions, value any) error {
	switch out.format {
	case "json":
		return encodeJSON(w, value, out.compact)
	case "yaml":
		data, err := yaml.Marshal(normalizeForEncoding(value))
		if err != nil {
			return err
		}
		_, err = w.Write(data)
		return err
	case "toon":
		data, err := toon.Marshal(normalizeForEncoding(value))
		if err != nil {
			return err
		}
		if len(data) == 0 || data[len(data)-1] != '\n' {
			data = append(data, '\n')
		}
		_, err = w.Write(data)
		return err
	default:
		return fmt.Errorf("unsupported format %q", out.format)
	}
}

func (a *App) writeFormatted(out outputOptions, doc any) *cliError {
	if out.format == "table" {
		text := renderTable(doc, out)
		if _, err := io.WriteString(a.stdout(), text); err != nil {
			return &cliError{Code: "output_error", Message: "写入输出失败: " + err.Error()}
		}
		return nil
	}
	if err := a.encodeStructured(a.stdout(), out, doc); err != nil {
		return &cliError{Code: "output_error", Message: "写入输出失败: " + err.Error()}
	}
	return nil
}

func (s *session) respond(out outputOptions, resp *v2ex.Response, call *apiCall) error {
	doc, err := decodeJSONDoc(resp.Raw)
	if err != nil {
		return &cliError{Code: "invalid_response", Message: "无法解析 API 返回的 JSON"}
	}

	if call.maskToken && !out.showToken {
		maskTokenInDoc(doc)
	}

	if len(out.selectors) > 0 {
		projected, matched := projectResult(doc, out.selectors)
		if !matched {
			return &cliError{
				Code:    "select_no_match",
				Message: fmt.Sprintf("--select 没有匹配到任何字段: %s", strings.Join(out.selectors, ", ")),
				Hint:    "使用 --format json 查看完整的字段名，或检查拼写。",
			}
		}
		doc = projected
	}

	if ce := s.app.writeFormatted(out, doc); ce != nil {
		return ce
	}
	return nil
}

func maskTokenInDoc(doc any) {
	envelope, ok := doc.(map[string]any)
	if !ok {
		return
	}
	result, ok := envelope["result"].(map[string]any)
	if !ok {
		return
	}
	token, ok := result["token"].(string)
	if !ok || token == "" {
		return
	}
	result["token"] = maskToken(token)
}

func projectResult(doc any, selectors []string) (any, bool) {
	envelope, ok := doc.(map[string]any)
	if !ok {
		return doc, false
	}
	result, exists := envelope["result"]
	if !exists || result == nil {
		return doc, false
	}

	switch typed := result.(type) {
	case []any:
		if len(typed) == 0 {
			return doc, true
		}
		projected := make([]any, len(typed))
		anyMatched := false
		for i, item := range typed {
			object, ok := item.(map[string]any)
			if !ok {
				projected[i] = item
				continue
			}
			itemProjection, matched := projectObject(object, selectors)
			projected[i] = itemProjection
			if matched {
				anyMatched = true
			}
		}
		if !anyMatched {
			return doc, false
		}
		envelope["result"] = projected
	case map[string]any:
		projection, matched := projectObject(typed, selectors)
		if !matched {
			return doc, false
		}
		envelope["result"] = projection
	default:
		return doc, false
	}
	return doc, true
}

func projectObject(source map[string]any, selectors []string) (map[string]any, bool) {
	projected := make(map[string]any)
	matched := false
	for _, selector := range selectors {
		path := strings.Split(selector, ".")
		value, ok := lookupPath(source, path)
		if !ok {
			continue
		}
		matched = true
		setProjectedPath(projected, path, value)
	}
	return projected, matched
}

func lookupPath(source map[string]any, path []string) (any, bool) {
	var current any = source
	for _, segment := range path {
		object, ok := current.(map[string]any)
		if !ok {
			return nil, false
		}
		value, exists := object[segment]
		if !exists {
			return nil, false
		}
		current = value
	}
	return current, true
}

func setProjectedPath(target map[string]any, path []string, value any) {
	current := target
	for i, segment := range path {
		if i == len(path)-1 {
			current[segment] = value
			return
		}
		next, ok := current[segment].(map[string]any)
		if !ok {
			if _, exists := current[segment]; exists {
				return
			}
			next = make(map[string]any)
			current[segment] = next
		}
		current = next
	}
}
