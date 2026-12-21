<h4 align="right"><strong>English</strong> | <a href="README.md">简体中文</a></h4>

<p align="center">
  <img src="resources/icon.svg" alt="GoTTY icon" width="72" height="72">
</p>

<h1 align="center">GoTTY</h1>

<p align="center"><strong>Publish a local command or shell as a secure, shareable, automatable web terminal.</strong></p>

<p align="center">
  <img alt="Go" src="https://img.shields.io/badge/Go-1.26-00add8?style=flat-square&logo=go">
  <img alt="Terminal" src="https://img.shields.io/badge/xterm.js-6.x-111827?style=flat-square">
  <img alt="Protocol" src="https://img.shields.io/badge/HTTP%20%2F%20WebSocket-terminal-2563eb?style=flat-square">
  <img alt="Share" src="https://img.shields.io/badge/share-http--tunnel-16a34a?style=flat-square">
  <img alt="License" src="https://img.shields.io/badge/license-MIT-blue?style=flat-square">
</p>

GoTTY is a single-binary web terminal server. It starts a local command, connects to it through a PTY, and exposes terminal output, input, file transfer, REST API automation, and share management to the browser.

This repository evolved from [sorenisanerd/gotty](https://github.com/sorenisanerd/gotty) and the original [yudai/gotty](https://github.com/yudai/gotty). The current focus is reliable remote terminals, resumable browser sessions, browser-side management, HTTP tunnel sharing, and automation APIs.

Typical request path:

```text
browser
  -> HTTP / WebSocket
  -> gotty
  -> PTY
  -> local command / shell
```

Public share path:

```text
https://gotty-<suffix>.httptunnel.top
  -> http-tunnel server
  -> persistent WebSocket tunnel
  -> http-tunnel-client
  -> http://localhost:<gotty-port>
  -> gotty
```

The project implements an HTTP / WebSocket web terminal and sharing flow. It does not implement raw TCP tunneling, SSH reverse forwarding, multi-user/team authorization, or an orchestration platform.

## Connect to GoTTY Hub

Pass `--hub-url` to register on startup. The username defaults to `admin` and the display name defaults to the actual GoTTY listening port. The first example registers `2222` under `admin`. The second sets both fields explicitly.

```bash
gotty -w -p 2222 --hub-url https://hub.example.com bash
gotty -w -p 2222 --hub-url https://hub.example.com --hub-user alice --hub-name dev bash
```

Alternatively, start `gotty -w bash` and open the Hub panel at the top right. Only the Hub root URL is required. You can edit the prefilled username and display name. The account must exist. Registration requires no Hub password, so verify the target account before sharing a writable terminal.

Within one account, Hub trims surrounding whitespace and ignores ASCII case. An online instance blocks duplicate registrations. An updated Hub lets a newly registered device reuse an offline name such as `2222`. The previous device keeps its own ID, credentials and grants and reconnects under a name such as `2222 [random suffix]`. Manual renames still require a unique name.

### Startup configuration

Set these options on the **GoTTY host**. For each setting, command-line flags take precedence over environment variables, which take precedence over the config file.

| Flag | Environment variable | Config key | When omitted |
| --- | --- | --- | --- |
| `--hub-url` | `GOTTY_HUB_URL` | `hub_url` | Respect the saved binding and pause state |
| `--hub-user` | `GOTTY_HUB_USER` | `hub_user` | `admin` |
| `--hub-name` | `GOTTY_HUB_NAME` | `hub_name` | Actual listening port, including the assigned port for `-p 0` |

A single line in the GoTTY configuration file enables automatic connection.

```hcl
hub_url = "https://hub.example.com"
```

Use only a scheme, host and optional port, such as `http://192.168.1.10:8088`. Omit paths, credentials, query strings and fragments. Setting a username or display name requires a URL. A configured URL conflicts with `--hub-disabled`.

**Restarts and retries**

With a URL configured, each startup requests a connection even after a manual disconnect. Remove all three settings to keep a paused connection paused across restarts. GoTTY retries network failures in the background while the local terminal remains available. If the account is missing or the name is taken, check the account and device status, edit the panel and retry.

## Features

- Publish any local command as a web terminal: `bash`, `top`, `vim`, `python`, operational scripts, or interactive CLIs.
- Read-only by default. Browser input is allowed only when `--permit-write` / `-w` is enabled.
- Multiple browser clients share the same terminal session, with a connection counter and optional connection limit.
- xterm.js frontend with WebGL rendering, link detection, Unicode support, responsive sizing, and mobile recovery behavior.
- Built-in display panel: Nord and bundled Source Code Pro by default, with runtime theme, text size, and font choices persisted to localStorage. Paper offers a soft beige background (`#f5f5d5`) and a matching light ANSI palette. Additional open-source fonts load from this server on demand and remain cached across reloads.
- Automatically copies selected terminal text to the clipboard and shows a browser notification after success.
- [File browser and Quick Look](#file-browser-and-quick-look) for images, audio, video and downloads, alongside uploads and ZMODEM transfers.
- Automatic reconnect and offset-based terminal output replay after refresh or disconnect.
- Dynamic resize policies: fixed size, leader client, or median of multiple clients, with configurable bounds.
- Basic Auth, TLS, TLS client auth, random URL, WebSocket Origin checks, and custom favicon support.
- Built-in REST API for simulated input, command execution, SSE streaming execution, output lines, and terminal status.
- API execution uses a terminal state machine to block normal user input while automation is running.
- Optional ASR voice-input proxy for sherpa-onnx streaming server.
- Web restart button with `exec`, `fork`, `exit`, and `disabled` server restart modes.
- Share Manager is enabled by default and creates public HTTPS subdomain shares through `http-tunnel-client`.
- Shares support custom targets, subdomain suffixes, minute/hour/day expiration, read-only mode, passwordless mode, and custom password mode.
- Share records are isolated by gotty instance and can restore unexpired active shares after gotty restarts.
- Release builds can embed the matching `http-tunnel-client`; runtime prefers `/usr/local/bin/http-tunnel-client` and falls back to the embedded payload.

## Quick Start

Install on Linux amd64:

```bash
wget https://github.com/Xiechengqi/gotty/releases/download/latest/gotty-linux-amd64 -O /usr/local/bin/gotty && chmod +x /usr/local/bin/gotty
```

Install on Linux arm64:

```bash
wget https://github.com/Xiechengqi/gotty/releases/download/latest/gotty-linux-arm64 -O /usr/local/bin/gotty && chmod +x /usr/local/bin/gotty
```

Publish a read-only command:

```bash
gotty top
```

Publish an interactive shell:

```bash
gotty -w bash
```

The shell starts in `$HOME` by default. To start in the current project, run `gotty -w --work-dir . bash`. See [Initial working directory](#initial-working-directory). See [Interactive prompt](#interactive-prompt) for colors, path length and Git status.

Use a custom port:

```bash
gotty -w -p 9000 bash
```

Add Basic Auth:

```bash
gotty -w -p 9000 -c user:pass bash
```

Open in a browser:

```text
http://localhost:8080
```

A common secured setup:

```bash
gotty \
  --permit-write \
  --credential user:pass \
  --random-url \
  --max-connection 3 \
  bash
```

`--credential` enables Basic Auth. For public access, use authentication, HTTPS, or a controlled private entry point.

## Terminal home and Bash startup

By default, GoTTY sets `HOME` for all terminal commands to the home directory registered for the system account running GoTTY. For example, when iVNC assigns a separate application home to a service running as root, the terminal uses root’s account home (usually `/root`). If the account lookup cannot provide a home, GoTTY inherits the launcher’s `HOME`. GoTTY config and Hub state files stay in their existing locations.

| Goal | Command |
| --- | --- |
| Start a login Bash in a project with the account home | `gotty -w --work-dir /data/projects bash` |
| Choose an existing home directory | `gotty -w --home-dir /home/alice bash` |
| Keep the launcher’s HOME and previous non-login behavior | `gotty -w --home-dir inherit --login-shell=false bash` |

**Check launcher isolation when upgrading.** Set `--home-dir inherit` explicitly if your application relies on a private `HOME`. Choosing a directory does not switch users. Only use trusted directories because the shell runs startup files with the service account’s privileges.

GoTTY starts plain `bash` and `bash -i` as interactive login shells by default. Bash reads `/etc/profile`, then the first readable file among `~/.bash_profile`, `~/.bash_login` and `~/.profile`, in that order. To load `~/.bashrc`, check the selected profile for a block like this before adding one.

```sh
if [ -n "$BASH_VERSION" ] && [ -r "$HOME/.bashrc" ]; then
    . "$HOME/.bashrc"
fi
```

Startup files can change `HOME` and the current directory. Run `shopt login_shell`, `echo "$HOME"` and `pwd` in the terminal to verify the result. GoTTY preserves the arguments of `bash -c`, scripts, Bash with other options and other commands.

You can also set `--home-dir` and `--login-shell` via `GOTTY_HOME_DIR` and `GOTTY_LOGIN_SHELL`, or via `home_dir` and `login_shell` in the config file. Flags take precedence over environment variables, which take precedence over the config file.

## Interactive prompt

Run `gotty -w bash` to use the default `auto` mode. GoTTY replaces recognized stock Bash prompts with a compact colored prompt and keeps unfamiliar or customized prompts. It hides the hostname, displays home as `~` and keeps the last two directory names on deep paths. Run `pwd` to see the full working directory.

| Style | Example for root in `/data/projects/gotty` |
| --- | --- |
| `compact` | `root  …/projects/gotty  ❯` |
| `classic` | `root:…/projects/gotty#` |
| `minimal` | `gotty #` |
| `multiline` | `╭─ root  …/projects/gotty` followed by `╰─ ❯` on the next line |

### Show Git status

Git information is off by default. To reproduce the example below, run GoTTY from a trusted Git repository with Git on the shell’s `PATH`.

```sh
gotty -w --work-dir . --prompt-style compact --prompt-git --prompt-git-dirty bash
```

![GoTTY showing the main branch, local changes and exit status 1](docs/prompt.png)

Here `git:main*` indicates local changes on `main`. The red `✗ 1` shows that `false` returned 1. A successful command clears the indicator.

### Prompt options

Place flags before the shell name. Command-line flags override environment variables, which override the [configuration file](#configuration). Changes apply to newly started shells. Reconnecting to a running shell keeps its existing prompt.

| Flag | Config key | Environment variable | Default | Effect |
| --- | --- | --- | --- | --- |
| `--prompt-style` | `prompt_style` | `GOTTY_PROMPT_STYLE` | `auto` | Choose `auto`, `compact`, `classic`, `minimal`, `multiline` or `off` |
| `--prompt-path-depth` | `prompt_path_depth` | `GOTTY_PROMPT_PATH_DEPTH` | `2` | Trailing path components. Use 0 for unlimited depth |
| `--prompt-user` | `prompt_user` | `GOTTY_PROMPT_USER` | `true` | Show the user, with root in red |
| `--prompt-host` | `prompt_host` | `GOTTY_PROMPT_HOST` | `false` | Show the short hostname |
| `--prompt-git` | `prompt_git` | `GOTTY_PROMPT_GIT` | `false` | Show branch or abbreviated detached HEAD |
| `--prompt-git-dirty` | `prompt_git_dirty` | `GOTTY_PROMPT_GIT_DIRTY` | `false` | With Git enabled, mark worktree changes with `*` |
| `--prompt-status` | `prompt_status` | `GOTTY_PROMPT_STATUS` | `true` | Show the previous nonzero exit status |
| `--prompt-adaptive` | `prompt_adaptive` | `GOTTY_PROMPT_ADAPTIVE` | `true` | Shorten the prompt to fit the shared PTY width |
| `--prompt-palette` | `prompt_palette` | `GOTTY_PROMPT_PALETTE` | `theme` | Choose `theme`, `warm` or `plain`. Set `NO_COLOR` to disable colors |
| `--prompt-template` | `prompt_template` | `GOTTY_PROMPT_TEMPLATE` | `""` | Override the layout with a single line of up to 512 bytes |

Templates support `{user}`, `{host}`, `{path}`, `{git}`, `{status}` and `{symbol}`. GoTTY inserts values as text. Hidden fields expand to empty strings and literal punctuation stays visible.

```sh
gotty -w --prompt-style compact --prompt-template '[{path}] {symbol}' bash
gotty -w --prompt-style compact --prompt-path-depth=0 --prompt-adaptive=false bash
gotty -w --prompt-style off bash
```

### Troubleshooting

- **Original PS1 still visible?** Use `compact` to override a custom prompt or to opt in with Zsh or Fish. Launch the shell directly with no arguments or just `-i`. Scripts, URL arguments, SSH and tmux bypass customization.
- **Path still shortened?** Depth 0 removes the directory count limit. Also disable adaptive sizing as in the second command above to keep all components. Home still appears as `~`.
- **Missing fields?** Run `echo "$COLUMNS"` in Bash. Adaptive layouts target 45% of the shared PTY width. Below 120 columns GoTTY skips dirty checks. Below 80 it hides Git and shows only the basename. Below 50 it also hides the user and host. Minimal style always omits Git, user and host.
- **Slow prompts?** Each refresh calls the GoTTY executable. Optional Git queries share a 200 ms timeout. Disable `--prompt-git-dirty` with `--prompt-git-dirty=false` to skip `git status` in large repositories while keeping the branch.

**Bash startup** uses a one-time hook before the first prompt. Login mode keeps `login_shell` enabled and sources the profiles above. Non-login mode sources readable `/etc/bash.bashrc` and `~/.bashrc`. History loads afterwards. A profile-defined `PROMPT_COMMAND` first runs after the first command. This timing also applies when auto preserves a custom PS1. Disabling Bash `promptvars` prevents dynamic prompts. Use `--prompt-style off` for native shell startup and prompt handling.

## Initial working directory

`--work-dir` sets the starting directory for every terminal command. It leaves the terminal’s `HOME` unchanged. These examples assume you launch GoTTY from `/opt/gotty` with `HOME=/home/alice`.

| Command | Initial `pwd` | Directory after `cd` |
| --- | --- | --- |
| `gotty -w bash` | `/home/alice` | `/home/alice` |
| `gotty -w --work-dir /data/projects bash` | `/data/projects` | `/home/alice` |
| `gotty -w --work-dir . bash` | `/opt/gotty` | `/home/alice` |
| `gotty -w --work-dir ./src bash` | `/opt/gotty/src` | `/home/alice` |

**Precedence** runs from the `--work-dir` flag to the `GOTTY_WORK_DIR` environment variable to the `work_dir` config setting. An empty or omitted setting defaults to `$HOME`. If `HOME` is also empty, GoTTY uses its launch directory.

- Relative paths resolve from GoTTY’s launch directory. A config entry such as `work_dir = "~/projects"` expands using the terminal’s `HOME`. If `HOME` is unset, use an absolute path or `.`.
- The directory must exist and the service account must be able to enter it. GoTTY reports an error at startup if the path is invalid. It never creates the directory.
- Reconnecting to a running terminal preserves its current directory. Restarting the terminal process restores the initial directory.
- `--file-browser-root` controls file browser access separately. Docker uses paths and `HOME` inside the container. Mount host directories explicitly to access them.

**Upgrade note**

Scripts and other CLI tools also start in `$HOME` by default. If a script relies on relative paths in the current project, run `gotty --work-dir . ./run.sh`. With systemd, `--work-dir .` uses the service’s `WorkingDirectory`.

## File browser and Quick Look

Run the following command. Open GoTTY and click the **folder** at the top right. Both direct and Hub sessions support this without editing `.bashrc`.

```sh
gotty --address 127.0.0.1 -w bash
```

| Task | Controls |
| --- | --- |
| Navigate | In list view, click a folder to expand it or its chevron to enter it. After running `cd`, click **Terminal directory** in the sidebar to follow the terminal directory. Filter searches loaded entries only. |
| Preview | Click a file, use Up/Down to change files and press Space or double-click for Quick Look. Escape goes back. On mobile, tap the back button to return to the list. |
| Inspect images | Zoom with the wheel or pinch, drag to pan and select **Load original** when viewing a thumbnail. |
| Open other files | Play audio or video using browser codecs, view PDFs in the browser, read text, source and Markdown, inspect ZIP/TAR listings or download files. |

Use the toolbar to switch between icons, list, columns and gallery. Click a folder in columns to enter it or in list view to expand its tree. After minimizing, click the terminal folder button to restore the window. Right-click or open Actions to favorite a folder, copy paths or insert a quoted `cd` command for review before pressing Enter. Favorites and recent folders stay in the current browser tab.

Use Command with 1–4 to switch views, ↑ to go up, ↓ to open, Shift-G to go to a folder, Shift-period to show hidden items, F to filter and I for info. Ctrl also works where the browser permits it.

**Writable sessions allow file changes and deletion by default.** Users can create folders and upload files, plus rename and move items on Linux and macOS. Deletion requires confirmation and permanently removes files or empty directories. Uploads are limited to 512 MiB each and cannot overwrite existing files. With the default root `/`, Hub owners and operators can modify or delete system files where the GoTTY service account has permission. Restrict access with `--file-browser-root`. Set `--file-browser-delete=false` to disable deletion alone or `--file-browser-write=false` to disable all file browser writes.

**Writable sessions enable browsing by default, rooted at `/`.** This includes system files readable by the GoTTY service account, even when running a restricted command. Use `--file-browser=false` to hide the folder and disable browsing. To limit access to a project, add `--file-browser-root "$PWD"` or set these top-level options.

```hcl
permit_write = true
file_browser_root = "/path/to/project"
```

- The browser starts at the configured root each time. **Terminal directory** in the sidebar jumps to the terminal working directory if it is inside that root. Nested SSH and tmux sessions may have different working directories.
- Enable this only for trusted writable clients. Hub owners and operators can read files under the root, including hidden files. Observers, read-only clients and public shares cannot browse. The root does not restrict shell commands or existing uploads.
- Direct and updated Hub media players support HTTP ranges. PDF previews, older Hub devices and buffered Hub downloads retain a 512 MiB Blob limit. If the button is missing, check the instance flags, your role and whether Hub includes `@gotty/terminal-core` 0.14.0 or compatible.

The optional `gotty-play` command prompts for browser confirmation. Its enable flag and size limit are independent of the file browser. See [file access, transport and troubleshooting](docs/MEDIA_DESIGN.md) (Chinese).

## Share Manager

Share management is enabled by default:

```bash
gotty -w -p 8080 bash
```

Open the page and click the connection counter in the top-right corner to open Share Manager. The default target is:

```text
localhost:<actual-gotty-listen-port>
```

Creating a share returns a URL like:

```text
https://gotty-abcxyz.httptunnel.top
```

Create options:

- `Target`: local HTTP service to expose. By default this is the current gotty instance, for example `localhost:8080`.
- `Subdomain suffix`: user-defined suffix. The actual subdomain is always `gotty-<suffix>`. Blank values generate a six-letter lowercase suffix.
- `Expiry`: positive integer with minutes, hours, or days. Blank means never expires.
- `Read only`: visitors can only watch the terminal. Input, upload, clear history, restart, and share management are disabled.
- `Passwordless`: visitors can open the share URL without the original gotty password.
- `Custom password`: visitors only enter the share password. No username is required.

Related configuration:

```bash
gotty \
  --share-enabled \
  --share-server-url https://httptunnel.top \
  --share-max-active 3 \
  --share-runtime-dir ~/.gotty-http-tunnel \
  --share-registry-file ~/.gotty-shares.json \
  -w bash
```

Shares support HTTP / WebSocket services only, not raw TCP tunnels. The default http-tunnel server is `https://httptunnel.top`.

## REST API

The API is disabled by default. When enabled, it uses Bearer authentication. The token is `--credential`; if no credential is configured, the default API token is `user:pass`.

```bash
gotty --enable-api --permit-write --credential user:pass bash
```

Common endpoints:

| Method | Path | Purpose |
| --- | --- | --- |
| `POST` | `/api/v1/input` | Write text, keys, or Ctrl combinations |
| `POST` | `/api/v1/exec` | Execute a command and return JSON |
| `POST` | `/api/v1/exec/stream` | Stream execution events through SSE |
| `GET` | `/api/v1/output/lines?n=50` | Read recent output lines; use `strip_ansi=true` to remove ANSI |
| `GET` | `/api/v1/status` | Read terminal state, connection count, and size |

Example:

```bash
curl -H 'Authorization: Bearer user:pass' \
  http://127.0.0.1:8080/api/v1/status
```

Write text:

```bash
curl -X POST \
  -H 'Authorization: Bearer user:pass' \
  -H 'Content-Type: application/json' \
  -d '{"type":"text","data":"echo hello\n"}' \
  http://127.0.0.1:8080/api/v1/input
```

Execute a command:

```bash
curl -X POST \
  -H 'Authorization: Bearer user:pass' \
  -H 'Content-Type: application/json' \
  -d '{"command":"pwd","timeout":10}' \
  http://127.0.0.1:8080/api/v1/exec
```

## Configuration

The default config path is `~/.gotty`. If it is a directory (for example after enabling Hub), GoTTY reads `~/.gotty/config`; a missing default config uses the built-in defaults. Use `--config` or `GOTTY_CONFIG` to specify another file. Flags also map to environment variables with a `GOTTY_` prefix, for example `--permit-write` maps to `GOTTY_PERMIT_WRITE`.

Hub is enabled by default. Use `--hub-disabled`, `GOTTY_HUB_DISABLED=true`, or `hub_disabled = true` in the config to disable it. Hub connections accept HTTP and HTTPS by default, using WS and WSS respectively. Set `--hub-allow-http=false` to require HTTPS.

Example:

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

Clients share one terminal grid. The default adaptive policy prefers visible desktop clients, including when a phone connected first; phone reloads do not shrink an active desktop terminal. Hidden controllers yield and reloads retain a five-second grace period. Explicit leader/fixed/median configurations remain supported. Reloading restores retained history and Vim screen state from a server checkpoint. See [terminal recovery](docs/terminal-recovery.md) for policies, limits, and compatibility.

## Key Settings

| Area | Settings |
| --- | --- |
| Listen endpoint | `address`, `port`, `path`, `random-url`, `random-url-length` |
| Input and connections | `permit-write`, `max-connection`, `once`, `timeout`, `permit-arguments`, `pass-headers` |
| Security | `credential`, `tls`, `tls-crt`, `tls-key`, `tls-ca-crt`, `ws-origin` |
| Reconnect and replay | `reconnect`, `reconnect-time`, `history-lines`, `history-replay-bytes`, `ping-interval` |
| Terminal size | `width`, `height`, `resize-policy`, `min-cols`, `max-cols`, `min-rows`, `max-rows`, `leader-select`, `leader-switch`, `leader-grace-ms` |
| Display preferences | `preferences.theme`, `font_size`, `font_family`, `cursor_style`, `scrollback_lines`, `alt_is_meta` |
| API | `enable-api`, `api-probe-timeout`, `api-user-idle-ms`, `api-exec-timeout` |
| File browser and optional media helper | `file-browser`, `file-browser-root`, `file-browser-write`, `file-browser-delete`, `media-enabled`, `media-max-size`, `print-media-helper` |
| ASR | `enable-asr`, `asr-backend`, `asr-hold-ms`, `asr-hotkey` |
| Web restart | `restart-mode` |
| Sharing | `share-enabled`, `share-server-url`, `share-client-path`, `share-runtime-dir`, `share-registry-file`, `share-instance-id`, `share-restore-active`, `share-max-active` |
| Hub connection | `hub-url`, `hub-user`, `hub-name`, `hub-disabled`, `hub-state-file`, `hub-allow-http` |
| Interactive prompt | [`prompt-*`](#interactive-prompt) |
| Command process | [`home-dir`, `login-shell`](#terminal-home-and-bash-startup), [`work-dir`](#initial-working-directory), `close-signal`, `close-timeout` |

## Build

Development builds require Go, Node.js, npm, and GNU Make. Frontend build outputs are written to `bindata/static/` and embedded into the Go binary.

```bash
cd js
npm install
cd ..
make
```

Development mode:

```bash
DEV=1 make
```

The release workflow downloads the matching Linux amd64 / arm64 `http-tunnel-client` into `server/http_tunnel_client_bin/http-tunnel-client` before embedding it into the gotty binary.

## Local Verification

Recommended checks before development handoff or release:

```bash
go test ./...
go build ./...
cd js && npx tsc --noEmit
cd js && npx webpack --mode=production
git diff --check
```

Basic smoke:

```bash
gotty -w -p 8080 bash
curl http://127.0.0.1:8080/config.js
curl -H 'Authorization: Bearer user:pass' http://127.0.0.1:8080/api/v1/status
```

## Files and Runtime State

| Path | Purpose |
| --- | --- |
| `~/.gotty` / `~/.gotty/config` | Default HCL configuration file; use the latter when the former is a directory |
| `~/.gotty/hub/<identity>.json` | Hub credentials isolated by listening address, port and base path; use `~/.gotty-hub-bindings/<identity>.json` when `~/.gotty` is a file |
| `~/.gotty-http-tunnel` | http-tunnel-client runtime directory used by Share Manager |
| `~/.gotty-shares.json` | Share history, status, owner, and access-mode registry |
| `bindata/static/` | Frontend assets embedded into the gotty binary |
| `server/http_tunnel_client_bin/` | Location for the embedded http-tunnel-client in release builds |

## Security Notes

- `--permit-write` allows browser users to control your PTY. Enable it only on trusted networks or behind authentication.
- `--credential` enables Basic Auth and is also used as the REST API Bearer token. Use a strong secret for public API access.
- Share `Passwordless` bypasses the original gotty password. Visitors with a non-read-only share URL can use Share Manager under the current policy.
- Share custom passwords protect only that share URL; after password access, they are not a separate multi-user authorization boundary.
- Read-only shares disable input, upload, clear history, restart, ASR, and share management.
- `--pass-headers` passes HTTP headers into the command environment. Avoid exposing sensitive headers to untrusted commands.
- Public deployments should be served through HTTPS and should set `--ws-origin` to restrict WebSocket origins.

## Project Files

- [NEWS.md](NEWS.md): major change history.
- [API_PLAN.md](API_PLAN.md): REST API design background.
- [LICENSE](LICENSE): MIT License.

## License

MIT

## Mobile keys and close confirmation

Touch devices show Esc, Tab, Ctrl, Alt, Shift, arrows, Home/End and PgUp/PgDn above the on-screen keyboard. Modifiers affect the next key; multi-character pastes and IME commits pass through unchanged. The strip requires effective write permission and is hidden for read-only shares.

```hcl
mobile_keys = true
confirm_close = true
```

Both settings default to true. Disable them with `--mobile-keys=false` or `--confirm-close=false`. Close confirmation is armed while the WebSocket is connected; the browser controls the dialog and usually requires prior user interaction. An intentional reload after restarting the server bypasses the guard. Font changes and restored display preferences refit the terminal. Source Code Pro, JetBrains Mono, Fira Code, DejaVu Sans Mono, and Cascadia Code ship with the program, load from the same server on demand, and persist as font bytes in IndexedDB for reuse after reload. Downloads can be retried; loading still works without persistent browser storage. Monaco and Menlo require an existing system installation; `monospace` is always available. Caches belong to each browser and origin; clearing site data or browser eviction requires downloading fonts again.

## Reverse proxies

The proxy's GoTTY connection must support HTTP/1.1 WebSocket Upgrade and forward the `Upgrade` and `Connection` headers. Check for `101 Switching Protocols` on the `ws` request. Authentication, Origin checks, routing and connection limits can all cause failures; the connection limit returns `503`.

Preserve the original Host (nginx: `proxy_set_header Host $http_host;`) or configure a precise `--ws-origin` regular expression. Preserve the path prefix and match `--path` for subpath deployments.

## Development and release validation

Use Go 1.26 and Node.js 24:

```bash
cd js && npm ci && cd ..
make typecheck test-js assets
go vet ./...
go test -race ./...
cd js && npx playwright install --with-deps chromium && cd ..
# Install lrzsz with your system package manager before the browser tests.
make test-e2e
```

esbuild transpiles the frontend; TypeScript 7 checks types separately. Commit rebuilt JS, sourcemaps and license inventories with frontend changes. CI checks all embedded assets and the xterm license entries.

GitHub Actions must not run UI tests, including frontend component tests and Playwright browser tests. Do not add such workflow steps. Run `make test-js` and `make test-e2e` only in an authorized isolated test environment outside Actions, never against a live GoTTY instance. CI retains type checks, asset builds/consistency checks, Go checks, and backend tests.

`./scripts/build-linux.sh` (also used by `make cross_compile`) builds Linux amd64/arm64 with a matching embedded tunnel client, and restores the original local payload on exit. Pass an architecture to build one target. Other platforms can be built with Go, but have no bundled tunnel-client release artifact. Docker builds the frontend on the build platform, cross-compiles Go for the target, and uses Alpine 3.24. The workflows publish Linux amd64/arm64 only and require shared validation first. Tunnel downloads still follow the external `latest` release; pin that artifact for fully reproducible release builds.

Hub identities remain stable across restarts. Use `--hub-state-file` to pin an identity independently of listener changes. A process lock rejects simultaneous use of one state file before the command starts. Legacy `~/.gotty/hub.json` and `~/.gotty-hub.json` are preserved but not automatically adopted: verify which instance owns the saved `instance_id`, then select the old file explicitly for that instance only. Other instances should register independently. A shared legacy file cannot recover credentials that were already overwritten by another instance.
