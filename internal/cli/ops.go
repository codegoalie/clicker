package cli

import (
	"archive/tar"
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"github.com/codegoalie/clicker/internal/bootstrap"
	"github.com/codegoalie/clicker/internal/shell"
	"github.com/codegoalie/clicker/internal/sprites"
)

const stampLayout = "20060102-150405"

var checkpointNameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$`)

// ValidateCheckpointName checks a user-chosen checkpoint name.
func ValidateCheckpointName(s string) error {
	if !checkpointNameRe.MatchString(s) {
		return fmt.Errorf("invalid checkpoint name %q: use letters, digits, '_', '.' and '-' (max 64, starting with a letter or digit)", s)
	}
	return nil
}

// stampedName returns "<prefix>-YYYYMMDD-HHMMSS" in UTC.
func stampedName(prefix string, t time.Time) string {
	return prefix + "-" + t.UTC().Format(stampLayout)
}

// redactBytes applies the secret patterns and extra literals to the whole of p.
func redactBytes(p []byte, extra []string) []byte {
	p = secretRe.ReplaceAll(p, []byte("[REDACTED]"))
	for _, x := range extra {
		if x != "" {
			p = bytes.ReplaceAll(p, []byte(x), []byte("[REDACTED]"))
		}
	}
	return p
}

// emitRedacted redacts the complete text first and writes it in one call, so a
// secret can never straddle two writes.
func emitRedacted(w io.Writer, text string, extra []string) error {
	_, err := w.Write(redactBytes([]byte(text), extra))
	return err
}

// lastLines returns the last n lines of text.
func lastLines(lines []string, n int) []string {
	if n > 0 && len(lines) > n {
		return lines[len(lines)-n:]
	}
	return lines
}

// trimPane right-trims every line and drops trailing blank lines.
func trimPane(s string) []string {
	lines := strings.Split(s, "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " \t\r")
	}
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// decodeServiceLogs turns `service logs --json` NDJSON into "<time> <stream> <line>" lines.
func decodeServiceLogs(raw [][]byte) []string {
	var out []string
	for _, l := range raw {
		var e struct {
			Type   string `json:"type"`
			AtMS   int64  `json:"at_ms"`
			Stream string `json:"stream"`
			Data   string `json:"data"`
		}
		if json.Unmarshal(l, &e) != nil || e.Type != "log" {
			continue
		}
		ts := time.UnixMilli(e.AtMS).UTC().Format("2006-01-02T15:04:05Z")
		for _, line := range strings.Split(strings.TrimRight(e.Data, "\n"), "\n") {
			out = append(out, fmt.Sprintf("%s %s %s", ts, e.Stream, strings.TrimRight(line, "\r")))
		}
	}
	return out
}

// clickerSprite returns an error unless the task Sprite exists and carries the clicker label.
func clickerSprite(ctx context.Context, sc sprites.Client, name string) error {
	sp, err := sc.Get(ctx, name)
	if err != nil {
		return err
	}
	if sp == nil {
		return fmt.Errorf("sprite %s not found", name)
	}
	if !sp.HasLabel(label) {
		return fmt.Errorf("sprite %s is not managed by clicker (missing label %q)", name, label)
	}
	return nil
}

func logsCmd(backend func() sprites.Backend, client func() sprites.Client) *cobra.Command {
	var n int
	var service bool
	c := &cobra.Command{
		Use:   "logs <task>",
		Short: "Show the agent's recent screen history (or --service: the agent service log)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			task := args[0]
			if err := ValidateTask(task); err != nil {
				return err
			}
			if n < 1 {
				return fmt.Errorf("-n must be at least 1")
			}
			ctx := cmd.Context()
			if service {
				raw, err := client().ServiceLogs(ctx, task, "agent")
				if err != nil {
					return err
				}
				lines := lastLines(decodeServiceLogs(raw), n)
				return emitRedacted(cmd.OutOrStdout(), joinLines(lines), nil)
			}
			b := backend()
			extra := []string{}
			if key, err := guestOut(ctx, b, task, `cat ~/.config/clicker/wake-key 2>/dev/null; true`, redactWriter{w: io.Discard}); err == nil {
				if k := strings.TrimSpace(key); k != "" {
					extra = append(extra, k)
				}
			}
			const noSession = 3
			script := fmt.Sprintf(`tmux has-session -t agent 2>/dev/null || exit %d; tmux capture-pane -p -J -t agent -S -%d`, noSession, n)
			var out, errb bytes.Buffer
			if err := b.Guest(ctx, task, "bash -c "+shell.Quote(script), nil, &out, &errb); err != nil {
				if strings.Contains(err.Error(), fmt.Sprintf("exit status %d", noSession)) {
					return fmt.Errorf("%s has no agent session; run `clicker attach %s` to start one", task, task)
				}
				return fmt.Errorf("reading agent screen: %w: %s", err, strings.TrimSpace(string(redactBytes(errb.Bytes(), extra))))
			}
			lines := lastLines(trimPane(out.String()), n)
			return emitRedacted(cmd.OutOrStdout(), joinLines(lines), extra)
		},
	}
	c.Flags().IntVarP(&n, "lines", "n", 200, "number of lines")
	c.Flags().BoolVar(&service, "service", false, "show the agent service log instead of the screen")
	return c
}

func joinLines(lines []string) string {
	if len(lines) == 0 {
		return ""
	}
	return strings.Join(lines, "\n") + "\n"
}

func checkpointCmd(client func() sprites.Client) *cobra.Command {
	return &cobra.Command{
		Use:   "checkpoint <task> [name]",
		Short: "Checkpoint a task's Sprite (default name cp-YYYYMMDD-HHMMSS, UTC)",
		Args:  cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			task := args[0]
			if err := ValidateTask(task); err != nil {
				return err
			}
			name := stampedName("cp", time.Now())
			if len(args) == 2 {
				name = args[1]
			}
			if err := ValidateCheckpointName(name); err != nil {
				return err
			}
			ctx, sc := cmd.Context(), client()
			if err := clickerSprite(ctx, sc, task); err != nil {
				return err
			}
			if err := sc.Checkpoint(ctx, task, name); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "checkpoint %s created\nrestore with: clicker restore %s %s\n", name, task, name)
			return nil
		},
	}
}

func checkpointsCmd(client func() sprites.Client) *cobra.Command {
	return &cobra.Command{
		Use:   "checkpoints <task>",
		Short: "List a task's checkpoints, newest first",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := ValidateTask(args[0]); err != nil {
				return err
			}
			cps, err := client().Checkpoints(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			sort.SliceStable(cps, func(i, j int) bool { return cps[i].CreatedAt > cps[j].CreatedAt })
			tw := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 8, 2, ' ', 0)
			fmt.Fprintln(tw, "NAME\tCREATED")
			for _, cp := range cps {
				fmt.Fprintf(tw, "%s\t%s\n", cp.Name(args[0]), time.UnixMilli(cp.CreatedAt).Local().Format(time.DateTime))
			}
			return tw.Flush()
		},
	}
}

// preserved are the guest paths (relative to $HOME) that hold current secrets
// and identity. A checkpoint holds old versions of them, so restore carries
// the current ones across.
var preserved = []string{
	".config/clicker/env",
	".claude/.credentials.json",
	".config/clicker/remote",
	".config/clicker/remote-url",
	".config/clicker/wake-key",
	".config/clicker/wake-url",
}

const wakeURLPath = ".config/clicker/wake-url"

// saveScript tars whichever preserved files exist to stdout.
func saveScript() string {
	return `cd "$HOME" && files=(); for f in ` + strings.Join(preserved, " ") +
		`; do if [ -e "$f" ]; then files+=("$f"); fi; done; if [ ${#files[@]} -gt 0 ]; then tar -cpf - "${files[@]}"; fi`
}

// putBackScript stops the agent for good (service and session), deletes the
// preserved paths and the stale busy flag. The tar, if any, is untarred over stdin.
func putBackScript(untar bool) string {
	s := `sprite-env service stop agent >/dev/null 2>&1; tmux kill-session -t agent 2>/dev/null
for i in 1 2 3 4 5 6 7 8 9 10; do pgrep -x claude >/dev/null || break; sleep 1; done
cd "$HOME" && rm -f ` + strings.Join(preserved, " ") + ` .config/clicker/busy && mkdir -p .config/clicker .claude`
	if untar {
		s += ` && tar -xpf -`
	}
	return s
}

// expectedFiles maps each path in the tar to its mode.
func expectedFiles(data []byte) (map[string]int64, error) {
	files := map[string]int64{}
	tr := tar.NewReader(bytes.NewReader(data))
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return files, nil
		}
		if err != nil {
			return nil, err
		}
		files[h.Name] = h.Mode & 0o777
	}
}

