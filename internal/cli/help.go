package cli

import "fmt"

const topHelp = `v2ex — V2EX API 2.0 命令行工具

用法:
  v2ex [全局选项] <命令> [参数...]
  v2ex help <命令...>
  v2ex <命令> --help

命令:
  notifications list [--page N]           获取最新提醒（省略 list 同此命令）
  notifications delete <id>               删除指定提醒
  member                                  获取自己的 Profile
  token show                              查看当前令牌（省略 show 同此命令）
  token create                            创建新的 Personal Access Token
  nodes get <node_name>                   获取指定节点信息
  nodes topics <node_name> [--page N]     获取指定节点下的主题
  topics get <topic_id>                   获取指定主题
  topics replies <topic_id> [--page N]    获取指定主题下的回复
  topics set-sticky <topic_id>            置顶自己的主题
  topics boost <topic_id>                 将自己的主题放置到首页
  version                                 显示版本
  help [命令...]                          显示帮助

全局选项:
  -f, --format <auto|json|text>  输出格式（默认 auto：终端为 text，管道或重定向为 json）
      --json                    等价于 --format json
      --compact                 输出紧凑 JSON（不缩进）
      --select <字段,...>       只保留 result 中的指定字段，支持点号路径（仅查询命令，隐含 JSON）
      --base-url <url>          API 根地址（默认 https://www.v2ex.com/api/v2；非回环地址仅支持 https）
      --timeout <duration>      单次请求超时（默认 20s，例如 10s、1m）
  -y, --yes                     跳过变更操作的确认（非交互或 JSON 输出时必需）
  -h, --help                    显示帮助
      --version                 显示版本

认证:
  读取环境变量 V2EX_TOKEN；未设置时读取当前目录 .env 文件中的 V2EX_TOKEN。
  Personal Access Token 在 https://www.v2ex.com/settings/tokens 创建。

输出与退出码:
  JSON 输出保留 API 返回的全部字段（UTF-8，不转义 HTML）；错误写入 stderr。
  退出码: 0 成功；1 认证、API、网络或输出错误；2 用法或参数错误。

示例:
  v2ex member
  v2ex nodes topics python --page 2
  v2ex topics replies 1 --select id,member.username,content
  v2ex topics set-sticky 123 --duration 1hr --yes

使用 'v2ex help <命令>' 查看各命令的参数与示例。
`

var groupHelp = map[string]string{
	"notifications": `管理提醒。

用法:
  v2ex notifications list [--page N] [全局选项]
  v2ex notifications [--page N] [全局选项]
  v2ex notifications delete <notification_id> [--yes] [全局选项]

子命令:
  list     获取最新提醒，每页 20 条；--page/-p 指定页码，默认为 1
  delete   删除指定提醒；非交互或 JSON 输出时必须传入 --yes

示例:
  v2ex notifications
  v2ex notifications list --page 2
  v2ex notifications delete 123456 --yes

使用 'v2ex help notifications list' 或 'v2ex help notifications delete' 查看详情。
`,
	"token": `管理当前账号的 Personal Access Token。

用法:
  v2ex token show [--show-token] [全局选项]
  v2ex token [--show-token] [全局选项]
  v2ex token create --scope <everything|regular> --expiration <30d|60d|90d|180d> [--yes] [全局选项]

子命令:
  show     查看当前令牌；text 输出默认遮挡完整令牌，JSON 输出保留 API 返回值
  create   创建新令牌（每个账号最多 10 个）；regular 令牌不能再次创建令牌

示例:
  v2ex token
  v2ex token create --scope regular --expiration 30d --yes

使用 'v2ex help token show' 或 'v2ex help token create' 查看详情。
`,
	"nodes": `查看节点与节点下的主题。

用法:
  v2ex nodes get <node_name> [全局选项]
  v2ex nodes topics <node_name> [--page N] [全局选项]

子命令:
  get     获取指定节点信息（GET nodes/:node_name）
  topics  获取指定节点下的主题（GET nodes/:node_name/topics），每页 20 条

示例:
  v2ex nodes get python
  v2ex nodes topics python --page 2

使用 'v2ex help nodes get' 或 'v2ex help nodes topics' 查看详情。
`,
	"topics": `查看主题与回复，或对自己的主题执行置顶、首页展示操作。

用法:
  v2ex topics get <topic_id> [全局选项]
  v2ex topics replies <topic_id> [--page N] [全局选项]
  v2ex topics set-sticky <topic_id> [--duration <15min|1hr|8hr>] [--yes] [全局选项]
  v2ex topics boost <topic_id> [--yes] [全局选项]

子命令:
  get         获取主题详情（GET topics/:topic_id）
  replies     获取主题回复（GET topics/:topic_id/replies），每页 20 条
  set-sticky  置顶自己的主题（POST topics/:topic_id/set-sticky）
  boost       将自己的主题放置到首页（POST topics/:topic_id/boost）

使用 'v2ex help topics <子命令>' 查看详情。
`,
}

