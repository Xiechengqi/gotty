package localcommand

import (
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/sorenisanerd/gotty/server"
	"golang.org/x/sys/unix"
)

type Options struct {
	PromptStyle     string `hcl:"prompt_style" flagName:"prompt-style" flagDescribe:"Interactive prompt: auto, compact, classic, minimal, multiline or off" default:"auto"`
	PromptPathDepth int    `hcl:"prompt_path_depth" flagName:"prompt-path-depth" flagDescribe:"Trailing path components to show (0 keeps the full path)" default:"2"`
	PromptUser      bool   `hcl:"prompt_user" flagName:"prompt-user" flagDescribe:"Show the current username" default:"true"`
	PromptHost      bool   `hcl:"prompt_host" flagName:"prompt-host" flagDescribe:"Show the short hostname" default:"false"`
	PromptGit       bool   `hcl:"prompt_git" flagName:"prompt-git" flagDescribe:"Show Git branch or detached HEAD" default:"false"`
	PromptGitDirty  bool   `hcl:"prompt_git_dirty" flagName:"prompt-git-dirty" flagDescribe:"Mark worktree changes when prompt-git is enabled" default:"false"`
	PromptStatus    bool   `hcl:"prompt_status" flagName:"prompt-status" flagDescribe:"Show a nonzero exit status" default:"true"`
	PromptAdaptive  bool   `hcl:"prompt_adaptive" flagName:"prompt-adaptive" flagDescribe:"Fit the prompt to the shared terminal width" default:"true"`
	PromptPalette   string `hcl:"prompt_palette" flagName:"prompt-palette" flagDescribe:"Prompt colors: theme, warm or plain" default:"theme"`
	PromptTemplate  string `hcl:"prompt_template" flagName:"prompt-template" flagDescribe:"Literal prompt with {user}, {host}, {path}, {git}, {status} and {symbol} placeholders"`

	HomeDir      string `hcl:"home_dir" flagName:"home-dir" flagDescribe:"Terminal HOME: an absolute path or inherit (default: system account home)"`
	LoginShell   bool   `hcl:"login_shell" flagName:"login-shell" flagDescribe:"Start bare bash or bash -i as an interactive login shell" default:"true"`
	WorkDir      string `hcl:"work_dir" flagName:"work-dir" flagDescribe:"Initial command directory (default: $HOME, or the launch directory if HOME is empty)"`
	CloseSignal  int    `hcl:"close_signal" flagName:"close-signal" flagSName:"" flagDescribe:"Signal sent to the command process when gotty close it (default: SIGHUP)" default:"1"`
	CloseTimeout int    `hcl:"close_timeout" flagName:"close-timeout" flagSName:"" flagDescribe:"Time in seconds to force kill process after client is disconnected (default: -1)" default:"-1"`
}

type Factory struct {
	command string
	argv    []string
	options *Options
	opts    []Option
}

func NewFactory(command string, argv []string, options *Options) (*Factory, error) {
	if err := options.validatePrompt(); err != nil {
		return nil, err
	}
	home, err := resolveHomeDir(options.HomeDir)
	if err != nil {
		return nil, err
	}
	dir, err := resolveWorkDir(options.WorkDir, home)
	if err != nil {
		return nil, err
	}
	opts := []Option{withHomeDir(home), WithWorkDir(dir), WithCloseSignal(syscall.Signal(options.CloseSignal))}
	if options.CloseTimeout >= 0 {
		opts = append(opts, WithCloseTimeout(time.Duration(options.CloseTimeout)*time.Second))
	}

	return &Factory{
		command: command,
		argv:    argv,
		options: options,
		opts:    opts,
	}, nil
}

func (factory *Factory) Name() string {
	return "local command"
}

func (factory *Factory) New(params map[string][]string, headers map[string][]string) (server.Slave, error) {
	extra := params["arg"]
	args := factory.commandArgs(extra)
	opts := factory.opts
	if len(extra) == 0 && (len(factory.argv) == 0 || (len(factory.argv) == 1 && factory.argv[0] == "-i")) {
		if cfg := factory.options.promptConfig(filepath.Base(factory.command)); cfg != nil {
			opts = append(slices.Clone(opts), func(l *LocalCommand) { l.prompt = cfg })
		}
	}
	return New(factory.command, args, headers, opts...)
}

func (factory *Factory) commandArgs(extra []string) []string {
	argv := make([]string, 0, len(factory.argv)+len(extra))
	argv = append(argv, factory.argv...)
	argv = append(argv, extra...)
	// Decide after appending client arguments so scripts and -c keep their semantics.
	if factory.options.LoginShell && filepath.Base(factory.command) == "bash" &&
		(len(argv) == 0 || (len(argv) == 1 && argv[0] == "-i")) {
		return []string{"--login", "-i"}
	}
	return argv
}

// Keep the service environment (config, Hub state, etc.) separate from the PTY.
func resolveHomeDir(dir string) (string, error) {
	switch dir {
	case "inherit":
		return os.Getenv("HOME"), nil
	case "":
		account, err := user.Current()
		if err != nil || !filepath.IsAbs(account.HomeDir) {
			return os.Getenv("HOME"), nil
		}
		return account.HomeDir, nil
	default:
		if !filepath.IsAbs(dir) {
			return "", fmt.Errorf("invalid --home-dir %q: expected an absolute directory or inherit", dir)
		}
		return checkDir("--home-dir", dir)
	}
}

// Resolve once so a replacement terminal starts in the same directory.
func resolveWorkDir(dir, home string) (string, error) {
	switch {
	case dir == "":
		dir = home
		if dir == "" {
			dir = "."
		}
	case dir == "~" || strings.HasPrefix(dir, "~/"):
		if home == "" {
			return "", fmt.Errorf("cannot expand --work-dir %q: HOME is empty", dir)
		}
		dir = filepath.Join(home, dir[1:])
	}

	path, err := filepath.Abs(dir)
	if err != nil {
		return "", fmt.Errorf("resolve --work-dir %q: %w", dir, err)
	}
	return checkDir("--work-dir", path)
}

func checkDir(flag, path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", fmt.Errorf("invalid %s: %w", flag, err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("invalid %s %q: not a directory", flag, path)
	}
	if err := unix.Access(path, unix.X_OK); err != nil {
		return "", fmt.Errorf("cannot enter %s %q: %w", flag, path, err)
	}
	return path, nil
}
