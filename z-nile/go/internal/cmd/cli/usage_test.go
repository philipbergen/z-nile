package cli

import (
	"strings"
	"testing"
)

func TestWantsHelp(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		args []string
		want bool
	}{
		{"empty", nil, false},
		{"short flag", []string{"-h"}, true},
		{"long flag", []string{"--help"}, true},
		{"after positional", []string{"c0010", "--help"}, true},
		{"after bool flag", []string{"--dry-run", "-h"}, true},
		{"after non-default bool --fresh", []string{"--fresh", "-h"}, true},
		{"after non-default bool --go", []string{"--go", "-h"}, true},
		{"after non-default bool --solo", []string{"--solo", "--help"}, true},
		{"after non-default bool --stage", []string{"c0010", "--stage", "-h"}, true},
		{"after non-default bool --forget-exchange", []string{"R0625", "--forget-exchange", "-h"}, true},
		{"after equals flag", []string{"--base=origin/main", "-h"}, true},
		{"after valued flag", []string{"-m", "msg", "-h"}, true},
		{"value of -m is -h", []string{"-m", "-h"}, false},
		{"value of --note is --help", []string{"c0010", "--stage", "design", "--note", "--help"}, false},
		{"after double dash", []string{"--", "--help"}, false},
		{"short after double dash", []string{"--", "-h"}, false},
		{"before double dash", []string{"-h", "--", "git", "status"}, true},
		{"wrap git help after double dash", []string{"--", "git", "--help"}, false},
		{"unrelated flags", []string{"--dry-run", "c0010"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := WantsHelp(tc.args); got != tc.want {
				t.Errorf("WantsHelp(%q) = %v, want %v", tc.args, got, tc.want)
			}
		})
	}
}

func TestWantsHelpFor(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		cmd  string
		args []string
		want bool
	}{
		{"board bool --open -h", "board", []string{"--open", "-h"}, true},
		{"app bool --open --help", "app", []string{"--open", "--help"}, true},
		{"guess valued --open -h", "guess", []string{"c0010", "--open", "-h"}, false},
		{"guess valued --open then -h", "guess", []string{"c0010", "--open", "q", "-h"}, true},
		{"pdi bool --template -h", "pdi", []string{"report", "P0001", "--template", "-h"}, true},
		{"pdi valued --hunch -h", "pdi", []string{"new", "slug", "--hunch", "-h"}, false},
		{"record bool --flush -h", "record", []string{"--id", "c0010", "--flush", "-h"}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := WantsHelpFor(tc.cmd, tc.args); got != tc.want {
				t.Errorf("WantsHelpFor(%q, %q) = %v, want %v", tc.cmd, tc.args, got, tc.want)
			}
		})
	}
}

func TestUsageOf(t *testing.T) {
	t.Parallel()
	sample := strings.Join([]string{
		"usage: zn <command> ...",
		"  work [<R-id>]           print the z-work skill",
		"                          second line of work",
		"  work next [<R-id>]      the one next action",
		"  workstreams <R-id>      plan parallel workstreams",
		"  worktree <R-id>         create or reuse worktree",
		"  publish [-m <msg>]      in a capture worktree:",
		"                          merge, gate, push",
		"  land [-m <msg>]         alias for publish",
	}, "\n")

	t.Run("exact whole word match with continuations and multiple entries", func(t *testing.T) {
		t.Parallel()
		got, ok := UsageOf(sample, "work")
		if !ok {
			t.Fatal("UsageOf(sample, work) = false, want true")
		}
		if !strings.HasPrefix(got, "usage: zn work ...\n") {
			t.Errorf("header missing: %q", got)
		}
		if !strings.Contains(got, "print the z-work skill") || !strings.Contains(got, "second line of work") {
			t.Errorf("missing first work entry or continuation: %q", got)
		}
		if !strings.Contains(got, "work next [<R-id>]") {
			t.Errorf("missing second work entry: %q", got)
		}
		if strings.Contains(got, "workstreams") || strings.Contains(got, "worktree") {
			t.Errorf("matched prefix command unexpectedly: %q", got)
		}
	})

	t.Run("single entry with continuation stops at next entry", func(t *testing.T) {
		t.Parallel()
		got, ok := UsageOf(sample, "publish")
		if !ok {
			t.Fatal("UsageOf(sample, publish) = false, want true")
		}
		if !strings.HasPrefix(got, "usage: zn publish ...\n") {
			t.Errorf("header missing: %q", got)
		}
		if !strings.Contains(got, "merge, gate, push") {
			t.Errorf("missing continuation line: %q", got)
		}
		if strings.Contains(got, "land [-m") {
			t.Errorf("bled into next entry: %q", got)
		}
	})

	t.Run("missing command returns false", func(t *testing.T) {
		t.Parallel()
		if got, ok := UsageOf(sample, "no-such"); ok || got != "" {
			t.Errorf("UsageOf(sample, no-such) = (%q, %v), want (\"\", false)", got, ok)
		}
	})
}
