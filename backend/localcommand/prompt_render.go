package localcommand

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/rivo/uniseg"
)

// RenderPrompt runs in a short-lived helper invoked by the interactive shell.
// Use the shell's current environment and directory, not the server's startup cwd.
func RenderPrompt(args []string) {
	var c promptConfig
	if len(args) != 3 || json.Unmarshal([]byte(args[0]), &c) != nil {
		fmt.Print("> ")
		return
	}
	cols, _ := strconv.Atoi(args[2])
	status, _ := strconv.Atoi(args[1])
	cwd, err := os.Getwd()
	if err != nil {
		cwd = "?"
	}
	info := promptInfo{path: cwd, home: os.Getenv("HOME"), root: os.Geteuid() == 0, status: status, cols: cols}
	if c.User {
		info.user = strconv.Itoa(os.Geteuid())
		if account, err := user.Current(); err == nil {
			info.user = account.Username
		}
	}
	if c.Host {
		host, _ := os.Hostname()
		info.host, _, _ = strings.Cut(host, ".")
	}
	if c.Git && c.Style != "minimal" && (!c.Adaptive || cols >= 80) {
		info.branch, info.dirty = gitInfo(c.Dirty && (!c.Adaptive || cols >= 120))
	}
	if _, ok := os.LookupEnv("NO_COLOR"); ok {
		c.Palette = "plain"
	}
	fmt.Print(c.render(info))
}

// Drain stdout without retaining a potentially large git status listing.
type gitOutput struct{ buf strings.Builder }

func (out *gitOutput) Write(data []byte) (int, error) {
	const limit = 4096
	out.buf.Write(data[:min(len(data), limit-out.buf.Len())])
	return len(data), nil
}

func gitInfo(dirty bool) (string, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	git := func(args ...string) string {
		cmd := exec.CommandContext(ctx, "git", append([]string{"--no-optional-locks", "-c", "core.fsmonitor=false"}, args...)...)
		cmd.WaitDelay = 40 * time.Millisecond
		var out gitOutput
		cmd.Stdout = &out
		if err := cmd.Run(); err != nil {
			return ""
		}
		return strings.TrimSpace(out.buf.String())
	}
	name := git("symbolic-ref", "--quiet", "--short", "HEAD")
	if name == "" {
		name = git("rev-parse", "--short", "HEAD")
	}
	return name, dirty && name != "" && git("status", "--porcelain", "--ignore-submodules", "--untracked-files=normal") != ""
}

type promptInfo struct {
	user, host, path, home, branch string
	dirty, root                    bool
	status, cols                   int
}

// Never allow untrusted paths or refs to inject ANSI, OSC or Readline markers.
func safeText(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.In(r, unicode.Bidi_Control) || r == '\u2028' || r == '\u2029' {
			return '?'
		}
		return r
	}, s)
}

func promptPath(path, home string, depth int) string {
	if home != "" && home != "/" {
		home = filepath.Clean(home)
		if path == home {
			return "~"
		}
		if strings.HasPrefix(path, home+"/") {
			path = "~" + path[len(home):]
		}
	}
	if depth > 0 {
		parts := strings.Split(path, "/")
		if depth < len(parts)-1 {
			return "…/" + strings.Join(parts[len(parts)-depth:], "/")
		}
	}
	return path
}

// Truncate between grapheme clusters, giving the suffix the extra cell.
func fit(s string, width int) string {
	if width <= 0 {
		return ""
	}
	if uniseg.StringWidth(s) <= width {
		return s
	}
	left, right := (width-1)/2, width/2
	var clusters []string
	g := uniseg.NewGraphemes(s)
	for g.Next() {
		clusters = append(clusters, g.Str())
	}
	i, j := 0, len(clusters)
	for i < j && left > 0 {
		left -= uniseg.StringWidth(clusters[i])
		if left < 0 {
			break
		}
		i++
	}
	for j > i && right > 0 {
		right -= uniseg.StringWidth(clusters[j-1])
		if right < 0 {
			break
		}
		j--
	}
	return strings.Join(clusters[:i], "") + "…" + strings.Join(clusters[j:], "")
}

