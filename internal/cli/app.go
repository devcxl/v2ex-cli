package cli

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/devcxl/v2ex-cli/internal/v2ex"
)

// App holds the I/O and environment dependencies of the CLI. Tests construct
// App directly; main wires it to the real process.
type App struct {
	Version     string
	Stdin       io.Reader
	Stdout      io.Writer
	Stderr      io.Writer
	StdinIsTTY  bool
	StdoutIsTTY bool
	Getenv      func(string) string
	Dir         string
	Location    *time.Location
}

func (a *App) stdin() io.Reader {
	if a.Stdin == nil {
		return strings.NewReader("")
	}
	return a.Stdin
}

func (a *App) stdout() io.Writer {
	if a.Stdout == nil {
		return io.Discard
	}
	return a.Stdout
}

func (a *App) stderr() io.Writer {
	if a.Stderr == nil {
		return io.Discard
	}
	return a.Stderr
}

func (a *App) getenv() func(string) string {
	if a.Getenv == nil {
		return os.Getenv
	}
	return a.Getenv
}

func (a *App) loc() *time.Location {
	if a.Location == nil {
		return time.Local
	}
	return a.Location
}

func (a *App) version() string {
	if strings.TrimSpace(a.Version) == "" {
		return "dev"
	}
	return a.Version
}

func (a *App) versionString() string {
	return "v2ex " + a.version()
}

func (a *App) userAgent() string {
	return "v2ex-cli/" + a.version()
}

// Run executes one CLI invocation and returns the process exit code.
func (a *App) Run(args []string) int {
	p, err := parseArgs(args)
	if err != nil {
		out := a.detectOutputIntent(args)
		return a.fail(out, usageError("invalid_usage", err.Error(), "运行 'v2ex --help' 查看用法。"))
	}

	if p.boolValue("help") {
		targets := p.positionals
		if len(targets) > 0 && targets[0] == "help" {
			targets = targets[1:]
		}
		text, helpErr := helpFor(targets)
		if helpErr != nil {
			return a.fail(a.outputForParsed(p), usageError("unknown_help_topic", helpErr.Error(), "运行 'v2ex --help' 查看全部命令。"))
		}
		_, _ = io.WriteString(a.stdout(), text)
		return 0
	}
	if p.boolValue("version") {
		_, _ = fmt.Fprintln(a.stdout(), a.versionString())
		return 0
	}
	if len(p.positionals) == 0 {
		_, _ = io.WriteString(a.stdout(), topHelp)
		return 0
	}

	switch p.positionals[0] {
	case "help":
		text, helpErr := helpFor(p.positionals[1:])
		if helpErr != nil {
			return a.fail(a.outputForParsed(p), usageError("unknown_help_topic", helpErr.Error(), "运行 'v2ex --help' 查看全部命令。"))
		}
		_, _ = io.WriteString(a.stdout(), text)
		return 0

	case "version":
		out, outErr := a.resolveOutput(p)
		if outErr != nil {
			return a.fail(a.outputForParsed(p), outErr)
		}
		versionSpec := commandSpec{key: "version", group: "version", allowedFlags: noLocalFlags}
		if len(p.positionals) > 1 {
			return a.fail(out, usageError("unexpected_argument",
				fmt.Sprintf("命令 %q 不接受位置参数，但收到 %q", "version", strings.Join(p.positionals[1:], " ")),
				"运行 'v2ex version' 或 'v2ex --help'。"))
		}
		if err := validateFlags(p, versionSpec); err != nil {
			return a.fail(out, usageError("flag_not_allowed", err.Error(), hintForCommand(versionSpec)))
		}
		if p.isSet("select") {
			return a.fail(out, usageError("flag_not_allowed", `选项 --select 不适用于命令 "version"`, hintForCommand(versionSpec)))
		}
		return a.printVersion(out)
	}

	spec, rest, resolveErr := resolveCommand(p.positionals)
	if resolveErr != nil {
		return a.fail(a.outputForParsed(p), resolveErr)
	}

	out, outErr := a.resolveOutput(p)
	if outErr != nil {
		return a.fail(a.outputForParsed(p), outErr)
	}
	if err := validateFlags(p, spec); err != nil {
		return a.fail(out, usageError("flag_not_allowed", err.Error(), hintForCommand(spec)))
	}
	if p.isSet("select") && !spec.supportsSelect {
		return a.fail(out, usageError("flag_not_allowed",
			fmt.Sprintf("选项 --select 不适用于命令 %q（仅支持返回数据的查询命令）", spec.key),
			hintForCommand(spec)))
	}
	if argErr := checkArgCount(spec, rest); argErr != nil {
		if argErr.Hint == "" {
			argErr.Hint = hintForCommand(spec)
		}
		return a.fail(out, argErr)
	}

	return a.execute(out, p, spec, rest)
}

func (a *App) printVersion(out outputOptions) int {
	if out.format == "json" {
		payload := struct {
			Version string `json:"version"`
		}{Version: a.version()}
		if err := encodeJSON(a.stdout(), payload, out.compact); err != nil {
			return a.fail(out, &cliError{Code: "output_error", Message: "写入输出失败: " + err.Error()})
		}
		return 0
	}
	_, _ = fmt.Fprintln(a.stdout(), a.versionString())
	return 0
}

