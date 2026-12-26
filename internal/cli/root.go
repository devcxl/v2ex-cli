package cli

import (
	"fmt"
	"strings"
	"time"

	"github.com/devcxl/v2ex-cli/internal/v2ex"
	"github.com/spf13/cobra"
)

type session struct {
	app *App
	cmd *cobra.Command

	format     string
	jsonFlag   bool
	compact    bool
	selectFlag string
	baseURL    string
	timeout    string
	yes        bool
	showToken  bool
	page       string
	scope      string
	expiration string
	duration   string

	out         outputOptions
	outResolved bool
}

const (
	pageFlagUsage      = "分页页码，默认为 1，每页 20 条"
	yesFlagUsage       = "跳过确认；非交互或 JSON/YAML 输出时必需"
	showTokenFlagUsage = "显示完整令牌（默认遮挡）"
)

func newSession(a *App) *session {
	return &session{
		app:     a,
		format:  "toon",
		baseURL: v2ex.DefaultBaseURL,
		timeout: "20s",
		page:    "1",
	}
}

const usageTemplate = `用法:
{{if .HasAvailableSubCommands}}  {{.CommandPath}} [命令]
{{else if .Runnable}}  {{.UseLine}}
{{end}}{{if .HasExample}}
示例:
{{.Example}}
{{end}}{{if .HasAvailableSubCommands}}
命令:
{{range .Commands}}{{if (or .IsAvailableCommand (eq .Name "help"))}}  {{rpad .Name .NamePadding }} {{.Short}}
{{end}}{{end}}{{end}}{{if .HasAvailableLocalFlags}}
选项:
{{.LocalFlags.FlagUsages | trimTrailingWhitespaces}}
{{end}}{{if .HasAvailableInheritedFlags}}
全局选项:
{{.InheritedFlags.FlagUsages | trimTrailingWhitespaces}}
{{end}}`

const rootLong = `v2ex — V2EX API 2.0 命令行工具

认证:
  读取环境变量 V2EX_TOKEN；未设置时读取当前目录 .env 文件中的 V2EX_TOKEN。
  Personal Access Token 在 https://www.v2ex.com/settings/tokens 创建。

输出:
  默认 TOON（Token-Oriented Object Notation）；可用 --format 选择 toon、json、yaml、table。
  结构化输出保留 API 返回的全部字段；table 输出适合人类快速浏览。
  错误写入 stderr。退出码: 0 成功；1 认证、API、网络或输出错误；2 用法或参数错误。`

func (s *session) buildRoot() *cobra.Command {
	root := &cobra.Command{
		Use:           "v2ex",
		Short:         "V2EX API 2.0 命令行工具",
		Long:          rootLong,
		Version:       s.app.version(),
		SilenceErrors: true,
		SilenceUsage:  true,
		Args:          cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				return usageError("unknown_command", fmt.Sprintf("未知命令: %q", args[0]), "运行 'v2ex --help' 查看全部命令。")
			}
			return cmd.Help()
		},
		Example: `  v2ex member
  v2ex nodes topics python --page 2
  v2ex topics replies 1 --format json --select id,member.username,content
  v2ex topics set-sticky 123 --duration 1hr --yes`,
	}
	root.SetVersionTemplate("v2ex {{.Version}}\n")
	root.SetUsageTemplate(usageTemplate)
	root.CompletionOptions.DisableDefaultCmd = true

	pf := root.PersistentFlags()
	pf.StringVarP(&s.format, "format", "f", "toon", "输出格式: toon、json、yaml、table（默认 toon）")
	pf.BoolVar(&s.jsonFlag, "json", false, "等价于 --format json")
	pf.BoolVar(&s.compact, "compact", false, "输出紧凑 JSON（不缩进，隐含 --format json）")
	pf.StringVar(&s.selectFlag, "select", "", "只保留 result 中的指定字段，支持点号路径（仅查询命令）")
	pf.StringVar(&s.baseURL, "base-url", v2ex.DefaultBaseURL, "API 根地址（默认 https://www.v2ex.com/api/v2；非回环地址仅支持 https）")
	pf.StringVar(&s.timeout, "timeout", "20s", "单次请求超时（默认 20s，例如 10s、1m）")

	root.AddCommand(
		s.newNotificationsCommand(),
		s.newMemberCommand(),
		s.newTokenCommand(),
		s.newNodesCommand(),
		s.newTopicsCommand(),
		s.newVersionCommand(),
	)
	root.SetHelpCommand(s.newHelpCommand(root))
	root.Flags().Bool("version", false, "显示版本")
	addChineseHelpFlags(root)
	return root
}