// verifyScript prints "<path> <octal mode>" for each preserved path that exists.
func verifyScript() string {
	return `cd "$HOME" && for f in ` + strings.Join(preserved, " ") + `; do if [ -e "$f" ]; then echo "$f $(stat -c %a "$f")"; fi; done`
}

// checkRestored compares the guest's state (verifyScript output) with the tar.
func checkRestored(got string, want map[string]int64) error {
	have := map[string]string{}
	for _, l := range strings.Split(strings.TrimSpace(got), "\n") {
		if f := strings.Fields(l); len(f) == 2 {
			have[f[0]] = f[1]
		}
	}
	for _, p := range preserved {
		mode, wanted := want[p]
		m, ok := have[p]
		switch {
		case wanted && !ok:
			return fmt.Errorf("%s is missing after restore", p)
		case !wanted && ok:
			return fmt.Errorf("%s exists after restore but did not before", p)
		case wanted && m != fmt.Sprintf("%o", mode):
			return fmt.Errorf("%s has mode %s, want %o", p, m, mode)
		}
	}
	return nil
}

func retry(n int, wait time.Duration, f func() error) error {
	var err error
	for i := 0; i < n; i++ {
		if err = f(); err == nil {
			return nil
		}
		time.Sleep(wait)
	}
	return err
}

