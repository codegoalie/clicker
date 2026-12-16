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
