package sprites

import (
	"context"
	"encoding/json"
	"fmt"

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
