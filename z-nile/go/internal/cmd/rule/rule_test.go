package rule

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
)

func TestRuleHelpAndValidation(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	// --help exits 0 even under ZN_DISPATCH and non-TTY stdin.
	var out, errOut bytes.Buffer
	env := guardutil.Env{
		Environ:    []string{"ZN_DISPATCH=1"},
		Stdout:     &out,
		Stderr:     &errOut,
		StdinIsTTY: func() bool { return false },
	}
	if code := Run(ctx, env, []string{"--help"}); code != 0 || !strings.Contains(out.String(), "usage: rule ") {
		t.Fatalf("--help: code=%d out=%q err=%q", code, out.String(), errOut.String())
	}

	// -h also works.
	out.Reset()
	errOut.Reset()
	if code := Run(ctx, env, []string{"-h"}); code != 0 || !strings.Contains(out.String(), "usage: rule ") {
		t.Fatalf("-h: code=%d out=%q err=%q", code, out.String(), errOut.String())
	}

	// Agent/TTY guards refuse before arg validation.
	for _, tc := range []struct {
		name string
		env  []string
		tty  bool
		want string
	}{
		{"dispatch", []string{"ZN_DISPATCH=1"}, true, "ZN_DISPATCH"},
		{"walkthrough", []string{"ZN_APPROVE_SESSION=abc"}, true, "ZN_APPROVE_SESSION"},
		{"marker", []string{"CLAUDECODE=1"}, true, "CLAUDECODE"},
		{"non-tty", nil, false, "terminal"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var so, se bytes.Buffer
			tty := tc.tty
			e := guardutil.Env{
				Environ:    tc.env,
				Stdout:     &so,
				Stderr:     &se,
				StdinIsTTY: func() bool { return tty },
			}
			if rc := Run(ctx, e, []string{"d0010", "F1", "--note", "ok"}); rc == 0 || !strings.Contains(se.String(), tc.want) {
				t.Fatalf("%s: want non-zero mentioning %q, got rc=%d err=%q", tc.name, tc.want, rc, se.String())
			}
		})
	}

	// Bad args rejected on a human TTY before touching git.
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"no args", nil},
		{"one arg", []string{"d0010", "--note", "ok"}},
		{"three args", []string{"d0010", "F1", "extra", "--note", "ok"}},
		{"bad id", []string{"R0010", "F1", "--note", "ok"}},
		{"empty ref", []string{"d0010", "", "--note", "ok"}},
		{"missing note", []string{"d0010", "F1"}},
		{"duplicate note", []string{"d0010", "F1", "--note", "a", "--note", "b"}},
		{"blank note", []string{"d0010", "F1", "--note", "   "}},
		{"multiline note", []string{"d0010", "F1", "--note", "a\nb"}},
		{"cr note", []string{"d0010", "F1", "--note", "a\rb"}},
		{"unknown flag", []string{"d0010", "F1", "--note", "ok", "--bogus"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var so, se bytes.Buffer
			e := guardutil.Env{
				Stdout:     &so,
				Stderr:     &se,
				StdinIsTTY: func() bool { return true },
			}
			if rc := Run(ctx, e, tc.args); rc == 0 {
				t.Fatalf("%s: expected non-zero exit", tc.name)
			}
		})
	}
}
