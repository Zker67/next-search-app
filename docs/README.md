# 桥接约定、检查方法与自动更新

## 与网页的约定

网页一侧在 `next-search` 仓库的 `lib/mygo-bridge.ts` 和 `components/mygo-client-bridge.tsx`，客户端一侧在 `internal/bridge/`。网页会先于客户端更新，所以**只能增加字段，不能改已有字段的含义**。

网页调用客户端（`window.mygo.call("ClientBridge.…")`）：

| 方法 | 参数 | 说明 |
| --- | --- | --- |
| `ClientReady` | 无 | 网页开始监听事件 |
| `StartTask` | `taskId, chatId, userMessageId, title, path` | 开始一次回答。同一 `userMessageId` 的新任务会接替旧任务，不发通知；临时对话的 `path` 为 `null` |
| `UpdateProgress` | `taskId, stage, label, detail` | 阶段变化，另每 15 秒一次心跳；`stage` 为 `thinking` / `searching` / `reading` / `writing` |
| `FinishTask` | `taskId, status, title, preview, path` | `status` 为 `completed` / `failed` / `stopped` / `disconnected`，同一任务只生效一次 |
| `SyncTheme` | `isDark, background` | `background` 为 `#rrggbb` |
| `SaveFile` | `name, data`（base64，最大 50 MB） | 由用户选择保存位置，返回是否已保存（取消为 `false`）。保留兼容旧网页与回退 |
| `CanSaveImageToGallery` | 无 | 仅在 Android 10 及以上且相册插件可用时返回 `true` |
| `SaveImageToGallery` | `name, data`（base64，最大 50 MB） | 把图片写入系统相册的「Next Search」文件夹。相册可读后返回 `true`，失败时抛出[对应错误](#android-保存到相册) |
| `ShareFile` | `name, data`（base64，最大 50 MB） | 将文件写入 `FileProvider` 缓存目录并调起系统原生分享面板（Android `ACTION_SEND`），过期临时文件自动清理 |
| `DeviceInfo` | 无 | 返回 `{ name }`：电脑名，或手机设置里的设备名，显示在网页的「登录设备」里 |
| `Assistants` | 无 | 只有 Windows。返回 `{ program, tokenId, assistants: [{ target, name, state, problem }] }`：自带命令行的位置、它正在用的令牌编号（没登录为空）、各个 AI 助手的 Skill 状态 |
| `ConnectAssistant` | `target, token` | 只有 Windows。给命令行登录并安装 Skill；`target` 为空时只登录，`token` 为空时沿用现在的登录。只接受 `claude` 和 `codex` |
| `RemoveAssistant` | `target` | 只有 Windows。移除 Skill |
| `Retry` | 无 | 只由客户端自己的加载失败页调用 |

客户端发给网页的事件：`client:navigate`（`{ path }`）、`client:new-chat`、`client:focus-input`。

180 秒收不到某个任务的消息时，按 `disconnected` 结束。

### Android 相册多选

主窗口每次加载站内网页后，[选图插件](../plugins/imagepicker/android/ImagePickerPlugin.kt)接管图片多选，成功后才写入 `window.__NEXT_SEARCH_MULTI_IMAGE__ = true`。Android 网页在打开选择器时检查这个标记，旧版客户端可逐张添加。头像等单选操作仍走 MyGo。

AndroidX 优先打开系统相册，最多选择 9 张。旧系统可能回退到文档选择器，超额时由网页按已有附件和本批图片的总量提示。选择结果可能只有 `ClipData`，即使用户只选了一张也要读取。仅将已有临时读权限的外部 `content://` 地址交给 WebView 的文件输入框，不申请相册权限。升级 MyGo 时核对 `WebWindow.Chrome` 的其他回调仍完整转发。

从仓库根目录用 Kotlin 编译器运行选择结果测试：

```bash
kotlinc plugins/imagepicker/android/Selection.kt plugins/imagepicker/test/SelectionTest.kt -include-runtime -d tmp/image-picker-test.jar
java -jar tmp/image-picker-test.jar
```

真机检查新对话和编辑消息。分别选择 1 张、9 张、取消后重新选择，确认缩略图、顺序和发送结果。已有 1 张时再选 9 张应提示超额并保留已有附件。

### Android 保存到相册

在图片详情、图片右上角「⋯」和长按菜单中点「保存到相册」，也可以从回答的「分享与导出」保存整张长图。Android 8、9 和没有相册接口的旧版客户端使用「保存到文件」，由用户选择位置。分享操作仍走 `ShareFile`。

[桥接方法](../internal/bridge/gallery.go)限制文件大小并清理文件名。[相册插件](../plugins/gallery/android/GalleryPlugin.kt)在后台读取应用缓存中的临时文件，按系统识别出的图片尺寸和类型校验内容。支持 PNG、JPEG、WebP、GIF，以及系统能识别的 AVIF。插件原样复制收到的图片，保留透明度和动画。写入 `MediaStore.Images` 的 `Pictures/Next Search/` 目录时，文件先标为待完成，关闭输出流后才公开。写入失败时尝试删除未完成的条目。无需申请相册读取或存储权限。

0.2.6 修复了 0.2.5 只传文件名导致读取失败的问题。MyGo 的 `PathCache` 在 Android 的 `cacheDir` 下多一层应用名。[Go 端](../plugins/gallery/gallery.go)生成临时文件并将完整路径交给插件，网页不能指定路径。插件校验解析后的路径仍在应用缓存内，按随机后缀区分重名图片。操作结束后清理临时文件。

网页按错误码区分缓存读写（`GalleryCache`）、图片格式（`GalleryFormat`）、系统权限（`GalleryPermission`）、相册写入（`GalleryWrite`）和相册可见状态更新（`GalleryPublish`）。提示不会显示内部路径。

在仓库根目录用 PowerShell 运行图片类型、原始字节、写入失败和清理测试。最后一步让 Go 在实际的子目录结构里创建临时图片，由 Kotlin 打开并复制，再由 Go 比对字节和检查清理。

```powershell
kotlinc plugins/gallery/android/ImageFile.kt plugins/gallery/test/ImageFileTest.kt -include-runtime -d tmp/gallery-test.jar
java -jar tmp/gallery-test.jar
$env:GALLERY_TEST_CLASSPATH = (Resolve-Path tmp/gallery-test.jar).Path
go test -v -count=1 ./plugins/gallery
```

真机检查单图与回答长图。确认直接保存时无需选择目录，相册出现完整图片，重复保存不会覆盖已有文件。再检查「分享图片」仍能打开系统分享面板。

### Android 通知

- 灵动岛使用网页上报的阶段短文案。通知用系统 `BigTextStyle`，按问题展示阶段、耗时、搜索词或来源域名。搜索没有可靠的总量，卡片不画进度条。计时从客户端接到提问开始，同一问题接管或切换阶段时不重置。
- 同时生成多条回答时，点击进入最近更新的一条。展开最多再显示两条其他任务。临时对话只打开应用。回答完成、生成失败、断线与后台时限到达使用普通通知，保留原来的通知渠道和点击路径。
- 安卓独立发布时只附加正式签名的 APK，发布时使用 `--latest=false`，让桌面自动更新继续从 `releases/latest` 读取含更新清单的版本。

### 桌面端的应用布局（Windows / macOS）

Windows 和 macOS 上窗口的顶栏、搜索和设置由网页来画，网页一侧在 `next-search` 的 `components/app-client/`，客户端一侧在 `internal/shell/client.go`。

客户端在页面脚本之前写入 `window.__NEXT_SEARCH_CLIENT__ = { version, height, left, right, platform }`：顶栏高度、左侧（macOS 红绿灯）与右侧（Windows 窗口按钮）的留白宽度以及平台标识（`windows` / `darwin`）。Android 没有这个标记。

每次页面加载完，客户端检查页面里有没有 `[data-app-shell]`。没有时（旧版网站、断网重试页）显示原生顶栏和原生设置，窗口始终能拖动和关闭。

网页调用 `window.mygo.call("Desktop.…")`，只在桌面端（Windows / macOS）上注册：

| 方法 | 参数 | 说明 |
| --- | --- | --- |
| `Chrome` | 无 | 返回 `{ height, left, right, zoom, platform }`，网页按页面缩放比例换算 |
| `State` | 无 | 返回版本、开机自启、两个全局快捷键（`hotkey` 呼出窗口、`searchHotkey` 呼出搜索）及其错误、更新频率、能否更新、是否正在检查 |
| `Change` | `openAtLogin, hotkey, searchHotkey, updateCheck`，只传要改的 | 返回新的状态。快捷键要带 Ctrl、Alt 或 Win（F1–F12 除外），空字符串是清除；被占用时保留原来的并返回原因 |
| `RecordHotkey` | `true` / `false` | 录制时先放开全局快捷键，同时暂停窗口级原生快捷键。页面跳转、窗口失去焦点或超过 30 秒时自动恢复 |
| `HideQuickSearch` | 无 | 隐藏全局快捷键唤出的独立悬浮搜索窗 |
| `QuickSearchAction` | `{ type, path, question, mode, tab, id }` | 隐藏独立悬浮搜索窗并把动作交给主窗口执行（参数经严格校验） |
| `CheckUpdate` | 无 | 立即检查更新，结果显示在右下角 |
| `OpenReleases` | 无 | 打开下载页，地址写死 |

客户端发给网页的事件：`desktop:changed`（重新读取 `State`）、`desktop:open-settings`、`desktop:open-search`、`desktop:quick-search-open`（独立悬浮搜索窗每次显示时触发）、`desktop:quick-action`（转发给主窗口执行独立悬浮搜索窗选中的动作）。

## 安全边界

网页能调用所有绑定方法，所以客户端不直接相信参数：路径只接受 `/` 和 `/search/<id>`，文字限长，颜色和状态按格式校验；只信任网站自己的源；站外链接交给系统浏览器；摄像头、麦克风和定位一律拒绝。

## 用自动化检查真实窗口

`e2e` 标签的构建带有 MyGo 自动化插件，可以从外部读取顶栏元素并点击；正式版不包含。

```bash
go build -tags e2e -o tmp/e2e.exe .
MYGO_AUTOMATION=tcp:127.0.0.1:9336 WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS=--remote-debugging-port=9335 tmp/e2e.exe
```

## Android 签名与安装

- 密钥库 `~/.next-search-app/android/next-search-app-release.jks`（别名 `next-search`），密码在同目录的 `next-search-app-release.env`。两个文件都不能进仓库，要一起备份：丢失后，新版本不能覆盖安装，只能卸载重装。
- `mygo build` 用调试密钥签名，构建后要再签一次：

```bash
go tool mygo build -platform android/arm64
set -a; . ~/.next-search-app/android/next-search-app-release.env; set +a
"$ANDROID_HOME/build-tools/36.1.0/apksigner.bat" sign --ks "$(cygpath -w ~/.next-search-app/android/next-search-app-release.jks)" --ks-key-alias next-search --ks-pass env:MYGO_ANDROID_KEYSTORE_PASSWORD --key-pass env:MYGO_ANDROID_KEYSTORE_PASSWORD build/android/next-search-<版本>.apk
adb install -r build/android/next-search-<版本>.apk
```

- Android 不能自己更新，要到 Release 页下载新版本的 APK 覆盖安装，登录保留。
- 手机上的 `App.IsActive()` 在后台也返回 `true`，判断前后台用 `Power.OnSuspend` / `OnResume`。
- 一加 13（ColorOS 17）没有单独的“实时更新”设置页，引导会打开应用的通知设置。

## 自动更新（Windows）

网页内容随线上部署更新，不需要更新客户端；这里说的是客户端程序本身。

- 更新来自公开仓库 `Zker67/next-search-app` 最新的正式 Release。客户端读取其中的 `update-windows-amd64.json`，下载更新包，用 `mygo.json` 里的公钥验证签名后替换自己；验证不过就保留原版本。
- github.com 6 秒内没有响应或出错时改走 GitHub API；网络问题会自动重试。
- 启动 3 秒后检查一次，之后按设置里的频率检查，默认每天。开发版不能更新。
- **私钥**在 `%AppData%\mygo\update-keys\next-search-app\mygo-update.key`，不能提交到仓库，要另外备份：丢失后，已安装的客户端再也收不到更新；泄露后，别人可以给用户推送程序。
- `mygo.json` 的 `identifier` 参与签名，改掉它会让已安装的客户端停止更新。

构建能用于更新的版本：改 `mygo.json` 的 `version`，在 `CHANGELOG.md` 写上对应一节，然后带私钥构建：

```bash
MYGO_UPDATER_PRIVATE_KEY="$(cat "$APPDATA/mygo/update-keys/next-search-app/mygo-update.key")" go tool mygo build
```

`mygo build` 会先编译命令行，放进安装目录的 `bin/`。各系统单独下载的命令行另外生成，在 `build/cli/`：

```bash
go run ./scripts/build-cli -release
```

发布（要先得到用户授权）：提交并推送代码，给该提交打上 `v<版本号>` 标签并推送，再用 `gh release create v<版本号> --draft --verify-tag` 上传这些文件：安装版 `next-search-setup-*.exe`、便携版 zip（`next-search.exe`、`icon.png` 和 `bin/` 文件夹），以及更新要用的 `next-search-*.tar.gz`、`*.delta`（从旧版本升级的增量包，每个旧版本一个）和 `update-windows-amd64.json`，文件名不能改。手机版签名后命名为 `next-search-<版本>-android.apk`，一起上传；`build/cli/` 里的文件也全部上传。检查草稿后执行 `gh release edit v<版本号> --draft=false --latest`，已安装的客户端才能看到更新。

不发布也能测试更新：把环境变量 `NEXT_SEARCH_UPDATE_DIR` 指向新版本的 `build/windows-amd64` 目录，再运行旧版本。签名照常验证。构建时加上 `MYGO_INSPECTOR=1 GOFLAGS=-tags=e2e` 可以让正式构建带上自动化插件，只用于测试。
