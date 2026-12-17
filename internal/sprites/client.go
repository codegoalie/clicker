package sprites

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/codegoalie/clicker/internal/shell"
)

// Sprite is the subset of sprite fields clicker uses.
type Sprite struct {
	Name   string   `json:"name"`
	Status string   `json:"status"`
	Labels []string `json:"labels"`
}

func (s Sprite) HasLabel(l string) bool {
	for _, x := range s.Labels {
		if x == l {
			return true
		}
	}
	return false
}

// Client wraps a Backend with typed control-plane operations.
type Client struct{ B Backend }

func (c Client) run(ctx context.Context, format string, args ...any) error {
	q := make([]any, len(args))
	for i, a := range args {
		q[i] = shell.Quote(a.(string))
	}
	_, err := c.B.Control(ctx, fmt.Sprintf(format, q...))
	return err
}

func (c Client) Create(ctx context.Context, name, label string) error {
	return c.run(ctx, "sprite create %s --label %s", name, label)
}

// Start wakes a sprite. Checkpoint and fork fail on suspended sprites, so call
// this first. Errors are ignored (e.g. already running).
func (c Client) Start(ctx context.Context, name string) {
	_ = c.run(ctx, "sprite start %s", name)
}

// Fork wakes the source, then forks it.
func (c Client) Fork(ctx context.Context, source, checkpoint, name string) error {
	c.Start(ctx, source)
	return c.run(ctx, "fork %s %s %s", source, checkpoint, name)
}

func (c Client) AddLabel(ctx context.Context, name, label string) error {
	return c.run(ctx, "sprite label add %s %s", label, name)
}

// Checkpoint wakes the sprite, then checkpoints it.
func (c Client) Checkpoint(ctx context.Context, name, cp string) error {
	c.Start(ctx, name)
	return c.run(ctx, "checkpoint %s %s", name, cp)
}

// Restore wakes the sprite, then restores its filesystem and services from a checkpoint.
func (c Client) Restore(ctx context.Context, name, cp string) error {
	c.Start(ctx, name)
	return c.run(ctx, "restore %s %s", name, cp)
}

// ServiceLogs returns the raw NDJSON lines of `sprite service logs --no-follow`.
// Without --no-follow the command streams forever.
func (c Client) ServiceLogs(ctx context.Context, name, service string) ([][]byte, error) {
	return c.B.Control(ctx, "sprite service logs "+shell.Quote(name)+" "+shell.Quote(service)+" --no-follow --json")
}

// SetServicePublic makes a service URL public (anyone with the link) or private.
func (c Client) SetServicePublic(ctx context.Context, name, service string, public bool) error {
	flag := "--private-service"
	if public {
		flag = "--public-service"
	}
	return c.run(ctx, "sprite update %s "+flag+" %s", name, service)
}

func (c Client) Delete(ctx context.Context, name string) error {
	return c.run(ctx, "sprite delete %s", name)
}

func (c Client) List(ctx context.Context) ([]Sprite, error) {
	lines, err := c.B.Control(ctx, "sprite list")
	if err != nil {
		return nil, err
	}
	var all []Sprite
	for _, l := range lines {
		var r struct {
			Data []Sprite `json:"data"`
		}
		if err := json.Unmarshal(l, &r); err != nil {
			return nil, err
		}
		all = append(all, r.Data...)
	}
	return all, nil
}

// Checkpoint is a checkpoint as reported by `checkpoint list`.
type Checkpoint struct {
	LocalID   string `json:"local_id"`
	ID        string `json:"id"`
	CreatedAt int64  `json:"created_at"` // unix milliseconds
}

// Name returns the user-facing checkpoint name (v1, ...).
func (c Checkpoint) Name(sprite string) string {
	n := c.LocalID
	if n == "" {
		n = c.ID
	}
	return strings.TrimPrefix(n, sprite+"-")
}

// Checkpoints wakes the sprite, then lists its checkpoints. Sprites 2 returns
// internal_error for `checkpoint list` on a suspended sprite, so start first.
func (c Client) Checkpoints(ctx context.Context, name string) ([]Checkpoint, error) {
	c.Start(ctx, name)
	lines, err := c.B.Control(ctx, "checkpoint list "+shell.Quote(name))
	if err != nil {
		return nil, err
	}
	var all []Checkpoint
	for _, l := range lines {
		var r struct {
			Checkpoints []Checkpoint `json:"checkpoints"`
		}
		if err := json.Unmarshal(l, &r); err != nil {
			return nil, err
		}
		all = append(all, r.Checkpoints...)
	}
	return all, nil
}

// Get returns the named sprite, or nil if absent.
func (c Client) Get(ctx context.Context, name string) (*Sprite, error) {
	list, err := c.List(ctx)
	if err != nil {
		return nil, err
	}
	for i := range list {
		if list[i].Name == name {
			return &list[i], nil
		}
	}
	return nil, nil
}

// VersionNumber parses "v<N>" and returns N.
func VersionNumber(cp string) (int, bool) {
	if len(cp) < 2 || cp[0] != 'v' {
		return 0, false
	}
	n, err := strconv.Atoi(cp[1:])
	return n, err == nil && n >= 0
}

// LatestVersion returns the highest v<N> among the checkpoints (0 if none).
func LatestVersion(sprite string, cps []Checkpoint) int {
	max := 0
	for _, cp := range cps {
		if n, ok := VersionNumber(cp.Name(sprite)); ok && n > max {
			max = n
		}
	}
	return max
}
