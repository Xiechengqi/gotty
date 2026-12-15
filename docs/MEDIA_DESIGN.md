# GoTTY Web 媒体播放设计文档（图片查看 / 音频 / 视频）

> 状态：待实施。前置调研见对话记录；参考实现已克隆至 `/data/projects/media-ref/`（ttyd、trzsz.js、trzsz-go、waveterm、xterm.js）。
> 本文档覆盖 **Phase 1：带外媒体传输 + 浏览器原生播放**。Phase 0（终端内联图片打磨）范围小、独立进行，见 §9。

## 1. 设计目标与边界

- 用户在 shell 中执行 `gotty-play video.mp4`（helper 脚本），浏览器弹出确认框，同意后在悬浮层中用浏览器原生控件播放音视频、查看高清图片。
- 媒体字节**带外传输**：自定义 WebTTY 消息类型，不进 PTY、不进 journal/滚动历史、不被阴影 vt 解析、只发给请求的浏览器。
- ssh 嵌套远端场景 v1 不支持（明确报错而非静默错误），见 §7。
- 终端内联图片（SIXEL/IIP）是另一条路，与本设计互不依赖。

## 2. 总体流程

```
shell: gotty-play /abs/path/video.mp4
  → helper 向 stdout 写 OSC 触发序列（含路径/nonce/token，<300 字节）
  → 序列随终端输出流经 gotty 服务端（vt 忽略 OSC）、hub（透传）
  → 每个浏览器的 terminal-core 用 xterm registerOscHandler 捕获
  → 浏览器发送 media open 请求（输入帧 '6'，JSON）
  → 服务端校验（token/路径/类型/大小/速率）后回复 offer（输出帧 'f'）：
    canonical 路径、大小、嗅探 MIME
  → 浏览器弹确认框，展示真实路径/大小/MIME/可播放性
  → 用户同意 → 发送 accept → 服务端窗口化分块推送（'f' chunk）
  → 浏览器逐块 ack（'6' ack），窗口滑动
  → 收齐 → Blob → objectURL → 悬浮层 <video>/<audio>/<img>
```

两阶段（open → offer → accept）而非直接确认，是为了让用户在看到**真实大小和 MIME** 后再决定是否消耗带宽。服务端 probe（stat + 首 512 字节嗅探）成本极低且有速率限制。

## 3. 触发协议：OSC 5399

### 3.1 序列格式

```
OSC 5399 ; <base64url(JSON)> BEL      （或 ST 结尾）
```

- OSC 5399 为私有占用段（已知占用：52 剪贴板、133 shell 集成、1337 iTerm2；5000+ 段无冲突记录）。
- payload 必须 base64url 编码，避免 OSC 字符集/引号问题。总长度 <300 字节，远低于 xterm.js OSC 缓冲限制。

JSON 字段：

| 字段 | 类型 | 说明 |
|---|---|---|
| `v` | number | 协议版本，当前 `1` |
| `app` | string | 固定 `"gotty-media"`，防命名碰撞 |
| `id` | string | nonce（时间戳+随机，≤32 字符），浏览器侧去重 |
| `path` | string | **绝对路径**（helper 用 realpath 规范化后发出） |
| `token` | string | 主机绑定令牌，见 §7 |

### 3.2 helper 脚本

`gotty-play` 为几行 shell 函数，发布方式：gotty 内嵌，`gotty --print-media-helper` 输出，用户 `eval` 或写入 `.bashrc`/`zshrc`：

```sh
gotty-play() {
  local p; p=$(realpath -- "$1") || return 1
  printf '\e]5399;%s\a' "$(printf '%s' "{\"v\":1,\"app\":\"gotty-media\",\"id\":\"$(date +%s)-$RANDOM\",\"path\":\"$p\",\"token\":\"${GOTTY_MEDIA_TOKEN}\"}" | base64 | tr '+/' '-_' | tr -d '=\n')"
}
```

（实施时处理 JSON 转义；鼓励同时发布 POSIX shell 与 fish 版本。）

### 3.3 浏览器侧捕获与抑制规则

terminal-core 新媒体模块 `media.ts`（framework-free，与 keyboard/paste 同风格）：

1. `terminal.registerOscHandler(5399, handler)` 注册捕获。
2. **回放抑制**：WebTTY 重放帧 `a`（replay begin）与 `b`（replay end）之间捕获的触发**一律忽略**——防止刷新/重连后历史中的触发反复弹窗。
3. **nonce 去重**：session 内 LRU 集合（容量 64）按 `id` 去重，防止输出重绘导致重复弹窗。
4. 共享会话中每个浏览器独立捕获、独立请求、独立拉流——"各自选择是否观看"，是设计意图。
5. 分享页面/observer 前端不加载该模块（与 upload 一致），双保险。

