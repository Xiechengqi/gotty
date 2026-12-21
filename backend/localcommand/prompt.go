package localcommand

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
)

//go:embed prompt.bash
var bashInit string

type promptConfig struct {
	Shell, Style, Palette, Template          string
	Depth                                    int
	User, Host, Git, Dirty, Status, Adaptive bool
}

func (o *Options) validatePrompt() error {
	switch o.PromptStyle {
	case "", "auto", "off", "classic", "compact", "minimal", "multiline":
	default:
		return fmt.Errorf("invalid --prompt-style %q", o.PromptStyle)
	}
	switch o.PromptPalette {
	case "", "theme", "warm", "plain":
	default:
		return fmt.Errorf("invalid --prompt-palette %q", o.PromptPalette)
	}
	if o.PromptPathDepth < 0 {
		return fmt.Errorf("--prompt-path-depth must not be negative")
	}
	if len(o.PromptTemplate) > 512 || strings.IndexFunc(o.PromptTemplate, unicode.IsControl) >= 0 {
		return fmt.Errorf("--prompt-template must be a single line of at most 512 bytes without control characters")
	}
	return nil
}

func (o *Options) promptConfig(shell string) *promptConfig {
	if o.PromptStyle == "" || o.PromptStyle == "off" {
		return nil
	}
	switch shell {
	case "bash":
	case "fish", "zsh":
		if o.PromptStyle == "auto" {
			return nil
		}
	default:
		return nil
	}
	return &promptConfig{
		Shell: shell, Style: o.PromptStyle, Palette: o.PromptPalette, Template: o.PromptTemplate,
		Depth: o.PromptPathDepth, User: o.PromptUser, Host: o.PromptHost, Git: o.PromptGit,
		Dirty: o.PromptGitDirty, Status: o.PromptStatus, Adaptive: o.PromptAdaptive,
	}
}

func (c promptConfig) prepare(cmd *exec.Cmd) (func(), error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	// Only fixed code is interpreted by shells. The template and executable
	// path travel as data and are copied to unexported variables at startup.
	data, err := json.Marshal(c)
	if err != nil {
		return nil, err
	}
	cmd.Env = slices.DeleteFunc(cmd.Env, func(entry string) bool {
		return strings.HasPrefix(entry, "_GOTTY_")
	})
	cmd.Env = append(cmd.Env, "_GOTTY_RENDERER="+exe, "_GOTTY_PROMPT_CONFIG="+string(data))
	switch c.Shell {
	case "bash":
		login := slices.Contains(cmd.Args[1:], "--login")
		if login {
			cmd.Args = []string{cmd.Args[0], "--login", "--noprofile", "-i"}
		} else {
			cmd.Args = []string{cmd.Args[0], "--norc", "-i"}
		}
		// Postpone history loading until the profile has chosen HISTFILE.
		if hist, ok := os.LookupEnv("HISTFILE"); ok {
			cmd.Env = append(cmd.Env, "_GOTTY_HISTORY="+hist)
		}
		if previous, ok := os.LookupEnv("PROMPT_COMMAND"); ok {
			cmd.Env = append(cmd.Env, "_GOTTY_PREVIOUS_HOOK="+previous)
		}
		cmd.Env = append(cmd.Env, "_GOTTY_STYLE="+c.Style, "HISTFILE=", "PROMPT_COMMAND="+bashInit)
	case "fish":
		cmd.Args = append(cmd.Args, "-C", fishInit)
	case "zsh":
		return prepareZsh(cmd)
	}
	return nil, nil
}

const fishInit = `set -g __gotty_exe "$_GOTTY_RENDERER"
set -g __gotty_config "$_GOTTY_PROMPT_CONFIG"
set -e _GOTTY_RENDERER
set -e _GOTTY_PROMPT_CONFIG
function fish_prompt
    set -l rc $status
    "$__gotty_exe" --internal-render-prompt "$__gotty_config" "$rc" "$COLUMNS"; or printf '> '
end`

// Zsh has no --rcfile. Restore ZDOTDIR before loading the user's interactive
// file so later nested shells and history use their normal paths.
func prepareZsh(cmd *exec.Cmd) (func(), error) {
	dir, err := os.MkdirTemp("", "gotty-zsh-")
	if err != nil {
		return nil, err
	}
	cleanup := func() {
		_ = os.Remove(filepath.Join(dir, ".zshrc"))
		_ = os.Remove(filepath.Join(dir, ".zshenv"))
		_ = os.Remove(dir)
	}
	files := map[string]string{
		".zshenv": `__gotty_dir=$ZDOTDIR
if (( ${+_GOTTY_ZDOTDIR} )); then export ZDOTDIR=$_GOTTY_ZDOTDIR; else unset ZDOTDIR; fi
unset _GOTTY_ZDOTDIR
[[ ! -r ${ZDOTDIR-$HOME}/.zshenv ]] || source "${ZDOTDIR-$HOME}/.zshenv"
if (( ${+ZDOTDIR} )); then __gotty_user_dir=$ZDOTDIR; fi
ZDOTDIR=$__gotty_dir
unset __gotty_dir
`,
		".zshrc": `if (( ${+__gotty_user_dir} )); then export ZDOTDIR=$__gotty_user_dir; else unset ZDOTDIR; fi
unset __gotty_user_dir
typeset -g __gotty_exe=$_GOTTY_RENDERER __gotty_config=$_GOTTY_PROMPT_CONFIG
unset _GOTTY_RENDERER _GOTTY_PROMPT_CONFIG
[[ ! -r ${ZDOTDIR-$HOME}/.zshrc ]] || source "${ZDOTDIR-$HOME}/.zshrc"
setopt promptsubst promptpercent
unsetopt promptbang
PROMPT='$("$__gotty_exe" --internal-render-prompt "$__gotty_config" "$?" "$COLUMNS" || printf "> ")'
`,
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0600); err != nil {
			cleanup()
			return nil, err
		}
	}
	if prev, ok := os.LookupEnv("ZDOTDIR"); ok {
		cmd.Env = append(cmd.Env, "_GOTTY_ZDOTDIR="+prev)
	}
	cmd.Env = append(cmd.Env, "ZDOTDIR="+dir)
	return cleanup, nil
}
