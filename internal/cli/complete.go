package cli

import (
	"context"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/codegoalie/clicker/internal/sprites"
)

// completeTasks completes a command's first argument with the names of clicker
// Sprites. It only lists them, so it never wakes a Sprite.
func completeTasks(client func() sprites.Client) cobra.CompletionFunc {
	return func(cmd *cobra.Command, args []string, toComplete string) ([]cobra.Completion, cobra.ShellCompDirective) {
		if len(args) > 0 {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		ctx, cancel := context.WithTimeout(cmd.Context(), 5*time.Second)
		defer cancel()
		list, err := client().List(ctx)
		if err != nil {
			cobra.CompDebugln(err.Error(), false)
			return nil, cobra.ShellCompDirectiveError | cobra.ShellCompDirectiveNoFileComp
		}
		var names []cobra.Completion
		for _, s := range list {
			if s.HasLabel(label) && strings.HasPrefix(s.Name, toComplete) {
				names = append(names, cobra.CompletionWithDesc(s.Name, s.Status))
			}
		}
		return names, cobra.ShellCompDirectiveNoFileComp
	}
}
