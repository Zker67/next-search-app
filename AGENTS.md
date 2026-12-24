# AGENTS.md

next-search 的 Windows 与 Android 客户端：Go + MyGo（`github.com/egoist/mygo`，版本见 `go.mod`），界面加载线上网页。先读 `README.md` 和 `docs/README.md`；实施计划在 `next-search` 仓库的 `plans/2026-12-23-mygo-desktop-android-client/` 和 `plans/2026-12-23-desktop-app-layout/`。

## 不变量

- **Windows 的界面由网页来画**：顶栏、搜索和设置在 `next-search` 的 `components/app-client/`，客户端只负责窗口、托盘、全局快捷键和更新。原生顶栏和原生设置是退路，网页没有 `[data-app-shell]` 时才显示，不再加新功能。Android 保持网页原样。
- **不相信网页传来的参数**：绑定方法都要校验，见 `docs/README.md` 的安全边界。
- **桥接只增不改**：改约定时同步 `next-search` 的 `lib/mygo-bridge.ts`、`components/app-client/`、两边测试和 `docs/README.md`。
- **`bridge.Tasks` 的方法不能在主线程上调用**：它的回调会等主线程。
- **网页的主题不影响系统主题**：只改窗口按钮和背景色，不调用 `Theme.SetSource`，否则网页的“跟随系统”会失效。
- **更新签名不能断**：不改 `mygo.json` 的 `identifier` 和更新公钥，否则已安装的客户端收不到更新，见 `docs/README.md`。
- **命令行不写死搜索工具**：工具、参数和说明来自 `next-search` 的 `lib/agent/tools`；`SKILL.md` 只放常用命令和核心规则，见 `internal/cli/README.md`。
- **仓库公开**：不提交密钥、签名文件、Cookie 或个人数据。

## 验证

`gofmt -l .`、`go vet ./...`、`go test ./...`、`go tool mygo build`；改了 Android 部分再运行 `go tool mygo build -platform android/arm64`。界面效果由用户在真实窗口里验收。提交、推送和发布需要用户明确授权。
