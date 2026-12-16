package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/codegoalie/clicker/internal/bootstrap"
	"github.com/codegoalie/clicker/internal/sprites"
)

var remoteURLRe = regexp.MustCompile(`https://claude\.ai/code/session_[A-Za-z0-9]+`)

const (
	// Remote Control needs a full claude.ai login, so the setup-token env var must be unset.
	claudeNoToken = `env -u CLAUDE_CODE_OAUTH_TOKEN claude`
	restartAgent  = `tmux kill-session -t agent 2>/dev/null; ` + bootstrap.EnsureAgent
)

func remoteCmd(backend func() sprites.Backend) *cobra.Command {
	var off, force bool
	c := &cobra.Command{
		Use:   "remote <task>",
		Short: "Enable (or --off disable) Claude Code Remote Control for a task",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := ValidateTask(args[0]); err != nil {
				return err
			}
			if off {
				return remoteOff(cmd, backend(), args[0], force)
			}
			return remoteOn(cmd, backend(), args[0], force)
		},
	}
	c.Flags().BoolVar(&off, "off", false, "disable Remote Control and log out")
	c.Flags().BoolVar(&force, "force", false, "restart even if the agent is mid-turn")
	return c
}

// guestOut runs a guest command and returns its stdout.
func guestOut(ctx context.Context, b sprites.Backend, task, script string, errw redactWriter) (string, error) {
	var out bytes.Buffer
	err := b.Guest(ctx, task, script, nil, &out, errw)
	return out.String(), err
}

func loggedIn(ctx context.Context, b sprites.Backend, task string, errw redactWriter) bool {
	out, _ := guestOut(ctx, b, task, claudeNoToken+` auth status </dev/null 2>/dev/null`, errw)
	var st struct {
		LoggedIn   bool   `json:"loggedIn"`
		AuthMethod string `json:"authMethod"`
	}
	return json.Unmarshal([]byte(out), &st) == nil && st.LoggedIn && st.AuthMethod == "claude.ai"
}

func checkBusy(ctx context.Context, b sprites.Backend, task string, force bool, errw redactWriter) error {
	out, err := guestOut(ctx, b, task, `[ -e ~/.config/clicker/busy ] && echo busy; true`, errw)
	if err != nil {
		return err
	}
	if strings.TrimSpace(out) == "busy" && !force {
		return fmt.Errorf("%s: the agent is mid-turn and a restart would interrupt it (use --force to override)", task)
	}
	return nil
}

func remoteOn(cmd *cobra.Command, b sprites.Backend, task string, force bool) error {
	ctx := cmd.Context()
	errw := redactWriter{w: cmd.ErrOrStderr()}
	if err := checkBusy(ctx, b, task, force, errw); err != nil {
		return err
	}
	if !loggedIn(ctx, b, task, errw) {
		fmt.Fprintln(cmd.ErrOrStderr(), "not logged in to claude.ai in this task; starting login")
		loginCtx, cancel := ctx, context.CancelFunc(func() {})
		if !stdinIsTTY() {
			// Without a terminal nobody can complete the browser flow; do not hang.
			fmt.Fprintln(cmd.ErrOrStderr(), "warning: stdin is not a terminal; login will time out in 30s")
			loginCtx, cancel = context.WithTimeout(ctx, 30*time.Second)
		}
		argv := b.AttachArgs(task, claudeNoToken+` auth login`)
		c := exec.CommandContext(loginCtx, argv[0], argv[1:]...)
		c.Stdin, c.Stdout, c.Stderr = os.Stdin, redactWriter{w: os.Stdout}, redactWriter{w: os.Stderr}
		_ = c.Run()
		cancel()
		if !loggedIn(ctx, b, task, errw) {
			return fmt.Errorf("login did not complete: %s is still not logged in; run `clicker remote %s` from an interactive terminal", task, task)
		}
	}
	if _, err := guestOut(ctx, b, task, `mkdir -p ~/.config/clicker && touch ~/.config/clicker/remote`, errw); err != nil {
		return err
	}
	if _, err := guestOut(ctx, b, task, restartAgent, errw); err != nil {
		return fmt.Errorf("restarting agent: %w", err)
	}
	fmt.Fprintln(cmd.ErrOrStderr(), "waiting for Remote Control session URL")
	deadline := time.Now().Add(30 * time.Second)
	var pane string
	for {
		pane, _ = guestOut(ctx, b, task, `tmux capture-pane -pt agent -J 2>/dev/null`, errw)
		if u := remoteURLRe.FindString(pane); u != "" {
			if _, err := guestOut(ctx, b, task, `printf '%s\n' '`+u+`' > ~/.config/clicker/remote-url`, errw); err != nil {
				return err
			}
			fmt.Fprintln(cmd.OutOrStdout(), u)
			return nil
		}
		if time.Now().After(deadline) {
			break
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
	lines := strings.Split(strings.TrimSpace(pane), "\n")
	if len(lines) > 10 {
		lines = lines[len(lines)-10:]
	}
	red := redactWriter{w: cmd.ErrOrStderr()}
	fmt.Fprintln(red, "no session URL after 30s; last pane lines:\n"+strings.Join(lines, "\n"))
	return fmt.Errorf("remote control enabled but session URL not found; try `clicker attach %s`", task)
}

func remoteOff(cmd *cobra.Command, b sprites.Backend, task string, force bool) error {
	ctx := cmd.Context()
	errw := redactWriter{w: cmd.ErrOrStderr()}
	if err := checkBusy(ctx, b, task, force, errw); err != nil {
		return err
	}
	_, _ = guestOut(ctx, b, task, `rm -f ~/.config/clicker/remote ~/.config/clicker/remote-url; `+claudeNoToken+` auth logout </dev/null`, errw)
	if _, err := guestOut(ctx, b, task, restartAgent, errw); err != nil {
		return fmt.Errorf("restarting agent: %w", err)
	}
	fmt.Fprintf(cmd.OutOrStdout(), "remote control off for %s\n", task)
	return nil
}

func stdinIsTTY() bool {
	fi, err := os.Stdin.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}
