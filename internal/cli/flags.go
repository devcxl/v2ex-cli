package cli

import (
	"fmt"
	"strconv"
	"strings"
)

type flagKind int

const (
	flagBool flagKind = iota
	flagString
)

type flagDef struct {
	name    string
	aliases []string
	kind    flagKind
}

var flagDefs = []flagDef{
	{name: "help", aliases: []string{"h"}, kind: flagBool},
	{name: "version", kind: flagBool},
	{name: "json", kind: flagBool},
	{name: "compact", kind: flagBool},
	{name: "yes", aliases: []string{"y"}, kind: flagBool},
	{name: "show-token", kind: flagBool},
	{name: "format", aliases: []string{"f"}, kind: flagString},
	{name: "select", kind: flagString},
	{name: "timeout", kind: flagString},
	{name: "base-url", kind: flagString},
	{name: "page", aliases: []string{"p"}, kind: flagString},
	{name: "scope", kind: flagString},
	{name: "expiration", kind: flagString},
	{name: "duration", kind: flagString},
}

var (
	longFlags  = map[string]flagDef{}
	shortFlags = map[string]flagDef{}
)

func init() {
	for _, def := range flagDefs {
		longFlags[def.name] = def
		for _, alias := range def.aliases {
			shortFlags[alias] = def
		}
	}
}

// parsedArgs is the result of parsing flags before the command is known. All
// flags, including global ones, may appear anywhere in the argument list.
type parsedArgs struct {
	positionals []string
	values      map[string]string
	set         map[string]bool
}

func (p *parsedArgs) boolValue(name string) bool {
	return p.values[name] == "true"
}

func (p *parsedArgs) stringValue(name string) (string, bool) {
	v, ok := p.values[name]
	return v, ok
}

func (p *parsedArgs) isSet(name string) bool {
	return p.set[name]
}

func parseArgs(args []string) (*parsedArgs, error) {
	p := &parsedArgs{
		values: make(map[string]string),
		set:    make(map[string]bool),
	}

	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			p.positionals = append(p.positionals, args[i+1:]...)
			break
		}
		switch {
		case strings.HasPrefix(arg, "--"):
			if err := p.parseLong(arg, args, &i); err != nil {
				return nil, err
			}
		case strings.HasPrefix(arg, "-") && arg != "-":
			if err := p.parseShort(arg, args, &i); err != nil {
				return nil, err
			}
		default:
			p.positionals = append(p.positionals, arg)
		}
	}
	return p, nil
}

func (p *parsedArgs) parseLong(arg string, args []string, index *int) error {
	body := arg[2:]
	name, value, hasValue := strings.Cut(body, "=")
	def, ok := longFlags[name]
	if !ok {
		return fmt.Errorf("未知选项: --%s", name)
	}
	return p.assign(def, value, hasValue, args, index, "--"+name)
}

func (p *parsedArgs) parseShort(arg string, args []string, index *int) error {
	body := arg[1:]

	// Exact short alias, optionally with "=value" or an attached value.
	name, value, hasValue := strings.Cut(body, "=")
	if def, ok := shortFlags[name]; ok {
		return p.assign(def, value, hasValue, args, index, "-"+name)
	}
	if def, ok := shortFlags[body]; ok {
		return p.assign(def, "", false, args, index, "-"+body)
	}

	// Attached value for a string flag, e.g. -p2 or -fjson.
	if len(body) > 1 {
		if def, ok := shortFlags[body[:1]]; ok && def.kind == flagString {
			v := strings.TrimPrefix(body[1:], "=")
			p.values[def.name] = v
			p.set[def.name] = true
			return nil
		}
		// Boolean clusters such as -yh.
		allBool := true
		for _, r := range body {
			def, ok := shortFlags[string(r)]
			if !ok || def.kind != flagBool {
				allBool = false
				break
			}
		}
		if allBool {
			for _, r := range body {
				def := shortFlags[string(r)]
				p.values[def.name] = "true"
				p.set[def.name] = true
			}
			return nil
		}
	}

	return fmt.Errorf("未知选项: %s", arg)
}

func (p *parsedArgs) assign(def flagDef, value string, hasValue bool, args []string, index *int, display string) error {
	if def.kind == flagBool {
		if hasValue {
			parsed, err := strconv.ParseBool(value)
			if err != nil {
				return fmt.Errorf("选项 %s 需要布尔值 true 或 false", display)
			}
			p.values[def.name] = strconv.FormatBool(parsed)
		} else {
			p.values[def.name] = "true"
		}
		p.set[def.name] = true
		return nil
	}

	if !hasValue {
		*index = *index + 1
		if *index >= len(args) {
			return fmt.Errorf("选项 %s 需要一个值", display)
		}
		next := args[*index]
		// Never treat a following option-looking token as a value. Otherwise
		// something like "--select --help" would silently swallow --help and
		// could let a mutation run. Values starting with "-" must use "=".
		if strings.HasPrefix(next, "-") {
			return fmt.Errorf("选项 %s 需要一个值（实际收到 %q）；如值以 - 开头，请使用 %s=<值>", display, next, display)
		}
		value = next
	}
	p.values[def.name] = value
	p.set[def.name] = true
	return nil
}

// detectOutputIntent scans raw arguments for output-related flags. It is used
// only when parsing or command resolution fails before options are validated.
func (a *App) detectOutputIntent(args []string) outputOptions {
	pref := "auto"
	jsonTrue := false
	compact := false
	selectSet := false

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
		case arg == "--select" || strings.HasPrefix(arg, "--select="):
			selectSet = true
			if arg == "--select" {
				i++
			}
		case arg == "--format" || arg == "-f":
			if i+1 < len(args) {
				i++
				pref = normalizeFormatPref(args[i])
			}
		case strings.HasPrefix(arg, "--format="):
			pref = normalizeFormatPref(strings.TrimPrefix(arg, "--format="))
		case strings.HasPrefix(arg, "-f="):
			pref = normalizeFormatPref(strings.TrimPrefix(arg, "-f="))
		case strings.HasPrefix(arg, "-f") && len(arg) > 2:
			pref = normalizeFormatPref(strings.TrimPrefix(arg[2:], "="))
		}
	}
	if jsonTrue {
		pref = "json"
	}
	if pref == "text" {
		return outputOptions{format: "text", compact: compact}
	}
	return outputOptions{
		format:  a.pickFormat(pref, compact || selectSet),
		compact: compact,
	}
}

func normalizeFormatPref(raw string) string {
	switch v := strings.ToLower(strings.TrimSpace(raw)); v {
	case "json", "text":
		return v
	default:
		return "auto"
	}
}

func (a *App) pickFormat(pref string, forceJSON bool) string {
	switch pref {
	case "json":
		return "json"
	case "text":
		return "text"
	default:
		if a.StdoutIsTTY && !forceJSON {
			return "text"
		}
		return "json"
	}
}