func addChineseHelpFlags(cmd *cobra.Command) {
	if cmd.Flags().Lookup("help") == nil {
		cmd.Flags().BoolP("help", "h", false, "显示帮助")
	}
	for _, sub := range cmd.Commands() {
		addChineseHelpFlags(sub)
	}
}

func (s *session) newHelpCommand(root *cobra.Command) *cobra.Command {
	return &cobra.Command{
		Use:   "help [command]",
		Short: "显示帮助",
		Long:  "显示指定命令的帮助。",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return root.Help()
			}
			target, _, err := root.Find(args)
			if err != nil || target == nil || target == root {
				return usageError("unknown_help_topic",
					fmt.Sprintf("未知的帮助主题: %q", strings.Join(args, " ")),
					"运行 'v2ex --help' 查看全部命令。")
			}
			return target.Help()
		},
	}
}

func (s *session) newVersionCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "显示版本",
		Long:  "显示版本。",
		Args:  exactArgs(0, ""),
		RunE: func(cmd *cobra.Command, args []string) error {
			out, err := s.resolveOutput(cmd)
			if err != nil {
				return err
			}
			s.out = out
			s.outResolved = true
			if ce := s.app.writeFormatted(out, map[string]any{"version": s.app.version()}); ce != nil {
				return ce
			}
			return nil
		},
	}
}

func (s *session) newMemberCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "member",
		Short: "获取自己的 Profile",
		Long:  "获取当前令牌对应账号的 Profile。\n\n对应接口: GET member",
		Example: `  v2ex member
  v2ex member --format json
  v2ex member --select id,username,url`,
		Args:        exactArgs(0, ""),
		Annotations: supportsSelectAnnotations,
		RunE: func(cmd *cobra.Command, args []string) error {
			return s.runCall(cmd, "member", args)
		},
	}
}

func (s *session) newNotificationsCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "notifications",
		Short: "管理提醒",
		Long: `管理提醒。

子命令:
  list     获取最新提醒，每页 20 条；--page/-p 指定页码，默认为 1
  delete   删除指定提醒；非交互或 JSON/YAML 输出时必须传入 --yes`,
		Example: `  v2ex notifications
  v2ex notifications list --page 2
  v2ex notifications delete 123456 --yes`,
		Args: groupArgs("list, delete"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return s.runCall(cmd, "notifications list", args)
		},
	}
	s.addPageFlag(cmd)

	list := &cobra.Command{
		Use:   "list",
		Short: "获取最新提醒",
		Long:  "获取最新提醒。\n\n对应接口: GET notifications",
		Example: `  v2ex notifications
  v2ex notifications --page 2
  v2ex notifications --format json --select id,member.username,text,created`,
		Args:        exactArgs(0, ""),
		Annotations: supportsSelectAnnotations,
		RunE: func(cmd *cobra.Command, args []string) error {
			return s.runCall(cmd, "notifications list", args)
		},
	}
	s.addPageFlag(list)

	del := &cobra.Command{
		Use:   "delete <notification_id>",
		Short: "删除指定提醒",
		Long: `删除指定提醒。

对应接口: DELETE notifications/:notification_id

参数:
  notification_id   提醒 ID（正整数，可从 notifications list 获取）`,
		Example: `  v2ex notifications delete 123456 --yes`,
		Args:    exactArgs(1, "<notification_id>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return s.runCall(cmd, "notifications delete", args)
		},
	}
	s.addYesFlag(del)

	cmd.AddCommand(list, del)
	return cmd
}

