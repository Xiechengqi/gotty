package localcommand

import (
	"bufio"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/rivo/uniseg"
)

// A test PTY invokes this binary just as production shells invoke GoTTY.
func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == "--internal-render-prompt" {
		RenderPrompt(os.Args[2:])
		return
	}
	os.Exit(m.Run())
}

func TestPromptPath(t *testing.T) {
	for _, tc := range []struct{ path, want string }{
		{"/", "/"}, {"/home/me", "~"}, {"/home/me/project", "~/project"},
		{"/home/me/a/b", "~/a/b"}, {"/home/me/a/b/c", "…/b/c"},
		{"/home/me2", "/home/me2"}, {"/data/projects", "/data/projects"},
		{"/data/projects/gotty/src", "…/gotty/src"},
	} {
		if got := promptPath(tc.path, "/home/me", 2); got != tc.want {
			t.Errorf("%q: %q, want %q", tc.path, got, tc.want)
		}
	}
	if got := promptPath("/a/b/c", "/", 0); got != "/a/b/c" {
		t.Error(got)
	}
}

func TestPromptLayout(t *testing.T) {
	c := promptConfig{Style: "compact", Palette: "plain", Depth: 2, User: true, Status: true, Adaptive: true}
	p := promptInfo{root: true, user: "root", host: "desk", path: "/data/projects/gotty", cols: 120}
	check := func(want string) {
		t.Helper()
		if got := c.render(p); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
	check("root  …/projects/gotty  ❯ ")
	c.Git, c.Dirty = true, true
	p.branch, p.dirty, p.status = "main", true, 127
	check("root  …/projects/gotty  git:main*  ✗ 127  ❯ ")
	p.cols = 60
	check("root  gotty  ✗ 127  ❯ ")
	p.cols, p.status = 40, 0
	check("gotty # ")
	p.cols = 120
	p.root = false
	c.Style = "minimal"
	check("gotty $ ")
	c.Style, c.Host, c.Git = "classic", true, false
	check("root@desk:…/projects/gotty$ ")
	c.Style = "multiline"
	check("╭─ root@desk  …/projects/gotty\n╰─ ❯ ")
	c.Template = "{user}@{host} [{path}] {symbol}"
	check("root@desk […/projects/gotty] ❯ ")
}

func TestPromptWidthAndEscapes(t *testing.T) {
	c := promptConfig{Style: "compact", Palette: "plain", Depth: 2, Adaptive: true, User: true, Host: true, Git: true, Status: true}
	p := promptInfo{user: "long-user-name", host: "long-hostname", path: "/very-long/目录-🧑‍💻-é文件夹-一二三四五六七八九十很长的路径", status: 127, branch: "long-branch-name"}
	for cols := 12; cols <= 200; cols++ {
		p.cols = cols
		got := c.render(p)
		if w := uniseg.StringWidth(got); w > cols*45/100 {
			t.Fatalf("%d cols: %q is %d cells", cols, got, w)
		}
	}
	if got := fit("a👨‍👩‍👧‍👦b长路径", 5); got != "a…径" {
		t.Error(got)
	}
	p.path = "/a/evil\x1b]0;title\a\n\x01\x02"
	if got := c.render(p); strings.ContainsAny(got, "\x1b\a\n\001\002") {
		t.Fatal(got)
	}
	c.Shell, c.Template = "zsh", "%F{red} {symbol}"
	if got := c.render(p); got != "%%F{red} ❯ " {
		t.Fatal(got)
	}
	c.Template = ""
	c.Palette, c.Shell = "theme", "bash"
	if got := c.render(p); !strings.Contains(got, "\001\033[1;36m\002") || !strings.HasSuffix(got, "\001\033[0m\002 ") {
		t.Fatalf("unbalanced prompt: %q", got)
	}
	c.Shell = "zsh"
	if got := c.paint("%F{red}x", "31"); !strings.Contains(got, "%%F{red}x") {
		t.Fatal(got)
	}
}

func TestPromptSelection(t *testing.T) {
	for _, o := range []Options{{PromptStyle: "bad"}, {PromptPalette: "bad"}, {PromptPathDepth: -1}, {PromptTemplate: "x\n"}} {
		if o.validatePrompt() == nil {
			t.Errorf("accepted invalid options: %+v", o)
		}
	}
	for _, shell := range []string{"sh", "tmux", "zsh", "fish", "python"} {
		if (&Options{PromptStyle: "auto"}).promptConfig(shell) != nil {
			t.Fatalf("auto changed %s", shell)
		}
	}
	if (&Options{PromptStyle: "off"}).promptConfig("bash") != nil {
		t.Fatal("off was ignored")
	}
}

func TestGitPrompt(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	for _, key := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR", "GIT_OBJECT_DIRECTORY"} {
		t.Setenv(key, "")
		if err := os.Unsetenv(key); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(t.TempDir())
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	for _, args := range [][]string{{"init", "-q"}, {"symbolic-ref", "HEAD", "refs/heads/feature/demo"}} {
		if err := exec.Command("git", args...).Run(); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile("changed", nil, 0600); err != nil {
		t.Fatal(err)
	}
	for _, enabled := range []bool{false, true} {
		if branch, dirty := gitInfo(enabled); branch != "feature/demo" || dirty != enabled {
			t.Fatalf("%q, %v", branch, dirty)
		}
	}
}

func TestBashPromptPTY(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash not installed")
	}
	t.Setenv("GORACE", "atexit_sleep_ms=0")
	t.Setenv("PROMPT_COMMAND", "")
	t.Setenv("HISTFILE", os.DevNull)
	t.Setenv("INPUTRC", os.DevNull)
	home := t.TempDir()
	for file, text := range map[string]string{
		".bashrc": `PS1='\u@\h:\w\$ '
PROMPT_COMMAND=('printf "hook=%s\n" "$?"' 'echo second')
HISTFILE="$HOME/test_history"
`,
		"test_history": "printf remembered\n",
	} {
		if err := os.WriteFile(filepath.Join(home, file), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	f, err := NewFactory(bash, nil, &Options{
		PromptStyle: "auto", PromptPalette: "plain", PromptStatus: true, PromptAdaptive: true, PromptPathDepth: 2,
		HomeDir: home, CloseSignal: int(syscall.SIGHUP), CloseTimeout: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	slave, err := f.New(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	cmd := slave.(*LocalCommand)
	defer cmd.Close()
	reader := bufio.NewReader(cmd)
	waitFor := func(suffix string) string {
		t.Helper()
		if err := cmd.pty.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
			t.Fatal(err)
		}
		var out strings.Builder
		for !strings.HasSuffix(out.String(), suffix) {
			b, err := reader.ReadByte()
			if err != nil {
				t.Fatalf("waiting for %q: %v, read %q", suffix, err, out.String())
			}
			out.WriteByte(b)
		}
		return out.String()
	}
	run := func(input, suffix string) string {
		t.Helper()
		if _, err := cmd.Write([]byte(input + "\n")); err != nil {
			t.Fatal(err)
		}
		return waitFor(suffix)
	}
	waitFor("~  ❯ ")
	if out := run("false", "✗ 1  ❯ "); !strings.Contains(out, "hook=1\r\nsecond") {
		t.Fatal(out)
	}
	if out := run("echo code=$?; history 5", "~  ❯ "); !strings.Contains(out, "code=1") || !strings.Contains(out, "printf remembered") || strings.Contains(out, "__gotty_") {
		t.Fatal(out)
	}
	bad := "$(touch PWNED)"
	if err := os.Mkdir(filepath.Join(home, bad), 0700); err != nil {
		t.Fatal(err)
	}
	run("cd '"+bad+"'", "~/"+bad+"  ❯ ")
	if _, err := os.Stat(filepath.Join(home, bad, "PWNED")); !os.IsNotExist(err) {
		t.Fatal("path was executed")
	}
	if err := cmd.ResizeTerminal(35, 24); err != nil {
		t.Fatal(err)
	}
	suffix := "$ "
	if os.Geteuid() == 0 {
		suffix = "# "
	}
	run("cd ~", "~ "+suffix)
}

func TestPromptBypassPTY(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash not installed")
	}
	t.Setenv("HISTFILE", os.DevNull)
	t.Setenv("INPUTRC", os.DevNull)
	t.Setenv("PROMPT_COMMAND", "")
	home := t.TempDir()
	if err := os.WriteFile(filepath.Join(home, ".bashrc"), []byte("PS1='CUSTOM> '\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, style string
		args, extra []string
		wrapped     bool
	}{
		{"custom", "auto", nil, nil, true},
		{"off", "off", nil, nil, false},
		{"explicit", "compact", []string{"--noprofile", "-i"}, nil, false},
		{"url", "compact", nil, []string{"-i"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, err := NewFactory(bash, tc.args, &Options{HomeDir: home, PromptStyle: tc.style, CloseSignal: int(syscall.SIGHUP), CloseTimeout: 1})
			if err != nil {
				t.Fatal(err)
			}
			slave, err := f.New(map[string][]string{"arg": tc.extra}, nil)
			if err != nil {
				t.Fatal(err)
			}
			cmd := slave.(*LocalCommand)
			defer cmd.Close()
			if (cmd.prompt != nil) != tc.wrapped {
				t.Fatal("unexpected prompt selection")
			}
			if err := cmd.pty.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
				t.Fatal(err)
			}
			out, err := bufio.NewReader(cmd).ReadString('>')
			if err != nil || !strings.HasSuffix(out, "CUSTOM>") {
				t.Fatalf("got %q, %v", out, err)
			}
		})
	}
}
