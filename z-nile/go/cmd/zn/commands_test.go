package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	cmdquery "znile/internal/cmd/query"
)

// decoyCalls is the log the decoy lune and perl first on the test process's PATH (TestMain) append each call to.
var decoyCalls string

// utilities are the commands run answers before the front door, in the caller's folder.
var utilities = []string{"app", "gocache", "hook", "init", "install", "kzone", "live", "replace-file", "run", "tmp", "upgrade", "version", "wrap"}

// dispatches says run has a Go runner for the command.
func dispatches(name string) bool {
	return slices.Contains(utilities, name) || name == "reap" || name == "hooks" || name == "talk" || cmdquery.Handles(name) || isWaveA3Cmd(name) ||
		isWaveBCmd([]string{name}) || isWaveB2Cmd([]string{name}) || isWaveCCmd(name) || isPortedCmd(name)
}

// c0524: nativeGoCommands is every live command, sorted and unique; each has a Go runner; each runs in Go with no Lune
// and no Perl started; replace-file --help writes nothing and wrap with no tool exits 2.
func TestNativeGoCommands(t *testing.T) {
	t.Parallel()
	if len(nativeGoCommands) != 113 { // c0250: block, resolve, rulings; d0856: rule, d0426: kzone, c0372: publish, f0446: stats, f0432: talk, c0394: reject, f0818: backtest, c0189: hooks, f0706: outcome, f0744: decision, d0760: gocache, f0597: plan, f0730: questions, f0339: explain, f0618: stage, f0600: budget, f0531: taste, c0152: merge-ready, f0529: eval, c0194: tmp, f0533: dream, f0601: pdi, f0729: rebalance-tributaries, f0750: tributary-describe, c0161: design-record
		t.Errorf("nativeGoCommands has %d commands, want 113", len(nativeGoCommands))
	}
	for i, name := range nativeGoCommands {
		if name == "" {
			t.Fatalf("nativeGoCommands[%d] is empty", i)
		}
		if i > 0 && nativeGoCommands[i-1] >= name {
			t.Fatalf("nativeGoCommands not strictly sorted (or a duplicate) at %d: %q >= %q", i, nativeGoCommands[i-1], name)
		}
		if !dispatches(name) {
			t.Errorf("%s has no Go runner", name)
		}
	}
	for _, gone := range []string{"gate-queue", "help"} {
		if slices.Contains(nativeGoCommands, gone) {
			t.Errorf("nativeGoCommands names %s", gone)
		}
	}
	for _, want := range []string{"guard-bash", "hook", "land", "local-limit", "preflight", "proof-cache", "publish", "reach-check", "replace-file", "settings", "static-cache", "watch-trace", "wrap"} {
		if !slices.Contains(nativeGoCommands, want) {
			t.Errorf("nativeGoCommands lacks %s", want)
		}
	}

	probe := map[string][]string{
		"app":     {"app", "--unknown-flag"},
		"init":    {"init", "--unknown-flag"},
		"install": {"install", "--unknown-flag"},
		"live":    {"live"},
		"run":     {"run"},
		"wrap":    {"wrap"},
		"version": {"version"},
	}
	before, _ := os.ReadFile(decoyCalls)
	for _, name := range nativeGoCommands {
		args, ok := probe[name]
		if !ok {
			args = []string{name, "--help"}
		}
		f := newFake(t, false)
		dir := resolved(t) // in no repository: nothing a command may write is anyone's
		f.d.cwd = func() (string, error) { return dir, nil }
		f.d.stdin = strings.NewReader("")
		f.d.env = append(f.d.env, "ZN_LIVE=off", "ZN_CACHE="+filepath.Join(dir, "cache"))
		code := run(args, f.d)
		if len(f.execs) != 0 {
			t.Errorf("%s replaced zn with %v", name, f.execs)
		}
		if strings.HasPrefix(f.errOut.String(), "unknown command") {
			t.Errorf("%s: %s", name, f.errOut.String())
		}
		switch name {
		case "hook":
			if code != 0 || !strings.HasPrefix(f.out.String(), "usage: zn hook") {
				t.Errorf("hook --help: exit %d: %q", code, f.out.String())
			}
		case "replace-file":
			if code != 0 || !strings.HasPrefix(f.out.String(), "usage: zn replace-file") {
				t.Errorf("replace-file --help: exit %d: %q", code, f.out.String())
			}
			if ents, _ := os.ReadDir(dir); len(ents) != 0 {
				t.Errorf("replace-file --help wrote %v", ents)
			}
		case "wrap":
			if code != 2 || !strings.Contains(f.errOut.String(), "usage: zn wrap") {
				t.Errorf("wrap with no tool: exit %d: %q", code, f.errOut.String())
			}
		}
	}
	if after, _ := os.ReadFile(decoyCalls); len(after) != len(before) {
		t.Errorf("a command started Lune or Perl:\n%s", after[len(before):])
	}
}
