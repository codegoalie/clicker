package cli

import (
	"fmt"
	"net/url"
	"path"
	"regexp"
	"strings"
)

var taskRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?$`)

// ValidateTask checks a task name: lowercase letters, digits and dashes.
func ValidateTask(s string) error {
	if !taskRe.MatchString(s) {
		return fmt.Errorf("invalid task name %q: use lowercase letters, digits and dashes", s)
	}
	return nil
}

var repoNameRe = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

// RepoName derives the directory name from a git URL (https, ssh or scp-like).
func RepoName(u string) (string, error) {
	u = strings.TrimSuffix(strings.TrimSpace(u), "/")
	var p string
	if parsed, err := url.Parse(u); err == nil && parsed.Scheme != "" {
		p = parsed.Path
	} else if i := strings.LastIndex(u, ":"); i >= 0 {
		p = u[i+1:]
	} else {
		p = u
	}
	name := strings.TrimSuffix(path.Base(p), ".git")
	if !repoNameRe.MatchString(name) || name == "." || name == ".." {
		return "", fmt.Errorf("cannot derive a repo name from %q", u)
	}
	return name, nil
}
