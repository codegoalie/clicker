package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// originRepo returns the https URL of the current directory's GitHub origin.
func originRepo(ctx context.Context) (string, error) {
	if _, err := exec.LookPath("git"); err != nil {
		return "", errors.New("git is not installed; pass --repo <url>")
	}
	if _, err := git(ctx, "rev-parse", "--git-dir"); err != nil {
		if strings.Contains(err.Error(), "not a git repository") {
			return "", errors.New("not inside a git repository; pass --repo <url>")
		}
		return "", fmt.Errorf("cannot read the git repository; pass --repo <url>: %w", err)
	}
	remote, err := git(ctx, "remote", "get-url", "origin")
	if err != nil {
		// git exits 2 when the remote does not exist.
		var ee *exec.ExitError
		if errors.As(err, &ee) && ee.ExitCode() == 2 {
			return "", errors.New("this git repository has no `origin` remote; pass --repo <url>")
		}
		return "", fmt.Errorf("cannot read the `origin` remote; pass --repo <url>: %w", err)
	}
	u, err := GitHubURL(remote)
	if err != nil {
		return "", fmt.Errorf("`origin` is not on GitHub (%w); pass --repo <url>", err)
	}
	return u, nil
}

// git runs git in the current directory, with untranslated messages.
func git(ctx context.Context, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	out, err := cmd.Output()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return "", fmt.Errorf("%w: %s", err, strings.TrimSpace(string(ee.Stderr)))
		}
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}