func (s *session) newTokenCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "token",
		Short: "管理当前账号的 Personal Access Token",
		Long: `管理当前账号的 Personal Access Token。

子命令:
  show     查看当前令牌；默认遮挡完整令牌，--show-token 显示完整值
  create   创建新令牌（每个账号最多 10 个）；regular 令牌不能再次创建令牌`,
		Example: `  v2ex token
  v2ex token show --show-token
  v2ex token create --scope regular --expiration 30d --yes`,
		Args: groupArgs("show, create"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return s.runCall(cmd, "token show", args)
		},
	}
	cmd.Flags().BoolVar(&s.showToken, "show-token", false, showTokenFlagUsage)

	show := &cobra.Command{
		Use:   "show",
		Short: "查看当前令牌",
		Long: `查看当前使用的令牌。

对应接口: GET token

说明:
  V2EX 只在令牌创建后的短时间内返回完整值，之后 API 可能返回被遮挡的令牌。
  默认遮挡令牌，避免终端或日志意外泄露；使用 --show-token 显示完整值。`,
		Example: `  v2ex token
  v2ex token show --show-token
  v2ex token show --format json`,
		Args:        exactArgs(0, ""),
		Annotations: supportsSelectAnnotations,
		RunE: func(cmd *cobra.Command, args []string) error {
			return s.runCall(cmd, "token show", args)
		},
	}
	show.Flags().BoolVar(&s.showToken, "show-token", false, showTokenFlagUsage)

	create := &cobra.Command{
		Use:   "create",
		Short: "创建新的 Personal Access Token",
		Long: `创建新的 Personal Access Token。

对应接口: POST tokens

选项:
      --scope <everything|regular>       令牌权限范围（必需）；regular 令牌不能再创建新令牌
      --expiration <30d|60d|90d|180d>    有效期（必需），也接受秒数 2592000、5184000、7776000、15552000

说明:
  每个账号最多创建 10 个 Personal Access Token。新令牌的完整值只在创建后短时间内可见，请立即保存。`,
		Example: `  v2ex token create --scope regular --expiration 30d --yes
  v2ex token create --scope everything --expiration 15552000 --yes --format json`,
		Args: exactArgs(0, ""),
		RunE: func(cmd *cobra.Command, args []string) error {
			return s.runCall(cmd, "token create", args)
		},
	}
	create.Flags().StringVar(&s.scope, "scope", "", "令牌权限范围: everything、regular（必需）")
	create.Flags().StringVar(&s.expiration, "expiration", "", "有效期: 30d、60d、90d、180d（必需）")
	s.addYesFlag(create)

	cmd.AddCommand(show, create)
	return cmd
}

func (s *session) newNodesCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "nodes",
		Short: "查看节点与节点下的主题",
		Long: `查看节点与节点下的主题。

子命令:
  get     获取指定节点信息（GET nodes/:node_name）
  topics  获取指定节点下的主题（GET nodes/:node_name/topics），每页 20 条`,
		Example: `  v2ex nodes get python
  v2ex nodes topics python --page 2`,
		Args: groupArgs("get, topics"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return missingSubcommand(cmd, "get、topics")
		},
	}

	get := &cobra.Command{
		Use:   "get <node_name>",
		Short: "获取指定节点信息",
		Long: `获取指定节点信息。

对应接口: GET nodes/:node_name

参数:
  node_name   节点名，例如 python、programmer`,
		Example: `  v2ex nodes get python
  v2ex nodes get python --select name,title,url,topics`,
		Args:        exactArgs(1, "<node_name>"),
		Annotations: supportsSelectAnnotations,
		RunE: func(cmd *cobra.Command, args []string) error {
			return s.runCall(cmd, "nodes get", args)
		},
	}

	topics := &cobra.Command{
		Use:   "topics <node_name>",
		Short: "获取指定节点下的主题",
		Long: `获取指定节点下的主题。

对应接口: GET nodes/:node_name/topics

参数:
  node_name   节点名，例如 python`,
		Example: `  v2ex nodes topics python
  v2ex nodes topics python --page 2
  v2ex nodes topics python --format table --select id,title,url,replies,last_touched`,
		Args:        exactArgs(1, "<node_name>"),
		Annotations: supportsSelectAnnotations,
		RunE: func(cmd *cobra.Command, args []string) error {
			return s.runCall(cmd, "nodes topics", args)
		},
	}
	s.addPageFlag(topics)

	cmd.AddCommand(get, topics)
	return cmd
}

