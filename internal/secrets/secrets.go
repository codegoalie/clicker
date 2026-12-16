// Package secrets reads secrets from 1Password via the op CLI.
package secrets

import (
	"fmt"
	"os/exec"
	"strings"
	"unicode"
)

// StripSpace removes all whitespace from s.
func StripSpace(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, s)
}

// Read runs `op read ref` and strips all whitespace from the result.
func Read(ref string) (string, error) {
	out, err := exec.Command("op", "read", ref).Output()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			// Stderr carries op's diagnostics; it never contains the secret value.
			return "", fmt.Errorf("op read %s failed: %w: %s", ref, err, strings.TrimSpace(string(ee.Stderr)))
		}
		return "", fmt.Errorf("op read %s failed: %w", ref, err)
	}
	v := StripSpace(string(out))
	if v == "" {
		return "", fmt.Errorf("op read %s returned an empty value", ref)
	}
	return v, nil
}
