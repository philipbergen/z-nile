package rework

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/stateutil"
	"znile/internal/gittest"
)

// gitStarts reads a GIT_TRACE2_EVENT file: how many git processes started, and their command lines, one per line.
func gitStarts(t *testing.T, trace string) (int, string) {
	t.Helper()
	b, err := os.ReadFile(trace)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	var argv strings.Builder
	for _, line := range strings.Split(string(b), "\n") {
		var ev struct {
			Event string   `json:"event"`
			Argv  []string `json:"argv"`
		}
		if line == "" || json.Unmarshal([]byte(line), &ev) != nil || ev.Event != "start" {
			continue
		}
		n++
		argv.WriteString(strings.Join(ev.Argv, " "))
		argv.WriteByte('\n')
	}
	return n, argv.String()
}

// reworkGitStarts runs one `zn rework <id> --stage design` from the main checkout of a fixture with roots registered
// roots, the issue in the last one with specs acceptance specs, and returns the git processes it started (counted
// through GIT_TRACE2_EVENT).
func reworkGitStarts(t *testing.T, roots, specs int) (int, string) {
	t.Helper()
	var reg strings.Builder
	for i := 1; i <= roots; i++ {
		fmt.Fprintf(&reg, "[[project]]\nname = \"demo%d\"\nroot = \".trackers/demo%d\"\n\n", i, i)
	}
	last := fmt.Sprintf(".trackers/demo%d/issues/c0010", roots)
	files := map[string]string{
		".gitignore":           ".cache/\n",
		"z-nile/projects.toml": reg.String(),
		"z-nile/lib/fence.sh":  "pickman_guarded() { echo unguarded; }\n",
		last + "/c0010.md":     "---\nid: c0010\ntype: chore\ntitle: One\nslug: one\nraft:\ndepends_on: []\ndesign: ready\nstatus: prepared-amber-otter-lynx\n---\n\n# c0010\n\n## Problem\nMissing.\n",
		last + "/check.sh":     "#!/usr/bin/env bash\ncheck \"AC1\" true\n",
		last + "/guesses.md":   "# guesses\n- G1 (design, 2026-12-01): q. Chose: a. Why: b.\n",
		last + "/approval.md":  "",
	}
	for i := 0; i < specs; i++ {
		files[fmt.Sprintf("%s/acceptance/s%02d.spec.luau", last, i)] = "--!strict\n"
	}
	for i := 1; i < roots; i++ {
		files[fmt.Sprintf(".trackers/demo%d/issues/c%04d/c%04d.md", i, 100+i, 100+i)] = fmt.Sprintf("---\nid: c%04d\n---\n", 100+i)
	}
	c := gittest.NewCheckouts(t, files)
	trace := filepath.Join(t.TempDir(), "trace2.json")
	drop := map[string]bool{"PICKMAN_PUBLISH": true, "ZN_APPROVE_SESSION": true, "ZN_APPROVE_RUN": true}
	for _, m := range stateutil.AllAgentMarkers() {
		drop[m] = true
	}
	env := make([]string, 0, len(c.Env)+2)
	for _, kv := range gittest.Env(t, "ZN_LIVE=off", "GIT_TRACE2_EVENT="+trace) {
		name, _, _ := strings.Cut(kv, "=")
		if !drop[name] {
			env = append(env, kv)
		}
	}
	var out, errBuf bytes.Buffer
	code := Run(context.Background(), guardutil.Env{RepoRoot: c.Main, Environ: env, Stdout: &out, Stderr: &errBuf, SkipBeat: true, StdinIsTTY: func() bool { return true }}, []string{"c0010", "--stage", "design", "--guess", "G1", "--note", "recheck"})
	if code != 0 || strings.TrimSpace(out.String()) != "reworked c0010 at design stage (W1)" {
		t.Fatalf("rework (%d roots, %d specs): code=%d out=%q err=%q", roots, specs, code, out.String(), errBuf.String())
	}
	if rw := c.Git(c.Main, "show", "origin/main:"+last+"/rework.md"); !strings.Contains(rw, "## W1 (design, ") {
		t.Fatalf("rework.md not published:\n%s", rw)
	}
	return gitStarts(t, trace)
}

// TestReworkGitProcessesBounded pins f0618 §4.2: one rework starts as many git processes for eight roots and ten
// acceptance specs as for one root and one spec (one ls-tree and one batched read, never a probe or a show per file).
func TestReworkGitProcessesBounded(t *testing.T) {
	t.Parallel()
	small, smallArgv := reworkGitStarts(t, 1, 1)
	large, largeArgv := reworkGitStarts(t, 8, 10)
	t.Logf("git processes: 1 root/1 spec = %d, 8 roots/10 specs = %d", small, large)
	if large != small {
		t.Fatalf("git processes grow with roots and specs: 1 root/1 spec = %d, 8 roots/10 specs = %d\n--- one root:\n%s--- eight roots:\n%s", small, large, smallArgv, largeArgv)
	}
}