func restoreCmd(backend func() sprites.Backend, client func() sprites.Client) *cobra.Command {
	var yes, force bool
	c := &cobra.Command{
		Use:   "restore <task> <checkpoint>",
		Short: "Restore a task's Sprite (files and conversation) to a checkpoint",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			task, cpName := args[0], args[1]
			if err := ValidateTask(task); err != nil {
				return err
			}
			if err := ValidateCheckpointName(cpName); err != nil {
				return err
			}
			ctx, sc, b := cmd.Context(), client(), backend()
			errw := redactWriter{w: cmd.ErrOrStderr()}
			if err := clickerSprite(ctx, sc, task); err != nil {
				return err
			}
			cps, err := sc.Checkpoints(ctx, task)
			if err != nil {
				return err
			}
			var target *sprites.Checkpoint
			for i := range cps {
				if cps[i].Name(task) == cpName {
					target = &cps[i]
				}
			}
			if target == nil {
				return fmt.Errorf("%s has no checkpoint %q (see `clicker checkpoints %s`)", task, cpName, task)
			}
			out, err := guestOut(ctx, b, task, `[ -e ~/.config/clicker/busy ] && echo busy; true`, errw)
			if err != nil {
				return err
			}
			if strings.TrimSpace(out) == "busy" && !force {
				return fmt.Errorf("%s: the agent is mid-turn and a restore would interrupt it (use --force to override)", task)
			}
			if !yes {
				fmt.Fprintf(cmd.ErrOrStderr(), "Restore %s to checkpoint %s (%s)?\nThis replaces the whole filesystem: files AND the Claude conversation go back to that point.\nA safety checkpoint is taken first. [y/N] ",
					task, cpName, time.UnixMilli(target.CreatedAt).Local().Format(time.DateTime))
				ans, _ := bufio.NewReader(cmd.InOrStdin()).ReadString('\n')
				if a := strings.ToLower(strings.TrimSpace(ans)); a != "y" && a != "yes" {
					return fmt.Errorf("aborted")
				}
			}

			safety := stampedName("pre-restore", time.Now())
			if err := sc.Checkpoint(ctx, task, safety); err != nil {
				return fmt.Errorf("safety checkpoint failed, nothing changed: %w", err)
			}
			fmt.Fprintf(cmd.ErrOrStderr(), "safety checkpoint %s created\n", safety)
			undo := fmt.Sprintf("clicker restore %s %s", task, safety)

			// Current secrets and identity, in memory only.
			var saved, serr bytes.Buffer
			if err := b.Guest(ctx, task, "bash -c "+shell.Quote(saveScript()), nil, &saved, &serr); err != nil {
				return fmt.Errorf("reading current secrets, nothing changed: %w", err)
			}
			want, err := expectedFiles(saved.Bytes())
			if err != nil {
				return fmt.Errorf("reading current secrets, nothing changed: %w", err)
			}

			fmt.Fprintf(cmd.ErrOrStderr(), "restoring %s to %s\n", task, cpName)
			if err := sc.Restore(ctx, task, cpName); err != nil {
				return fmt.Errorf("restore failed (safety checkpoint %s; undo with: %s): %w", safety, undo, err)
			}

			fail := func(step string, err error) error {
				return fmt.Errorf("restored %s, but %s failed: %w\nThe agent may be stopped and current credentials may not be back in place.\nSafety checkpoint: %s (roll back with: %s)", cpName, step, err, safety, undo)
			}
			// Wait for the Sprite to accept connections.
			if err := retry(30, 2*time.Second, func() error {
				sc.Start(ctx, task)
				return b.Guest(ctx, task, "true", nil, io.Discard, io.Discard)
			}); err != nil {
				return fail("reconnecting", err)
			}
			// Stop claude before it can use or refresh the old credentials, then put ours back.
			if err := retry(3, 3*time.Second, func() error {
				var stdin io.Reader
				if saved.Len() > 0 {
					stdin = bytes.NewReader(saved.Bytes())
				}
				return b.Guest(ctx, task, "bash -c "+shell.Quote(putBackScript(saved.Len() > 0)), stdin, errw, errw)
			}); err != nil {
				return fail("putting current credentials back", err)
			}
			if err := retry(3, 3*time.Second, func() error {
				return b.Guest(ctx, task, "bash -s", strings.NewReader(bootstrap.RemoteScript()), errw, errw)
			}); err != nil {
				return fail("re-installing the guest scripts", err)
			}
			_, wasPublic := want[wakeURLPath]
			if err := sc.SetServicePublic(ctx, task, "wake", wasPublic); err != nil {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: could not set the wake service %s: %v\n", map[bool]string{true: "public", false: "private"}[wasPublic], err)
			}
			got, err := guestOut(ctx, b, task, "bash -c "+shell.Quote(verifyScript()), errw)
			if err != nil {
				return fail("verifying credentials", err)
			}
			if err := checkRestored(got, want); err != nil {
				return fail("verifying credentials", err)
			}
			if err := retry(3, 3*time.Second, func() error {
				return b.Guest(ctx, task, `sprite-env service start agent >/dev/null 2>&1; `+bootstrap.EnsureAgent, nil, errw, errw)
			}); err != nil {
				return fail("starting the agent", err)
			}
			cont, _ := guestOut(ctx, b, task, `sleep 3; pgrep -ax claude | grep -c -- --continue; true`, errw)
			resumed := "fresh conversation (the checkpoint has none)"
			if strings.TrimSpace(cont) != "" && strings.TrimSpace(cont) != "0" {
				resumed = "resumed the restored conversation"
			}
			fmt.Fprintf(cmd.OutOrStdout(), "restored %s to %s; agent started: %s\nundo with: %s\n", task, cpName, resumed, undo)
			return nil
		},
	}
	c.Flags().BoolVarP(&yes, "yes", "y", false, "skip confirmation")
	c.Flags().BoolVar(&force, "force", false, "restore even if the agent is mid-turn")
	return c
}
