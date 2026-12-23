# 桥接约定与检查方法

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
| `Retry` | 无 | 只由客户端自己的加载失败页调用 |

客户端发给网页的事件：`client:navigate`（`{ path }`）、`client:new-chat`、`client:focus-input`。

180 秒收不到某个任务的消息时，按 `disconnected` 结束。

## 安全边界

网页能调用所有绑定方法，所以客户端不直接相信参数：路径只接受 `/` 和 `/search/<id>`，文字限长，颜色和状态按格式校验；只信任网站自己的源；站外链接交给系统浏览器；摄像头、麦克风和定位一律拒绝。

## 用自动化检查真实窗口

`e2e` 标签的构建带有 MyGo 自动化插件，可以从外部读取顶栏元素并点击；正式版不包含。

```bash
go build -tags e2e -o tmp/e2e.exe .
MYGO_AUTOMATION=tcp:127.0.0.1:9336 WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS=--remote-debugging-port=9335 tmp/e2e.exe
```
