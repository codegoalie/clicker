// Package bootstrap holds the scripts run inside a new Sprite.
package bootstrap

import (
	_ "embed"
	"strings"

	"github.com/codegoalie/clicker/internal/shell"
)

//go:embed bootstrap.sh
var script string

// Params are the values passed to the bootstrap script.
type Params struct {
	RepoURL  string
	RepoName string
	Prompt   string
}

// Script returns the full script: shell-quoted assignments, then the body.
func Script(p Params) string {
	var b strings.Builder
	b.WriteString("REPO_URL=" + shell.Quote(p.RepoURL) + "\n")
	b.WriteString("REPO_NAME=" + shell.Quote(p.RepoName) + "\n")
	b.WriteString("PROMPT=" + shell.Quote(p.Prompt) + "\n")
	b.WriteString(script)
	return b.String()
}

// EnsureAgent is the guest command that starts the tmux session if missing.
const EnsureAgent = `bash "$HOME/.config/clicker/agent.sh" ensure`