var leafHelp = map[string]string{
	"notifications list": `获取最新提醒。

用法:
  v2ex notifications list [--page N] [全局选项]

对应接口: GET notifications

选项:
  -p, --page N   分页页码，默认为 1，每页 20 条

示例:
  v2ex notifications
  v2ex notifications --page 2
  v2ex notifications --compact --select id,member.username,text,created
`,
	"notifications delete": `删除指定提醒。

用法:
  v2ex notifications delete <notification_id> [--yes] [全局选项]

对应接口: DELETE notifications/:notification_id

参数:
  notification_id   提醒 ID（正整数，可从 notifications list 获取）

选项:
  -y, --yes   跳过确认；非交互或 JSON 输出时必需

示例:
  v2ex notifications delete 123456 --yes
`,
	"member": `获取当前令牌对应账号的 Profile。

用法:
  v2ex member [全局选项]

对应接口: GET member

示例:
  v2ex member
  v2ex member --select id,username,url
`,
	"token show": `查看当前使用的令牌。

用法:
  v2ex token show [--show-token] [全局选项]

对应接口: GET token

选项:
      --show-token   text 输出时显示完整令牌（JSON 输出始终保留 API 返回值）

说明:
  V2EX 只在令牌创建后的短时间内返回完整值，之后 API 可能返回被遮挡的令牌。
  text 输出默认遮挡令牌，避免终端或日志意外泄露。

示例:
  v2ex token
  v2ex token show --show-token
  v2ex token show --json
`,
	"token create": `创建新的 Personal Access Token。

用法:
  v2ex token create --scope <everything|regular> --expiration <30d|60d|90d|180d> [--yes] [全局选项]

对应接口: POST tokens

选项:
      --scope <everything|regular>       令牌权限范围（必需）；regular 令牌不能再创建新令牌
      --expiration <30d|60d|90d|180d>    有效期（必需），也接受秒数 2592000、5184000、7776000、15552000
  -y, --yes                              跳过确认；非交互或 JSON 输出时必需

说明:
  每个账号最多创建 10 个 Personal Access Token。新令牌的完整值只在创建后短时间内可见，请立即保存。

示例:
  v2ex token create --scope regular --expiration 30d --yes
  v2ex token create --scope everything --expiration 15552000 --yes --json
`,
	"nodes get": `获取指定节点信息。

用法:
  v2ex nodes get <node_name> [全局选项]

对应接口: GET nodes/:node_name

参数:
  node_name   节点名，例如 python、programmer

示例:
  v2ex nodes get python
  v2ex nodes get python --select name,title,url,topics
`,
	"nodes topics": `获取指定节点下的主题。

用法:
  v2ex nodes topics <node_name> [--page N] [全局选项]

对应接口: GET nodes/:node_name/topics

参数:
  node_name   节点名，例如 python

选项:
  -p, --page N   分页页码，默认为 1，每页 20 条

说明:
  text 输出展示 ID、回复数、最后活动时间和标题；完整字段（正文、链接等）请使用 JSON 输出。

示例:
  v2ex nodes topics python
  v2ex nodes topics python --page 2
  v2ex nodes topics python --select id,title,url,replies,last_touched
`,
	"topics get": `获取指定主题详情。

用法:
  v2ex topics get <topic_id> [全局选项]

对应接口: GET topics/:topic_id

参数:
  topic_id   主题 ID（正整数）

示例:
  v2ex topics get 1
  v2ex topics get 1 --select id,title,url,content,replies
`,
	"topics replies": `获取指定主题下的回复。

用法:
  v2ex topics replies <topic_id> [--page N] [全局选项]

对应接口: GET topics/:topic_id/replies

参数:
  topic_id   主题 ID（正整数）

选项:
  -p, --page N   分页页码，默认为 1，每页 20 条

示例:
  v2ex topics replies 1
  v2ex topics replies 1 --page 2
  v2ex topics replies 1 --compact --select id,member.username,content,created
`,
	"topics set-sticky": `置顶自己的主题。

用法:
  v2ex topics set-sticky <topic_id> [--duration <15min|1hr|8hr>] [--yes] [全局选项]

对应接口: POST topics/:topic_id/set-sticky

参数:
  topic_id   主题 ID（正整数，必须是自己的主题）

选项:
      --duration <15min|1hr|8hr>   置顶时长，默认 15min；也接受 15m、1h、8h
  -y, --yes                        跳过确认；非交互或 JSON 输出时必需

说明:
  只能置顶自己的主题；可用性与费用以 V2EX API 返回为准。

示例:
  v2ex topics set-sticky 123456 --yes
  v2ex topics set-sticky 123456 --duration 1hr --yes
`,
	"topics boost": `将自己的主题放置到首页。

用法:
  v2ex topics boost <topic_id> [--yes] [全局选项]

对应接口: POST topics/:topic_id/boost

参数:
  topic_id   主题 ID（正整数，必须是自己的主题）

选项:
  -y, --yes   跳过确认；非交互或 JSON 输出时必需

说明:
  需要是主题创建者本人，且需要 PRO 用户、持有 50000 以上 Token，或持有超过 10000 铜币。
  费用为 100 铜币起；创建于过去年度的主题会根据年份增加费用。

示例:
  v2ex topics boost 123456 --yes
`,
	"version": `显示版本。

用法:
  v2ex version
  v2ex --version
`,
}

func helpFor(path []string) (string, error) {
	if len(path) == 0 {
		return topHelp, nil
	}
	first := path[0]
	if first == "help" {
		return topHelp, nil
	}
	if len(path) == 1 {
		if text, ok := groupHelp[first]; ok {
			return text, nil
		}
		if text, ok := leafHelp[first]; ok {
			return text, nil
		}
		return "", fmt.Errorf("未知的帮助主题: %q", first)
	}
	key := first + " " + path[1]
	if text, ok := leafHelp[key]; ok {
		return text, nil
	}
	if _, ok := groupHelp[first]; ok {
		return "", fmt.Errorf("未知的子命令: %q", key)
	}
	return "", fmt.Errorf("未知的命令: %q", first)
}
