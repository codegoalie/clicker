// Package shell has helpers for building POSIX shell text.
package shell

import "strings"

// Quote single-quotes s for a POSIX shell.
func Quote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
