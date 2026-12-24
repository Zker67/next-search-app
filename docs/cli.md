# 命令行 next-search

在终端里搜索和查看搜索历史，也给 Claude Code、Codex 等 AI 助手用。它直接连服务器，不用打开客户端。

## 安装

需要 next-search 的账号。

**装了 Windows 客户端**：命令行已经在里面，在 PowerShell 里运行一次：

```powershell
& "$env:LOCALAPPDATA\Programs\next-search\bin\next-search.exe" setup
```

**没装客户端，或用 macOS、Linux**：从[下载页](https://github.com/Zker67/next-search-app/releases/latest)下载对应系统的 `next-search-cli-…`，解压到固定的位置，在那个文件夹里打开终端，运行 `./next-search setup`。macOS 提示无法验证开发者时，先运行 `xattr -d com.apple.quarantine next-search`。

`setup` 依次做三件事，可以重复运行：

1. 登录：打开网页的「设置 › AI 接入」，新建令牌后粘贴到终端。
2. 把命令加入 PATH。macOS 和 Linux 上只提示要加的那一行。
3. 给找到的 Claude Code 和 Codex 安装 Skill。只装其中一个时用 `setup --for claude` 或 `--for codex`。

之后重新打开终端和 AI 软件，直接让它搜索就行。

## 用法

```sh
next-search ask "2026 年 12 月有哪些新显示器"        # 服务器搜索并写好回答
next-search ask "哪款更适合写代码" --chat <id>       # 接着问
next-search sources "显示器 新品" --topic news       # 只要网页资料
next-search history "显示器"                        # 找以前搜过的
next-search show <id>                               # 看回答，或接着等
next-search guide                                   # 进阶做法
```

- 每个命令的参数见 `next-search <命令> --help`。这几个命令由服务器提供，加了新参数不用更新命令行。
- `ask` 和 `show` 默认最多等 100 秒，用 `--wait <秒>` 改。到时间还没写完会给出编号，服务器会继续写完。
- 默认输出 Markdown，`--json` 输出完整的 JSON。
- 很长或带引号的问题可以从标准输入读：`next-search ask - < question.txt`，文件用 UTF-8。Windows PowerShell 5.1 用管道传中文前，先运行 `$OutputEncoding = [Text.UTF8Encoding]::new()`。
- 问题以 `--` 开头时，前面加一个 `--`：`next-search ask -- "--mode 是什么"`。

| 退出码 | 含义 |
|---|---|
| 0 | 成功，包括还没写完 |
| 1 | 失败 |
| 2 | 用法不对 |
| 3 | 没登录，或令牌已撤销 |

## Skill

Skill 是给 AI 助手看的说明，只有[一页](../skills/next-search/SKILL.md)：常用命令和核心规则。少见的参数和做法由助手用 `--help` 和 `guide` 按需查。

```sh
next-search skill install        # 安装或更新
next-search skill remove         # 移除
next-search skill show           # 输出内容，给其他助手用
```

安装位置是 `~/.claude/skills/next-search/`（设置过 `CLAUDE_CONFIG_DIR` 时在它下面）和 `~/.agents/skills/next-search/`。改过的或自己写的同名文件不会被覆盖。

不能运行命令的助手用 MCP，配置在网页的「设置 › AI 接入」里复制。

## 出问题时

先运行 `next-search doctor`，它检查命令位置、登录、连接、今天的次数和 Skill，并给出解决方法。

| 环境变量 | 作用 |
|---|---|
| `NEXT_SEARCH_URL` | 连自己部署的 next-search，要写 `https` 网址 |
| `NEXT_SEARCH_TOKEN` | 直接使用这个令牌，不用登录，适合服务器和 CI |
| `HTTPS_PROXY` | 通过代理连接 |

令牌保存在本机：Windows 用系统加密，其他系统只有当前用户能读。

## 卸载

`next-search uninstall` 移除 Skill、PATH 和登录，再删掉程序。令牌要到网页的「设置 › AI 接入」撤销。先运行它，再卸载 Windows 客户端。