## 4. WebTTY 消息类型分配

输入（浏览器→服务端）现有：`1` 输入、`2` ping、`3` resize、`4` 编码、`5` 粘贴、`7` 上传、`9` 重启。**`6` 空闲**。
输出（服务端→浏览器）现有：`1`–`9`、`a`/`b` 回放、`c` 流事件、`d` 上传回执、`e` 粘贴回执。**`f` 空闲**。

### 4.1 输入 `'6'`：media control（JSON）

| op | 字段 | 说明 |
|---|---|---|
| `open` | `{v, op:"open", id, path, token}` | 请求 probe；id 与触发 nonce 一致 |
| `accept` | `{v, op:"accept", id}` | 确认，开始传输 |
| `ack` | `{v, op:"ack", id, chunk}` | 累计确认：已收齐 0..chunk |
| `cancel` | `{v, op:"cancel", id}` | 任意时刻取消 |

### 4.2 输出 `'f'`：media event（JSON）

**只发请求方流，绝不进 PTY/journal/history**（与上传回执 `d` 相同先例）。

| op | 字段 | 说明 |
|---|---|---|
| `offer` | `{v, op:"offer", id, path, size, mime}` | probe 成功；path 为 canonical 路径 |
| `error` | `{v, op:"error", id, error}` | probe/传输任何失败，人读英文消息 |
| `chunk` | `{v, op:"chunk", id, chunk, data, final}` | data 为 base64；final=true 表示最后一块 |
| `end` | `{v, op:"end", id}` | 全部发送完成 |

## 5. 传输状态机与窗口化流控（对标 trzsz transfer.ts）

### 5.1 参数

- 块大小：**256 KiB 原始字节**（base64 后约 341 KiB + JSON 开销，远在 hub 1 MiB 帧上限内）。
- 窗口：**4 块在飞**（约 1 MiB），ack 为累计确认，服务端按 `acked + window` 边界发送。
- 单客户端**同时只有一个媒体传输**（镜像上传约束）；新的 open 自动取消进行中的传输（用户点了别的文件）。
- 大小上限：默认 **512 MiB**，`--media-max-size` 可配；`--media-enabled`（默认 true）总开关。
- Blob 方案意味着文件整体进浏览器内存——上限即内存保护，文档明确说明。

### 5.2 状态机（服务端，每客户端）

```
idle ──open(校验通过)──> offered ──accept──> streaming ──所有块ack──> done
  │                        │                   │
  │  open(校验失败)         cancel/超时          cancel/客户端断开/写超时
  └──error──> idle         └──> idle           └──> idle (清理文件句柄)
```

- `offered` 状态 60 秒无 accept 自动过期。
- 超时无 ack（30 秒）取消传输。
- 客户端 ws 断开/会话关闭时清理。

### 5.3 关键实现约束：可靠发送通道

现有 `enqueueClientMessage` 是**有界可丢弃**广播通道（满时丢弃甚至踢除慢客户端），媒体块不可丢失。实施时必须：

1. 为媒体块实现**可靠入队**路径：队列满时传输泵阻塞等待（带 30 秒超时，超时取消传输），绝不丢弃。
2. 传输泵为每客户端独立 goroutine，读文件→入队→等 ack 窗口推进，取消通过 channel 广播。
3. 需要审查 `Client` 写路径，确认分隔广播输出（可丢）与媒体帧（可靠）的队列机制——这是实施的第一验证点。
4. hub 路径三层队列嵌套（device tx 128 / 每流 128 / gotty client 256），窗口 4×341KiB 与终端输出共享带宽——**实测大文件传输中终端输出延迟**，必要时降窗口。

## 6. 服务端校验（`server/client_media.go`，镜像 client_upload.go 结构）

open 请求到达时，按序校验：

1. **readOnly 客户端拒绝**（直连模式只读/分享连接无文件读取权）。
2. **token 匹配**（见 §7）；不匹配 → error "media token mismatch (remote host?)"。
3. 路径必须绝对路径；`filepath.EvalSymlinks` 规范化；最终必须是 **regular file**。
4. 大小 ≤ 上限；>0。
5. **MIME 内容嗅探**：读首 512 字节 `http.DetectContentType`，并用扩展名映射补充常见媒体类型（Go 嗅探对 mp4/webm 覆盖不全）：`.mp4 .m4v .webm .mp3 .m4a .aac .flac .ogg .opus .wav .png .jpg .jpeg .gif .webp .avif .bmp`。
6. 速率限制：每客户端 probe ≤ 1 次/秒（burst 4）。
7. 审计日志一行：`media open user/client path size mime result`，**不记录内容**（符合日志隐私原则）。

