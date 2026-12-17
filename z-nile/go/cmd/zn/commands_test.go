package main

import (
	"io"
	"slices"
	"strings"
	"testing"
)

func TestNativeGoCommands(t *testing.T) {
	if len(nativeGoCommands) == 0 {
		t.Fatal("nativeGoCommands must not be empty")
	}
	seen := make(map[string]bool, len(nativeGoCommands))
	for i, name := range nativeGoCommands {
		if name == "" {
			t.Fatalf("nativeGoCommands[%d] is empty", i)
		}
		if seen[name] {
			t.Fatalf("nativeGoCommands contains duplicate %q", name)
		}
		seen[name] = true
		if i > 0 && nativeGoCommands[i-1] >= name {
			t.Fatalf("nativeGoCommands not strictly sorted at %d: %q >= %q", i, nativeGoCommands[i-1], name)
		}
	}

	probeArgs := map[string][]string{
		"app":     {"app", "--unknown-flag"},
		"init":    {"init", "--unknown-flag"},
		"install": {"install", "--unknown-flag"},
		"live":    {"live"},
		"upgrade": {"upgrade", "--help"},
		"version": {"version"},
	}

	for _, name := range nativeGoCommands {
		args, ok := probeArgs[name]
		if !ok {
			args = []string{name, "--help"}
		}
		f := newFake(t, true)
		f.d.env = append(slices.Clone(f.d.env), "ZN_LIVE=off")
		childCalled := false
		f.d.child = func(path string, argv, env []string, _, _ io.Writer) (int, error) {
			childCalled = true
			return 0, nil
		}
		_ = run(args, f.d)
		if childCalled {
			t.Fatalf("native Go command %q unexpectedly invoked child engine process", name)
		}
		for _, call := range f.execs {
			if strings.Contains(call.path, "lune") || strings.Contains(call.path, "perl") {
				t.Fatalf("native Go command %q unexpectedly invoked %q (argv=%v)", name, call.path, call.argv)
			}
		}
		if len(f.execs) != 0 {
			t.Fatalf("native Go command %q unexpectedly called exec: %v", name, f.execs)
		}
	}

	// Negative control: a Luau command still dispatches through embedded Lune, not Go.
	fLuau := newFake(t, true)
	plain := resolved(t)
	gitOut(t, plain, "init", "-q", "-b", "main")
	fLuau.d.cwd = func() (string, error) { return plain, nil }
	_ = run([]string{"no-such-command"}, fLuau.d)
	if len(fLuau.execs) == 0 || !strings.Contains(fLuau.execs[0].path, "lune") {
		t.Fatalf("expected Luau command 'work' to invoke embedded lune, got execs=%v", fLuau.execs)
	}
}
