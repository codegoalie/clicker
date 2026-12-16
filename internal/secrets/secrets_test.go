package secrets

import "testing"

func TestStripSpace(t *testing.T) {
	if got := StripSpace(" ab\n c\t\r\nd "); got != "abcd" {
		t.Fatal(got)
	}
}
