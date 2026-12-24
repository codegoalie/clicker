package cli

import (
	"errors"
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

// GitHubURL normalizes a github.com git remote to https://github.com/<owner>/<repo>.git,
// dropping any embedded credentials. The Sprite has no SSH key and clones over https
// with GH_TOKEN. Errors never include the remote, which may hold a token.
func GitHubURL(remote string) (string, error) {
	errNotGitHub := errors.New("not a github.com owner/repo URL")
	s := strings.TrimSpace(remote)
	var host, p string
	if strings.Contains(s, "://") {
		u, err := url.Parse(s)
		if err != nil || u.RawQuery != "" || u.Fragment != "" {
			return "", errNotGitHub
		}
		switch u.Scheme {
		case "https", "http", "ssh", "git":
		default:
			return "", errNotGitHub
		}
		host, p = u.Hostname(), strings.TrimPrefix(u.Path, "/")
	} else {
		// scp-like: [user@]host:owner/repo
		var ok bool
		host, p, ok = strings.Cut(s, ":")
		if !ok || strings.Contains(host, "/") {
			return "", errNotGitHub
		}
		host = host[strings.LastIndex(host, "@")+1:]
		p = strings.TrimPrefix(p, "/")
	}
	if h := strings.ToLower(host); h != "github.com" && h != "www.github.com" {
		return "", errNotGitHub
	}
	owner, repo, _ := strings.Cut(strings.TrimSuffix(p, "/"), "/")
	repo = strings.TrimSuffix(repo, ".git")
	for _, part := range []string{owner, repo} {
		if !repoNameRe.MatchString(part) || part == "." || part == ".." {
			return "", errNotGitHub
		}
	}
	return "https://github.com/" + owner + "/" + repo + ".git", nil
}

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
