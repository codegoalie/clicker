package shell

import (
	"os/exec"
	"testing"
)

func TestQuoteRoundTrip(t *testing.T) {
	for _, in := range []string{"plain", "it's", "a b $HOME `x` \"q\" \\ \n;rm", ""} {
		out, err := exec.Command("sh", "-c", "printf %s "+Quote(in)).Output()
		if err != nil || string(out) != in {
			t.Errorf("%q -> %q (%v)", in, out, err)
		}
	}
}
