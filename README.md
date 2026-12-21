<h4 align="right"><a href="README_EN.md">English</a> | <strong>简体中文</strong></h4>

<p align="center">
  <img src="resources/icon.svg" alt="GoTTY icon" width="72" height="72">
</p>

<h1 align="center">GoTTY</h1>

<p align="center"><strong>把本地命令或 Shell 安全发布成可访问、可分享、可自动化控制的 Web 终端。</strong></p>

<p align="center">
  <img alt="Go" src="https://img.shields.io/badge/Go-1.26-00add8?style=flat-square&logo=go">
  <img alt="Terminal" src="https://img.shields.io/badge/xterm.js-6.x-111827?style=flat-square">
  <img alt="Protocol" src="https://img.shields.io/badge/HTTP%20%2F%20WebSocket-terminal-2563eb?style=flat-square">
  <img alt="Share" src="https://img.shields.io/badge/share-http--tunnel-16a34a?style=flat-square">
  <img alt="License" src="https://img.shields.io/badge/license-MIT-blue?style=flat-square">
</p>

GoTTY 是一个单二进制 Web 终端服务。它启动一个本地命令，通过 PTY 连接该命令，并把终端画面、输入、文件传输、REST API、分享管理等能力暴露给浏览器。

本仓库基于 [sorenisanerd/gotty](https://github.com/sorenisanerd/gotty) 和原始 [yudai/gotty](https://github.com/yudai/gotty) 演进，当前重点是稳定的远程终端、可恢复连接、浏览器内管理、HTTP tunnel 分享和自动化控制接口。

典型链路：

```text
browser
  -> HTTP / WebSocket
  -> gotty
  -> PTY
  -> local command / shell
```

公网分享链路：

```text
https://gotty-<suffix>.httptunnel.top
  -> http-tunnel server
  -> persistent WebSocket tunnel
  -> http-tunnel-client
  -> http://localhost:<gotty-port>
  -> gotty
```

项目只实现 HTTP / WebSocket 层面的 Web 终端和分享，不实现原始 TCP 穿透、SSH 反向转发、多用户/团队权限系统或容器编排平台。

## 接入 GoTTY Hub

启动时指定 `--hub-url` 即可自动接入。用户名默认为 `admin`，显示名默认为 GoTTY 的实际监听端口。下面的第一条命令会在 `admin` 名下注册 `2222`，第二条命令指定账号和显示名。

```bash
gotty -w -p 2222 --hub-url https://hub.example.com bash
gotty -w -p 2222 --hub-url https://hub.example.com --hub-user alice --hub-name dev bash
```

也可启动 `gotty -w bash` 后点击右上角“接入 Hub”。只需填写 Hub 根地址，可修改预填的用户名和显示名。用户名必须已存在，设备注册无需提供 Hub 密码。请确认目标账号可信，尤其是在允许写入的终端上。

同一账号下，名字去除首尾空白后按 ASCII 大小写不敏感匹配。在线同名会拒绝注册。新版 Hub 允许新设备复用离线实例的名字，例如新设备使用 `2222`，旧设备改为 `2222 [随机后缀]`。两台设备的身份、凭据和授权相互独立。旧设备重新连接后使用带后缀的名字。该规则仅适用于新注册，手动改名仍要求名字唯一。

### 启动配置

以下选项在 **GoTTY 端** 设置。每项按命令行、环境变量、配置文件的顺序取值，前者优先。

| 命令行 | 环境变量 | 配置文件 | 省略时的行为 |
| --- | --- | --- | --- |
| `--hub-url` | `GOTTY_HUB_URL` | `hub_url` | 沿用已保存的绑定和暂停状态 |
| `--hub-user` | `GOTTY_HUB_USER` | `hub_user` | `admin` |
| `--hub-name` | `GOTTY_HUB_NAME` | `hub_name` | 实际监听端口，`-p 0` 时使用分配到的端口 |

自动接入只需在 GoTTY 配置文件中添加一行。

```hcl
hub_url = "https://hub.example.com"
```

地址只包含协议、主机和可选端口，例如 `http://192.168.1.10:8088`。不要添加路径、账号信息、查询参数或片段。设置用户名或显示名时必须同时配置地址。`--hub-disabled` 与已配置的 Hub 地址冲突。

**重启与重试**

配置地址后，每次启动都会尝试接入，包括之前手动断开的目标。若要让断开状态在重启后继续生效，请移除三项启动配置。网络异常时 GoTTY 在后台重试，本地终端仍可用。若提示用户名不存在或名字已占用，请核对账号与实例状态，在面板中修改后重试。

### 绑定与连接管理

Hub 默认开启，可用 `--hub-disabled` 关闭（环境变量 `GOTTY_HUB_DISABLED=true` 或配置 `hub_disabled = true`）；`--permit-write` 仍控制远程终端是否可写，观察者始终只读。

绑定及设备凭据按监听地址、端口和基路径分别保存在权限 `0600` 的 `~/.gotty/hub/<标识>.json`；若 `~/.gotty` 是已有配置文件，则使用 `~/.gotty-hub-bindings/<标识>.json`。重启保持同一身份，可通过 `--hub-state-file` 固定文件路径；同一文件被另一个进程占用时，在启动用户命令前报错。旧 `~/.gotty/hub.json` / `~/.gotty-hub.json` 会保留且不自动复用：先核对其 instance_id 属于哪个实例，只给该实例显式指定旧文件；其他实例独立接入，避免再次顶替。已有 GoTTY 密码时自动复用登录态；无密码且启用 Hub 时，主站访问者可以配置绑定，公开分享页面不能查看或管理 Hub 配置。成功后显示绿色“接入 Hub 地址 成功”提示，输入框变为只读；“编辑”可修改配置和显示名字，“重新接入”复用原实例身份，“断开”立即停止隧道并持久保留配置，没有配置 `--hub-url` 时重启也会保持断开。修改 Hub 地址或用户名失败时保留原绑定；跨 Hub 切换后原 Hub 中的记录保持离线，可在原 Hub 解绑。设备请求失败可直接重试，不需要验证码、Hub 密码或额外管理令牌。

GoTTY 默认支持 HTTP 和 HTTPS Hub，分别主动通过 WS 或 WSS 连接，终端直接复用本地 PTY 会话；Hub 连接不代理本地 HTTP 地址。Hub 与 GoTTY 使用相同的 Nord 默认主题、内置 DejaVu Sans Mono 字体、14px 默认字号和显示偏好翻译，远程字号、光标和回滚行数经专用终端通道传递。Hub 通过“设置 → 终端设置”统一管理当前账号的主题、字号和字体，终端右侧提供连接数、刷新、清屏、原生文件上传、重启和实例设置；重启与分享管理仅实例所有者可用，观察者保持只读。状态点在本地页面和 Hub 间同步：红色为正在查看、黄色为未查看时有新输出、绿色为输出已停止但尚未查看、灰色为无未读输出。可用 `--hub-allow-http=false` 仅允许 HTTPS Hub。

## 特性

- 将任意本地命令发布成 Web 终端，例如 `bash`、`top`、`vim`、`python`、运维脚本或交互式 CLI。
- 默认只读，显式使用 `--permit-write` / `-w` 后才允许浏览器向 PTY 写入输入。
- 多浏览器客户端共享同一个终端会话，右上角显示连接数，并支持最大连接数限制。
- xterm.js 前端，支持 WebGL 渲染、链接识别、Unicode、响应式尺寸和移动端恢复。
- 内置显示设置面板：默认 Nord 主题和内置 DejaVu Sans Mono 字体，支持运行时切换主题、字号和字体并保存到 localStorage；提供 Paper 柔和米色主题（背景 `#f5f5d5`），配套浅底 ANSI 调色板；其他开源字体从本站按需下载，字体数据缓存到浏览器供刷新后复用。
- 支持选中文本自动复制到剪贴板，复制成功后显示浏览器内通知。
- [文件浏览与快速预览](#文件浏览与快速预览)支持查看图片、播放音视频和下载文件。另有上传按钮和 ZMODEM 传输通道。
- 支持刷新/断线后的自动重连和基于 offset 的终端输出 replay，避免刷新后丢失最近输出。
- 支持动态 resize 策略：固定尺寸、leader 客户端、median 多客户端中位数，并可配置最小/最大行列。
- 支持 Basic Auth、TLS、TLS client auth、随机 URL、WebSocket Origin 校验和自定义 favicon。
- 内置 REST API：模拟输入、执行命令、SSE 流式执行、读取输出行、查询终端状态。
- API 执行期间会用终端状态机阻塞普通用户输入，避免自动化命令和人工输入互相打断。
- 支持可选 ASR 语音输入代理，把浏览器语音输入转发给 sherpa-onnx streaming server。
- 右上角提供 Web restart 按钮，支持 `exec`、`fork`、`exit`、`disabled` 等服务端重启模式。
- 默认启用 Share Manager，使用 `http-tunnel-client` 创建公网 HTTPS 子域名分享。
- Share 支持自定义 target、子域名后缀、分钟/小时/天过期时间、只读模式、免密模式和自定义密码模式。
- Share 记录按 gotty 实例隔离，重启后可恢复未过期 active share，避免多个 gotty 进程互相接管历史。
- 发布构建可内嵌对应架构的 `http-tunnel-client`；运行时优先使用 `/usr/local/bin/http-tunnel-client`，不存在时解压内嵌版本。

## 快速开始

Linux amd64 安装：

```bash
wget https://github.com/Xiechengqi/gotty/releases/download/latest/gotty-linux-amd64 -O /usr/local/bin/gotty && chmod +x /usr/local/bin/gotty
```

Linux arm64 安装：

```bash
wget https://github.com/Xiechengqi/gotty/releases/download/latest/gotty-linux-arm64 -O /usr/local/bin/gotty && chmod +x /usr/local/bin/gotty
```

只读发布一个命令：

```bash
gotty top
```

发布可交互 Shell：

```bash
gotty -w bash
```

默认进入 `$HOME`。要在当前项目打开 Shell，请使用 `gotty -w --work-dir . bash`。详见[初始工作目录](#初始工作目录)。颜色、路径长度和 Git 状态可在[交互式提示符](#交互式提示符)中配置。

指定监听端口：

```bash
gotty -w -p 9000 bash
```

加 Basic Auth：

```bash
gotty -w -p 9000 -c user:pass bash
```

浏览器打开：

```text
http://localhost:8080
```

常用安全组合：

```bash
gotty \
  --permit-write \
  --credential user:pass \
  --random-url \
  --max-connection 3 \
  bash
```

`--credential` 会启用 Basic Auth。生产环境公开访问时建议至少使用认证、HTTPS 或受控内网入口。

## 终端主目录与 Bash 启动

默认情况下，GoTTY 为所有终端命令设置运行账号在系统中登记的主目录作为 `HOME`。例如，iVNC 为应用分配了单独的 `HOME`，但 GoTTY 以 root 运行时，终端仍会使用该账号的主目录（通常为 `/root`）。查询不到账号主目录时，终端沿用父进程的 `HOME`。GoTTY 自身的配置文件和 Hub 状态文件位置保持不变。

| 目的 | 启动命令 |
| --- | --- |
| 使用账号主目录，在项目中启动登录式 Bash | `gotty -w --work-dir /data/projects bash` |
| 指定已有的主目录 | `gotty -w --home-dir /home/alice bash` |
| 保留启动器的 HOME 和原来的非登录模式 | `gotty -w --home-dir inherit --login-shell=false bash` |

**升级时请检查启动器的隔离设置。** 如果应用依赖自身的 `HOME`，请显式设置 `--home-dir inherit`。指定目录不会切换系统账号。Shell 会以 GoTTY 运行账号的权限执行启动文件，请仅使用可信目录。

直接运行 `bash` 或 `bash -i` 时，GoTTY 默认启动交互式登录 Shell。Bash 读取 `/etc/profile`，再按顺序读取 `~/.bash_profile`、`~/.bash_login`、`~/.profile` 中第一个可读的文件。要加载 `~/.bashrc`，请确认该登录文件已包含类似以下的逻辑，避免重复加载。

```sh
if [ -n "$BASH_VERSION" ] && [ -r "$HOME/.bashrc" ]; then
    . "$HOME/.bashrc"
fi
```

启动文件可以自行更改 `HOME` 和当前目录。可在终端执行 `shopt login_shell`、`echo "$HOME"` 和 `pwd` 核对结果。`bash -c`、脚本、带其他选项的 Bash 和其他命令保留原始参数。

`--home-dir` 和 `--login-shell` 也可通过 `GOTTY_HOME_DIR`、`GOTTY_LOGIN_SHELL` 或配置文件中的 `home_dir`、`login_shell` 设置。命令行优先于环境变量，环境变量优先于配置文件。

## 交互式提示符

直接运行 `gotty -w bash` 即可使用默认的 `auto` 模式。GoTTY 会将识别到的常见 Bash 默认提示符换成紧凑的彩色提示符，保留无法识别的自定义 PS1。默认隐藏主机名，主目录显示为 `~`，深层路径只保留最后两级目录。可用 `pwd` 查看完整路径。

| 样式 | root 在 `/data/projects/gotty` 下的显示效果 |
| --- | --- |
| `compact` | `root  …/projects/gotty  ❯` |
| `classic` | `root:…/projects/gotty#` |
| `minimal` | `gotty #` |
| `multiline` | 首行 `╭─ root  …/projects/gotty`，下一行 `╰─ ❯` |

### 显示 Git 状态

Git 信息默认关闭。要获得下图中的效果，请确认终端能找到 `git` 命令，然后在可信的 Git 仓库中运行以下命令。

```sh
gotty -w --work-dir . --prompt-style compact --prompt-git --prompt-git-dirty bash
```

![GoTTY 显示 main 分支、工作区变更和退出码 1](docs/prompt.png)

图中 `git:main*` 表示当前在 `main` 分支，且存在本地变更。红色的 `✗ 1` 表示上一条命令 `false` 返回了退出码 1。下一条命令成功后，该标记会消失。

### 提示符配置

启动选项放在 Shell 名称之前。命令行优先于环境变量，环境变量优先于[配置文件](#配置文件)。新配置在新启动的 Shell 中生效，重连已有会话会保留原来的提示符。

| 命令行 | 配置文件 | 环境变量 | 默认值 | 说明 |
| --- | --- | --- | --- | --- |
| `--prompt-style` | `prompt_style` | `GOTTY_PROMPT_STYLE` | `auto` | 可选 `auto`、`compact`、`classic`、`minimal`、`multiline`、`off` |
| `--prompt-path-depth` | `prompt_path_depth` | `GOTTY_PROMPT_PATH_DEPTH` | `2` | 保留末尾目录层数。设为 0 取消层数限制 |
| `--prompt-user` | `prompt_user` | `GOTTY_PROMPT_USER` | `true` | 显示用户名，root 用红色 |
| `--prompt-host` | `prompt_host` | `GOTTY_PROMPT_HOST` | `false` | 显示短主机名 |
| `--prompt-git` | `prompt_git` | `GOTTY_PROMPT_GIT` | `false` | 显示分支名或游离 HEAD 的短提交号 |
| `--prompt-git-dirty` | `prompt_git_dirty` | `GOTTY_PROMPT_GIT_DIRTY` | `false` | 启用 Git 后，用 `*` 标记工作区变化 |
| `--prompt-status` | `prompt_status` | `GOTTY_PROMPT_STATUS` | `true` | 显示上一条命令的非零退出码 |
| `--prompt-adaptive` | `prompt_adaptive` | `GOTTY_PROMPT_ADAPTIVE` | `true` | 根据共享 PTY 的列数缩短提示符 |
| `--prompt-palette` | `prompt_palette` | `GOTTY_PROMPT_PALETTE` | `theme` | 可选 `theme`、`warm`、`plain`。设置 `NO_COLOR` 可关闭颜色 |
| `--prompt-template` | `prompt_template` | `GOTTY_PROMPT_TEMPLATE` | `""` | 使用单行文本模板覆盖布局，最多 512 字节 |

模板支持 `{user}`、`{host}`、`{path}`、`{git}`、`{status}`、`{symbol}`。GoTTY 按文本替换占位符，隐藏字段替换为空，固定标点保留。

```sh
gotty -w --prompt-style compact --prompt-template '[{path}] {symbol}' bash
gotty -w --prompt-style compact --prompt-path-depth=0 --prompt-adaptive=false bash
gotty -w --prompt-style off bash
```

### 常见问题

- **仍然显示原来的 PS1**。可显式指定 `compact` 覆盖自定义提示符，Zsh 和 Fish 也需要显式选择样式。请直接启动 Shell，不带参数或仅带 `-i`。脚本、带 URL 附加参数的会话、SSH 和 tmux 会跳过提示符定制。
- **设为 0 后路径仍然缩短**。`--prompt-path-depth=0` 只取消目录层数限制。要保留所有目录层级，请参考上面的第二条命令，同时关闭自适应。主目录仍显示为 `~`。
- **部分字段没有显示**。可在 Bash 中执行 `echo "$COLUMNS"` 查看共享 PTY 列数。自适应布局以终端宽度的 45% 为目标。少于 120 列时跳过变更检查，少于 80 列时隐藏 Git 且路径只显示当前目录名，少于 50 列时再隐藏用户和主机名。`minimal` 始终隐藏 Git、用户名和主机名。
- **提示符刷新较慢**。每次刷新会调用 GoTTY 可执行文件，可选的 Git 查询共享 200 毫秒超时。在大仓库中可设置 `--prompt-git-dirty=false` 跳过 `git status`，同时保留分支名。

**Bash 启动时序**会发生变化。GoTTY 在首个提示符前通过一次性钩子加载启动文件。登录模式保留 `login_shell` 并按上文顺序加载 profile，非登录模式加载可读的 `/etc/bash.bashrc` 和 `~/.bashrc`，随后加载历史记录。启动文件定义的 `PROMPT_COMMAND` 会在第一条命令执行后首次运行。即使自动模式保留自定义 PS1，也有此时序差异。关闭 Bash 的 `promptvars` 后动态提示符不生效。使用 `--prompt-style off` 可恢复原生启动和提示符行为。

## 初始工作目录

`--work-dir` 指定所有终端命令的初始目录。它不会更改终端的 `HOME`。例如，在 `/opt/gotty` 下启动 GoTTY，且 `HOME=/home/alice`，以下命令会得到不同的初始目录。

| 启动命令 | 初始 `pwd` | 执行 `cd` 后的目录 |
| --- | --- | --- |
| `gotty -w bash` | `/home/alice` | `/home/alice` |
| `gotty -w --work-dir /data/projects bash` | `/data/projects` | `/home/alice` |
| `gotty -w --work-dir . bash` | `/opt/gotty` | `/home/alice` |
| `gotty -w --work-dir ./src bash` | `/opt/gotty/src` | `/home/alice` |

**配置优先级**从高到低为命令行 `--work-dir`、环境变量 `GOTTY_WORK_DIR`、配置文件中的 `work_dir`。未配置或生效值为空时使用 `$HOME`，若 `HOME` 也为空则使用 GoTTY 启动目录。

- 相对路径以 GoTTY 启动目录为基准。配置文件中的 `work_dir = "~/projects"` 使用终端的 `HOME` 展开。未设置 `HOME` 时，请改用绝对路径或 `.`。
- 目录必须存在且运行账号有权进入。路径无效时启动失败，GoTTY 不会创建目录。
- 重新连接已有终端会保留当前目录。重启终端进程会回到初始目录。
- `--file-browser-root` 单独控制文件浏览范围。Docker 使用容器内的路径和 `HOME`，访问宿主机目录需要显式挂载。

**升级提示**

脚本和其他 CLI 也默认从 `$HOME` 启动。若脚本依赖当前项目中的相对路径，请使用 `gotty --work-dir . ./run.sh`。使用 systemd 时，`--work-dir .` 会沿用服务的 `WorkingDirectory`。

## 文件浏览与快速预览

运行以下命令。打开 GoTTY 页面，点击右上角的**文件夹**。直连和 Hub 均支持这个入口，无需修改 `.bashrc`。

```sh
gotty --address 127.0.0.1 -w bash
```

| 操作 | 使用方法 |
| --- | --- |
| 定位目录 | 列表视图下单击目录展开文件树，点击行末箭头进入目录。终端执行 `cd` 后，点击侧栏「终端目录」重新定位。筛选框只搜索已加载的条目。 |
| 连续预览 | 单击文件，上下键切换。空格或双击进入 Quick Look，Esc 返回。手机上点左上角返回文件列表。 |
| 查看图片 | 滚轮或双指缩放，拖动平移。大图显示缩略图时，点 **Load original** 加载原图。 |
| 查看其他文件 | 浏览器可播放支持的音视频、显示 PDF。还支持文本、源码、Markdown、ZIP/TAR 目录预览和文件下载。 |

工具栏可切换图标、列表、分栏和画廊。分栏中单击目录进入，列表中单击目录展开文件树。黄色按钮最小化后，再点终端右上角的文件夹即可恢复。右键或打开「操作」菜单可收藏目录、复制路径，或在终端填入带引号的 `cd` 命令，按回车后才执行。收藏和最近目录保存在当前浏览器标签页中。

支持 ⌘1–4 切换视图、⌘↑ 返回上级、⌘↓ 打开、⌘⇧G 前往目录、⌘⇧. 切换隐藏文件、⌘F 筛选、⌘I 查看简介。其他平台可以用 Ctrl 代替 ⌘。部分组合键可能被浏览器保留。

**可写会话默认允许文件写入和删除。** 可新建目录、上传文件，在 Linux 和 macOS 上还可改名、移动。删除需确认，仅限文件和空目录，永久生效。上传单文件最多 512 MiB，不覆盖已有文件。默认根目录为 `/`，Hub 所有者和操作者可在 GoTTY 服务账号权限范围内修改或删除系统文件。建议用 `--file-browser-root` 限定目录。可用 `--file-browser-delete=false` 单独关闭删除，或用 `--file-browser-write=false` 关闭文件浏览器的所有写操作。

**可写会话默认开启文件浏览，根目录为 `/`。** 使用 `--file-browser=false` 可关闭文件夹入口。若只需访问一个项目，可添加 `--file-browser-root "$PWD"`，或使用以下顶层配置限制目录。

```hcl
permit_write = true
file_browser_root = "/path/to/project"
```

- 浏览器显示 GoTTY 主机上的文件，每次打开都从浏览根目录开始。点击侧栏「终端目录」可切换到终端工作目录，无法定位或超出范围时回到根目录。嵌套 SSH 和 tmux 内的路径可能不同。
- 只允许可信用户访问。默认范围包括 GoTTY 服务账号可读取的系统文件，即使启动的是受限命令也一样。Hub 所有者和操作者可读取范围内的文件，包括隐藏文件。观察者、只读连接和公开分享页面没有入口。浏览根目录不会限制 shell 或现有上传功能。
- 直连和新版 Hub 支持音视频 HTTP Range 播放。旧版设备、非流式 Hub 下载及 PDF 仍有 512 MiB 的 Blob 限制。缺少按钮时，检查实例启动参数、账号角色以及 Hub 是否包含 `@gotty/terminal-core` 0.14.0 或兼容版本。

可选的 `gotty-play` 命令仍可从 shell 发起预览，浏览器会先要求确认。其开关和大小限制独立于文件浏览器。详见[文件访问、传输协议与故障排查](docs/MEDIA_DESIGN.md)。

## Share Manager

GoTTY 默认启用分享管理：

```bash
gotty -w -p 8080 bash
```

打开页面后点击右上角连接数按钮，进入 Share Manager。默认 target 会填入：

```text
localhost:<gotty实际监听端口>
```

创建 share 后会得到类似地址：

```text
https://gotty-abcxyz.httptunnel.top
```

创建参数：

- `Target`：要暴露的本地 HTTP 服务，默认是当前 gotty，例如 `localhost:8080`。
- `Subdomain suffix`：用户自定义后缀；实际子域名固定使用 `gotty-<suffix>`。留空时自动生成 6 位小写字母。
- `Expiry`：正整数，单位支持 minutes、hours、days；留空表示永不过期。
- `Read only`：打开 share URL 后只能查看终端，不能输入、上传、清历史、重启或继续管理 share。
- `Passwordless`：打开 share URL 不需要 gotty 原始密码。
- `Custom password`：打开 share URL 只需要输入分享密码，不需要用户名。

相关配置：

```bash
gotty \
  --share-enabled \
  --share-server-url https://httptunnel.top \
  --share-max-active 3 \
  --share-runtime-dir ~/.gotty-http-tunnel \
  --share-registry-file ~/.gotty-shares.json \
  -w bash
```

Share 只支持 HTTP / WebSocket 服务，不支持原始 TCP 穿透。http-tunnel server 默认是 `https://httptunnel.top`。

## REST API

API 默认关闭。启用后使用 Bearer token 认证；token 为 `--credential` 的值，未设置 credential 时默认是 `user:pass`。

```bash
gotty --enable-api --permit-write --credential user:pass bash
```

常用接口：

| 方法 | 路径 | 作用 |
| --- | --- | --- |
| `POST` | `/api/v1/input` | 写入文本、单键或 Ctrl 组合键 |
| `POST` | `/api/v1/exec` | 执行命令并返回 JSON 结果 |
| `POST` | `/api/v1/exec/stream` | 通过 SSE 流式返回执行事件 |
| `GET` | `/api/v1/output/lines?n=50` | 读取最近输出行，可用 `strip_ansi=true` 去除 ANSI |
| `GET` | `/api/v1/status` | 查询终端状态、连接数和当前尺寸 |

示例：

```bash
curl -H 'Authorization: Bearer user:pass' \
  http://127.0.0.1:8080/api/v1/status
```

写入文本：

```bash
curl -X POST \
  -H 'Authorization: Bearer user:pass' \
  -H 'Content-Type: application/json' \
  -d '{"type":"text","data":"echo hello\n"}' \
  http://127.0.0.1:8080/api/v1/input
```

执行命令：

```bash
curl -X POST \
  -H 'Authorization: Bearer user:pass' \
  -H 'Content-Type: application/json' \
  -d '{"command":"pwd","timeout":10}' \
  http://127.0.0.1:8080/api/v1/exec
```

## 配置文件

默认配置路径是 `~/.gotty`；如果它是目录（例如启用 Hub 后），则读取 `~/.gotty/config`，文件不存在时使用默认值。也可以用 `--config` 或 `GOTTY_CONFIG` 指定其他配置文件。命令行 flag 对应环境变量采用 `GOTTY_` 前缀，例如 `--permit-write` 对应 `GOTTY_PERMIT_WRITE`。

示例：

```hcl
address = "0.0.0.0"
port = "8080"
home_dir = ""
login_shell = true
work_dir = ""
prompt_style = "auto"
prompt_path_depth = 2
permit_write = true
enable_basic_auth = true
credential = "user:pass"
enable_reconnect = true
history_replay_bytes = 524288
history_lines = 5000
resize_policy = "adaptive"
leader_grace_ms = 5000
restart_mode = "exec"

preferences {
  theme = "nord"
  font_family = "'Source Code Pro', monospace"
  font_size = 14
  cursor_style = "block"
  cursor_blink = true
  scrollback_lines = 5000
}
```

多客户端共用一套终端网格，默认自动优先可见桌面端；手机先连接后，电脑能够自动恢复大网格，手机刷新不会缩小正在使用的桌面终端。隐藏控制端会让权，刷新保留 5 秒宽限；显式配置的 leader/fixed/median 保持兼容。刷新通过服务端状态快照恢复保留历史和 Vim 屏幕。策略、尺寸诊断及保留上限见 [终端恢复说明](docs/terminal-recovery.md)。

## 关键配置

| 领域 | 配置 |
| --- | --- |
| 监听入口 | `address`、`port`、`path`、`random-url`、`random-url-length` |
| 写入和连接 | `permit-write`、`max-connection`、`once`、`timeout`、`permit-arguments`、`pass-headers` |
| 安全 | `credential`、`tls`、`tls-crt`、`tls-key`、`tls-ca-crt`、`ws-origin` |
| 重连和回放 | `reconnect`、`reconnect-time`、`history-lines`、`history-replay-bytes`、`ping-interval` |
| 终端尺寸 | `width`、`height`、`resize-policy`、`min-cols`、`max-cols`、`min-rows`、`max-rows`、`leader-select`、`leader-switch`、`leader-grace-ms` |
| 显示偏好 | `preferences.theme`、`font_size`、`font_family`、`cursor_style`、`scrollback_lines`、`alt_is_meta` |
| API | `enable-api`、`api-probe-timeout`、`api-user-idle-ms`、`api-exec-timeout` |
| 文件浏览与可选媒体命令 | `file-browser`, `file-browser-root`, `file-browser-write`, `file-browser-delete`, `media-enabled`, `media-max-size`, `print-media-helper` |
| ASR | `enable-asr`、`asr-backend`、`asr-hold-ms`、`asr-hotkey` |
| Web 重启 | `restart-mode` |
| 分享 | `share-enabled`、`share-server-url`、`share-client-path`、`share-runtime-dir`、`share-registry-file`、`share-instance-id`、`share-restore-active`、`share-max-active` |
| Hub 接入 | `hub-url`、`hub-user`、`hub-name`、`hub-disabled`、`hub-state-file`、`hub-allow-http` |
| 交互式提示符 | [`prompt-*`](#交互式提示符) |
| 命令进程 | [`home-dir`、`login-shell`](#终端主目录与-bash-启动)、[`work-dir`](#初始工作目录)、`close-signal`、`close-timeout` |

## 构建

开发构建需要 Go、Node.js、npm 和 GNU Make。前端构建产物会写入 `bindata/static/`，Go binary 会嵌入这些资源。

```bash
cd js
npm install
cd ..
make
```

开发模式：

```bash
DEV=1 make
```

发布工作流会为 Linux amd64 / arm64 下载对应的 `http-tunnel-client`，放入 `server/http_tunnel_client_bin/http-tunnel-client`，再嵌入 gotty binary。

## 本地验证

开发或发布前建议执行：

```bash
go test ./...
go build ./...
cd js && npx tsc --noEmit
cd js && npx webpack --mode=production
git diff --check
```

基础 smoke：

```bash
gotty -w -p 8080 bash
curl http://127.0.0.1:8080/config.js
curl -H 'Authorization: Bearer user:pass' http://127.0.0.1:8080/api/v1/status
```

## 文件和运行态

| 路径 | 用途 |
| --- | --- |
| `~/.gotty` / `~/.gotty/config` | 默认 HCL 配置文件；前者为目录时使用后者 |
| `~/.gotty/hub/<标识>.json` | 按监听配置隔离的 Hub 身份；`~/.gotty` 为文件时使用 `~/.gotty-hub-bindings/<标识>.json`；可用 `--hub-state-file` 固定路径 |
| `~/.gotty-http-tunnel` | Share Manager 的 http-tunnel-client 运行态目录 |
| `~/.gotty-shares.json` | share 历史、状态、owner 和访问模式记录 |
| `bindata/static/` | 嵌入 gotty binary 的前端静态资源 |
| `server/http_tunnel_client_bin/` | 发布构建时内嵌 http-tunnel-client 的位置 |

## 安全说明

- `--permit-write` 会允许浏览器控制你的 PTY，请只在可信网络或认证保护下开启。
- `--credential` 使用 Basic Auth，也会作为 REST API Bearer token；公开 API 时请设置强密码。
- Share 的 `Passwordless` 会绕过 gotty 原始密码；拿到非只读 share URL 的访问者可以按当前策略使用 Share Manager。
- Share 的自定义密码只保护该 share URL；通过密码后同样不是独立的多用户权限边界。
- 只读 share 会禁用输入、上传、清历史、重启、ASR 和 share 管理。
- 使用 `--pass-headers` 会把 HTTP headers 传给被启动命令的环境变量，请避免把敏感 header 泄露给不可信命令。
- 公开部署建议放在 HTTPS 之后，并设置 `--ws-origin` 限制 WebSocket 来源。

## 项目文件

- [NEWS.md](NEWS.md)：主要变更记录。
- [API_PLAN.md](API_PLAN.md)：REST API 设计背景。
- [LICENSE](LICENSE)：MIT License。

## License

MIT

## 移动端按键与关闭确认

触摸设备打开软键盘时，终端会显示 Esc、Tab、Ctrl、Alt、Shift、方向键、Home/End 和 PgUp/PgDn。修饰键作用于下一次按键；多字符粘贴和输入法提交保留原文。按键栏需要有效写权限，只读分享不会显示。

```hcl
mobile_keys = true
confirm_close = true
```

两个选项默认开启，可用 `--mobile-keys=false` 和 `--confirm-close=false` 关闭。关闭确认仅在 WebSocket 已连接时启用；浏览器通常要求用户先与页面交互，提示文字由浏览器决定。服务重启完成后的主动刷新不会触发确认。

修改字号、字体或恢复保存的显示设置后，终端会重新计算行列。Source Code Pro、JetBrains Mono、Fira Code、DejaVu Sans Mono 和 Cascadia Code 随程序提供，选择后按需从本站加载，字体数据保存到 IndexedDB；刷新后重新注册缓存的字体，无需再次下载。下载失败可重试，浏览器禁止持久存储时仍可加载但无法保证缓存。Monaco 和 Menlo 只使用设备已有字体，不提供下载；`monospace` 始终可用。缓存按浏览器和访问地址隔离，清除站点数据或浏览器回收缓存后会重新下载。

## 反向代理

代理到 GoTTY 的 WebSocket 路径需要支持 HTTP/1.1 Upgrade，并转发 `Upgrade` 和 `Connection` 请求头。浏览器开发者工具中 `ws` 请求应返回 `101 Switching Protocols`；失败时结合状态码和服务端日志排查鉴权、Origin、路径及连接上限，超过连接上限返回 `503`。

默认 Origin 校验要求浏览器 Origin 与 GoTTY 收到的 Host 匹配。保留原始 Host（nginx 可配置 `proxy_set_header Host $http_host;`），或使用精确的 `--ws-origin` 正则配置允许来源。子路径部署时保留路径前缀，并与 `--path` 一致。

## 开发验证与发布

使用 Go 1.26 和 Node.js 24：

```bash
cd js && npm ci && cd ..
make typecheck test-js assets
go vet ./...
go test -race ./...
# 首次运行浏览器测试需安装 Chromium 和系统 lrzsz
cd js && npx playwright install --with-deps chromium && cd ..
make test-e2e
```

前端构建使用 esbuild 转译，类型检查由 TypeScript 7 独立执行，两者都需要通过。提交前端源码或依赖变更时，同时提交 `make assets` 生成的 JS、sourcemap 和许可清单。CI 检查整个 `bindata/static` 目录及 xterm 许可条目。

GitHub Actions 不运行 UI 测试，包括前端组件测试及 Playwright 浏览器测试，也不得新增这类步骤。`make test-js`、`make test-e2e` 仅用于 Actions 之外经授权的隔离测试环境，不得针对正在运行的 GoTTY 实例执行。CI 保留类型检查、资源构建与一致性检查、Go 检查及后端测试。

`./scripts/build-linux.sh` 构建 Linux amd64/arm64，并为每个目标嵌入对应的 `http-tunnel-client`；也可指定单个架构。脚本退出时恢复本地原有嵌入文件。`make cross_compile` 使用相同流程；其余平台可自行使用 Go 构建，但没有配套的内嵌隧道客户端发布产物。

Docker 使用 Node.js 24 在构建平台生成前端，Go 按目标架构编译，运行镜像固定为 Alpine 3.24。官方工作流仅发布 Linux amd64/arm64。隧道客户端下载仍跟随其 `latest` 发布，因此完整发布复现还需要固定该外部产物。自动发布及手动发布均先运行统一验证流程。
