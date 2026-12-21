package main

import (
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/sorenisanerd/gotty/backend/localcommand"
	"github.com/sorenisanerd/gotty/server"
	"github.com/sorenisanerd/gotty/utils"
	cli "github.com/urfave/cli/v2"
)

func TestApplyConfigFile(t *testing.T) {
	for _, test := range []struct {
		name    string
		file    string
		content string
		dir     string
		custom  string
		port    string
		wantErr bool
	}{
		{name: "no default config", port: "8080"},
		{name: "legacy config file", file: ".gotty", content: `port = "2222"`, port: "2222"},
		{name: "Hub state directory without config", dir: ".gotty", port: "8080"},
		{name: "Hub state file without config", file: ".gotty/hub.json", content: `{"url":"http://hub.example"}`, port: "8080"},
		{name: "config alongside Hub state", file: ".gotty/config", content: `port = "2222"`, port: "2222"},
		{name: "invalid directory config", file: ".gotty/config", content: "{", wantErr: true},
		{name: "config is itself a directory", dir: ".gotty/config", wantErr: true},
		{name: "explicit config", file: "custom.hcl", content: `port = "3333"`, custom: "custom.hcl", port: "3333"},
		{name: "missing explicit config", custom: "missing.hcl", wantErr: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			taskHome := t.TempDir()
			t.Setenv("HOME", taskHome)
			if test.dir != "" {
				if err := os.MkdirAll(filepath.Join(taskHome, test.dir), 0700); err != nil {
					t.Fatal(err)
				}
			}
			if test.file != "" {
				path := filepath.Join(taskHome, test.file)
				if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(test.content), 0600); err != nil {
					t.Fatal(err)
				}
			}
			path := "~/.gotty"
			if test.custom != "" {
				path = filepath.Join(taskHome, test.custom)
			}
			options := &server.Options{Port: "8080"}
			err := applyConfigFile(path, options)
			if (err != nil) != test.wantErr {
				t.Fatalf("error = %v, wantErr = %v", err, test.wantErr)
			}
			if !test.wantErr && options.Port != test.port {
				t.Fatalf("port = %s, want %s", options.Port, test.port)
			}
		})
	}
}

func TestHubDisabledOption(t *testing.T) {
	for _, test := range []struct {
		name    string
		args    []string
		env     string
		config  string
		want    bool
		wantErr bool
	}{
		{name: "enabled by default"},
		{name: "disable flag", args: []string{"--hub-disabled"}, want: true},
		{name: "environment disables Hub", env: "true", want: true},
		{name: "config disables Hub", config: "hub_disabled = true", want: true},
		{name: "flag overrides config", args: []string{"--hub-disabled=false"}, config: "hub_disabled = true"},
		{name: "flag overrides environment", args: []string{"--hub-disabled=false"}, env: "true"},
		{name: "environment overrides config", env: "true", config: "hub_disabled = false", want: true},
		{name: "old enable flag removed", args: []string{"--hub-enabled"}, wantErr: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv("GOTTY_HUB_DISABLED", test.env)
			if test.env == "" {
				if err := os.Unsetenv("GOTTY_HUB_DISABLED"); err != nil {
					t.Fatal(err)
				}
			}
			options := &server.Options{}
			if err := utils.ApplyDefaultValues(options); err != nil {
				t.Fatal(err)
			}
			flags, mappings, err := utils.GenerateFlags(options)
			if err != nil {
				t.Fatal(err)
			}
			app := &cli.App{Flags: flags, Writer: io.Discard, ErrWriter: io.Discard}
			app.Action = func(c *cli.Context) error {
				if test.config != "" {
					path := filepath.Join(t.TempDir(), "config")
					if err := os.WriteFile(path, []byte(test.config), 0600); err != nil {
						return err
					}
					if err := applyConfigFile(path, options); err != nil {
						return err
					}
				}
				utils.ApplyFlags(flags, mappings, c, options)
				return nil
			}
			err = app.Run(append(append([]string{"gotty"}, test.args...), "bash"))
			if (err != nil) != test.wantErr {
				t.Fatalf("error = %v, wantErr = %v", err, test.wantErr)
			}
			if !test.wantErr && options.HubDisabled != test.want {
				t.Fatalf("HubDisabled = %t, want %t", options.HubDisabled, test.want)
			}
		})
	}
}

