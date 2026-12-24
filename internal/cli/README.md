# cli

命令行 `next-search`，用法见 [docs/cli.md](../../docs/cli.md)。入口在 `cmd/next-search`，不依赖 MyGo，各系统都能编译。

| 文件 | 作用 |
|---|---|
| `run.go` | 分派命令、等待回答、帮助、退出码 |
| `catalog.go` | 工具目录：从服务器读，本机留 10 分钟；连不上时用旧的或自带的 `catalog.json` |
| `parse.go` | 按目录解析参数 |
| `client.go` | 请求服务器。断线自动重试；会计次数的请求，只有带 `requestId` 时才重试 |
| `token*.go` | 保存令牌，按服务器分开；Windows 用 DPAPI 加密 |
| `connect.go` | 登录：打开网页，用户点「允许」后用授权码换令牌，令牌不经过浏览器 |
| `assistants.go` | 客户端设置里的一键接入，由 `internal/bridge` 调用 |
| `mcp.go` | `next-search mcp`：把 MCP 消息转给服务器并加上令牌 |
| `local.go` | 只在本机执行的命令：`setup`、`login`、`doctor`、`skill` 等 |
| `setup.go`、`path_*.go` | 安装 Skill 和 PATH，做法和 Vibe Atlas 相同，修通用问题时两边都看一下 |

- 工具只在 `next-search` 仓库的 `lib/agent/tools` 登记，这里不写死。那边改了参数或说明后，在 `next-search` 目录运行 `bun run export:agent-catalog ../next-search-app/internal/cli/catalog.json`。
- 给 AI 看的说明在 [`skills/next-search/SKILL.md`](../../skills/next-search/SKILL.md)，最多 60 行。模型、渠道、次数这类会变的内容不写进去。测试会把里面的每条命令解析一遍。
