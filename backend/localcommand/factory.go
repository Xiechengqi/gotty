package localcommand

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/sorenisanerd/gotty/server"
	"golang.org/x/sys/unix"
)

type Options struct {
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
	dir, err := resolveWorkDir(options.WorkDir)
	if err != nil {
		return nil, err
	}
	opts := []Option{WithWorkDir(dir), WithCloseSignal(syscall.Signal(options.CloseSignal))}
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
	argv := make([]string, len(factory.argv))
	copy(argv, factory.argv)
	if params["arg"] != nil && len(params["arg"]) > 0 {
		argv = append(argv, params["arg"]...)
	}

	return New(factory.command, argv, headers, factory.opts...)
}

// Resolve once so a replacement terminal starts in the same directory.
func resolveWorkDir(dir string) (string, error) {
	switch {
	case dir == "":
		dir = os.Getenv("HOME")
		if dir == "" {
			dir = "."
		}
	case dir == "~" || strings.HasPrefix(dir, "~/"):
		home := os.Getenv("HOME")
		if home == "" {
			return "", fmt.Errorf("cannot expand --work-dir %q: HOME is empty", dir)
		}
		dir = filepath.Join(home, dir[1:])
	}

	path, err := filepath.Abs(dir)
	if err != nil {
		return "", fmt.Errorf("resolve --work-dir %q: %w", dir, err)
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", fmt.Errorf("invalid --work-dir: %w", err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("invalid --work-dir %q: not a directory", path)
	}
	if err := unix.Access(path, unix.X_OK); err != nil {
		return "", fmt.Errorf("cannot enter --work-dir %q: %w", path, err)
	}
	return path, nil
}
