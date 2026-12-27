// Package configsync builds the allowlisted subset of ~/.claude synced into the base.
package configsync

import (
	"archive/tar"
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// GuestHome is the home directory of the Sprite user.
const GuestHome = "/home/sprite"

//go:embed merge.py
var MergeScript string

// settingsKeys is the allowlist of settings.json keys that are synced.
var settingsKeys = []string{
	"outputStyle", "alwaysThinkingEnabled", "includeCoAuthoredBy",
	"agentPushNotifEnabled", "enabledPlugins", "extraKnownMarketplaces", "statusLine",
	"model",
}

// spritesPlugin is never enabled in the guest: its MCP server needs auth and
// isn't useful inside a task.
const spritesPlugin = "sprites@sprites"

// FilterSettings keeps only allowlisted keys and rewrites the local home dir
// prefix in statusLine.command to the guest home.
func FilterSettings(in map[string]any, home string) map[string]any {
	out := map[string]any{}
	for _, k := range settingsKeys {
		v, ok := in[k]
		if !ok {
			continue
		}
		if k == "statusLine" {
			if sl, ok := v.(map[string]any); ok {
				cp := map[string]any{}
				for sk, sv := range sl {
					cp[sk] = sv
				}
				if cmd, ok := cp["command"].(string); ok && home != "" {
					cp["command"] = strings.ReplaceAll(cmd, home, GuestHome)
				}
				v = cp
			}
		}
		if k == "enabledPlugins" {
			if m, ok := v.(map[string]any); ok {
				if _, has := m[spritesPlugin]; has {
					cp := make(map[string]any, len(m))
					for pk, pv := range m {
						cp[pk] = pv
					}
					cp[spritesPlugin] = false
					v = cp
				}
			}
		}
		if k == "extraKnownMarketplaces" {
			if m, ok := v.(map[string]any); ok {
				if _, has := m["sprites"]; has {
					cp := make(map[string]any, len(m))
					for mk, mv := range m {
						if mk != "sprites" {
							cp[mk] = mv
						}
					}
					v = cp
				}
			}
		}
		out[k] = v
	}
	return out
}

// BuildTar returns a tar stream (paths relative to the guest home) of the
// allowlisted files found in claudeDir.
func BuildTar(claudeDir, home string) ([]byte, error) {
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	add := func(name string, data []byte, mode int64) error {
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: mode, Size: int64(len(data))}); err != nil {
			return err
		}
		_, err := tw.Write(data)
		return err
	}
	for _, f := range []struct {
		name string
		mode int64
	}{{"CLAUDE.md", 0o644}, {"statusline-command.sh", 0o755}} {
		data, err := os.ReadFile(filepath.Join(claudeDir, f.name))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if err := add(".claude/"+f.name, data, f.mode); err != nil {
			return nil, err
		}
	}
	data, err := os.ReadFile(filepath.Join(claudeDir, "settings.json"))
	if err == nil {
		var in map[string]any
		if err := json.Unmarshal(data, &in); err != nil {
			return nil, err
		}
		out, err := json.MarshalIndent(FilterSettings(in, home), "", "  ")
		if err != nil {
			return nil, err
		}
		if err := add(".claude/settings.sync.json", out, 0o644); err != nil {
			return nil, err
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	if err := tw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
