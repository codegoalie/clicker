package sprites

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
)

// Backend is the transport used to talk to Sprites. The ssh implementation is
// the MVP; an SDK-based one can be added later.
type Backend interface {
	// Control runs one control-plane command line and returns parsed NDJSON lines.
	Control(ctx context.Context, line string) ([][]byte, error)
	// Guest runs cmd in the sprite's default shell, piping stdin.
	Guest(ctx context.Context, sprite, cmd string, stdin io.Reader, stdout, stderr io.Writer) error
	// AttachArgs returns the argv for an interactive (tty) guest session.
	AttachArgs(sprite, cmd string) []string
	// ServiceURL is the public long-form URL of a Sprite service (no trailing path).
	ServiceURL(sprite, service string) string
}

// SSH is a Backend that shells out to the system ssh binary.
type SSH struct{ Org string }

func (s SSH) host(user string) string { return user + "@sprites.dev" }

func (s SSH) Control(ctx context.Context, line string) ([][]byte, error) {
	// Shell completion can get here without an org; do not run ssh as "@sprites.dev".
	if s.Org == "" {
		return nil, errors.New("no Sprites org")
	}
	cmd := exec.CommandContext(ctx, "ssh", "-o", "BatchMode=yes", s.host(s.Org), line)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	runErr := cmd.Run()
	lines, perr := ParseNDJSON(out.Bytes())
	if perr != nil {
		return nil, perr
	}
	if runErr != nil {
		return nil, fmt.Errorf("ssh control %q: %w: %s", firstWord(line), runErr, strings.TrimSpace(errb.String()))
	}
	return lines, nil
}

func (s SSH) ServiceURL(sprite, service string) string {
	return "https://" + service + "--" + sprite + "--default--" + s.Org + ".sprites.app"
}

func (s SSH) guestUser(sprite string) string { return sprite + "--default--" + s.Org }

func (s SSH) Guest(ctx context.Context, sprite, cmd string, stdin io.Reader, stdout, stderr io.Writer) error {
	c := exec.CommandContext(ctx, "ssh", "-o", "BatchMode=yes", "-o", "StrictHostKeyChecking=accept-new",
		s.host(s.guestUser(sprite)), cmd)
	c.Stdin, c.Stdout, c.Stderr = stdin, stdout, stderr
	return c.Run()
}

func (s SSH) AttachArgs(sprite, cmd string) []string {
	return []string{"ssh", "-t", "-o", "StrictHostKeyChecking=accept-new", s.host(s.guestUser(sprite)), cmd}
}

func firstWord(s string) string {
	if f := strings.Fields(s); len(f) > 0 {
		return f[0]
	}
	return s
}
