package configsync

import (
	"archive/tar"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"testing"
)

func TestFilterSettings(t *testing.T) {
	in := map[string]any{
		"outputStyle":           "x",
		"model":                 "opus",
		"permissions":           map[string]any{"allow": []any{"Bash"}},
		"hooks":                 map[string]any{},
		"autoMode":              true,
		"enabledPlugins":        map[string]any{"a@b": true},
		"agentPushNotifEnabled": true,
		"statusLine":            map[string]any{"type": "command", "command": "bash /home/me/.claude/statusline-command.sh"},
	}
	out := FilterSettings(in, "/home/me")
	var keys []string
	for k := range out {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	if want := []string{"agentPushNotifEnabled", "enabledPlugins", "model", "outputStyle", "statusLine"}; !reflect.DeepEqual(keys, want) {
		t.Fatalf("keys %v", keys)
	}
	if got := out["statusLine"].(map[string]any)["command"]; got != "bash /home/sprite/.claude/statusline-command.sh" {
		t.Fatalf("command %v", got)
	}
	if in["statusLine"].(map[string]any)["command"] != "bash /home/me/.claude/statusline-command.sh" {
		t.Fatal("input mutated")
	}
}

func TestBuildTarOnlyAllowlisted(t *testing.T) {
	dir := t.TempDir()
	for _, f := range []string{"CLAUDE.md", "statusline-command.sh", "settings.json", ".credentials.json", "history.jsonl"} {
		content := "x"
		if f == "settings.json" {
			content = `{"permissions":{},"outputStyle":"y"}`
		}
		if err := os.WriteFile(filepath.Join(dir, f), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(dir, "projects"), 0o700); err != nil {
		t.Fatal(err)
	}
	data, err := BuildTar(dir, "/home/me")
	if err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(bytes.NewReader(data))
	var names []string
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		names = append(names, h.Name)
	}
	sort.Strings(names)
	want := []string{".claude/CLAUDE.md", ".claude/settings.sync.json", ".claude/statusline-command.sh"}
	if !reflect.DeepEqual(names, want) {
		t.Fatalf("got %v", names)
	}
}

func TestFilterSettingsDisablesSpritesPlugin(t *testing.T) {
	in := map[string]any{
		"enabledPlugins":         map[string]any{"sprites@sprites": true, "a@b": true},
		"extraKnownMarketplaces": map[string]any{"sprites": map[string]any{}, "other": map[string]any{}},
	}
	out := FilterSettings(in, "/home/me")
	if got := out["enabledPlugins"].(map[string]any); got["sprites@sprites"] != false || got["a@b"] != true {
		t.Fatalf("enabledPlugins %v", got)
	}
	if got := out["extraKnownMarketplaces"].(map[string]any); !reflect.DeepEqual(got, map[string]any{"other": map[string]any{}}) {
		t.Fatalf("marketplaces %v", got)
	}
	if in["enabledPlugins"].(map[string]any)["sprites@sprites"] != true {
		t.Fatal("enabledPlugins mutated")
	}
	if _, ok := in["extraKnownMarketplaces"].(map[string]any)["sprites"]; !ok {
		t.Fatal("marketplaces mutated")
	}
}
