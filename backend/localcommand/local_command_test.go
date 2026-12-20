package localcommand

import (
	"bufio"
	"bytes"
	"os"
	"os/user"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestNewFactory(t *testing.T) {
	factory, err := NewFactory("/bin/false", []string{}, &Options{CloseSignal: 123, CloseTimeout: 321})
	if err != nil {
		t.Errorf("NewFactory() returned error")
		return
	}
	if factory.command != "/bin/false" {
		t.Errorf("factory.command = %v, expected %v", factory.command, "/bin/false")
	}
	if !reflect.DeepEqual(factory.argv, []string{}) {
		t.Errorf("factory.argv = %v, expected %v", factory.argv, []string{})
	}
	if !reflect.DeepEqual(factory.options, &Options{CloseSignal: 123, CloseTimeout: 321}) {
		t.Errorf("factory.options = %v, expected %v", factory.options, &Options{})
	}

	slave, _ := factory.New(nil, nil)
	lcmd := slave.(*LocalCommand)
	if lcmd.closeSignal != 123 {
		t.Errorf("lcmd.closeSignal = %v, expected %v", lcmd.closeSignal, 123)
	}
	if lcmd.closeTimeout != time.Second*321 {
		t.Errorf("lcmd.closeTimeout = %v, expected %v", lcmd.closeTimeout, time.Second*321)
	}
}

func TestFactoryNew(t *testing.T) {
	factory, err := NewFactory("/bin/cat", []string{}, &Options{})
	if err != nil {
		t.Errorf("NewFactory() returned error")
		return
	}

	slave, err := factory.New(nil, nil)
	if err != nil {
		t.Errorf("factory.New() returned error")
		return
	}

	writeBuf := []byte("foobar\n")
	n, err := slave.Write(writeBuf)
	if err != nil {
		t.Errorf("write() failed: %v", err)
		return
	}
	if n != 7 {
		t.Errorf("Unexpected write length. n = %d, expected n = %d", n, 7)
		return
	}

	// Local echo is on, so we get the output twice:
	// Once because we're "typing" it, and once more
	// repeated back to us by `cat`. Also, \r\n
	// because we're a terminal.
	expectedBuf := []byte("foobar\r\nfoobar\r\n")
	readBuf := make([]byte, 1024)
	var totalRead int
	for totalRead < 16 {
		n, err = slave.Read(readBuf[totalRead:])
		if err != nil {
			t.Errorf("read() failed: %v", err)
			return
		}
		totalRead += n
	}
	if totalRead != 16 {
		t.Errorf("Unexpected read length. totalRead = %d, expected totalRead = %d", totalRead, 16)
		return
	}
	if !bytes.Equal(readBuf[:totalRead], expectedBuf) {
		t.Errorf("unexpected output from slave: got %v, expected %v", readBuf[:totalRead], expectedBuf)
	}
	err = slave.Close()
	if err != nil {
		t.Errorf("close() failed: %v", err)
		return
	}

}

func TestShellHome(t *testing.T) {
	// Compare pwd -P against the physical path even on systems with a symlinked TMPDIR.
	work, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(work)
	home := filepath.Join(work, "user home")
	if err := os.Mkdir(home, 0700); err != nil {
		t.Fatal(err)
	}
	project := filepath.Join(home, "src")
	if err := os.Mkdir(project, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", t.TempDir())
	t.Setenv("ENV", "")
	t.Setenv("PS1", "")
	for _, tc := range []struct {
		name, dir, wantDir string
		args               []string
	}{
		{"default", "", home, nil},
		{"absolute", project, project, nil},
		{"launch directory", ".", work, nil},
		{"relative", "./user home/src", project, nil},
		{"tilde", "~", home, nil},
		{"home relative", "~/src", project, nil},
		{"script", "", home, []string{"-c", "exec /bin/sh"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			factory, err := NewFactory("/bin/sh", tc.args, &Options{
				HomeDir: home, WorkDir: tc.dir, CloseSignal: int(syscall.SIGHUP), CloseTimeout: 1,
			})
			if err != nil {
				t.Fatal(err)
			}
			slave, err := factory.New(map[string][]string{"work-dir": {"/"}}, nil)
			if err != nil {
				t.Fatal(err)
			}
			cmd := slave.(*LocalCommand)
			defer cmd.Close()
			if err := cmd.pty.SetReadDeadline(time.Now().Add(3 * time.Second)); err != nil {
				t.Fatal(err)
			}
			const probe = `printf '\nresult=%s|%s|%s|%s\n' "$HOME" "$PWD" "$(pwd -P)" "$(cd && pwd -P)"`
			if _, err := cmd.Write([]byte(probe + "\n")); err != nil {
				t.Fatal(err)
			}
			scanner := bufio.NewScanner(cmd)
			for scanner.Scan() {
				if got := scanner.Text(); strings.HasPrefix(got, "result=") {
					want := "result=" + home + "|" + tc.wantDir + "|" + tc.wantDir + "|" + home
					if got != want {
						t.Fatalf("got %q, want %q", got, want)
					}
					return
				}
			}
			t.Fatalf("no shell output: %v", scanner.Err())
		})
	}
}

func TestInheritEmptyOrUnsetHome(t *testing.T) {
	for _, unset := range []bool{false, true} {
		t.Setenv("HOME", "")
		if unset {
			if err := os.Unsetenv("HOME"); err != nil {
				t.Fatal(err)
			}
		}
		factory, err := NewFactory("/bin/cat", nil, &Options{HomeDir: "inherit", CloseSignal: int(syscall.SIGHUP)})
		if err != nil {
			t.Fatal(err)
		}
		slave, err := factory.New(nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		cmd := slave.(*LocalCommand)
		wd, err := os.Getwd()
		if err != nil || cmd.cmd.Dir != wd {
			t.Errorf("dir = %q, want launch directory %q (err=%v)", cmd.cmd.Dir, wd, err)
		}
		env := cmd.cmd.Environ()
		cmd.Close()
		i := slices.IndexFunc(env, func(e string) bool { return strings.HasPrefix(e, "HOME=") })
		if unset && i >= 0 || !unset && (i < 0 || env[i] != "HOME=") {
			t.Errorf("child did not preserve HOME (unset=%v)", unset)
		}
	}
}

func TestInvalidWorkDir(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "file")
	if err := os.WriteFile(file, nil, 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", "")
	for _, path := range []string{file, filepath.Join(dir, "missing"), "~/src"} {
		if _, err := NewFactory("/bin/sh", nil, &Options{HomeDir: "inherit", WorkDir: path}); err == nil || !strings.Contains(err.Error(), "--work-dir") {
			t.Errorf("work-dir %q: expected directory error, got %v", path, err)
		}
	}
}

func TestWorkDirOnRestart(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.Mkdir("project", 0700); err != nil {
		t.Fatal(err)
	}
	want, err := filepath.Abs("project")
	if err != nil {
		t.Fatal(err)
	}
	factory, err := NewFactory("/bin/cat", nil, &Options{WorkDir: "project", CloseSignal: int(syscall.SIGHUP)})
	if err != nil {
		t.Fatal(err)
	}
	for attempt := range 2 {
		if attempt == 1 {
			t.Chdir(t.TempDir())
		}
		slave, err := factory.New(nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		got := slave.(*LocalCommand).cmd.Dir
		slave.Close()
		if got != want {
			t.Fatalf("command directory = %q, want %q", got, want)
		}
	}
}

func TestTerminalHome(t *testing.T) {
	parent := t.TempDir()
	t.Setenv("HOME", parent)
	account, err := user.Current()
	if err != nil || !filepath.IsAbs(account.HomeDir) {
		t.Skip("no account home")
	}
	explicit := t.TempDir()
	for _, tc := range []struct{ setting, want string }{
		{"", account.HomeDir},
		{"inherit", parent},
		{explicit, explicit},
	} {
		factory, err := NewFactory("/bin/cat", nil, &Options{
			HomeDir: tc.setting, WorkDir: ".", CloseSignal: int(syscall.SIGHUP),
		})
		if err != nil {
			t.Fatal(err)
		}
		slave, err := factory.New(map[string][]string{"home-dir": {"/"}}, nil)
		if err != nil {
			t.Fatal(err)
		}
		env := slave.(*LocalCommand).cmd.Env
		slave.Close()
		var homes []string
		for _, entry := range env {
			if strings.HasPrefix(entry, "HOME=") {
				homes = append(homes, entry)
			}
		}
		if !slices.Equal(homes, []string{"HOME=" + tc.want}) || os.Getenv("HOME") != parent {
			t.Fatalf("setting %q: child %q, parent HOME=%q", tc.setting, homes, os.Getenv("HOME"))
		}
	}
}

func TestInvalidHomeDir(t *testing.T) {
	dir := t.TempDir()
	for _, path := range []string{"relative", filepath.Join(dir, "missing"), "/bin/sh"} {
		if _, err := NewFactory("bash", nil, &Options{HomeDir: path, WorkDir: "."}); err == nil || !strings.Contains(err.Error(), "--home-dir") {
			t.Errorf("home-dir %q: expected home directory error, got %v", path, err)
		}
	}
}

func TestLoginShellArgs(t *testing.T) {
	login := []string{"--login", "-i"}
	for _, tc := range []struct {
		command           string
		enabled           bool
		args, extra, want []string
	}{
		{"bash", true, nil, nil, login},
		{"/bin/bash", true, []string{"-i"}, nil, login},
		{"bash", false, nil, nil, nil},
		{"bash", true, []string{"--login"}, nil, []string{"--login"}},
		{"bash", true, []string{"--norc", "-i"}, nil, []string{"--norc", "-i"}},
		{"bash", true, []string{"-c", "pwd"}, nil, []string{"-c", "pwd"}},
		{"bash", true, []string{"run.sh"}, nil, []string{"run.sh"}},
		{"bash", true, nil, []string{"-c", "pwd"}, []string{"-c", "pwd"}},
		{"sh", true, nil, nil, nil},
		{"tmux", true, []string{"bash"}, nil, []string{"bash"}},
	} {
		f := Factory{command: tc.command, argv: tc.args, options: &Options{LoginShell: tc.enabled}}
		if got := f.commandArgs(tc.extra); !slices.Equal(got, tc.want) {
			t.Errorf("%s %q + %q: got %q, want %q", tc.command, tc.args, tc.extra, got, tc.want)
		}
	}
}