func (s *session) newTopicsCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "topics",
		Short: "查看主题与回复，或管理自己的主题",
		Long: `查看主题与回复，或对自己的主题执行置顶、首页展示操作。

子命令:
  get         获取主题详情（GET topics/:topic_id）
  replies     获取主题回复（GET topics/:topic_id/replies），每页 20 条
  set-sticky  置顶自己的主题（POST topics/:topic_id/set-sticky）
  boost       将自己的主题放置到首页（POST topics/:topic_id/boost）`,
		Example: `  v2ex topics get 1
  v2ex topics replies 1 --page 2
  v2ex topics set-sticky 123456 --duration 1hr --yes`,
		Args: groupArgs("get, replies, set-sticky, boost"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return missingSubcommand(cmd, "get、replies、set-sticky、boost")
		},
	}

	get := &cobra.Command{
		Use:   "get <topic_id>",
		Short: "获取指定主题详情",
		Long: `获取指定主题详情。

对应接口: GET topics/:topic_id

参数:
  topic_id   主题 ID（正整数）`,
		Example: `  v2ex topics get 1
  v2ex topics get 1 --format table --select id,title,url,replies,content`,
		Args:        exactArgs(1, "<topic_id>"),
		Annotations: supportsSelectAnnotations,
		RunE: func(cmd *cobra.Command, args []string) error {
			return s.runCall(cmd, "topics get", args)
		},
	}

	replies := &cobra.Command{
		Use:   "replies <topic_id>",
		Short: "获取指定主题下的回复",
		Long: `获取指定主题下的回复。

对应接口: GET topics/:topic_id/replies

参数:
  topic_id   主题 ID（正整数）`,
		Example: `  v2ex topics replies 1
  v2ex topics replies 1 --page 2
  v2ex topics replies 1 --format json --select id,member.username,content,created`,
		Args:        exactArgs(1, "<topic_id>"),
		Annotations: supportsSelectAnnotations,
		RunE: func(cmd *cobra.Command, args []string) error {
			return s.runCall(cmd, "topics replies", args)
		},
	}
	s.addPageFlag(replies)

	sticky := &cobra.Command{
		Use:   "set-sticky <topic_id>",
		Short: "置顶自己的主题",
		Long: `置顶自己的主题。

对应接口: POST topics/:topic_id/set-sticky

参数:
  topic_id   主题 ID（正整数，必须是自己的主题）

说明:
  只能置顶自己的主题；可用性与费用以 V2EX API 返回为准。`,
		Example: `  v2ex topics set-sticky 123456 --yes
  v2ex topics set-sticky 123456 --duration 1hr --yes`,
		Args: exactArgs(1, "<topic_id>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return s.runCall(cmd, "topics set-sticky", args)
		},
	}
	sticky.Flags().StringVar(&s.duration, "duration", "15min", "置顶时长: 15min、1hr、8hr（默认 15min）")
	s.addYesFlag(sticky)

	boost := &cobra.Command{
		Use:   "boost <topic_id>",
		Short: "将自己的主题放置到首页",
		Long: `将自己的主题放置到首页。

对应接口: POST topics/:topic_id/boost

参数:
  topic_id   主题 ID（正整数，必须是自己的主题）

说明:
  需要是主题创建者本人，且需要 PRO 用户、持有 50000 以上 Token，或持有超过 10000 铜币。
  费用为 100 铜币起；创建于过去年度的主题会根据年份增加费用。`,
		Example: `  v2ex topics boost 123456 --yes`,
		Args:    exactArgs(1, "<topic_id>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return s.runCall(cmd, "topics boost", args)
		},
	}
	s.addYesFlag(boost)

	cmd.AddCommand(get, replies, sticky, boost)
	return cmd
}

func (s *session) addPageFlag(cmd *cobra.Command) {
	cmd.Flags().StringVarP(&s.page, "page", "p", "1", pageFlagUsage)
}

func (s *session) addYesFlag(cmd *cobra.Command) {
	cmd.Flags().BoolVarP(&s.yes, "yes", "y", false, yesFlagUsage)
}

func exactArgs(n int, argsDesc string) cobra.PositionalArgs {
	return func(cmd *cobra.Command, args []string) error {
		key := strings.TrimPrefix(cmd.CommandPath(), "v2ex ")
		hint := fmt.Sprintf("运行 'v2ex %s --help' 查看用法。", key)
		if len(args) < n {
			return usageError("missing_argument", fmt.Sprintf("缺少参数: %s 需要 %s", key, argsDesc), hint)
		}
		if len(args) > n {
			if n == 0 {
				return usageError("unexpected_argument",
					fmt.Sprintf("命令 %q 不接受位置参数，但收到 %q", key, strings.Join(args, " ")), hint)
			}
			return usageError("unexpected_argument",
				fmt.Sprintf("参数过多: %q 之后还有多余的参数 %q", key, strings.Join(args[n:], " ")), hint)
		}
		return nil
	}
}

