package cli

import (
	"archive/tar"
	"bytes"
	"strings"
	"testing"
	"time"
)

func TestValidateCheckpointName(t *testing.T) {
	for in, ok := range map[string]bool{
		"v1": true, "cp-20261217-101500": true, "before.upgrade_2": true,
		"": false, "-x": false, "a b": false, "a:b": false, "a/b": false, "a;b": false,
		strings.Repeat("a", 65): false,
	} {
		if (ValidateCheckpointName(in) == nil) != ok {
			t.Errorf("%q: want ok=%v", in, ok)
		}
	}
}

func TestStampedName(t *testing.T) {
	ts := time.Date(2026, 12, 17, 9, 5, 7, 0, time.FixedZone("x", -5*3600))
	if got := stampedName("pre-restore", ts); got != "pre-restore-20261217-140507" {
		t.Errorf("got %s", got)
	}
}

func TestDecodeServiceLogs(t *testing.T) {
	raw := [][]byte{
		[]byte(`{"type":"log","at_ms":1797506538066,"stream":"stderr","data":"one\ntwo\n"}`),
		[]byte(`{"type":"logs_status","status":"complete"}`),
	}
	got := decodeServiceLogs(raw)
	want := []string{"2026-12-17T11:22:18Z stderr one", "2026-12-17T11:22:18Z stderr two"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("got %q", got)
	}
}

func TestRedactBytes(t *testing.T) {
	in := "x sk-ant-oat01-abc_DEF-123 y https://wake--t--default--example.sprites.app/w/AbCdEfGhIjKlMnOpQrStUvWxYz012345 z KEY123"
	got := string(redactBytes([]byte(in), []string{"KEY123"}))
	for _, bad := range []string{"sk-ant", "AbCdEf", "KEY123"} {
		if strings.Contains(got, bad) {
			t.Errorf("%q leaked in %q", bad, got)
		}
	}
}

func TestTrimPane(t *testing.T) {
	got := trimPane("a  \n\nb \n\n\n")
	if strings.Join(got, "|") != "a||b" {
		t.Errorf("got %q", got)
	}
}

func TestCheckRestored(t *testing.T) {
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	_ = tw.WriteHeader(&tar.Header{Name: ".config/clicker/env", Mode: 0o600})
	_ = tw.Close()
	want, err := expectedFiles(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	for got, ok := range map[string]bool{
		".config/clicker/env 600\n": true,
		"":                          false, // missing
		".config/clicker/env 644\n": false, // wrong mode
		".config/clicker/env 600\n.config/clicker/remote 644": false, // should be absent
	} {
		if (checkRestored(got, want) == nil) != ok {
			t.Errorf("%q: want ok=%v", got, ok)
		}
	}
}
