package watchcmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// R26: the defect carries gobudget's own lines and how to measure again; nothing else of the output.
func TestBudgetDefect(t *testing.T) {
	t.Parallel()
	out := "go: downloading nothing\ngobudget: attempt 1: 31.2s wall, 300 CPU-s, load 2.1, 18 CPUs, 116 packages: over the 90s budget\n" +
		"  gobudget: slowest by elapsed: 20.1s znile/cmd/zn\n"
	report := budgetReport(out)
	if report != "gobudget: attempt 1: 31.2s wall, 300 CPU-s, load 2.1, 18 CPUs, 116 packages: over the 90s budget\ngobudget: slowest by elapsed: 20.1s znile/cmd/zn" {
		t.Errorf("budgetReport = %q", report)
	}
	doc := budgetDefect(report, "abc123").doc("d0001", "2026-12-18")
	for _, want := range []string{"slug: go-suite-over-budget", "title: Go suite over its 90 s budget", "ran over its 90 s budget on abc123",
		"slowest by elapsed: 20.1s znile/cmd/zn", "Raising the budget.", "`z-nile/go`", "cd z-nile/go && pickman_signal_jail -- go run ./cmd/gobudget passes."} {
		if !strings.Contains(doc, want) {
			t.Errorf("the defect does not say %q:\n%s", want, doc)
		}
	}
	if strings.Contains(doc, "downloading") {
		t.Errorf("the defect carries output that is not gobudget's:\n%s", doc)
	}
}

// R26: the time left is the net's limit less what it used; a net with no limit known always has enough.
func TestBudgetTimeLeft(t *testing.T) {
	t.Parallel()
	n := &net{began: time.Now().Add(-40 * time.Second), limit: 100}
	if left := n.left(); left > 60*time.Second || left < 55*time.Second {
		t.Errorf("left = %s; want about 60 s", left)
	}
	if left := (&net{}).left(); left < budgetMargin {
		t.Errorf("a net with no limit has %s left", left)
	}
}

// R26: a gobudget that cannot be started (no go on PATH, so bash's command fails) is not judged, opens nothing and
// leaves the round passing; a stand-in go that hangs past the net's time is not judged either.
func TestBudgetNotJudgedOnAFailure(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	bin := filepath.Join(filepath.Dir(f.main), "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "go"), []byte("#!/bin/sh\necho 'go: cannot find main module' >&2\nexit 2\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	for i, kv := range f.env.Environ {
		if v, ok := strings.CutPrefix(kv, "PATH="); ok {
			f.env.Environ[i] = "PATH=" + bin + string(os.PathListSeparator) + v
		}
	}
	f.write("z-nile/lib/fence.sh", "pickman_signal_jail() { [ \"$1\" = -- ] && shift; \"$@\"; }\n")
	f.write("z-nile/go/go.mod", "module znile\n")
	f.land("budget files")
	said := f.net(0)
	f.has(said, "pushed main", "watch-net: the Go budget is not judged: go: cannot find main module")
	if strings.Contains(said, "(go-suite-over-budget)") { // the net's "captured <path> (<slug>)"
		t.Errorf("a failed gobudget opened a defect:\n%s", said)
	}
}

// R26 (deviation): a worktree with no Go module has no Go suite: the step says nothing and starts nothing.
func TestBudgetSilentWithoutAGoModule(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.write("z-nile/lib/fence.sh", "pickman_signal_jail() { [ \"$1\" = -- ] && shift; \"$@\"; }\n")
	f.land("fence only")
	said := f.net(0)
	f.has(said, "pushed main", "slow tier passed")
	if strings.Contains(said, "Go budget") || strings.Contains(said, "Go suite") {
		t.Errorf("a worktree with no Go module judged its budget:\n%s", said)
	}
}

// R26 (final-review-001 F5): an over-budget verdict that gobudget gave after the machine stayed loaded through its
// wait ("running anyway") is not judged and opens nothing; the same verdict measured on a machine that settled opens
// the one defect.
func TestBudgetNotJudgedWhenLoaded(t *testing.T) {
	t.Parallel()
	const over = "gobudget: attempt 1: 1m35.091s wall, 885.6 CPU-s, load 36.98, 18 CPUs, 123 packages: over the 90s budget\n"
	const loaded = "gobudget: load 36.98 still at or above 9 after 2m0s; running anyway\n"
	for _, c := range []struct {
		name, said string
		defect     bool
		want       string
	}{
		{"loaded", loaded + over, false, "watch-net: the Go budget is not judged: the machine was loaded (gobudget: load 36.98 still at or above 9 after 2m0s; running anyway)"},
		{"settled", over, true, "watch-net: the Go suite is over its 90 s budget; pushed a defect"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			bin := filepath.Join(filepath.Dir(f.main), "bin")
			if err := os.MkdirAll(bin, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(bin, "go"), []byte("#!/bin/sh\nprintf '%s' '"+c.said+"'\nexit 1\n"), 0o755); err != nil {
				t.Fatal(err)
			}
			for i, kv := range f.env.Environ {
				if v, ok := strings.CutPrefix(kv, "PATH="); ok {
					f.env.Environ[i] = "PATH=" + bin + string(os.PathListSeparator) + v
				}
			}
			f.write("z-nile/lib/fence.sh", "pickman_signal_jail() { [ \"$1\" = -- ] && shift; \"$@\"; }\n")
			f.write("z-nile/go/go.mod", "module znile\n")
			f.land("budget files")
			said := f.net(0)
			f.has(said, "pushed main", c.want)
			if got := strings.Contains(said, "(go-suite-over-budget)"); got != c.defect { // the net's "captured <path> (<slug>)"
				t.Errorf("a defect captured: %v, want %v:\n%s", got, c.defect, said)
			}
		})
	}
}
