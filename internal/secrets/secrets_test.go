package secrets

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStripSpace(t *testing.T) {
	if got := StripSpace(" ab\n c\t\r\nd "); got != "abcd" {
		t.Fatal(got)
	}
}

func TestLoadToken(t *testing.T) {
	dir := t.TempDir()

	ok := filepath.Join(dir, "ok")
	if err := os.WriteFile(ok, []byte("ops_abc\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(ok, 0o600); err != nil {
		t.Fatal(err)
	}
	token, found, err := loadToken(ok)
	if err != nil || !found || token != "ops_abc" {
		t.Fatalf("0600: token=%q found=%v err=%v", token, found, err)
	}

	loose := filepath.Join(dir, "loose")
	if err := os.WriteFile(loose, []byte("ops_abc"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(loose, 0o644); err != nil {
		t.Fatal(err)
	}
	_, found, err = loadToken(loose)
	if err == nil || found {
		t.Fatalf("0644: want error, got found=%v err=%v", found, err)
	}

	_, found, err = loadToken(filepath.Join(dir, "missing"))
	if err != nil || found {
		t.Fatalf("missing: found=%v err=%v", found, err)
	}
}
