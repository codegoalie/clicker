// Package bootstrap holds the scripts run inside a new Sprite.
package bootstrap

import (
	_ "embed"
	"strings"

	"github.com/codegoalie/clicker/internal/shell"
)

//go:embed bootstrap.sh
var script string

//go:embed base.sh
var baseScript string

//go:embed seed.sh
var seedScript string

//go:embed notify.sh
var notifyScript string

// installNotify is a shell function, shared by both scripts, that writes the
// embedded notification hook into the guest.
func installNotify() string {
	return "install_notify() {\nmkdir -p \"$HOME/.config/clicker\"\ncat > \"$HOME/.config/clicker/notify.sh\" <<'CLICKER_NOTIFY_EOF'\n" +
		notifyScript + "CLICKER_NOTIFY_EOF\nchmod 700 \"$HOME/.config/clicker/notify.sh\"\n}\n"
}

// shared is the function library prepended to both scripts.
func shared() string { return seedScript + "\n" + installNotify() }

// Params are the values passed to the bootstrap script.
type Params struct {
	RepoURL  string
	RepoName string
	Prompt   string
}

// Script returns the full script: shell-quoted assignments, shared functions, then the body.
func Script(p Params) string {
	var b strings.Builder
	b.WriteString("REPO_URL=" + shell.Quote(p.RepoURL) + "\n")
	b.WriteString("REPO_NAME=" + shell.Quote(p.RepoName) + "\n")
	b.WriteString("PROMPT=" + shell.Quote(p.Prompt) + "\n")
	b.WriteString(shared() + "\n")
	b.WriteString(script)
	return b.String()
}

// BaseScript returns the script that provisions the golden base Sprite.
func BaseScript() string { return shared() + "\n" + baseScript }

// EnsureAgent is the guest command that starts the tmux session if missing.
const EnsureAgent = `bash "$HOME/.config/clicker/agent.sh" ensure`