func groupArgs(valid string) cobra.PositionalArgs {
	return func(cmd *cobra.Command, args []string) error {
		if len(args) == 0 {
			return nil
		}
		key := strings.TrimPrefix(cmd.CommandPath(), "v2ex ")
		return usageError("unknown_subcommand",
			fmt.Sprintf("未知子命令: %q；%q 支持: %s", key+" "+args[0], key, valid),
			fmt.Sprintf("运行 'v2ex %s --help' 查看用法。", key))
	}
}

func missingSubcommand(cmd *cobra.Command, valid string) *cliError {
	key := strings.TrimPrefix(cmd.CommandPath(), "v2ex ")
	return usageError("missing_subcommand",
		fmt.Sprintf("缺少子命令: %q 需要 %s", key, valid),
		fmt.Sprintf("运行 'v2ex %s --help' 查看用法。", key))
}

func (s *session) runCall(cmd *cobra.Command, key string, args []string) error {
	out, err := s.resolveOutput(cmd)
	if err != nil {
		return err
	}
	s.out = out
	s.outResolved = true
	s.cmd = cmd

	call, callErr := s.prepareCall(key, args)
	if callErr != nil {
		return callErr
	}

	baseURL, baseErr := s.resolveBaseURL()
	if baseErr != nil {
		return baseErr
	}
	timeout, timeoutErr := s.resolveTimeout()
	if timeoutErr != nil {
		return timeoutErr
	}

	needsPrompt := false
	if call.confirmPrompt != "" {
		var confirmErr *cliError
		needsPrompt, confirmErr = s.app.requireConfirmation(out, s.yes)
		if confirmErr != nil {
			return confirmErr
		}
	}

	token, tokenErr := v2ex.ResolveToken(s.app.getenv(), s.app.Dir)
	if tokenErr != nil {
		return &cliError{
			Code:    "auth_missing",
			Message: "缺少 V2EX_TOKEN：请设置环境变量 V2EX_TOKEN，或在当前目录的 .env 文件中配置。",
			Hint:    "在当前目录的 .env 中写入 V2EX_TOKEN=<你的令牌>，或执行 export V2EX_TOKEN=<你的令牌>；请勿提交 .env。",
		}
	}

	if needsPrompt {
		if confirmErr := s.app.promptConfirmation(call.confirmPrompt); confirmErr != nil {
			return confirmErr
		}
	}

	resp, reqErr := s.app.doRequest(baseURL, token, timeout, call)
	if reqErr != nil {
		return apiErrorToCLI(reqErr, s.app.loc())
	}
	return s.respond(out, resp, call)
}

func (s *session) resolveBaseURL() (string, *cliError) {
	if strings.TrimSpace(s.baseURL) == "" {
		return "", usageError("invalid_base_url", "API 根地址不能为空",
			"示例: --base-url https://www.v2ex.com/api/v2")
	}
	baseURL, err := v2ex.NormalizeBaseURL(s.baseURL)
	if err != nil {
		return "", usageError("invalid_base_url", err.Error(),
			"示例: --base-url https://www.v2ex.com/api/v2")
	}
	return baseURL, nil
}

func (s *session) resolveTimeout() (time.Duration, *cliError) {
	d, err := time.ParseDuration(strings.TrimSpace(s.timeout))
	if err != nil || d <= 0 {
		return 0, usageError("invalid_timeout",
			fmt.Sprintf("无效的 --timeout 值 %q：需要大于 0 的时长，例如 20s 或 1m", s.timeout),
			"示例: --timeout 30s")
	}
	return d, nil
}

func (a *App) requireConfirmation(out outputOptions, yes bool) (needsPrompt bool, err *cliError) {
	if yes {
		return false, nil
	}
	if !a.StdinIsTTY || out.format == "json" || out.format == "yaml" {
		return false, usageError("confirmation_required", "该操作需要确认：请传入 --yes", "非交互模式以及 JSON/YAML 输出不会弹出确认提示。")
	}
	return true, nil
}
