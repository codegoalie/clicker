package cli

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"sort"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"github.com/codegoalie/clicker/internal/bootstrap"
	"github.com/codegoalie/clicker/internal/configsync"
	"github.com/codegoalie/clicker/internal/sprites"
)

const (
	baseLabel   = "clicker-base"
	defaultBase = "clicker-base"
)

func baseCmd(backend func() sprites.Backend, client func() sprites.Client) *cobra.Command {
	var name string
	c := &cobra.Command{Use: "base", Short: "Manage the golden base Sprite"}
	c.PersistentFlags().StringVar(&name, "name", defaultBase, "base Sprite name")

	build := &cobra.Command{
		Use:               "build",
		Short:             "Create or update the base Sprite (tools, config, plugins) and checkpoint it",
		Args:              cobra.NoArgs,
		ValidArgsFunction: cobra.NoFileCompletions,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := ValidateTask(name); err != nil {
				return err
			}
			ctx, sc, b := cmd.Context(), client(), backend()
			sp, err := sc.Get(ctx, name)
			if err != nil {
				return err
			}
			if sp == nil {
				fmt.Fprintf(cmd.ErrOrStderr(), "creating %s\n", name)
				if err := sc.Create(ctx, name, baseLabel); err != nil {
					return err
				}
			} else {
				sc.Start(ctx, name)
			}
			out := redactWriter{w: cmd.ErrOrStderr()}
			if err := syncConfig(ctx, b, name, out); err != nil {
				return err
			}
			fmt.Fprintln(cmd.ErrOrStderr(), "provisioning base")
			if err := b.Guest(ctx, name, "bash -s", strings.NewReader(bootstrap.BaseScript()), out, out); err != nil {
				return fmt.Errorf("base provisioning failed: %w", err)
			}
			return checkpointBase(cmd, b, sc, name, out)
		},
	}
	sync := &cobra.Command{
		Use:               "sync",
		Short:             "Sync allowlisted Claude config into the base and checkpoint it",
		Args:              cobra.NoArgs,
		ValidArgsFunction: cobra.NoFileCompletions,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := ValidateTask(name); err != nil {
				return err
			}
			ctx, sc, b := cmd.Context(), client(), backend()
			sp, err := sc.Get(ctx, name)
			if err != nil {
				return err
			}
			if sp == nil {
				return fmt.Errorf("base %s not found; run `clicker base build`", name)
			}
			sc.Start(ctx, name)
			out := redactWriter{w: cmd.ErrOrStderr()}
			if err := syncConfig(ctx, b, name, out); err != nil {
				return err
			}
			return checkpointBase(cmd, b, sc, name, out)
		},
	}
	ls := &cobra.Command{
		Use:               "ls",
		Short:             "List the base's v<N> checkpoints",
		Args:              cobra.NoArgs,
		ValidArgsFunction: cobra.NoFileCompletions,
		RunE: func(cmd *cobra.Command, args []string) error {
			cps, err := client().Checkpoints(cmd.Context(), name)
			if err != nil {
				return err
			}
			vs := versionCheckpoints(name, cps)
			tw := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 8, 2, ' ', 0)
			fmt.Fprintln(tw, "CHECKPOINT\tCREATED")
			for _, cp := range vs {
				fmt.Fprintf(tw, "%s\t%s\n", cp.Name(name), time.UnixMilli(cp.CreatedAt).Local().Format(time.DateTime))
			}
			return tw.Flush()
		},
	}
	c.AddCommand(build, sync, ls)
	return c
}

func versionCheckpoints(sprite string, cps []sprites.Checkpoint) []sprites.Checkpoint {
	var vs []sprites.Checkpoint
	for _, cp := range cps {
		if _, ok := sprites.VersionNumber(cp.Name(sprite)); ok {
			vs = append(vs, cp)
		}
	}
	sort.Slice(vs, func(i, j int) bool {
		a, _ := sprites.VersionNumber(vs[i].Name(sprite))
		b, _ := sprites.VersionNumber(vs[j].Name(sprite))
		return a < b
	})
	return vs
}

// syncConfig pipes the allowlisted config tar to the guest and merges settings.
func syncConfig(ctx context.Context, b sprites.Backend, name string, out redactWriter) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	data, err := configsync.BuildTar(home+"/.claude", home)
	if err != nil {
		return fmt.Errorf("building config tar: %w", err)
	}
	if err := b.Guest(ctx, name, "mkdir -p ~/.claude && tar -x -C /home/sprite", bytes.NewReader(data), out, out); err != nil {
		return fmt.Errorf("config sync: %w", err)
	}
	if err := b.Guest(ctx, name, "python3 -", strings.NewReader(configsync.MergeScript), out, out); err != nil {
		return fmt.Errorf("settings merge: %w", err)
	}
	return nil
}

// checkpointBase asserts the base holds no secrets, then creates the next v<N>.
func checkpointBase(cmd *cobra.Command, b sprites.Backend, sc sprites.Client, name string, out redactWriter) error {
	ctx := cmd.Context()
	const check = `for f in ~/.config/clicker/env ~/.claude/.credentials.json; do [ -e "$f" ] && { echo "secret file present: $f" >&2; exit 1; }; done; exit 0`
	if err := b.Guest(ctx, name, check, nil, out, out); err != nil {
		return fmt.Errorf("refusing to checkpoint: base contains secrets: %w", err)
	}
	cps, err := sc.Checkpoints(ctx, name)
	if err != nil {
		return err
	}
	cp := fmt.Sprintf("v%d", sprites.LatestVersion(name, cps)+1)
	if err := sc.Checkpoint(ctx, name, cp); err != nil {
		return fmt.Errorf("checkpoint: %w", err)
	}
	fmt.Fprintln(cmd.OutOrStdout(), cp)
	return nil
}

// latestBaseCheckpoint returns "<base>:v<N>" if the base exists and has one.
func latestBaseCheckpoint(ctx context.Context, sc sprites.Client, name string) (string, error) {
	sp, err := sc.Get(ctx, name)
	if err != nil || sp == nil {
		return "", err
	}
	cps, err := sc.Checkpoints(ctx, name)
	if err != nil {
		return "", err
	}
	if n := sprites.LatestVersion(name, cps); n > 0 {
		return fmt.Sprintf("%s:v%d", name, n), nil
	}
	return "", nil
}