func (c promptConfig) paint(s, color string) string {
	if s == "" {
		return ""
	}
	if c.Shell == "zsh" {
		s = strings.ReplaceAll(s, "%", "%%")
	}
	if c.Palette == "plain" {
		return s
	}
	code := func(n string) string {
		esc := "\033[" + n + "m"
		switch c.Shell {
		case "bash":
			return "\001" + esc + "\002"
		case "zsh":
			return "%{" + esc + "%}"
		}
		return esc
	}
	return code("1;"+color) + s + code("0")
}

func (c promptConfig) render(p promptInfo) string {
	if p.cols <= 0 || p.cols > 65535 {
		p.cols = 80
	}
	path := safeText(promptPath(p.path, p.home, c.Depth))
	name, host, branch := safeText(p.user), safeText(p.host), safeText(p.branch)
	if !c.User {
		name = ""
	}
	if !c.Host {
		host = ""
	}
	if !c.Git {
		branch = ""
	}
	if c.Style == "minimal" || c.Adaptive && p.cols < 50 {
		name, host, branch = "", "", ""
	}
	if c.Style == "minimal" || c.Adaptive && p.cols < 80 {
		path = filepath.Base(path)
		branch = ""
	}
	status := ""
	if c.Status && p.status != 0 {
		status = "✗ " + strconv.Itoa(p.status)
	}
	symbol := "❯"
	if c.Style == "classic" || c.Style == "minimal" || c.Adaptive && p.cols < 50 {
		symbol = "$"
		if p.root {
			symbol = "#"
		}
	}
	userColor, pathColor, gitColor := "32", "36", "35"
	if c.Palette == "warm" {
		userColor, pathColor, gitColor = "36", "33", "34"
	}
	if p.root {
		userColor = "31"
	}
	dirty := ""
	if c.Dirty && p.dirty && branch != "" {
		dirty = "*"
	}
	if c.Adaptive {
		budget := max(4, p.cols*45/100)
		// Reserve a space after the symbol and separate each visible field.
		free := func() int {
			n := budget - uniseg.StringWidth(symbol) - 3
			if name != "" || host != "" {
				n -= uniseg.StringWidth(name+host) + 2
			}
			if name != "" && host != "" {
				n--
			}
			if status != "" {
				n -= uniseg.StringWidth(status) + 2
			}
			if branch != "" {
				n -= uniseg.StringWidth(branch+dirty) + 6
			}
			return n
		}
		if free() < uniseg.StringWidth(path) {
			host = ""
		}
		if free() < uniseg.StringWidth(path) {
			dirty = ""
			branch = fit(branch, 10)
		}
		if free() < min(12, uniseg.StringWidth(path)) {
			branch = ""
		}
		if free() < min(6, uniseg.StringWidth(path)) {
			name = ""
		}
		if free() < 2 {
			status = ""
		}
		path = fit(path, max(1, free()))
	}
	if branch != "" {
		branch = "git:" + branch
	} else {
		dirty = ""
	}
	who := c.paint(name, userColor)
	machine := c.paint(host, "35")
	dir := c.paint(path, pathColor)
	ref := c.paint(branch, gitColor) + c.paint(dirty, "33")
	failure := c.paint(status, "31")
	mark := c.paint(symbol, "32")
	if status != "" {
		mark = c.paint(symbol, "31")
	}
	if c.Template != "" {
		template := safeText(c.Template)
		if c.Shell == "zsh" {
			template = strings.ReplaceAll(template, "%", "%%")
		}
		return strings.NewReplacer("{user}", who, "{host}", machine, "{path}", dir, "{git}", ref, "{status}", failure, "{symbol}", mark).Replace(template) + " "
	}
	if who != "" && machine != "" {
		who += "@"
	}
	who += machine
	if c.Style == "classic" && who != "" {
		dir = who + ":" + dir
		who = ""
	}
	var fields []string
	for _, v := range []string{who, dir, ref, failure} {
		if v != "" {
			fields = append(fields, v)
		}
	}
	line := strings.Join(fields, "  ")
	if c.Style == "multiline" && (!c.Adaptive || p.cols >= 50) {
		return "╭─ " + line + "\n╰─ " + mark + " "
	}
	if c.Style == "classic" && ref == "" && failure == "" {
		return line + mark + " "
	}
	if c.Style == "minimal" || (c.Adaptive && p.cols < 50) {
		return line + " " + mark + " "
	}
	return line + "  " + mark + " "
}
