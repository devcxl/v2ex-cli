# v2ex-cli

[![CI](https://github.com/devcxl/v2ex-cli/actions/workflows/ci.yml/badge.svg)](https://github.com/devcxl/v2ex-cli/actions/workflows/ci.yml)
[![Release](https://github.com/devcxl/v2ex-cli/actions/workflows/release.yml/badge.svg)](https://github.com/devcxl/v2ex-cli/actions/workflows/release.yml)

基于 Go 标准库实现的 V2EX API 2.0 命令行工具，覆盖 [V2EX API 文档](https://www.v2ex.com/help/api) 中的全部接口（包括文档正文中的 `POST tokens`），同时面向人类用户和 AI Agent。

- 零第三方依赖，编译为单个二进制；开发需要 Go 1.22+
- 终端（TTY）自动输出可读文本，管道或重定向自动输出 JSON
- JSON 保留 API 返回的全部字段，支持 `--compact` 和 `--select`（含 `member.username` 点号路径）以节省 Agent 上下文
- 错误写入 stderr，提供稳定的错误码和退出码；JSON 模式下错误同样是结构化 JSON
- 变更操作需要确认：交互文本模式会提示，非交互模式和 JSON 模式必须显式传入 `--yes`，不会挂起等待输入
- `V2EX_TOKEN` 同时支持环境变量和当前目录的 `.env` 文件；日志与错误信息不会包含令牌

## 安装

```bash
go build -o bin/v2ex ./cmd/v2ex
# 或
make build
# 可选：安装到 $GOBIN
go install ./cmd/v2ex
```

下面示例中的命令名均为 `v2ex`，可直接替换为 `./bin/v2ex`。

## 认证

在 [V2EX 令牌设置](https://www.v2ex.com/settings/tokens) 创建 Personal Access Token，然后任选一种方式配置：

```bash
# 方式一：环境变量（优先级更高）
export V2EX_TOKEN="你的令牌"

# 方式二：当前目录的 .env 文件
printf 'V2EX_TOKEN=你的令牌\n' > .env
chmod 600 .env
```

- 环境变量 `V2EX_TOKEN` 非空时优先使用；否则读取**当前工作目录**下的 `.env`。
- `.env` 支持 `export V2EX_TOKEN=...`、单/双引号、行尾注释、CRLF 和 BOM。
- `.gitignore` 已忽略 `.env`，请勿提交令牌。
- `v2ex token show` 的文本输出默认遮挡完整令牌，使用 `--show-token` 可显示；JSON 输出始终保留 API 返回值。V2EX 官方只在令牌创建后的短时间内返回完整值，之后 API 可能返回被遮挡的令牌。
- 可用全局选项 `--base-url <url>` 覆盖 API 根地址（默认 `https://www.v2ex.com/api/v2`），用于代理或测试。为防止令牌明文传输，自定义地址必须是 `https://`；仅 `localhost` 和回环地址（如 `127.0.0.1`、`[::1]`）允许使用 `http://`。

## 命令

| 命令 | HTTP 方法 | API 接口 | 说明 |
| --- | --- | --- | --- |
| `v2ex notifications list [--page N]` | GET | `notifications` | 获取最新提醒；可省略 `list`；每页 20 条 |
| `v2ex notifications delete <id> [--yes]` | DELETE | `notifications/:notification_id` | 删除指定提醒 |
| `v2ex member` | GET | `member` | 获取自己的 Profile |
| `v2ex token show [--show-token]` | GET | `token` | 查看当前令牌；可省略 `show` |
| `v2ex token create --scope <scope> --expiration <时长> [--yes]` | POST | `tokens` | 创建新令牌，每个账号最多 10 个 |
| `v2ex nodes get <node_name>` | GET | `nodes/:node_name` | 获取节点信息 |
| `v2ex nodes topics <node_name> [--page N]` | GET | `nodes/:node_name/topics` | 获取节点下的主题，每页 20 条 |
| `v2ex topics get <topic_id>` | GET | `topics/:topic_id` | 获取主题详情 |
| `v2ex topics replies <topic_id> [--page N]` | GET | `topics/:topic_id/replies` | 获取主题回复，每页 20 条 |
| `v2ex topics set-sticky <topic_id> [--duration <时长>] [--yes]` | POST | `topics/:topic_id/set-sticky` | 置顶自己的主题，时长默认 `15min` |
| `v2ex topics boost <topic_id> [--yes]` | POST | `topics/:topic_id/boost` | 将自己的主题放置到首页，消耗铜币 |

其他命令：`v2ex help [命令...]`、`v2ex <命令> --help`、`v2ex version`（JSON 模式输出 `{"version":"..."}`）、`v2ex --version`。

参数细节：

- `--scope`：`everything` 或 `regular`；`regular` 令牌不能再次创建新令牌。
- `--expiration`：`30d`、`60d`、`90d`、`180d`，也接受秒数 `2592000`、`5184000`、`7776000`、`15552000`。
- `--duration`：`15min`、`1hr`、`8hr`，也接受 `15m`、`1h`、`8h`；请求时统一转换为 API 值。
- `--page` / `-p`：从 1 开始的正整数；`<topic_id>`、`<notification_id>` 必须是正整数。
- 所有选项都可以放在命令前后，例如 `v2ex --json topics replies 1 --page 2` 等价于 `v2ex topics replies 1 --page 2 --json`。
- 选项后面若缺少值，或下一个参数以 `-` 开头，会被当作用法错误；需要以 `-` 开头的值时请使用 `--option=<值>`，避免误吞 `--help` 等选项。

### 示例

```bash
# 人类用户（TTY 自动使用文本输出）
v2ex member
v2ex notifications
v2ex nodes topics python --page 2
v2ex topics get 1
v2ex topics replies 1 --page 2
v2ex topics set-sticky 123456 --duration 1hr --yes
v2ex token create --scope regular --expiration 30d --yes

# Agent / 脚本（管道自动使用 JSON 输出）
v2ex nodes topics python --page 2 --compact --select id,title,url,replies,last_touched
v2ex topics replies 1 --page 2 --compact --select id,member.username,content,created
v2ex topics get 1 --select id,title,url,content,node.name,member.username
```

## 输出模式

全局选项 `-f, --format <auto|json|text>` 控制输出格式，默认 `auto`：

| 场景 | `auto` 的结果 |
| --- | --- |
| stdout 是终端（TTY） | `text`，带标题、元数据和可读排版；无 ANSI 颜色 |
| stdout 是管道、文件或 `$(...)` | `json`，UTF-8 编码、两空格缩进、不转义 HTML |
| 使用 `--json` | 始终 `json` |
| 显式 `--format text` | 始终 `text` |

### JSON 输出

- 保留 API 返回的完整响应结构（`success`、`message`、`result`、`pagination` 等），重复输出字段值不变。
- `--json` 等价于 `--format json`；`--compact` 输出单行紧凑 JSON。
- `--select <字段,...>` 只保留 `result` 中的指定字段，外层结构不变：
  - 仅适用于有数据结果的查询命令（`notifications list`、`member`、`token show`、`nodes get`、`nodes topics`、`topics get`、`topics replies`）；变更命令不支持字段投影，会在发送请求前报 `flag_not_allowed`。
  - 支持对象和数组结果；列表中的每个对象分别投影。
  - 支持点号路径，例如 `id,member.username,content`；不存在的字段被忽略。
  - 非空结果中所有指定字段都未匹配，或 `result` 缺失、为 `null`、为标量时，返回错误码 `select_no_match`，不会静默输出未投影的数据；空数组保持为空数组。
  - `--select` 和 `--compact` 隐含 JSON 输出，不能与 `--format text` 同时使用。
- 管道中需要人类可读文本时，显式加上 `--format text`。

```bash
# 只取需要的字段，减少 Agent 上下文占用
v2ex nodes topics python --compact --select id,title,url,replies
# 结果示例：
# {"message":"Node topics found","pagination":{"pages":815,"per_page":20,"total":16299},"result":[{"id":1267548,"replies":18,"title":"...","url":"https://www.v2ex.com/t/1267548"}, ...],"success":true}
```

### 文本输出

- 提醒：标题、ID、时间、用户、纯文本摘要和回复内容（去除 HTML 标签并解码实体）。
- 令牌：默认遮挡完整令牌；`--show-token` 显示完整值；`token create` 总是显示新令牌的完整值，因为 V2EX 只在创建后短时间内提供。
- 主题和回复：显示正文纯文本；Markdown 源码中的链接等按原文输出，不做渲染。
- 安全：文本输出会移除 ESC 等终端控制字符和 Unicode 双向覆盖控制符，只保留正常换行与制表符，避免外部内容操纵终端；JSON 输出保持 API 原值（仅做标准 JSON 转义）。

## 错误处理

所有错误退出码非零，stdout 不输出部分数据。`auto` 在非 TTY 或 JSON 模式下把错误以 JSON 写入 stderr：

```json
{
  "success": false,
  "error": {
    "code": "not_found",
    "message": "Notification not found",
    "status": 404,
    "rate_limit": {
      "limit": 600,
      "remaining": 583,
      "reset": 1798254211
    }
  }
}
```

文本模式下错误格式为 `错误: ...` 或 `用法错误: ...`，并附带 `提示: ...`。

| 退出码 | 含义 |
| --- | --- |
| `0` | 成功 |
| `1` | 认证、API、网络、超时、输出或确认取消等运行时错误 |
| `2` | 用法或参数错误（未知选项、缺少参数、非法取值、非交互模式缺少 `--yes` 等） |

常见错误码：

| 错误码 | 含义 |
| --- | --- |
| `auth_missing` | 环境变量和 `.env` 中都没有 `V2EX_TOKEN` |
| `unauthorized` / `forbidden` / `not_found` / `bad_request` / `rate_limited` / `server_error` | 对应 HTTP 状态的 API 错误 |
| `api_error` | HTTP 200 但 API 返回 `success: false` |
| `timeout` / `network_error` / `invalid_response` | 请求超时、网络失败、响应不是预期的 JSON 对象 |
| `confirmation_required` | 变更操作在非交互或 JSON 模式下未传 `--yes` |
| `cancelled` | 交互确认被拒绝 |
| `invalid_usage` / `unknown_command` / `unknown_subcommand` / `flag_not_allowed` | 命令行用法错误 |
| `missing_argument` / `unexpected_argument` / `invalid_id` / `invalid_page` / `invalid_node_name` | 位置参数或取值错误 |
| `missing_required_flag` / `invalid_scope` / `invalid_expiration` / `invalid_duration` | 命令专属选项错误 |
| `option_conflict` / `invalid_format` / `invalid_select` / `select_no_match` | 输出选项错误 |
| `invalid_base_url` / `invalid_timeout` | 全局选项错误（包括显式空 `--base-url`、非回环地址使用 `http://`） |
| `render_error` / `output_error` | 文本渲染失败（可改用 `--format json`）或写入 stdout 失败 |

- API 的 HTTP 错误若返回 HTML（例如不存在的节点），CLI 提取页面 `<title>` 作为消息，不输出整段 HTML。
- 遇到 `429` 时错误中会带 `rate_limit`，文本提示会给出按本地时区格式化的重置时间。

## 变更操作与安全

以下四个命令会修改账号数据，受确认机制保护：

| 命令 | 副作用 |
| --- | --- |
| `notifications delete` | 删除提醒，不可撤销 |
| `token create` | 创建新的 Personal Access Token，最多 10 个；新令牌值只在创建后短时间内可见 |
| `topics set-sticky` | 置顶自己的主题；可用性与费用以 API 返回为准 |
| `topics boost` | 将主题放置到首页；需要主题作者本人、PRO / 50000 Token / 10000 铜币条件之一，费用 100 铜币起，较早主题更贵 |

- 交互式文本模式（stdin 是 TTY 且输出为 `text`）：未传 `--yes` 时在 stderr 提示 `[y/N]`，默认否。
- 非交互模式或 JSON 输出：未传 `--yes` 时直接返回 `confirmation_required`（退出码 2），**不会发送 API 请求**；这一检查发生在读取令牌之前，因此缺少令牌时也优先报告确认要求。
- 需要 Agent 或脚本自动执行时显式传入 `--yes`。`--select` 不适用于这四个变更命令，会在确认和发送请求之前被拒绝。
- API 错误消息、HTML 错误标题和网络错误在返回前都会把当前令牌替换为 `[REDACTED]`，防止上游或代理回显认证信息。
- API 速率限制默认为每个 IP 每小时 600 次；成功响应头中的 `X-Rate-Limit-*` 只在错误对象中透出。

## 开发与测试

```bash
make fmt       # gofmt
make vet       # go vet
make test      # go test ./...
make build     # 构建 bin/v2ex
make dist VERSION=0.1.0  # 本地生成跨平台发布包和 checksums.txt 到 dist/
make smoke     # 对真实 API 执行只读冒烟测试（需要有效令牌和 jq）
```

- 单元测试与 CLI 集成测试全部使用 `net/http/httptest` 模拟 API，不消耗真实账号配额，也不访问真实 V2EX。
- 测试覆盖所有 11 个接口的请求方法、路径、查询参数、JSON 请求体、认证头、成功响应渲染、API 错误、HTML 错误、超时、交互/非交互确认、字段投影、输出模式回退、令牌脱敏、终端控制字符过滤和参数校验。
- `scripts/smoke.sh` 只对真实 API 执行 7 个只读接口，以及无效令牌、缺少 `--yes`、非法参数等安全错误路径；脚本不包含任何变更请求，也不读取或打印 `.env` 内容。
- 变更操作（删除提醒、创建令牌、置顶、boost）会修改真实账号数据或消耗铜币，因此自动化测试通过 mock 验证其请求格式与成功分支，不提供真实写请求的冒烟脚本。

## CI/CD

GitHub Actions 工作流位于 `.github/workflows/`，所有 Action 固定到完整 commit SHA 并附带版本注释；仓库默认 `GITHUB_TOKEN` 权限为只读，工作流按最小权限显式声明。

### CI（`.github/workflows/ci.yml`）

触发条件：推送到 `main`、任意 Pull Request、手动 `workflow_dispatch`。PR 上新的推送会取消旧运行，`main` 上的运行不会互相取消。

| Job | 内容 |
| --- | --- |
| `lint` | `gofmt` 格式检查、`go vet ./...`、`bash -n scripts/*.sh` |
| `test` | 矩阵：Ubuntu 与 Windows 测试 Go `1.22.x`（`go.mod` 最低版本）和 `stable`；macOS 测试 `stable`（Go 1.22 测试二进制与当前 macOS arm64 runner 不兼容）；Ubuntu + stable 运行 `go test -race` 并把覆盖率写入 Job Summary |
| `build` | 使用最新 `stable` Go 运行 `scripts/build-release.sh 0.0.0-ci` 交叉编译全部发布目标，校验 `checksums.txt`，解压并冒烟测试 Linux 二进制 |

测试完全基于 `httptest`，不需要真实 `V2EX_TOKEN`，也不访问 V2EX API。项目没有第三方 Go 模块，因此显式关闭 `setup-go` 的模块缓存。

### CD（`.github/workflows/release.yml`）

触发条件：推送 `v*` 标签，或在 Actions 页面手动运行 `Release` 并填写已存在的标签（例如 `v0.1.0`）。

1. `verify`：校验标签格式为 `v<major>.<minor>.<patch>`（可带 `-prerelease` / `+build`），使用最新 `stable` Go 执行格式检查、`go vet`、`go test -race` 和脚本语法检查。
2. `release`（仅此 Job 拥有 `contents: write`）：使用最新 `stable` Go 调用 `scripts/build-release.sh` 构建 6 个目标（Linux/macOS/Windows × amd64/arm64，`CGO_ENABLED=0`、`-trimpath`、`-s -w`），生成 `tar.gz` / `zip` 与 `checksums.txt`，校验校验和并冒烟测试 Linux 二进制，然后用 `gh release create` 创建 GitHub Release 并自动生成发布说明。
3. 带 `-` 的标签（如 `v0.2.0-rc.1`）自动标记为 prerelease；同名 Release 已存在时改为 `gh release upload --clobber`，重跑工作流是幂等的。

发布新版本：

```bash
git tag -a v0.1.0 -m "v2ex-cli v0.1.0"
git push origin v0.1.0
```

发布包命名：`v2ex_<version>_<os>_<arch>.tar.gz`（Linux/macOS）或 `.zip`（Windows），每个包内含二进制和 `README.md`。

### 依赖更新

`.github/dependabot.yml` 每周检查 `github-actions` 和 `gomod` 更新，按生态分组提交 PR（前缀分别为 `ci` 和 `chore`），由上面的 CI 自动验证。

目录结构：

```text
.github/workflows/       CI 与发布工作流
.github/dependabot.yml   GitHub Actions / Go 模块依赖更新
cmd/v2ex/                程序入口、TTY 检测、版本注入
internal/v2ex/           API 客户端、错误与速率限制解析、类型定义、.env 解析
internal/cli/            参数解析、命令分发、确认流程、输出投影、文本渲染、帮助
scripts/build-release.sh 跨平台发布包与校验和构建脚本
scripts/smoke.sh         真实 API 只读冒烟脚本
```
