// Package cli implements the clicker commands.
package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"syscall"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/codegoalie/clicker/internal/bootstrap"
	"github.com/codegoalie/clicker/internal/secrets"
	"github.com/codegoalie/clicker/internal/shell"
	"github.com/codegoalie/clicker/internal/sprites"
)

const (
	defaultClaudeRef = "op://clicker/claude/token"
	defaultNtfyRef   = "op://clicker/ntfy/url"
	label            = "clicker"
)

var secretRe = regexp.MustCompile(`sk-ant-[A-Za-z0-9_-]+|https://ntfy\.sh/[A-Za-z0-9_-]+|/w/[A-Za-z0-9_-]{16,}`)

// redactWriter redacts known secret patterns, and any extra literal values, from remote output.
type redactWriter struct {
	w     io.Writer
	extra []string
}

func (r redactWriter) Write(p []byte) (int, error) {
	_, err := r.w.Write(redactBytes(p, r.extra))
	return len(p), err
}

// New builds the root command.
func New() *cobra.Command {
	var org string
	root := &cobra.Command{Use: "clicker", Short: "Run coding agents in per-task Sprites", SilenceUsage: true}
	root.PersistentFlags().StringVar(&org, "org", "", "Sprites org (required unless env CLICKER_ORG is set)")

	root.PersistentPreRunE = func(cmd *cobra.Command, _ []string) error {
		for c := cmd; c != nil; c = c.Parent() {
			switch c.Name() {
			case "help", "completion", cobra.ShellCompRequestCmd, cobra.ShellCompNoDescRequestCmd:
				return nil
			}
		}
		if org == "" {
			org = os.Getenv("CLICKER_ORG")
		}
		if org == "" {
			return errors.New("no Sprites org: set CLICKER_ORG or pass --org")
		}
		return nil
	}

	backend := func() sprites.Backend {
		if org == "" {
			org = os.Getenv("CLICKER_ORG")
		}
		return sprites.SSH{Org: org}
	}
	client := func() sprites.Client { return sprites.Client{B: backend()} }

	root.AddCommand(newCmd(backend, client), attachCmd(backend, client), lsCmd(backend, client), rmCmd(client), notifyCmd(backend, client), remoteCmd(backend, client), baseCmd(backend, client), logsCmd(backend, client), checkpointCmd(backend, client), checkpointsCmd(client), restoreCmd(backend, client))
	return root
}

