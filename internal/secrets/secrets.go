// Package secrets reads secrets from 1Password via the op CLI.
package secrets

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"unicode"
)

// tokenFileEnv overrides the service-account token file location.
const tokenFileEnv = "CLICKER_OP_TOKEN_FILE"

// defaultTokenFile is relative to the user's home directory.
const defaultTokenFile = ".config/clicker/op-service-account-token"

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
//
// Authentication, in order of preference:
//  1. OP_SERVICE_ACCOUNT_TOKEN already set in the environment: op uses it as-is.
//  2. A token file ($CLICKER_OP_TOKEN_FILE, default ~/.config/clicker/op-service-account-token):
//     its value is passed to op via the subprocess environment only.
//  3. Otherwise plain op, which uses the desktop-app integration.
func Read(ref string) (string, error) {
	cmd := exec.Command("op", "read", ref)
	if os.Getenv("OP_SERVICE_ACCOUNT_TOKEN") == "" {
		path, err := tokenPath()
		if err != nil {
			return "", err
		}
		token, found, err := loadToken(path)
		if err != nil {
			return "", err
		}
		if found {
			cmd.Env = append(os.Environ(), "OP_SERVICE_ACCOUNT_TOKEN="+token)
		}
	}
	return runOp(cmd, ref)
}

// tokenPath returns the token file location from the environment or the default.
func tokenPath() (string, error) {
	if p := os.Getenv(tokenFileEnv); p != "" {
		return p, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("locate home directory for 1Password token file: %w", err)
	}
	return filepath.Join(home, defaultTokenFile), nil
}

// loadToken reads a service-account token from path. It reports found=false
// when the file does not exist, and refuses files readable by group or other.
// Error messages never include the token contents.
func loadToken(path string) (token string, found bool, err error) {
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("stat 1Password token file %s: %w", path, err)
	}
	if perm := info.Mode().Perm(); perm&0o077 != 0 {
		return "", false, fmt.Errorf("1Password token file %s has permissions %04o, which allow group or other access; run: chmod 600 %s", path, perm, path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", false, fmt.Errorf("read 1Password token file %s: %w", path, err)
	}
	token = StripSpace(string(data))
	if token == "" {
		return "", false, fmt.Errorf("1Password token file %s is empty", path)
	}
	return token, true, nil
}

// runOp runs a prepared `op read` command and returns its whitespace-stripped output.
func runOp(cmd *exec.Cmd, ref string) (string, error) {
	out, err := cmd.Output()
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
