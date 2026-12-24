package cli

import "testing"

func TestValidateTask(t *testing.T) {
	for in, ok := range map[string]bool{"a": true, "fix-bug-2": true, "Bad": false, "a_b": false, "": false, "-x": false, "x-": false} {
		if (ValidateTask(in) == nil) != ok {
			t.Errorf("%q: want ok=%v", in, ok)
		}
	}
}

func TestRepoName(t *testing.T) {
	for in, want := range map[string]string{
		"https://github.com/octocat/Hello-World.git": "Hello-World",
		"https://github.com/octocat/Hello-World/":    "Hello-World",
		"git@github.com:foo/bar.git":                 "bar",
		"ssh://git@host/x/y.git":                     "y",
		"https://h/a/b":                              "b",
	} {
		got, err := RepoName(in)
		if err != nil || got != want {
			t.Errorf("%q: %q %v", in, got, err)
		}
	}
	if _, err := RepoName("https://github.com/"); err == nil {
		t.Error("expected error")
	}
}

func TestGitHubURL(t *testing.T) {
	const want = "https://github.com/foo/bar.git"
	for _, in := range []string{
		"https://github.com/foo/bar.git",
		"https://github.com/foo/bar",
		"https://github.com/foo/bar/",
		"http://www.github.com/foo/bar",
		"https://user:token@GitHub.com/foo/bar.git",
		"ssh://git@github.com/foo/bar.git",
		"ssh://git@github.com:22/foo/bar",
		"git://github.com/foo/bar.git",
		"git@github.com:foo/bar.git",
		"git@GITHUB.COM:foo/bar",
	} {
		got, err := GitHubURL(in)
		if err != nil || got != want {
			t.Errorf("%q: %q %v", in, got, err)
		}
	}
	for _, in := range []string{
		"",
		"https://gitlab.com/foo/bar.git",
		"https://github.com.evil.com/foo/bar",
		"https://evilgithub.com/foo/bar",
		"https://github.com@evil.com/foo/bar",
		"git@github.com.evil.com:foo/bar.git",
		"https://github.com/foo",
		"https://github.com/foo/bar/baz",
		"https://github.com/foo/..",
		"https://github.com/foo/bar?x=1",
		"file://github.com/foo/bar",
		"/srv/git/foo/bar.git",
		"../github.com:foo/bar",
	} {
		if got, err := GitHubURL(in); err == nil {
			t.Errorf("%q: want error, got %q", in, got)
		}
	}
}
