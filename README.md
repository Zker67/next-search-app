<div align="center">

# next-search-app

**next-search 的 Windows 和 Android 客户端，回答生成时不用守着页面。**

`快捷键呼出` · `状态栏看进度` · `答完发通知` · `点通知回到对话`

[![License](https://img.shields.io/badge/license-MIT-blue?style=flat-square)](#license)
[![Stack](https://img.shields.io/badge/stack-Go%20%2B%20MyGo-00add8?style=flat-square)](#开发栈)
[![Install](https://img.shields.io/badge/install-GitHub%20Releases-orange?style=flat-square)](#启动)
[![Platform](https://img.shields.io/badge/platform-Windows%20%7C%20Android-brightgreen?style=flat-square)](#核心能力)
[![Update](https://img.shields.io/badge/update-Windows%20%E8%87%AA%E5%8A%A8%E6%9B%B4%E6%96%B0-yellow?style=flat-square)](#更新)
[![Live Updates](https://img.shields.io/badge/Live%20Updates-Android%2016%2B-ff69b4?style=flat-square)](#核心能力)

[核心能力](#核心能力) · [启动](#启动) · [使用流程](#使用流程) · [配置](#配置) · [开发栈](#开发栈) · [文档导航](#文档导航) · [协同关系](#协同关系)

</div>

> AI 接手前先读 [AGENTS.md](./AGENTS.md)。本 README 是用户视角速览；开发时不能破坏的约定和验证方法全在 AGENTS.md。

---

> 以前用浏览器提问，要一直留意标签页才知道答完没有。现在提问后可以去做别的事，进度显示在顶栏或手机状态栏，答完会发通知，点一下就回到那条对话。

---

## 核心能力

对话内容来自[线上网页](https://search.zker67.com)，和浏览器里是同一份。Windows 上换成桌面应用的布局，再补上网页做不到的部分。

| 能力 | Windows | Android |
|---|---|---|
| **一个入口** | 顶栏的搜索能找对话、开新对话提问，也能打开设置、换主题等各种功能 | — |
| **看进度** | 顶栏显示正在生成的回答，任务栏同步显示 | 状态栏的 [Live Updates 胶囊](plugins/liveupdate/liveupdate.go)显示思考中、搜索中、生成中；Android 16 以下是常驻通知 |
| **完成通知** | 窗口不在前台时发[系统通知](internal/shell/shell.go)，点击打开那条对话 | 切到后台后发通知，点击打开那条对话 |
| **随时呼出** | [全局快捷键](internal/shell/hotkey.go)打开窗口或搜索；关闭窗口后留在托盘 | 从通知或桌面图标打开，返回手势逐页后退 |
| **外观跟随网页** | 顶栏颜色跟随网页主题 | 状态栏和导航栏颜色[跟随网页主题](internal/shell/android.go) |
| **上传图片** | 每条消息最多 9 张 | 可在系统相册一次选择多张，每条消息最多 9 张 |
| **保存与分享** | 导出的文件直接下载，保存后有[提示](internal/shell/desktop.go)，可以打开所在位置 | Android 10 及以上可把单张图片或回答长图[保存到相册](docs/README.md#android-保存到相册)，Android 8 和 9 可选择保存位置。图片和文档都能通过系统分享 |
| **断网重连** | 连不上时显示[重试页](internal/shell/offline.html)，恢复联网后自动重连 | 同左 |
| **给 AI 助手用** | 自带[命令行和 Skill](docs/cli.md)，Claude Code、Codex 可以直接搜索和查历史 | — |
| **认出设备** | 把[电脑名](plugins/deviceinfo/deviceinfo.go)告诉网页，在「设置 › 登录设备」里显示 | 把手机设置里的设备名告诉网页 |

---

## 启动

本仓库是桌面和手机应用，下载安装后就能用，没有服务端口。

### 下载安装

打开[版本列表](https://github.com/Zker67/next-search-app/releases)，按设备选择对应的最新安装包。单独更新 Android 时，桌面端保留在[桌面版下载页](https://github.com/Zker67/next-search-app/releases/latest)。

| 设备 | 文件 | 怎么装 |
|---|---|---|
| Windows 电脑 | `next-search-setup-<版本>-amd64.exe` | 双击安装，装在当前用户目录，不需要管理员权限 |
| Windows 电脑，不想安装 | `next-search-<版本>-portable.zip` | 解压后运行 `next-search.exe` |
| Android 手机 | `next-search-<版本>-android.apk` | 用手机浏览器下载后打开，按提示允许安装未知应用 |
| 只要命令行（Windows、macOS、Linux） | `next-search-cli-<版本>-<系统>` | 用一行命令安装，见[命令行说明](docs/cli.md) |

手机要求 Android 8 以上的 64 位系统。下载页里的其他文件供 Windows 自动更新使用，不用下载。

⚠ next-search 是自用服务，只有允许名单里的邮箱能注册。没有账号时，装好客户端也只能看到登录页。

### 更新

| 设备 | 怎么更新 |
|---|---|
| Windows | 发现新版本时右下角会提示，点「去更新」后自动下载并重新打开 |
| Android | 不会自动更新，到下载页下载新版本覆盖安装，登录会保留 |

网页内容随线上部署更新，不需要更新客户端。每个版本改了什么见[更新日志](CHANGELOG.md)。

### 本地开发

需要 Go 1.27.3 以上。Android 另需 JDK 17 以上、Android SDK 36 和 NDK，用 `go tool mygo doctor` 检查环境。

```bash
git clone https://github.com/Zker67/next-search-app.git
cd next-search-app
go tool mygo dev                              # Windows 开发版
go tool mygo dev -platform android            # Android 开发版，先连接手机
go test ./...                                 # 测试
go tool mygo build                            # Windows 安装包，输出到 build/
go tool mygo build -platform android/arm64    # Android 安装包
```

开发版默认打开 `http://localhost:3000`，要先在 `next-search` 目录运行 `bun run dev`。签名、更新包和发布步骤见[开发与发布说明](docs/README.md)。

---

## 使用流程

### 1 · 登录

打开客户端，用 next-search 的邮箱和密码登录。连续 7 天没用才需要重新登录，电脑、手机和浏览器的登录互不影响。

### 2 · 允许通知

手机第一次打开时会请求通知权限，允许后才能看到进度和完成通知。

### 3 · 提问后去做别的事

- Windows：按 `Ctrl+Shift+Space` 呼出窗口，或按 `Ctrl+Alt+F` 直接呼出搜索，输入问题后回车，然后切走或关掉窗口。
- Android：提问后回到桌面，状态栏会显示进度。

### 4 · 点通知看回答

答完后点通知，直接打开那条对话。

### 5 · 让 AI 助手来搜

打开「设置 › AI 接入」，点 Claude Code 或 Codex 旁边的「安装」，再重新打开它，让它「用 next-search 搜一下……」。其他系统和用法见[命令行说明](docs/cli.md)。

### 软件内快捷键（Windows）

| 快捷键 | 作用 |
|---|---|
| `Ctrl+K` | 搜索或提问 |
| `Ctrl+\` | 收起或展开侧栏 |
| `F5` | 刷新 |
| `Alt+←` | 后退 |
| `Ctrl+,` | 打开设置 |

---

## 配置

Windows 在「设置 › 客户端」里改，Android 没有需要设置的项目：

| 设置 | 默认 | 说明 |
|---|---|---|
| 呼出窗口 | `Ctrl+Shift+Space` | 在任何软件里显示或隐藏窗口，可以换成别的组合 |
| 呼出搜索 | `Ctrl+Alt+F` | 在任何软件里打开顶栏的搜索，可以换成别的组合 |
| 开机自启 | 关 | 登录 Windows 后自动运行 |
| 检查更新 | 每天 | 可选不自动检查、打开时、每小时、每 6 小时、每天 |

开发和测试时可以用环境变量：

| 变量 | 默认 | 说明 |
|---|---|---|
| `NEXT_SEARCH_URL` | `http://localhost:3000` | 开发版打开的网址；正式版固定打开线上网页 |
| `NEXT_SEARCH_UPDATE_DIR` | 空 | 从本机文件夹读取更新包，用来在发布前[测试更新](docs/README.md#自动更新windows) |

---

## 开发栈

| 用途 | 技术 |
|---|---|
| **应用框架** | [MyGo](https://github.com/egoist/mygo) `v1.0.0-beta.15`，版本由 [go.mod](go.mod) 锁定 |
| **主要语言** | Go 1.27 |
| **网页显示** | Windows 用 WebView2，Android 用系统自带的 WebView |
| **Android 插件** | Kotlin，[进度通知](plugins/liveupdate/android/LiveUpdatePlugin.kt)、[系统选图](plugins/imagepicker/android/ImagePickerPlugin.kt)、[保存到相册](plugins/gallery/android/GalleryPlugin.kt)和[设备名](plugins/deviceinfo/android/DeviceInfoPlugin.kt) |
| **自动更新** | GitHub Releases，更新包用私钥签名，客户端验证后才安装 |

---

## 目录结构

```text
next-search-app/
├─ main.go                  # 入口
├─ mygo.json                # 应用名、版本号、更新公钥
├─ cmd/next-search/         # 命令行的入口
├─ internal/
│  ├─ cli/                  # 命令行：登录、搜索、历史、安装 Skill
│  ├─ bridge/               # 与网页的约定：任务进度、主题、保存文件，以及参数校验
│  ├─ shell/                # 应用外壳：Windows 的窗口、托盘和快捷键，Android 的通知
│  ├─ settings/             # 本机设置
│  └─ update/               # Windows 自动更新
├─ plugins/
│  ├─ liveupdate/           # Android 进度通知
│  ├─ imagepicker/          # Android 相册多选
│  ├─ gallery/              # Android 保存到相册
│  └─ deviceinfo/           # 读取电脑名或手机设备名
├─ skills/                  # 给 AI 助手的说明
├─ scripts/build-cli/       # 编译命令行
├─ resources/               # 应用图标
├─ installer.nsh            # 安装界面的中文
├─ docs/                    # 桥接约定、签名、更新和发布
├─ CHANGELOG.md             # 更新日志
└─ AGENTS.md                # AI 协作约定
```

---

## 文档导航

| 文档 | 说明 |
|---|---|
| [与网页的约定](docs/README.md#与网页的约定) | 网页和客户端互相调用的方法与事件 |
| [安全边界](docs/README.md#安全边界) | 客户端怎么校验网页传来的内容 |
| [Android 签名与安装](docs/README.md#android-签名与安装) | 正式签名和真机安装 |
| [自动更新](docs/README.md#自动更新windows) | 更新来源、签名和发布步骤 |
| [命令行](docs/cli.md) | 安装、用法、Skill 和排查 |
| [更新日志](CHANGELOG.md) | 各版本的改动 |
| [AGENTS.md](./AGENTS.md) | AI 协作约定和验证方法 |

---

## 协同关系

| 关联仓库 | 关系 |
|---|---|
| `next-search`（私有仓库） | 提供聊天网页、Windows 的应用布局、账号和搜索；本仓库加载它的线上版本，两边按[同一份约定](docs/README.md#与网页的约定)通信 |
| [`appshelf`](https://github.com/Zker67/appshelf) | 同样用 MyGo 的 Windows 应用；本仓库的更新下载逻辑取自它 |

---

## License

[MIT](./LICENSE) © Zker67
