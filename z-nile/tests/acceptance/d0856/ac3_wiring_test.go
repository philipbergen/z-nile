package main

import (
	"os"
	"slices"
	"sort"
	"strings"
	"testing"

	"znile/internal/boundcmd"
)

func TestD0856AC3_RuleWiringAndHumanGuards(t *testing.T) {
	t.Parallel()

	// Registered, sorted, dispatched, and conflict-refused by default.
	if !sort.StringsAreSorted(nativeGoCommands) || !slices.Contains(nativeGoCommands, "rule") || !dispatches("rule") {
		t.Fatalf("rule must be sorted in nativeGoCommands and dispatched by cmd/zn")
	}
	if conflictOk("rule", nil) {
		t.Fatalf("rule must not be conflict-OK")
	}
	if !strings.Contains(usage, "rule ") {
		t.Fatalf("cmd/zn usage text must document rule")
	}

	// boundcmd refuses non-help zn rule invocations and allows --help.
	if v := boundcmd.Check(`./zn rule c0010 "idea-review-001 F1" --note "ok"`, nil); v.OK {
		t.Fatalf("expected boundcmd to refuse zn rule mutation")
	}
	if v := boundcmd.Check(`./zn rule --help`, nil); !v.OK {
		t.Fatalf("expected boundcmd to allow zn rule --help, got: %s", v.Say)
	}

	// --help exits 0 outside any repo and leaves the folder untouched.
	dir := resolved(t)
	f := newFake(t, false)
	f.d.cwd = func() (string, error) { return dir, nil }
	f.d.env = append(f.d.env, "ZN_LIVE=off")
	code := run([]string{"rule", "--help"}, f.d)
	if code != 0 || !strings.Contains(f.out.String(), "rule") {
		t.Fatalf("rule --help: code=%d out=%q err=%q", code, f.out.String(), f.errOut.String())
	}
	if ents, err := os.ReadDir(dir); err != nil || len(ents) != 0 {
		t.Fatalf("rule --help wrote files: %v err=%v", ents, err)
	}

	// Human-terminal guards refuse ZN_DISPATCH, ZN_APPROVE_SESSION, agent markers, and non-TTY stdin.
	for _, tc := range []struct {
		name  string
		extra []string
		tty   bool
		want  string
	}{
		{"dispatch", []string{"ZN_DISPATCH=1"}, true, "ZN_DISPATCH"},
		{"walkthrough", []string{"ZN_APPROVE_SESSION=run1"}, true, "ZN_APPROVE_SESSION"},
		{"agent marker", []string{"CLAUDECODE=1"}, true, "CLAUDECODE"},
		{"non-tty", nil, false, "terminal"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			fr := newFake(t, false)
			fr.d.cwd = func() (string, error) { return dir, nil }
			fr.d.env = append(fr.d.env, append([]string{"ZN_LIVE=off"}, tc.extra...)...)
			tty := tc.tty
			fr.d.stdinIsTTY = func() bool { return tty }
			rc := run([]string{"rule", "c0010", "idea-review-001 F1", "--note", "ok"}, fr.d)
			if rc == 0 || !strings.Contains(fr.errOut.String(), tc.want) {
				t.Fatalf("%s: expected non-zero exit mentioning %q, got rc=%d stderr=%q", tc.name, tc.want, rc, fr.errOut.String())
			}
		})
	}
}