ssh 远端误触发的路径恰好在本地存在的情况，由 token 机制根除（§7），确认框是最终人工防线。

## 7. 主机绑定 token（防跨主机混淆）

**问题**：ssh 到远端后，远端 shell 的触发序列穿回本地浏览器，但路径是远端路径，gotty 读不到——更糟的是同名路径可能在本地存在（如 `/etc/passwd`），造成跨主机文件混淆。

**方案**：

1. gotty 启动时生成随机 token（hex 32 字符），作为环境变量 `GOTTY_MEDIA_TOKEN` **注入 slave 命令的 spawn 环境**（与 TERM 等并列）。
2. helper 把该变量值放进触发 payload；服务端 open 校验严格相等。
3. ssh 远端：默认 ssh 不转发环境变量，远端 helper 拿不到 token → 发出空 token → 服务端拒绝并报错 "media token mismatch (remote host?)"——**正确失败**而非错误播放。
4. tmux 内窗格继承启动 tmux server 时的环境——同主机，行为正确。
5. 定位：这不是硬安全边界（本机 shell 用户本来就能读到该 env），而是跨主机**正确性**机制 + 注入成本提升。攻击者要伪造有效触发需先读 token，与"能控制终端输出"相比显著抬高门槛。

## 8. 浏览器端实现（terminal-core `media.ts` + UI）

### 8.1 模块结构（framework-free DOM，对标 waveterm UX 但不引入 React 依赖）

- `MediaController`：OSC 捕获、open/ack/cancel 发送、offer/chunk 接收、状态机。
- 悬浮层 UI（terminal-core 内建 shadow DOM 或绝对定位 div，沿用 keyboard-viewport 的模式）：
  - **确认框**：文件名、完整 canonical 路径、大小（人类可读）、MIME、可播放性提示；按钮"播放/查看"、"取消"。
  - **传输进度**：进度条 + 百分比 + 取消按钮。
  - **播放器**：mime 分派——`video/*` → `<video controls>`、`audio/*` → `<audio controls>`、`image/*` → `<img>` + 自实现 wheel 缩放/拖拽平移（约 100 行，不引入 react-zoom-pan-pinch）；统一 `object-fit: contain` 居中，ESC/点击遮罩关闭，关闭时 `URL.revokeObjectURL`。
  - 文件名/路径一律 `textContent` 渲染（XSS 防线）。

### 8.2 可播放性协商

浏览器在收到 offer 后自行判断（`video.canPlayType(mime)`、`audio.canPlayType`、image 类型白名单），无需上报能力清单——offer 阶段尚未传输任何字节，天然零浪费：

- 支持 → 确认框正常展示。
- 不支持 → 确认框显示"浏览器不支持播放此格式"，仅提供取消（下载兜底列为 v1 可选增强：同一传输完成后 save-as Blob）。

### 8.3 编解码现实（文档化给用户）

通吃 mp4(h264/aac)、mp3、m4a、wav；Chrome/Firefox 额外支持 webm/opus/flac；mkv/avi/wmv/flv 所有浏览器均不支持——明确报错，不消耗带宽。

### 8.4 组装

chunk 按序存 `Uint8Array` 数组；final 到达且序号连续 → `new Blob(parts, {type: mime})` → objectURL。缺序号/乱序属协议错误，报错取消（ack 累计语义保证有序）。

## 9. Hub 集成改动（gotty-hub）

| 位置 | 改动 |
|---|---|
| `crates/hub-server/src/gateway.rs:328` | 输入白名单 `b"123457"` → `b"1234567"`；媒体帧作为输入帧走**与 `1` 完全相同的角色/grant 校验**——observer 天然被拒，无需新权限逻辑 |
| `crates/hub-server/src/assets.rs:118` CSP | 加 `media-src blob:`；`img-src 'self' data:` → `img-src 'self' data: blob:`（图片查看器用 blob URL） |
| gotty `server/hub.go:636` | 连接器入站过滤 `"123457"` → `"1234567"`（两端同步，否则 hub 模式媒体控制帧被丢） |
| terminal-core tarball | 媒体模块随版本升级发布，`scripts/check-core.py` 流程不变 |
| hub 前端 | 无需 React 改动（UI 全在 terminal-core）；仅需确认模块在终端初始化时挂载 |

输出方向不做过滤（hub 对 `data` 帧内容透明），`'f'` 帧天然透传。

## 10. gotty 服务端改动清单