func (a *App) execute(out outputOptions, p *parsedArgs, spec commandSpec, args []string) int {
	call, callErr := prepareCall(spec, args, p)
	if callErr != nil {
		if callErr.Hint == "" {
			callErr.Hint = hintForCommand(spec)
		}
		return a.fail(out, callErr)
	}

	baseURL := v2ex.DefaultBaseURL
	if raw, ok := p.stringValue("base-url"); ok {
		if strings.TrimSpace(raw) == "" {
			return a.fail(out, usageError("invalid_base_url", "API 根地址不能为空",
				"示例: --base-url https://www.v2ex.com/api/v2"))
		}
		normalized, err := v2ex.NormalizeBaseURL(raw)
		if err != nil {
			return a.fail(out, usageError("invalid_base_url", err.Error(), "示例: --base-url https://www.v2ex.com/api/v2"))
		}
		baseURL = normalized
	}

	timeout := v2ex.DefaultTimeout
	if raw, ok := p.stringValue("timeout"); ok {
		d, err := time.ParseDuration(strings.TrimSpace(raw))
		if err != nil || d <= 0 {
			return a.fail(out, usageError("invalid_timeout",
				fmt.Sprintf("无效的 --timeout 值 %q：需要大于 0 的时长，例如 20s 或 1m", raw),
				"示例: --timeout 30s"))
		}
		timeout = d
	}

	needsPrompt := false
	if call.confirmPrompt != "" {
		var confirmErr *cliError
		needsPrompt, confirmErr = a.requireConfirmation(out, p)
		if confirmErr != nil {
			return a.fail(out, confirmErr)
		}
	}

	token, err := v2ex.ResolveToken(a.getenv(), a.Dir)
	if err != nil {
		return a.fail(out, &cliError{
			Code:    "auth_missing",
			Message: "缺少 V2EX_TOKEN：请设置环境变量 V2EX_TOKEN，或在当前目录的 .env 文件中配置。",
			Hint:    "在当前目录的 .env 中写入 V2EX_TOKEN=<你的令牌>，或执行 export V2EX_TOKEN=<你的令牌>；请勿提交 .env。",
		})
	}

	if needsPrompt {
		if confirmErr := a.promptConfirmation(call.confirmPrompt); confirmErr != nil {
			return a.fail(out, confirmErr)
		}
	}

	client, err := v2ex.NewClient(baseURL, token, a.userAgent(), timeout)
	if err != nil {
		return a.fail(out, &cliError{Code: "internal_error", Message: "初始化 API 客户端失败: " + err.Error()})
	}
	resp, err := client.Do(context.Background(), v2ex.Request{
		Method: call.method,
		Path:   call.path,
		Query:  call.query,
		Body:   call.body,
	})
	if err != nil {
		return a.fail(out, apiErrorToCLI(err, a.loc()))
	}
	return a.respond(out, resp, call)
}

func (a *App) respond(out outputOptions, resp *v2ex.Response, call *apiCall) int {
	if out.format == "json" {
		if err := a.writeJSONResponse(out, resp.Raw); err != nil {
			return a.fail(out, err)
		}
		return 0
	}
	text, err := renderText(resp, call, out, a.loc())
	if err != nil {
		return a.fail(out, &cliError{
			Code:    "render_error",
			Message: "无法生成文本输出: " + err.Error(),
			Hint:    "可使用 --format json 查看 API 返回的原始数据。",
		})
	}
	if _, err := io.WriteString(a.stdout(), text); err != nil {
		return a.fail(out, &cliError{Code: "output_error", Message: "写入输出失败: " + err.Error()})
	}
	return 0
}

// requireConfirmation decides whether a mutation needs an interactive prompt.
// Non-interactive and JSON invocations must pass --yes; this is checked before
// credentials so that usage errors are reported consistently without a token.
func (a *App) requireConfirmation(out outputOptions, p *parsedArgs) (needsPrompt bool, err *cliError) {
	if p.boolValue("yes") {
		return false, nil
	}
	if out.format != "text" || !a.StdinIsTTY {
		return false, usageError("confirmation_required", "该操作需要确认：请传入 --yes", "非交互模式以及 JSON 输出不会弹出确认提示。")
	}
	return true, nil
}

func (a *App) promptConfirmation(prompt string) *cliError {
	_, _ = fmt.Fprintf(a.stderr(), "%s [y/N] ", prompt)
	line, readErr := bufio.NewReader(a.stdin()).ReadString('\n')
	answer := strings.ToLower(strings.TrimSpace(line))
	if answer == "y" || answer == "yes" {
		return nil
	}
	if readErr != nil && strings.TrimSpace(line) == "" {
		return &cliError{Code: "cancelled", Message: "操作已取消：未收到确认输入", Hint: "如需非交互执行，请传入 --yes。"}
	}
	return &cliError{Code: "cancelled", Message: "操作已取消", Hint: "未发送任何 API 请求。"}
}

func (a *App) fail(out outputOptions, e *cliError) int {
	if out.format == "json" {
		payload := errorEnvelope{
			Success: false,
			Error: errorBody{
				Code:      e.Code,
				Message:   e.Message,
				Status:    e.Status,
				RateLimit: e.RateLimit,
				Hint:      e.Hint,
			},
		}
		if err := encodeJSON(a.stderr(), payload, out.compact); err != nil {
			_, _ = fmt.Fprintf(a.stderr(), "错误: %s\n", e.Message)
		}
		return e.exitCode()
	}

	label := "错误"
	if e.Usage {
		label = "用法错误"
	}
	_, _ = fmt.Fprintf(a.stderr(), "%s: %s\n", label, e.Message)
	if e.Hint != "" {
		_, _ = fmt.Fprintf(a.stderr(), "提示: %s\n", e.Hint)
	}
	return e.exitCode()
}