func newCmd(backend func() sprites.Backend, client func() sprites.Client) *cobra.Command {
	var repo, base, prompt, agent string
	var noBase, remote bool
	c := &cobra.Command{
		Use:               "new <task>",
		Short:             "Create a Sprite for a task and start the agent in it",
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: cobra.NoFileCompletions,
		RunE: func(cmd *cobra.Command, args []string) error {
			task := args[0]
			if err := ValidateTask(task); err != nil {
				return err
			}
			if agent != "claude" {
				return fmt.Errorf("unsupported agent %q (only claude)", agent)
			}
			// Changed, not repo == "": an explicit empty --repo stays an error.
			if !cmd.Flags().Changed("repo") {
				u, err := originRepo(cmd.Context())
				if err != nil {
					return err
				}
				repo = u
				fmt.Fprintf(cmd.ErrOrStderr(), "using repo %s\n", repo)
			}
			repoName, err := RepoName(repo)
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			sc, b := client(), backend()
			forkedFromTask := false

			// Read secrets first so we fail before creating anything.
			claudeRef := envOr("CLICKER_CLAUDE_TOKEN_REF", defaultClaudeRef)
			claudeTok, err := secrets.Read(claudeRef)
			if err != nil {
				return err
			}
			var envFile strings.Builder
			envFile.WriteString("export CLAUDE_CODE_OAUTH_TOKEN=" + shell.Quote(claudeTok) + "\n")
			if ref := os.Getenv("CLICKER_GH_TOKEN_REF"); ref != "" {
				gh, err := secrets.Read(ref)
				if err != nil {
					return err
				}
				envFile.WriteString("export GH_TOKEN=" + shell.Quote(gh) + "\n")
			} else {
				fmt.Fprintln(cmd.ErrOrStderr(), "gh not authenticated in this task: CLICKER_GH_TOKEN_REF is not set")
			}

			var redact []string
			ntfyRef, ntfyExplicit := os.LookupEnv("CLICKER_NTFY_REF")
			if ntfyRef == "" {
				ntfyRef, ntfyExplicit = defaultNtfyRef, false
			}
			if url, err := secrets.Read(ntfyRef); err != nil {
				if ntfyExplicit {
					return err
				}
				fmt.Fprintf(cmd.ErrOrStderr(), "notifications disabled: %v\n", err)
			} else {
				redact = append(redact, url)
				envFile.WriteString("export NTFY_URL=" + shell.Quote(url) + "\n")
				if ref := os.Getenv("CLICKER_NTFY_TOKEN_REF"); ref != "" {
					tok, err := secrets.Read(ref)
					if err != nil {
						return err
					}
					redact = append(redact, tok)
					envFile.WriteString("export NTFY_TOKEN=" + shell.Quote(tok) + "\n")
				}
			}

			if base == "" && !noBase {
				if base, err = latestBaseCheckpoint(ctx, sc, defaultBase); err != nil {
					return err
				}
			}
			if base != "" {
				src, cp, ok := strings.Cut(base, ":")
				if !ok || src == "" || cp == "" {
					return fmt.Errorf("--base must be <sprite>:<checkpoint>")
				}
				fmt.Fprintf(cmd.ErrOrStderr(), "forking %s@%s -> %s\n", src, cp, task)
				if err := sc.Fork(ctx, src, cp, task); err != nil {
					return err
				}
				if err := sc.AddLabel(ctx, task, label); err != nil {
					return err
				}
				forkedFromTask = src != defaultBase
			} else {
				fmt.Fprintf(cmd.ErrOrStderr(), "creating %s\n", task)
				if err := sc.Create(ctx, task, label); err != nil {
					return err
				}
			}

			out := redactWriter{w: cmd.ErrOrStderr(), extra: redact}
			const writeEnv = `umask 077; mkdir -p ~/.config/clicker && cat > ~/.config/clicker/env`
			if err := b.Guest(ctx, task, writeEnv, strings.NewReader(envFile.String()), out, out); err != nil {
				return fmt.Errorf("writing env file: %w", err)
			}
			if forkedFromTask {
				// OAuth refresh tokens rotate, so a forked login would break both copies.
				const strip = `rm -f ~/.claude/.credentials.json ~/.config/clicker/remote ~/.config/clicker/remote-url ~/.config/clicker/wake-key ~/.config/clicker/wake-url`
				if err := b.Guest(ctx, task, strip, nil, out, out); err != nil {
					return fmt.Errorf("removing inherited login: %w", err)
				}
				// A fork must never expose the source's wake link.
				_ = sc.SetServicePublic(ctx, task, "wake", false)
				fmt.Fprintf(cmd.ErrOrStderr(), "note: removed the Claude login inherited from %s; run `clicker remote %s` to log in again\n", base, task)
			}
			fmt.Fprintln(cmd.ErrOrStderr(), "bootstrapping")
			script := bootstrap.Script(bootstrap.Params{RepoURL: repo, RepoName: repoName, Prompt: prompt})
			if err := b.Guest(ctx, task, "bash -s", strings.NewReader(script), out, out); err != nil {
				return fmt.Errorf("bootstrap failed: %w", err)
			}
			if err := taskCheckpoint(ctx, b, sc, task, "initial"); err != nil {
				return fmt.Errorf("checkpoint: %w", err)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "ready: clicker attach %s\n", task)
			if remote {
				return remoteOn(cmd, b, task, true)
			}
			return nil
		},
	}
	c.Flags().StringVar(&repo, "repo", "", "git URL to clone (default: the current directory's GitHub origin)")
	c.Flags().StringVar(&base, "base", "", "fork from <sprite>:<checkpoint> (default: latest clicker-base checkpoint)")
	c.Flags().BoolVar(&noBase, "no-base", false, "do not fork from clicker-base; create a fresh Sprite")
	c.Flags().StringVar(&prompt, "prompt", "", "initial prompt for the agent")
	c.Flags().BoolVar(&remote, "remote", false, "enable Claude Code Remote Control (interactive login)")
	c.Flags().StringVar(&agent, "agent", "claude", "agent to run")
	return c
}

