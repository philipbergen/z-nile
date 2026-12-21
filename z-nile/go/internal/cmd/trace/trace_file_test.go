package trace

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/query"
	"znile/internal/gittest"
)

func TestTraceFileFlagAndUnmarkedThroughRefusal(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	env := gittest.Env(t, "ZN_LIVE=off")
	tmp := t.TempDir()
	origin := filepath.Join(tmp, "origin.git")
	repo := filepath.Join(tmp, "repo")
	gittest.Run(t, tmp, env, "init", "-q", "--bare", "-b", "main", origin)
	gittest.Run(t, tmp, env, "clone", "-q", origin, repo)

	writeRel := func(rel, body string) {
		p := filepath.Join(repo, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeRel("z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	writeRel(".trackers/z-nile/rafts/active/R0010/R0010.md", "---\nid: R0010\ntype: chore\ntitle: Unmarked\nslug: unmarked\nissues: [c0010]\ndesign: ready\ncreated: 2026-12-19\nstatus: active\n---\n\n# R0010\n\n## Order & dependencies\nc0010\n")
	writeRel(".trackers/z-nile/issues/active/c0010/c0010.md", "---\nid: c0010\ntype: chore\ntitle: One\nslug: one\nraft: R0010\ndepends_on: []\nrisk: normal\ndesign: ready\ncreated: 2026-12-19\nstatus: active\n---\n\n# c0010\n\n## Problem\nMissing.\n\n## Acceptance criteria\n- AC1: ok\n")
	writeRel(".trackers/z-nile/issues/active/c0010/check.sh", "check \"AC1: ok\" true\n")
	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-qm", "seed")
	gittest.Run(t, repo, env, "push", "-q", "-u", "origin", "main")
	gittest.Run(t, repo, env, "checkout", "-q", "-b", "R0010/1/c0010")
	writeRel("z-nile/a.txt", "a\n")
	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-qm", "c0010: One")
	finishSHA := strings.TrimSpace(gittest.Run(t, repo, env, "rev-parse", "HEAD"))

	var out, errBuf bytes.Buffer
	// (1) --file without --check is refused (F8).
	if code := Run(ctx, []string{"R0010"}, map[string][]string{"--file": {"/tmp/t.md"}}, query.Options{Dir: repo, Env: env, Stdout: &out, Stderr: &errBuf}); code == 0 || !strings.Contains(errBuf.String(), "--file requires --check") {
		t.Fatalf("expected --file without --check refusal, got code=%d stderr=%q", code, errBuf.String())
	}

	// (2) Unmarked raft refuses --through (F10 AC11).
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"R0010"}, map[string][]string{"--through": {"c0010"}}, query.Options{Dir: repo, Env: env, Stdout: &out, Stderr: &errBuf}); code == 0 || !strings.Contains(errBuf.String(), "layers: reviewed") {
		t.Fatalf("expected unmarked --through refusal naming layers: reviewed, got code=%d stderr=%q", code, errBuf.String())
	}

	// (3) --check --file reads candidate table outside worktree (F8).
	cand := filepath.Join(tmp, "candidate-trace.md")
	table := "# Trace R0010\n\nCommit: " + finishSHA + "\n\n## Claims\n| claim | design | test | code |\n|---|---|---|---|\n| c0010:P1: Missing. | .trackers/z-nile/issues/active/c0010/c0010.md:15 | .trackers/z-nile/issues/active/c0010/check.sh:1 | z-nile/a.txt:1 |\n| c0010:AC1: ok | .trackers/z-nile/issues/active/c0010/c0010.md:18 | .trackers/z-nile/issues/active/c0010/check.sh:1 | z-nile/a.txt:1 |\n\n## Source files\n| file | claims |\n|---|---|\n| z-nile/a.txt | c0010:P1, c0010:AC1 |\n"
	if err := os.WriteFile(cand, []byte(table), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errBuf.Reset()
	if code := Run(ctx, []string{"R0010"}, map[string][]string{"--check": {"1"}, "--file": {cand}}, query.Options{Dir: repo, Env: env, Stdout: &out, Stderr: &errBuf}); code != 0 {
		t.Fatalf("trace --check --file failed (%d): %s%s", code, out.String(), errBuf.String())
	}
}
