package sprites

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
)

// Error is an error reported by the Sprites control plane.
type Error struct {
	Code    any
	Message string
}

func (e *Error) Error() string { return fmt.Sprintf("sprites: %s (code %v)", e.Message, e.Code) }

// ParseNDJSON splits control-plane output into JSON lines. If any line is an
// error object, it returns an *Error.
func ParseNDJSON(out []byte) ([][]byte, error) {
	var lines [][]byte
	sc := bufio.NewScanner(bytes.NewReader(out))
	sc.Buffer(make([]byte, 0, 1<<16), 1<<24)
	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 || line[0] != '{' {
			continue
		}
		var probe struct {
			Type  string `json:"type"`
			Error *struct {
				Code    any    `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := json.Unmarshal(line, &probe); err != nil {
			continue
		}
		if probe.Type == "error" || probe.Error != nil {
			e := &Error{Message: "unknown error"}
			if probe.Error != nil {
				e.Code, e.Message = probe.Error.Code, probe.Error.Message
			}
			return nil, e
		}
		lines = append(lines, append([]byte(nil), line...))
	}
	return lines, sc.Err()
}