func TestFileBrowserDefaultsAndOverrides(t *testing.T) {
	for _, tc := range []struct {
		name                                 string
		args                                 []string
		write, browse, fileWrite, fileDelete bool
		root                                 string
	}{
		{"read-only by default", nil, false, true, true, true, "/"},
		{"writable uses filesystem root", []string{"-w"}, true, true, true, true, "/"},
		{"explicit opt-out", []string{"-w", "--file-browser=false"}, true, false, true, true, "/"},
		{"scoped root", []string{"-w", "--file-browser-root", "/data"}, true, true, true, true, "/data"},
		{"disable writes", []string{"-w", "--file-browser-write=false"}, true, true, false, true, "/"},
		{"disable deletion", []string{"-w", "--file-browser-delete=false"}, true, true, true, false, "/"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, key := range []string{"GOTTY_PERMIT_WRITE", "GOTTY_FILE_BROWSER", "GOTTY_FILE_BROWSER_ROOT", "GOTTY_FILE_BROWSER_WRITE", "GOTTY_FILE_BROWSER_DELETE"} {
				t.Setenv(key, "")
				if err := os.Unsetenv(key); err != nil {
					t.Fatal(err)
				}
			}
			opts := &server.Options{}
			if err := utils.ApplyDefaultValues(opts); err != nil {
				t.Fatal(err)
			}
			flags, mapping, err := utils.GenerateFlags(opts)
			if err != nil {
				t.Fatal(err)
			}
			app := &cli.App{Flags: flags, Action: func(c *cli.Context) error {
				utils.ApplyFlags(flags, mapping, c, opts)
				return nil
			}}
			if err := app.Run(append([]string{"gotty"}, tc.args...)); err != nil {
				t.Fatal(err)
			}
			if opts.FileBrowserWrite != tc.fileWrite || opts.FileBrowserDelete != tc.fileDelete {
				t.Fatalf("file write=%v delete=%v", opts.FileBrowserWrite, opts.FileBrowserDelete)
			}
			if opts.PermitWrite != tc.write || opts.FileBrowser != tc.browse || opts.FileBrowserRoot != tc.root {
				t.Fatalf("write=%v browse=%v root=%q", opts.PermitWrite, opts.FileBrowser, opts.FileBrowserRoot)
			}
		})
	}
}

func TestTerminalOptionPrecedence(t *testing.T) {
	config := filepath.Join(t.TempDir(), "config")
	if err := os.WriteFile(config, []byte(`work_dir = "/config"
home_dir = "/home-config"
login_shell = false`), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name            string
		config          bool
		env, work, home string
		login           bool
		args            []string
	}{
		{"defaults", false, "", "", "", true, nil},
		{"config", true, "", "/config", "/home-config", false, nil},
		{"environment", true, "/env", "/env", "/home-env", true, nil},
		{"flag", true, "/env", "/flag", "/home-flag", false, []string{"--work-dir", "/flag", "--home-dir", "/home-flag", "--login-shell=false"}},
		{"explicit reset", true, "/env", "", "", true, []string{"--work-dir=", "--home-dir="}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, key := range []string{"GOTTY_HOME_DIR", "GOTTY_WORK_DIR", "GOTTY_LOGIN_SHELL"} {
				t.Setenv(key, "")
				if err := os.Unsetenv(key); err != nil {
					t.Fatal(err)
				}
			}
			if tc.env != "" {
				t.Setenv("GOTTY_WORK_DIR", tc.env)
				t.Setenv("GOTTY_HOME_DIR", "/home-env")
				t.Setenv("GOTTY_LOGIN_SHELL", "true")
			}
			opts := &localcommand.Options{}
			if err := utils.ApplyDefaultValues(opts); err != nil {
				t.Fatal(err)
			}
			flags, mappings, err := utils.GenerateFlags(opts)
			if err != nil {
				t.Fatal(err)
			}
			app := &cli.App{Flags: flags, Action: func(c *cli.Context) error {
				if tc.config {
					if err := applyConfigFile(config, opts); err != nil {
						return err
					}
				}
				utils.ApplyFlags(flags, mappings, c, opts)
				return nil
			}}
			if err := app.Run(append([]string{"gotty"}, tc.args...)); err != nil {
				t.Fatal(err)
			}
			if opts.WorkDir != tc.work || opts.HomeDir != tc.home || opts.LoginShell != tc.login {
				t.Fatalf("got %+v, want work=%q home=%q login=%v", opts, tc.work, tc.home, tc.login)
			}
		})
	}
}

