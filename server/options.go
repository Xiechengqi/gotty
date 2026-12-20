package server

import (
	"github.com/pkg/errors"
)

type Options struct {
	HubURL       string `hcl:"hub_url" flagName:"hub-url" flagDescribe:"Register with this Hub HTTP(S) origin on startup"`
	HubUser      string `hcl:"hub_user" flagName:"hub-user" flagDescribe:"Hub username for --hub-url (default: admin)"`
	HubName      string `hcl:"hub_name" flagName:"hub-name" flagDescribe:"Hub display name for --hub-url (default: listening port)"`
	HubDisabled  bool   `hcl:"hub_disabled" flagName:"hub-disabled" flagDescribe:"Disable GoTTY Hub registration and connector (enabled by default)" default:"false"`
	HubStateFile string `hcl:"hub_state_file" flagName:"hub-state-file" flagDescribe:"Private Hub binding file (default: isolated by listening address, port and path)" default:""`
	HubAllowHTTP bool   `hcl:"hub_allow_http" flagName:"hub-allow-http" flagDescribe:"Allow HTTP Hub addresses as well as HTTPS (set false to require HTTPS)" default:"true"`

	Address             string `hcl:"address" flagName:"address" flagSName:"a" flagDescribe:"IP address(es) to listen (comma-separated for multiple)" default:"0.0.0.0"`
	Port                string `hcl:"port" flagName:"port" flagSName:"p" flagDescribe:"Port number to liten" default:"8080"`
	Path                string `hcl:"path" flagName:"path" flagSName:"m" flagDescribe:"Base path" default:"/"`
	PermitWrite         bool   `hcl:"permit_write" flagName:"permit-write" flagSName:"w" flagDescribe:"Permit clients to write to the TTY (BE CAREFUL)" default:"false"`
	EnableBasicAuth     bool   `hcl:"enable_basic_auth" default:"false"`
	Credential          string `hcl:"credential" flagName:"credential" flagSName:"c" flagDescribe:"Credential for Basic Authentication (ex: user:pass, default disabled)" default:""`
	EnableRandomUrl     bool   `hcl:"enable_random_url" flagName:"random-url" flagSName:"r" flagDescribe:"Add a random string to the URL" default:"false"`
	RandomUrlLength     int    `hcl:"random_url_length" flagName:"random-url-length" flagDescribe:"Random URL length" default:"8"`
	EnableTLS           bool   `hcl:"enable_tls" flagName:"tls" flagSName:"t" flagDescribe:"Enable TLS/SSL" default:"false"`
	TLSCrtFile          string `hcl:"tls_crt_file" flagName:"tls-crt" flagDescribe:"TLS/SSL certificate file path" default:"~/.gotty.crt"`
	TLSKeyFile          string `hcl:"tls_key_file" flagName:"tls-key" flagDescribe:"TLS/SSL key file path" default:"~/.gotty.key"`
	EnableTLSClientAuth bool   `hcl:"enable_tls_client_auth" default:"false"`
	TLSCACrtFile        string `hcl:"tls_ca_crt_file" flagName:"tls-ca-crt" flagDescribe:"TLS/SSL CA certificate file for client certifications" default:"~/.gotty.ca.crt"`
	IndexFile           string `hcl:"index_file" flagName:"index" flagDescribe:"Custom index.html file" default:""`
	TitleFormat         string `hcl:"title_format" flagName:"title-format" flagSName:"" flagDescribe:"Title format of browser window" default:"{{ .command }}@{{ .hostname }}"`
	EnableReconnect     bool   `hcl:"enable_reconnect" flagName:"reconnect" flagDescribe:"Enable reconnection" default:"false"`
	ReconnectTime       int    `hcl:"reconnect_time" flagName:"reconnect-time" flagDescribe:"Time to reconnect" default:"10"`
	HistoryReplayBytes  int    `hcl:"history_replay_bytes" flagName:"history-replay-bytes" flagDescribe:"Bytes of terminal history to replay on refresh/reconnect (0 for all buffered history)" default:"524288"`
	MaxConnection       int    `hcl:"max_connection" flagName:"max-connection" flagDescribe:"Maximum connection to gotty" default:"0"`
	Once                bool   `hcl:"once" flagName:"once" flagDescribe:"Accept only one client and exit on disconnection" default:"false"`
	Timeout             int    `hcl:"timeout" flagName:"timeout" flagDescribe:"Timeout seconds for waiting a client(0 to disable)" default:"0"`
	PermitArguments     bool   `hcl:"permit_arguments" flagName:"permit-arguments" flagDescribe:"Permit clients to send command line arguments in URL (e.g. http://example.com:8080/?arg=AAA&arg=BBB)" default:"false"`
	PassHeaders         bool   `hcl:"pass_headers" flagName:"pass-headers" flagDescribe:"Pass HTTP request headers as environment variables (e.g. Cookie becomes HTTP_COOKIE)" default:"false"`
	Width               int    `hcl:"width" flagName:"width" flagDescribe:"Static width of the screen, 0(default) means dynamically resize" default:"0"`
	Height              int    `hcl:"height" flagName:"height" flagDescribe:"Static height of the screen, 0(default) means dynamically resize" default:"0"`
	ResizePolicy        string `hcl:"resize_policy" flagName:"resize-policy" flagDescribe:"Terminal resize policy: adaptive (visible desktop preferred), fixed, leader, or median" default:"adaptive"`
	MinCols             int    `hcl:"min_cols" flagName:"min-cols" flagDescribe:"Minimum terminal columns when resizing dynamically" default:"60"`
	MaxCols             int    `hcl:"max_cols" flagName:"max-cols" flagDescribe:"Maximum terminal columns when resizing dynamically" default:"240"`
	MinRows             int    `hcl:"min_rows" flagName:"min-rows" flagDescribe:"Minimum terminal rows when resizing dynamically" default:"20"`
	MaxRows             int    `hcl:"max_rows" flagName:"max-rows" flagDescribe:"Maximum terminal rows when resizing dynamically" default:"80"`
	ResizeDebounceMs    int    `hcl:"resize_debounce_ms" flagName:"resize-debounce-ms" flagDescribe:"Debounce window in milliseconds for terminal resize updates" default:"120"`
	LeaderSelect        string `hcl:"leader_select" flagName:"leader-select" flagDescribe:"Fallback leader selection: first or latest (new connections never preempt an active leader)" default:"first"`
	LeaderSwitch        string `hcl:"leader_switch" flagName:"leader-switch" flagDescribe:"Leader change mode for leader policy: never, on_disconnect, or on_idle" default:"on_disconnect"`
	LeaderIdleMs        int    `hcl:"leader_idle_ms" flagName:"leader-idle-ms" flagDescribe:"Idle timeout in milliseconds before leader can be replaced in on_idle mode" default:"10000"`
	LeaderGraceMs       int    `hcl:"leader_grace_ms" flagName:"leader-grace-ms" flagDescribe:"Keep terminal size ownership during a brief reconnect, in milliseconds" default:"5000"`
	HistoryLines        int    `hcl:"history_lines" flagName:"history-lines" flagDescribe:"Maximum normal-screen history lines restored to a new browser" default:"5000"`
	ShowTerminalState   bool   `hcl:"show_terminal_state" flagName:"show-terminal-state" flagDescribe:"Show terminal resize state overlay in the browser" default:"false"`
	WSOrigin            string `hcl:"ws_origin" flagName:"ws-origin" flagDescribe:"A regular expression that matches origin URLs to be accepted by WebSocket. No cross origin requests are acceptable by default" default:""`
	WSQueryArgs         string `hcl:"ws_query_args" flagName:"ws-query-args" flagDescribe:"Querystring arguments to append to the websocket instantiation" default:""`
	EnableWebGL         bool   `hcl:"enable_webgl" flagName:"enable-webgl" flagDescribe:"Enable WebGL renderer" default:"true"`
	EnableIdleAlert     bool   `hcl:"enable_idle_alert" flagName:"enable-idle-alert" flagDescribe:"Enable idle alert feature (show speaker icon)" default:"false"`
	IdleAlertTimeout    int    `hcl:"idle_alert_timeout" flagName:"idle-alert-timeout" flagDescribe:"Idle alert timeout in seconds" default:"30"`
	ConfirmClose        bool   `hcl:"confirm_close" flagName:"confirm-close" flagDescribe:"Ask the browser to confirm before closing/reloading the page while a session is connected" default:"true"`
	MobileKeys          bool   `hcl:"mobile_keys" flagName:"mobile-keys" flagDescribe:"Show a strip of special keys (Esc, Ctrl, Alt, Tab, arrows, ...) above the on-screen keyboard on touch devices" default:"true"`
	Quiet               bool   `hcl:"quiet" flagName:"quiet" flagDescribe:"Don't log" default:"false"`
	FileBrowser         bool   `hcl:"file_browser" flagName:"file-browser" flagDescribe:"Allow writable terminals to browse files under the configured root" default:"true"`
	FileBrowserWrite    bool   `hcl:"file_browser_write" flagName:"file-browser-write" flagDescribe:"Allow file browser uploads, new directories and moves" default:"true"`
	FileBrowserDelete   bool   `hcl:"file_browser_delete" flagName:"file-browser-delete" flagDescribe:"Also allow removal of files and empty directories with --file-browser-write" default:"true"`
	FileBrowserRoot     string `hcl:"file_browser_root" flagName:"file-browser-root" flagDescribe:"Directory exposed by --file-browser" default:"/"`
	MediaEnabled        bool   `hcl:"media_enabled" flagName:"media-enabled" flagDescribe:"Enable browser media playback via the gotty-play helper" default:"true"`
	MediaMaxSize        int    `hcl:"media_max_size" flagName:"media-max-size" flagDescribe:"Maximum media file size in MiB for browser playback" default:"512"`

	EnableAPI      bool `hcl:"enable_api" flagName:"enable-api" flagDescribe:"Enable REST API for terminal control" default:"false"`
	ProbeTimeoutMs int  `hcl:"probe_timeout_ms" flagName:"api-probe-timeout" flagDescribe:"Shell probe timeout in milliseconds" default:"500"`
	UserIdleMs     int  `hcl:"user_idle_ms" flagName:"api-user-idle-ms" flagDescribe:"User idle timeout in milliseconds for API lock" default:"2000"`
	ExecTimeoutSec int  `hcl:"exec_timeout_sec" flagName:"api-exec-timeout" flagDescribe:"Default API command execution timeout in seconds" default:"30"`

	EnableASR  bool   `hcl:"enable_asr" flagName:"enable-asr" flagDescribe:"Enable voice input UI and ASR proxy endpoint" default:"false"`
	ASRBackend string `hcl:"asr_backend" flagName:"asr-backend" flagDescribe:"WebSocket address of sherpa-onnx streaming_server (e.g. ws://127.0.0.1:6006)" default:"ws://127.0.0.1:6006"`
	ASRHoldMs  int    `hcl:"asr_hold_ms" flagName:"asr-hold-ms" flagDescribe:"Hold duration (ms) for ASR hotkey to start recording" default:"500"`
	ASRHotkey  string `hcl:"asr_hotkey" flagName:"asr-hotkey" flagDescribe:"KeyboardEvent.code for ASR hold-to-talk hotkey" default:"ShiftRight"`

	TitleVariables map[string]interface{}

	// Notify with RemoteAddr when client disconnects (optional)
	ClientGoneCh chan<- string

	// Rewrite the index template (optional)
	IndexRewrite func(string) string

	// Favicon specifies a custom favicon. Accepts a local file path (e.g.
	// "/path/to/favicon.png"), an HTTP(S) URL, or a base64 data URI.
	// A local file path is read at startup, converted to an inline data URI,
	// and injected into the HTML template. Empty string (default) keeps the
	// built-in favicon.ico / icon.svg.
	Favicon string `hcl:"favicon" flagName:"favicon" flagDescribe:"Custom favicon (file path, URL, or data URI)" default:""`

	// Terminal preferences — font, colors, cursor, theme, and palette.
	// These are sent to the browser on each WebSocket connection.
	// Users set them in the config file inside a `preferences { ... }` block.
	Preferences *Preferences `hcl:"preferences"`

	// PingInterval is the interval (in seconds) for WebSocket server-side ping/pong.
	// The server sends a WebSocket Ping frame every PingInterval seconds.
	// This keeps the connection alive through NAT/firewall idle timeouts even
	// when the browser tab is in the background (where JS timers are throttled).
	// Set to 0 to disable.
	PingInterval int `hcl:"ping_interval" flagName:"ping-interval" flagSName:"" flagDescribe:"WebSocket server ping interval in seconds (0 to disable)" default:"30"`

	RestartMode string `hcl:"restart_mode" flagName:"restart-mode" flagDescribe:"Server restart mode for the web restart button: auto, exec, fork, exit, or disabled" default:"auto"`

	ShareEnabled       bool   `hcl:"share_enabled" flagName:"share-enabled" flagDescribe:"Enable HTTP tunnel share management" default:"true"`
	ShareServerURL     string `hcl:"share_server_url" flagName:"share-server-url" flagDescribe:"HTTP tunnel server URL" default:"https://httptunnel.top"`
	ShareCreateToken   string `hcl:"share_create_token" flagName:"share-create-token" flagDescribe:"Optional HTTP tunnel creation bearer token" default:""`
	ShareClientPath    string `hcl:"share_client_path" flagName:"share-client-path" flagDescribe:"Path to http-tunnel-client; empty uses /usr/local/bin or the embedded release payload" default:""`
	ShareRuntimeDir    string `hcl:"share_runtime_dir" flagName:"share-runtime-dir" flagDescribe:"Directory for HTTP tunnel client runtime files" default:"~/.gotty-http-tunnel"`
	ShareRegistryFile  string `hcl:"share_registry_file" flagName:"share-registry-file" flagDescribe:"Path to gotty share history registry" default:"~/.gotty-shares.json"`
	ShareInstanceID    string `hcl:"share_instance_id" flagName:"share-instance-id" flagDescribe:"Stable ID used to isolate share history and restore ownership across gotty processes" default:""`
	ShareRestoreActive bool   `hcl:"share_restore_active" flagName:"share-restore-active" flagDescribe:"Restore unexpired shares after gotty restarts" default:"true"`
	ShareMaxActive     int    `hcl:"share_max_active" flagName:"share-max-active" flagDescribe:"Maximum active shares" default:"3"`
	ShareManageToken   string `hcl:"share_manage_token" flagName:"share-manage-token" flagDescribe:"Bearer token for share management API" default:""`

	// Deprecated share options are kept for config compatibility only.
	ShareSSHURL                        string `hcl:"share_ssh_url" default:""`
	ShareTunnelDomain                  string `hcl:"share_tunnel_domain" default:""`
	ShareSecretKey                     string `hcl:"share_secret_key" default:""`
	ShareDefaultTTLSeconds             int    `hcl:"share_default_ttl_seconds" default:"0"`
	ShareMaxTTLSeconds                 int    `hcl:"share_max_ttl_seconds" default:"0"`
	ShareInsecureSkipHostKeyValidation bool   `hcl:"share_insecure_skip_host_key_validation" default:"true"`
}

