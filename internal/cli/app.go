package cli

import (
	"bufio"
	"context"
	"errors"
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

func (a *App) userAgent() string {
	return "v2ex-cli/" + a.version()
}

// Run executes one CLI invocation and returns the process exit code.
func (a *App) Run(args []string) int {
	s := newSession(a)
	root := s.buildRoot()
	root.SetArgs(args)
	root.SetOut(a.stdout())
	root.SetErr(a.stderr())

	err := root.Execute()
	if err == nil {
		return 0
	}
	ce := toCLIError(err)
	out := s.out
	if !s.outResolved {
		out = a.detectOutputIntent(args)
	}
	return a.fail(out, ce)
}

func toCLIError(err error) *cliError {
	var ce *cliError
	if errors.As(err, &ce) {
		return ce
	}
	msg := err.Error()
	lower := strings.ToLower(msg)
	switch {
	case strings.HasPrefix(lower, "unknown command"):
		return usageError("unknown_command", msg, "运行 'v2ex --help' 查看全部命令。")
	case strings.Contains(lower, "unknown help topic"):
		return usageError("unknown_help_topic", msg, "运行 'v2ex --help' 查看全部命令。")
	default:
		return usageError("invalid_usage", msg, "运行 'v2ex --help' 查看用法。")
	}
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
	switch out.format {
	case "json", "yaml", "toon":
		payload := errorEnvelope{Success: false, Error: e}
		if err := a.encodeStructured(a.stderr(), out, payload); err != nil {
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

func (a *App) doRequest(baseURL, token string, timeout time.Duration, call *apiCall) (*v2ex.Response, error) {
	client, err := v2ex.NewClient(baseURL, token, a.userAgent(), timeout)
	if err != nil {
		return nil, err
	}
	return client.Do(context.Background(), v2ex.Request{
		Method: call.method,
		Path:   call.path,
		Query:  call.query,
		Body:   call.body,
	})
}
