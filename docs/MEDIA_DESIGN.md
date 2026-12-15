# GoTTY 文件浏览、快速预览与媒体协议

日常使用见 [README 的文件浏览与快速预览](../README.md#文件浏览与快速预览)。本文说明文件由谁读取、如何传输，以及怎样排查问题。

## 选择入口

| 入口 | 如何触发 | 确认与传输 |
| --- | --- | --- |
| 直连文件夹 | 在 GoTTY 右上角选择文件 | 主动选择即请求预览。图片、音视频和下载使用临时 HTTP 地址，播放器可按需请求字节范围。 |
| Hub 文件夹 | 在目标终端或分屏的上传按钮旁点击文件夹 | 通过该终端的 WebSocket 分块读取。新版 Hub 可将音视频 HTTP Range 请求转换为按需分块读取。 |
| 可选的 `gotty-play` | 在 GoTTY 启动的本地 shell 中运行命令 | 每个可写客户端独立确认路径、大小和类型，确认后通过 WebSocket 分块传输。 |

文件浏览不依赖 shell 初始化脚本。浏览器发出的目录和读取请求直接由 GoTTY 处理，只有主动选择「在终端填入 cd」才会向 PTY 写入命令文本，不发送回车。文件内容只发给请求方，不写入终端回放历史。

## 参数与权限

| 命令行选项 | HCL 顶层字段 | 默认值 | 作用 |
| --- | --- | --- | --- |
| `--permit-write` | `permit_write` | `false` | 允许终端输入，也是两个文件入口的前提。 |
| `--file-browser` | `file_browser` | `true` | 启用文件夹入口、目录查询、预览和下载。 |
| `--file-browser-root` | `file_browser_root` | `/` | 自定义相对路径以 GoTTY 启动目录为基准。启用浏览后，同样限制 `gotty-play` 的路径。 |
| `--media-enabled` | `media_enabled` | `true` | 控制 `gotty-play`。设为 `false` 后文件夹仍可独立启用。 |
| `--file-browser-write` | `file_browser_write` | `true` | 允许新建目录、上传及受支持平台的移动和重命名。 |
| `--file-browser-delete` | `file_browser_delete` | `true` | 需同时开启写入。允许删除文件与空目录。 |
| `--media-max-size` | `media_max_size` | `512` | 仅控制 `gotty-play` 传输上限，单位为 MiB。 |

使用 `-w` 时文件浏览、写入和删除默认开启。默认根目录为 `/`，用户可在服务账号权限范围内修改或删除系统文件。设置 `file_browser_write = false` 可同时关闭文件浏览器的写入和删除。若只需项目目录，请指定 `--file-browser-root "$PWD"`。关闭浏览后，该目录限制不适用于单独使用的 helper。要同时关闭两个入口，在 GoTTY 上设置 `--file-browser=false --media-enabled=false`。可写 shell 仍有自己的文件访问能力。

- **读取身份**。GoTTY 按服务进程的系统权限读取文件。Hub 所有者和操作者均可能读取范围内的隐藏文件。请使用最小必要的目录和系统权限。公开分享、只读客户端及 Hub 观察者不能通过这两个入口读取文件。
- **目录边界**。服务启动时使用 `os.OpenRoot` 固定根目录。目录树忽略符号链接和特殊文件。请求路径按根目录解析，拒绝越界，读文件前检查打开的句柄是否为普通文件。根目录内的挂载点仍可能暴露其他文件系统。该设置不会约束 shell、上传或 ZMODEM。
- **当前目录**。面板每次从浏览根目录打开。点击侧栏「终端目录」时，Linux 通过 `/proc/<pid>/cwd` 查询 GoTTY 启动的进程。无法定位或路径在根目录外时使用根目录。界面显示主机名和路径。SSH 或 tmux 中看到的目录可能不同。

## WebTTY 文件浏览协议

连接初始化时，GoTTY 在输出帧 `4` 的偏好中发送 `"file-browser":"direct"` 或 `"file-browser":"socket"`。没有该字段时不显示浏览按钮。Hub 通过 Connector v1 转发已有终端流，前端使用 `@gotty/terminal-core` 0.14.0 或兼容版本。

每个请求是字符 `6` 加 JSON，含 `v:1`、`op`、`id`。响应是字符 `f` 加 JSON，含 `op:"file"`、相同的 `id` 和操作结果或 `error`。请求 ID 非空且最多 64 字节，控制帧的 JSON 最多 8192 字节。路径相对于浏览根目录，根目录写作 `.`。

| 请求 | 参数 | 结果 |
| --- | --- | --- |
| `cwd` | 无 | `host`、`root`、`path`、可选的 `home`、`write`、`move` 和 `delete` |
| `list` | `path`、可选 `offset` | 返回名称、类型、大小与修改时间。每页读取 256 个原始条目。若 `more` 为真，使用返回的 `offset` 继续，过滤后的条目数可能更少。 |
| `stat` | `path` | `size`、`modified`（Unix 毫秒）、`mime`、`ticket` |
| `read` | `path`、字节偏移 `offset` | `data` 为最多 256 KiB 原始数据的 Base64 编码，`size` 为文件总长度。 |
| `thumbnail` | `path` | Base64 编码的 JPEG 缩略图 |
| `archive` | `path` | 压缩包条目列表及截断标志 |
| `range` | `token`、`offset` | 由 Hub 使用。要求当前连接的 `stat` 返回 `range:true`，校验票据、文件身份、大小和修改时间，每次最多读取 256 KiB。 |
| `mkdir`、`move`、`remove` | `path`，移动另需 `dest` | 根目录内操作，不覆盖目标，不递归删除。批量操作逐项提交，中途失败不会回滚。 |
| `begin` | 目标 `path` | 每连接一个上传临时文件，返回上传 `ticket`。 |
| `append`、`finish`、`abort` | `token`、`offset`，追加时发送 Base64 `data` | 每块等待确认，客户端原始块 5 KiB，单文件上限 512 MiB。完成时用硬链接发布，取消或断开时清理临时文件。 |
| `release` | `token` 为当前选择的 `ticket` | 撤销匹配的临时地址，不返回响应。 |

例如，读取根目录的第一页时，浏览器发送以下 WebSocket 文本帧。

```text
6{"v":1,"id":"list-1","op":"list","path":".","offset":0}
```

每个连接最多有 3 个并发文件任务，实例最多 8 个。前端切换文件后忽略旧响应并停止后续分块请求。面板关闭或连接断开时释放预览资源。

### 直连 HTTP

在 GoTTY 基路径下，`GET` 或 `HEAD` 请求使用 `-/file?key=<ticket>`，下载追加 `&download=1`。端点不接收任意文件路径。临时凭据最长有效一小时，仅对应当前连接最近选择的文件。重新选择、释放或断开后，旧凭据无法发起新请求。文件被替换或大小、修改时间改变也会导致请求失败。

反向代理需保留基路径、`Range` 请求头和 `206 Partial Content` 响应。不要缓存该端点或记录包含访问凭据的查询参数。Hub 使用 WebSocket，不需要对外开放 GoTTY 的文件地址。

## 预览与下载限制

| 类型 | 行为 |
| --- | --- |
| 图片 | 大于 4 MiB 的 JPEG、PNG、GIF 优先尝试最长边 512 像素的缩略图。缩略图解码最多读取 32 MiB，最多处理 1600 万像素。失败时尝试原图。 |
| 音视频 | 编解码器由浏览器提供。自动播放受限时点击原生播放按钮。无法解码时可下载。 |
| 文本、源码、Markdown | 按 UTF-8 分段读取，每次最多 256 KiB，预览最多 2 MiB。Markdown 只保留允许的排版元素。超过 2 万行时使用纯文本。 |
| PDF | 收齐后交给内嵌 PDF 阅读器，依赖浏览器支持。 |
| ZIP、TAR | ZIP 文件最大 32 MiB，TAR 只支持未压缩格式。最多列出 256 条记录，不解压。 |

Hub 组装的图片原图、未走 Range 的音视频和下载及两种模式的 PDF 均有 **512 MiB 单文件 Blob 上限**。浏览器实际内存开销可能更高。直连 HTTP 音视频和下载不经过 Blob 组装。调整 `--media-max-size` 不改变这些限制。

## 可选的 shell 命令

在能运行 `gotty` 的本地 Bash 会话中执行以下命令即可临时加载 helper。将示例路径替换为现有文件。

```sh
eval "$(gotty --print-media-helper)"
gotty-play ./demo.webm
```

1. [内嵌 helper](../resources/media_helper.sh) 将绝对路径、请求 ID、`GOTTY_MEDIA_TOKEN` 等编码为 Base64URL JSON，输出 OSC 5399。触发元数据会经过共享终端输出。浏览器忽略回放中的触发，并对最近 64 个 ID 去重。
2. 浏览器发送 `open`。服务端检查权限、主机令牌、路径、文件类型及大小，对每个连接限制为 4 秒内最多 4 次探测。主机令牌用来识别嵌套 SSH 等跨主机场景，本地 shell 用户可读取该变量。
3. `offer` 显示服务端确认的路径、大小和 MIME。未确认的请求 60 秒后过期。用户可以取消，浏览器不支持播放时可选择下载。
4. 收到 `accept` 后，服务端发送带序号的 `chunk`，每块最多 256 KiB，窗口为 4 块。浏览器发送累计 `ack`。等待确认或发送超时为 30 秒。收到 `end` 后校验总字节数再生成 Blob。新请求可替换旧传输，`cancel` 或断线会清理状态。

## 故障排查与验证

| 现象 | 检查项 |
| --- | --- |
| 看得到上传按钮，找不到文件夹 | 在 GoTTY 上检查 `gotty --help`、写入权限、文件浏览开关及当前角色。Hub 还需包含新版前端。修改启动参数后重启对应实例并重新连接。 |
| 目录为空或缺少文件 | 检查顶部主机与路径、筛选条件、分页和 GoTTY 进程权限。符号链接不在目录树中显示。 |
| 直连播放或下载返回 404 | 刷新目录并重新选择文件，检查凭据是否过期、文件是否改变、代理是否保留基路径及查询参数。 |
| Hub 大文件等待时间长 | 确认 Hub 和设备均已升级，代理放行 /api/v1/file 的 Range 请求。超过 Blob 上限时使用受信任的直连入口或其他文件传输方式。 |

在 GoTTY 仓库根目录运行以下测试。浏览器测试需要 Playwright Chromium 和已安装的前端依赖，使用本机端口 8099。

```sh
go test -race ./server -run 'Browser|Media'
cd js
npm run typecheck
npm test -- src/__tests__/media.test.ts
npx webpack --mode production
npm run test:e2e -- media.spec.ts
```

实现见[服务端文件操作](../server/file_browser.go)、[媒体传输](../server/client_media.go)、[共享文件浏览器](../js/packages/terminal-core/file-browser.ts)和[真实浏览器测试](../js/e2e/media.spec.ts)。[上传协议](HUB_UPLOAD_PROTOCOL.md)单独维护。
