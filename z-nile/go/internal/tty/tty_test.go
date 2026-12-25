package tty_test

import (
	"os"
	"testing"

	"znile/internal/tty"
)

func TestIsTerminalPipeAndFileAreFalse(t *testing.T) {
	t.Parallel()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	if tty.IsTerminal(r.Fd()) || tty.IsTerminal(w.Fd()) {
		t.Fatal("pipe fd reported as terminal")
	}
	f, err := os.CreateTemp(t.TempDir(), "tty-test-")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if tty.IsTerminal(f.Fd()) {
		t.Fatal("regular file fd reported as terminal")
	}
}