// Preferences holds terminal color/font/cursor settings.
// All fields are optional; nil-pointer fields are omitted when sent to the browser.
// Users set these in their .gotty config under a `preferences` block.
type Preferences struct {
	Theme                 string   `hcl:"theme"`
	FontSize              int      `hcl:"font_size"`
	FontFamily            string   `hcl:"font_family"`
	ForegroundColor       string   `hcl:"foreground_color"`
	BackgroundColor       string   `hcl:"background_color"`
	CursorColor           string   `hcl:"cursor_color"`
	CursorAccent          string   `hcl:"cursor_accent"`
	SelectionColor        string   `hcl:"selection_color"`
	CursorStyle           string   `hcl:"cursor_style"`
	CursorBlink           bool     `hcl:"cursor_blink"`
	ScrollbackLines       int      `hcl:"scrollback_lines"`
	EnableWebGL           bool     `hcl:"enable_webgl"`
	AltIsMeta             bool     `hcl:"alt_is_meta"`
	ColorPaletteOverrides []string `hcl:"color_palette_overrides"`
}

func (options *Options) hubRequest() hubRequest {
	return hubRequest{URL: options.HubURL, Username: options.HubUser, Name: options.HubName}
}

func (options *Options) Validate() error {
	if options.HubURL == "" && (options.HubUser != "" || options.HubName != "") {
		return errors.New("--hub-user and --hub-name require --hub-url")
	}
	if options.HubURL != "" {
		if options.HubDisabled {
			return errors.New("--hub-url cannot be combined with --hub-disabled")
		}
		v := options.hubRequest()
		if problem := v.normalize(options.HubAllowHTTP, options.Port); problem != nil {
			return errors.New(problem.message)
		}
	}
	if options.EnableTLSClientAuth && !options.EnableTLS {
		return errors.New("TLS client authentication is enabled, but TLS is not enabled")
	}
	if options.EnableIdleAlert && options.IdleAlertTimeout <= 0 {
		return errors.New("idle alert is enabled, but idle-alert-timeout must be > 0")
	}
	if options.EnableASR && options.ASRHoldMs < 0 {
		return errors.New("enable-asr is enabled, but asr-hold-ms must be >= 0")
	}
	if options.LeaderGraceMs < 0 || options.LeaderGraceMs > 60000 {
		return errors.New("leader-grace-ms must be between 0 and 60000")
	}
	if options.HistoryLines < 0 || options.HistoryLines > 50000 {
		return errors.New("history-lines must be between 0 and 50000")
	}
	if options.HistoryReplayBytes < 0 {
		return errors.New("history-replay-bytes must be >= 0")
	}
	switch options.ResizePolicy {
	case "adaptive", "fixed", "leader", "median":
	default:
		return errors.New("resize-policy must be one of: adaptive, fixed, leader, median")
	}
	switch options.LeaderSwitch {
	case "never", "on_disconnect", "on_idle":
	default:
		return errors.New("leader-switch must be one of: never, on_disconnect, on_idle")
	}
	switch options.LeaderSelect {
	case "latest", "first":
	default:
		return errors.New("leader-select must be one of: latest, first")
	}
	if options.MinCols <= 0 || options.MaxCols <= 0 || options.MinRows <= 0 || options.MaxRows <= 0 {
		return errors.New("min/max terminal bounds must be > 0")
	}
	if options.MinCols > options.MaxCols || options.MinRows > options.MaxRows {
		return errors.New("min terminal bounds must be <= max bounds")
	}
	if options.ResizeDebounceMs < 0 {
		return errors.New("resize-debounce-ms must be >= 0")
	}
	if options.LeaderIdleMs < 0 {
		return errors.New("leader-idle-ms must be >= 0")
	}
	if options.EnableAPI {
		if options.ProbeTimeoutMs <= 0 {
			return errors.New("api-probe-timeout must be > 0 when API is enabled")
		}
		if options.UserIdleMs <= 0 {
			return errors.New("api-user-idle-ms must be > 0 when API is enabled")
		}
		if options.ExecTimeoutSec <= 0 {
			return errors.New("api-exec-timeout must be > 0 when API is enabled")
		}
	}
	switch normalizeRestartMode(options.RestartMode) {
	case RestartModeAuto, RestartModeExec, RestartModeFork, RestartModeExit, RestartModeDisabled:
	default:
		return errors.New("restart-mode must be one of: auto, exec, fork, exit, disabled")
	}
	if options.ShareEnabled {
		if options.ShareServerURL == "" {
			return errors.New("share-server-url must not be empty when share is enabled")
		}
		if options.ShareMaxActive <= 0 {
			return errors.New("share-max-active must be > 0 when share is enabled")
		}
	}
	return nil
}
