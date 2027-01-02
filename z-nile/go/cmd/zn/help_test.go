package main

import (
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/cli"
)

func TestSubcommandHelpDispatch(t *testing.T) {
	t.Parallel()

	// Every nativeGoCommand has a usage entry in main.go.
	for _, name := range nativeGoCommands {
		if got, ok := cli.UsageOf(usage, name); !ok || !strings.Contains(got, "usage: zn "+name) {
			t.Errorf("nativeGoCommands entry %q has no usage entry in main.go", name)
		}
	}

	// Usage header has no ./zn.
	if strings.Contains(usage, "./zn") {
		t.Errorf("usage text contains ./zn")
	}

	// Subcommand -h and --help print usage on stdout and exit 0 without touching repo state.
	cases := [][]string{
		{"publish", "-h"},
		{"publish", "--help"},
		{"land", "-h"},
		{"land", "--help"},
		{"new", "-h"},
		{"new", "--help"},
		{"status", "-h"},
		{"status", "--help"},
		{"version", "-h"},
		{"version", "--help"},
		{"init", "-h"},
		{"init", "--help"},
		{"install", "-h"},
		{"install", "--help"},
		{"live", "-h"},
		{"live", "--help"},
		{"app", "-h"},
		{"app", "--help"},
		{"wrap", "-h"},
		{"wrap", "--help"},
		{"dream", "-h"},
		{"stage", "-h"},
		{"run", "-h"},
		{"run", "--help"},
		{"approve", "-h"},
		{"approve", "--help"},
		{"rework", "-h"},
		{"rework", "--help"},
		{"outcome", "-h"},
		{"outcome", "--help"},
		{"list", "--fresh", "-h"},
		{"affected", "--go", "-h"},
		{"affected", "--base=origin/main", "-h"},
		{"work", "next", "--fresh", "-h"},
		{"new", "issue", "c", "slug", "--solo", "-h"},
		{"idea", "c0010", "--stage", "-h"},
		{"release", "R0010", "-h"},
		{"release", "R0010", "--help"},
		{"hook", "session-end", "-h"},
		{"hook", "session-end", "--help"},
		{"board", "--open", "-h"},
		{"app", "--open", "-h"},
		{"pdi", "report", "P0001", "--template", "-h"},
		{"record", "--id", "c0010", "--flush", "-h"},
		{"approve", "--owner-apply", "-h"},
		{"approve", "--owner-answer", "-h"},
	}
	for _, args := range cases {
		t.Run(strings.Join(args, "_"), func(t *testing.T) {
			t.Parallel()
			f := newFake(t, false)
			dir := resolved(t)
			f.d.cwd = func() (string, error) { return dir, nil }
			f.d.stdin = strings.NewReader("")
			f.d.stdinIsTTY = func() bool { return false }
			f.d.env = append(f.d.env, "ZN_DISPATCH=1", "ZN_LIVE=off", "ZN_CACHE="+filepath.Join(dir, "cache"))
			code := run(args, f.d)
			if code != 0 {
				t.Fatalf("run(%v) = %d, want 0; out=%q err=%q", args, code, f.out.String(), f.errOut.String())
			}
			out := f.out.String()
			if !strings.Contains(strings.ToLower(out), "usage:") {
				t.Errorf("run(%v) stdout missing usage: %q", args, out)
			}
			if args[0] == "outcome" {
				if !strings.Contains(out, "outcome record") || !strings.Contains(out, "outcome list") {
					t.Errorf("run(%v) lost custom outcome help: %q", args, out)
				}
			}
		})
	}

	// Unknown command with -h/--help still exits 1.
	t.Run("unknown_command_help", func(t *testing.T) {
		t.Parallel()
		f := newFake(t, false)
		dir := resolved(t)
		f.d.cwd = func() (string, error) { return dir, nil }
		code := run([]string{"no-such-cmd", "--help"}, f.d)
		if code != 1 || !strings.Contains(f.errOut.String(), "unknown command") {
			t.Fatalf("unknown command --help: code=%d err=%q", code, f.errOut.String())
		}
	})

	// ZN_SPEC_TRACE fails closed on invalid trace path even on subcommand -h.
	t.Run("invalid_spec_trace_fails_closed", func(t *testing.T) {
		t.Parallel()
		f := newFake(t, false)
		dir := resolved(t)
		f.d.cwd = func() (string, error) { return dir, nil }
		f.d.env = append(f.d.env, "ZN_SPEC_TRACE="+filepath.Join(dir, "no-such-dir", "trace.txt"))
		code := run([]string{"publish", "-h"}, f.d)
		if code != 2 {
			t.Fatalf("publish -h with bad ZN_SPEC_TRACE: code=%d want 2; err=%q", code, f.errOut.String())
		}
	})
}
