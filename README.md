# next-search-app

[next-search](https://search.zker67.com) 的客户端：Windows 桌面应用和 Android App。聊天界面直接使用线上网页，客户端负责窗口、顶栏、托盘、快捷键和系统通知。

## 功能

| Windows | Android |
| --- | --- |
| 自带顶栏，颜色跟随网页主题，显示正在生成的回答 | 状态栏颜色跟随网页主题 |
| 关闭窗口后留在托盘，托盘菜单可新建对话、打开设置 | 系统返回手势逐页后退 |
| 全局快捷键呼出并聚焦输入框，默认 `Ctrl+Shift+Space`，可在设置里更换 | 回答进度显示为 Live Updates 胶囊（Android 16+），低版本为常驻进度通知 |
| 窗口不在前台时，回答完成后发系统通知，点击直达对话 | 切到后台后，回答完成会发通知，点击直达对话 |
| | 导出的文件由用户选择保存位置 |
| 记住窗口位置和大小，可设置开机自启 | |
| 自动更新：右下角提示新版本，点「去更新」后自动下载并重新打开；检查频率可在设置里选 | |
| 连不上网站时显示重试页，恢复联网后自动重连 | 同左 |

软件内快捷键：`F5` 刷新，`Alt+←` 后退，`Ctrl+,` 设置。

## 开发

需要 Go 1.27。Android 另需 JDK 17+、Android SDK 36 和 NDK，用 `go tool mygo doctor` 检查。

```bash
# 先在 next-search 目录启动网页：bun run dev（http://localhost:3000）
go tool mygo dev                      # Windows
go tool mygo dev -platform android    # 连接手机后
go test ./...                         # 测试
go tool mygo build                    # Windows 安装包，输出到 build/
go tool mygo build -platform android/arm64
```

开发版默认打开 `http://localhost:3000`，在电脑上可用环境变量 `NEXT_SEARCH_URL` 换成别的地址。正式版固定打开 `https://search.zker67.com`。

## 目录

| 路径 | 内容 |
| --- | --- |
| `internal/bridge/` | 与网页的约定：任务进度、主题、跳转，以及参数校验 |
| `internal/shell/` | 应用外壳：`desktop.go`、`view.go` 是 Windows 的窗口和顶栏，`android.go` 是手机端 |
| `internal/settings/` | 本机设置 |
| `internal/update/` | Windows 自动更新：检查时机、下载来源和安装状态 |
| `plugins/liveupdate/` | Android Live Updates 插件（Kotlin） |
| `plugins/deviceinfo/` | 读取设备名：Windows 的电脑名，Android 设置里的设备名（Kotlin） |
| `docs/` | 桥接约定、检查方法和自动更新 |
| `CHANGELOG.md` | 各版本的更新说明，构建带签名的版本时必须有对应一节 |