func attachCmd(backend func() sprites.Backend, client func() sprites.Client) *cobra.Command {
	return &cobra.Command{
		Use:               "attach <task>",
		Short:             "Attach to the agent's tmux session",
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: completeTasks(client),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := ValidateTask(args[0]); err != nil {
				return err
			}
			// Start the session first if it is gone (e.g. claude exited), then attach.
			remote := bootstrap.EnsureAgent + ` && exec tmux attach -t agent`
			argv := backend().AttachArgs(args[0], remote)
			bin, err := exec.LookPath(argv[0])
			if err != nil {
				return err
			}
			return syscall.Exec(bin, argv, os.Environ())
		},
	}
}

func lsCmd(backend func() sprites.Backend, client func() sprites.Client) *cobra.Command {
	return &cobra.Command{
		Use:               "ls",
		Short:             "List clicker Sprites",
		Args:              cobra.NoArgs,
		ValidArgsFunction: cobra.NoFileCompletions,
		RunE: func(cmd *cobra.Command, args []string) error {
			list, err := client().List(cmd.Context())
			if err != nil {
				return err
			}
			tw := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 8, 2, ' ', 0)
			fmt.Fprintln(tw, "NAME\tSTATUS\tREMOTE")
			for _, s := range list {
				if !s.HasLabel(label) {
					continue
				}
				// Only ask running Sprites so sleeping ones are not woken.
				rc := "-"
				if s.Status == "running" {
					rc = "no"
					if backend().Guest(cmd.Context(), s.Name, `test -e ~/.config/clicker/remote`, nil, io.Discard, io.Discard) == nil {
						rc = "yes"
					}
				}
				fmt.Fprintf(tw, "%s\t%s\t%s\n", s.Name, s.Status, rc)
			}
			return tw.Flush()
		},
	}
}

func rmCmd(client func() sprites.Client) *cobra.Command {
	var yes bool
	c := &cobra.Command{
		Use:               "rm <task>",
		Short:             "Delete a task's Sprite",
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: completeTasks(client),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := ValidateTask(args[0]); err != nil {
				return err
			}
			list, err := client().List(cmd.Context())
			if err != nil {
				return err
			}
			var target *sprites.Sprite
			for i := range list {
				if list[i].Name == args[0] {
					target = &list[i]
					break
				}
			}
			if target == nil {
				return fmt.Errorf("sprite %s not found", args[0])
			}
			if !target.HasLabel(label) {
				return fmt.Errorf("sprite %s is not managed by clicker (missing label %q)", args[0], label)
			}
			if !yes {
				fmt.Fprintf(cmd.ErrOrStderr(), "Delete sprite %s? [y/N] ", args[0])
				ans, _ := bufio.NewReader(cmd.InOrStdin()).ReadString('\n')
				if a := strings.ToLower(strings.TrimSpace(ans)); a != "y" && a != "yes" {
					return fmt.Errorf("aborted")
				}
			}
			if err := client().Delete(context.Background(), args[0]); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "deleted %s\n", args[0])
			return nil
		},
	}
	c.Flags().BoolVarP(&yes, "yes", "y", false, "skip confirmation")
	return c
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func notifyCmd(backend func() sprites.Backend, client func() sprites.Client) *cobra.Command {
	c := &cobra.Command{Use: "notify", Short: "Notification helpers"}
	c.AddCommand(&cobra.Command{
		Use:               "test <task>",
		Short:             "Send a test push notification from a task's Sprite",
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: completeTasks(client),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := ValidateTask(args[0]); err != nil {
				return err
			}
			out := redactWriter{w: cmd.ErrOrStderr()}
			const run = `CLICKER_NOTIFY_SYNC=1 bash ~/.config/clicker/notify.sh test </dev/null`
			if err := backend().Guest(cmd.Context(), args[0], run, nil, out, out); err != nil {
				return fmt.Errorf("notification test failed (is NTFY_URL set in the task's env?): %w", err)
			}
			fmt.Fprintln(cmd.OutOrStdout(), "notification sent")
			return nil
		},
	})
	return c
}
