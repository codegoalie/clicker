package sprites

import (
	"errors"
	"testing"
)

func TestParseNDJSONError(t *testing.T) {
	_, err := ParseNDJSON([]byte("{\"type\":\"error\",\"error\":{\"code\":404,\"message\":\"not found\"}}\n"))
	var e *Error
	if !errors.As(err, &e) || e.Message != "not found" {
		t.Fatalf("got %v", err)
	}
}

func TestParseNDJSONOK(t *testing.T) {
	lines, err := ParseNDJSON([]byte("{\"a\":1}\n\nnoise\n{\"b\":2}\n"))
	if err != nil || len(lines) != 2 {
		t.Fatalf("got %v %v", lines, err)
	}
}
