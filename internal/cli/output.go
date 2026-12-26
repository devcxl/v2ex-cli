package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"unicode"
)

type outputOptions struct {
	format    string // "json" or "text"
	compact   bool
	selectors []string
	showToken bool
}

func (a *App) resolveOutput(p *parsedArgs) (outputOptions, *cliError) {
	pref := "auto"
	rawFormat, formatSet := p.stringValue("format")
	if formatSet {
		pref = strings.ToLower(strings.TrimSpace(rawFormat))
	}

	if p.isSet("json") && p.boolValue("json") {
		if formatSet && pref != "json" {
			return outputOptions{}, usageError("option_conflict",
				fmt.Sprintf("选项冲突: --json 不能与 --format %s 同时使用", rawFormat),
				"只保留其中一个选项，或使用 --format auto。")
		}
		pref = "json"
	}

	switch pref {
	case "auto", "json", "text":
	default:
		return outputOptions{}, usageError("invalid_format",
			fmt.Sprintf("无效的 --format 值 %q；可选值: auto、json、text", rawFormat),
			"auto 在终端输出 text，在管道或重定向时输出 json。")
	}

	compact := p.boolValue("compact")
	var selectors []string
	if raw, ok := p.stringValue("select"); ok {
		parsed, err := parseSelectors(raw)
		if err != nil {
			return outputOptions{}, usageError("invalid_select", err.Error(),
				"示例: --select id,title,member.username")
		}
		selectors = parsed
	}

	forceJSON := compact || len(selectors) > 0
	if forceJSON && pref == "text" {
		return outputOptions{}, usageError("option_conflict",
			"--compact 和 --select 只适用于 JSON 输出，不能与 --format text 同时使用",
			"去掉 --format text，或移除 --compact / --select。")
	}

	return outputOptions{
		format:    a.pickFormat(pref, forceJSON),
		compact:   compact,
		selectors: selectors,
		showToken: p.boolValue("show-token"),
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

// outputForParsed derives an error-output mode from parsed flags without
// requiring the full option set to be valid. Explicit --json (or --format
// json) and --compact/--select intent survive errors in other output options.
func (a *App) outputForParsed(p *parsedArgs) outputOptions {
	pref := "auto"
	if raw, ok := p.stringValue("format"); ok {
		pref = normalizeFormatPref(raw)
	}
	if p.isSet("json") && p.boolValue("json") {
		pref = "json"
	}
	return a.errorOutput(pref, p.boolValue("compact"), p.isSet("select"))
}

// errorOutput resolves how errors are rendered when the normal output options
// may not be fully valid. An explicit text format wins; otherwise JSON is used
// for explicit JSON, compact/select requests, or non-TTY output.
func (a *App) errorOutput(pref string, compact, forceJSON bool) outputOptions {
	if pref == "text" {
		return outputOptions{format: "text", compact: compact}
	}
	return outputOptions{
		format:  a.pickFormat(pref, compact || forceJSON),
		compact: compact,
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

// writeJSONResponse writes the API envelope as UTF-8 JSON without HTML
// escaping, optionally projecting result objects to selected fields.
func (a *App) writeJSONResponse(out outputOptions, raw []byte) *cliError {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var doc any
	if err := dec.Decode(&doc); err != nil {
		return &cliError{Code: "invalid_response", Message: "无法解析 API 返回的 JSON"}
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

	if err := encodeJSON(a.stdout(), doc, out.compact); err != nil {
		return &cliError{Code: "output_error", Message: "写入输出失败: " + err.Error()}
	}
	return nil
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
		// Scalars and other shapes cannot be projected by field name.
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
				// A parent object was already selected in full; the child is
				// necessarily present in it.
				return
			}
			next = make(map[string]any)
			current[segment] = next
		}
		current = next
	}
}
