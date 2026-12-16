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

//go:embed agent.sh
var agentScript string

//go:embed run-claude.sh
var runClaudeScript string

//go:embed wake.py
var wakeScript string

// installFile returns a shell function that atomically (write + mv, so a running
// script is never overwritten in place) installs content into the guest.
func installFile(fn, name, mode, content string) string {
	d := "CLICKER_" + strings.ToUpper(fn) + "_EOF"
	return fn + "() {\nmkdir -p \"$HOME/.config/clicker\"\ncat > \"$HOME/.config/clicker/." + name + ".new\" <<'" + d + "'\n" +
		content + d + "\nchmod " + mode + " \"$HOME/.config/clicker/." + name + ".new\"\nmv \"$HOME/.config/clicker/." + name + ".new\" \"$HOME/.config/clicker/" + name + "\"\n}\n"
}

// installAgentFiles installs agent.sh, run-claude.sh and wake.py.
func installAgentFiles() string {
	return installFile("install_agent_sh", "agent.sh", "755", agentScript) +
		installFile("install_run_claude", "run-claude.sh", "755", runClaudeScript) +
		installFile("install_wake_py", "wake.py", "700", wakeScript) +
		"install_agent_files() { install_agent_sh; install_run_claude; install_wake_py; }\n" +
		`install_wake() {
CFG="$HOME/.config/clicker"
if [ ! -s "$CFG/wake-key" ]; then
  ( umask 077; python3 -c 'import secrets;print(secrets.token_urlsafe(24))' > "$CFG/wake-key" )
fi
chmod 600 "$CFG/wake-key"
sprite-env service delete wake >/dev/null 2>&1 || true
sprite-env service register wake --restart always --port 8099 --protocol http -- python3 "$CFG/wake.py" >/dev/null
}
`
}

// shared is the function library prepended to the scripts.
func shared() string { return seedScript + "\n" + installNotify() + installAgentFiles() }

// RemoteScript refreshes the agent, notify and wake pieces on an existing task.
func RemoteScript() string {
	return shared() + "\nmain() {\ninstall_notify\ninstall_agent_files\ninstall_wake\n}\nmain </dev/null\n"
}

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
