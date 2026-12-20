package localcommand

import (
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/sorenisanerd/gotty/server"
	"golang.org/x/sys/unix"
)

type Options struct {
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
	return New(factory.command, factory.commandArgs(params["arg"]), headers, factory.opts...)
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