| 文件 | 改动 |
|---|---|
| `server/client_media.go`（新） | probe 校验、传输泵 goroutine、状态机、审计日志；结构镜像 `client_upload.go` |
| `server/client_handler.go` | 输入 `'6'` 路由到 media handler；readOnly 拒绝 |
| `server/session_manager.go` | 客户端注册/注销时 media 状态生命周期；close 清理 |
| `server/hub.go` | 入站白名单加 `6` |
| `server/slave*.go` / spawn 处 | 注入 `GOTTY_MEDIA_TOKEN` 环境变量；token 生成与持有 |
| `server/options.go` / `main.go` | `--media-enabled`、`--media-max-size`  flags |
| `main.go` 或新文件 | `--print-media-helper` 输出 helper 脚本（嵌入 asset） |
| `docs/MEDIA_HELPER.md`（新） | helper 安装说明、ssh 行为说明 |

## 11. terminal-core / 前端改动清单

| 文件 | 改动 |
|---|---|
| `js/packages/terminal-core/media.ts`（新） | 全部浏览器端逻辑（§8） |
| `js/src/xterm.tsx` | 初始化时挂载 media controller（分享页面不挂） |
| hub `frontend/src/terminal/Terminal.tsx` | 挂载（随 tarball 升级后） |
| 两端 webtty 输出分发 | `'f'` 帧路由给 media controller |

## 12. 安全模型汇总

1. 触发注入 = 输出注入，**确认框是必要防线**：展示 canonical 真实路径/大小/MIME，用户显式同意。
2. token 绑定消除跨主机路径混淆，抬高注入成本。
3. 服务端纵深校验：绝对路径、symlink 解析、regular file、内容嗅探、大小上限、速率限制、单客户端单传输。
4. 权限语义 = 文件读取：writable 客户端放行（其 shell 本来就有全权），readOnly/observer/分享页面全部拒绝（服务端+网关双层）。
5. XSS：textContent 渲染、blob URL、hub CSP 精确放行。
6. 审计记元数据不记内容。
7. 服务端以 shell 同用户身份读文件，无权限提升。

## 13. 测试计划

**gotty Go 单测**（镜像 `client_upload_test.go` 风格）：open 校验各失败分支、token 不匹配、路径穿越/symlink、大小上限、速率限制、窗口化 ack 推进、cancel 清理、readOnly 拒绝、可靠入队不丢帧。

**terminal-core vitest**：OSC 捕获与 base64url 解码、回放抑制（a/b 间触发忽略）、nonce 去重、offer→accept→chunk→组装 Blob 字节完整性（hash 对比）、错误路径 UI 状态。

**hub 集成**（tests/workspace-regressions.cjs 新增 suite）：真实 hub+gotty 端到端播放小 mp4/mp3/png；observer 发送 `'6'` 被拒；分享页面无模块；hub 直连两条链路字节一致性。

**手工/实测**：512 MiB 大文件传输中终端输出延迟测量（窗口调优依据）；多浏览器共享会话各自拉流；慢客户端超时取消。

## 14. 分阶段路线

- **Phase 0**（独立小任务）：内联图片实证（imgcat/chafa/lsix/viu 端到端）、journal 冲击测量、文档化兼容工具；评估 addon-image 0.10.0-beta（Kitty，仅支持 t=d 介质）升级，锁版本+留回退。
- **Phase 1**（本文档）：OSC 触发 + token + 带外窗口化传输 + Blob 播放 + 确认框 + hub 集成。
- **Phase 2**：MSE 流式（开播快、内存低，容器受限）；可选 host ffmpeg remux。
- **Phase 3**：OSC8 file:// 链接点击预览；seek 支持；下载兜底。

## 15. 版本兼容矩阵（滚动升级）

| 组件新旧组合 | 行为 |
|---|---|
| 新浏览器端 + 新 gotty + 新 hub | 完整功能 |
| 新浏览器端 + 旧 hub | hub 网关白名单拒绝 `'6'` 并关闭连接（1008）——**滚动升级必须先升 hub** |
| 新浏览器端 + 旧 gotty（直连） | gotty 忽略未知输入类型 `'6'`，媒体静默不可用，终端不受影响 |
| 旧浏览器端 + 新服务端 | 无触发捕获，功能不启用，无影响 |
| 旧 gotty 无 token/helper | 用户无 `gotty-play` 命令、无 `GOTTY_MEDIA_TOKEN`，触发链路天然不成立 |

部署顺序要求：**hub 先于 gotty 升级，gotty 先于/随浏览器端（terminal-core tarball）升级**。

## 16. 明确不做

- 不做服务端 PTY 输出扫描（trzsz 式浏览器侧检测已验证为正确架构）。
- 不做带内传输（转义成本、journal 污染、vt 空转——见 trzsz 对比分析）。
- 不做浏览器端文件管理器面板。
- 不做终端协议内视频流（带宽/历史爆炸，产品否决）。
- v1 不做 ssh 远端媒体播放（正确报错；未来可走 trzsz 带内兜底，独立项目）。