func TestHubStartupFlags(t *testing.T) {
	for _, key := range []string{"GOTTY_HUB_URL", "GOTTY_HUB_USER", "GOTTY_HUB_NAME", "GOTTY_HUB_DISABLED", "GOTTY_HUB_ALLOW_HTTP"} {
		t.Setenv(key, "")
		if err := os.Unsetenv(key); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		args  []string
		valid bool
	}{
		{nil, true},
		{[]string{"--hub-url", "https://hub.example"}, true},
		{[]string{"--hub-url", "http://hub.example", "--hub-user", "alice", "--hub-name", "2222"}, true},
		{[]string{"--hub-user", "alice"}, false},
		{[]string{"--hub-name", "2222"}, false},
		{[]string{"--hub-url", "http://hub.example", "--hub-allow-http=false"}, false},
		{[]string{"--hub-url", "https://hub.example", "--hub-disabled"}, false},
		{[]string{"--hub-url", "https://hub.example", "--hub-user", "?"}, false},
		{[]string{"--hub-url", "https://hub.example/path"}, false},
	} {
		opts := &server.Options{}
		if err := utils.ApplyDefaultValues(opts); err != nil {
			t.Fatal(err)
		}
		flags, mapping, err := utils.GenerateFlags(opts)
		if err != nil {
			t.Fatal(err)
		}
		app := &cli.App{Flags: flags, Action: func(c *cli.Context) error {
			utils.ApplyFlags(flags, mapping, c, opts)
			return opts.Validate()
		}}
		if err := app.Run(append([]string{"gotty"}, tc.args...)); (err == nil) != tc.valid {
			t.Errorf("args %q: %v", tc.args, err)
		}
	}
}

func TestPromptOptionPrecedence(t *testing.T) {
	config := filepath.Join(t.TempDir(), "config")
	if err := os.WriteFile(config, []byte(`prompt_style = "classic"
prompt_path_depth = 3
prompt_status = false`), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name        string
		config, env bool
		args        []string
		style       string
		depth       int
		status      bool
	}{
		{"defaults", false, false, nil, "auto", 2, true},
		{"config", true, false, nil, "classic", 3, false},
		{"environment", true, true, nil, "minimal", 4, true},
		{"flags", true, true, []string{"--prompt-style=off", "--prompt-path-depth=0", "--prompt-status=false"}, "off", 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for key, value := range map[string]string{"GOTTY_PROMPT_STYLE": "minimal", "GOTTY_PROMPT_PATH_DEPTH": "4", "GOTTY_PROMPT_STATUS": "true"} {
				t.Setenv(key, value)
				if !tc.env {
					if err := os.Unsetenv(key); err != nil {
						t.Fatal(err)
					}
				}
			}
			opts := &localcommand.Options{}
			if err := utils.ApplyDefaultValues(opts); err != nil {
				t.Fatal(err)
			}
			flags, mappings, err := utils.GenerateFlags(opts)
			if err != nil {
				t.Fatal(err)
			}
			app := &cli.App{Flags: flags, Action: func(c *cli.Context) error {
				if tc.config {
					if err := applyConfigFile(config, opts); err != nil {
						return err
					}
				}
				utils.ApplyFlags(flags, mappings, c, opts)
				return nil
			}}
			if err := app.Run(append([]string{"gotty"}, tc.args...)); err != nil {
				t.Fatal(err)
			}
			if opts.PromptStyle != tc.style || opts.PromptPathDepth != tc.depth || opts.PromptStatus != tc.status {
				t.Fatalf("unexpected prompt settings: %+v", opts)
			}
		})
	}
}
