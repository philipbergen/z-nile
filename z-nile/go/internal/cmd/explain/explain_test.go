package explain

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
)

func TestRunUsageAndRaftRefusal(t *testing.T) {
	t.Parallel()
	var out, errOut bytes.Buffer
	env := guardutil.Env{RepoRoot: t.TempDir(), Stdout: &out, Stderr: &errOut}

	if code := Run(context.Background(), env, nil); code != 1 || !strings.Contains(errOut.String(), "usage: explain <issue-id>") {
		t.Fatalf("no args: code=%d stderr=%q", code, errOut.String())
	}
	errOut.Reset()
	if code := Run(context.Background(), env, []string{"c0001", "--bad"}); code != 1 || !strings.Contains(errOut.String(), "unknown option --bad") {
		t.Fatalf("unknown flag: code=%d stderr=%q", code, errOut.String())
	}
	errOut.Reset()
	if code := Run(context.Background(), env, []string{"R0001"}); code != 1 || !strings.Contains(errOut.String(), "explain takes an issue (R0001 is a raft)") {
		t.Fatalf("raft arg: code=%d stderr=%q", code, errOut.String())
	}
}

func TestRunMissingPage(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "z-nile"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "z-nile", "projects.toml"), []byte("[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	issueDir := filepath.Join(root, ".trackers", "z-nile", "issues", "c0001")
	if err := os.MkdirAll(issueDir, 0o755); err != nil {
		t.Fatal(err)
	}
	doc := "---\nid: c0001\ntype: chore\ntitle: Demo\nslug: demo\ndesign: ready\ncreated: 2026-12-09\nstatus: prepared-amber-brisk-otter\n---\n\n# c0001: Demo\n\n## Problem\n- Test.\n\n## Solution\n- Test.\n\n## Design\n- Test.\n\n### Touched modules\n\n## Test plan\nMutants: mutants.md\n\n## Acceptance criteria\n\n### Checked\n- AC1: ok\n"
	if err := os.WriteFile(filepath.Join(issueDir, "c0001.md"), []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(issueDir, "check.sh"), []byte("#!/usr/bin/env bash\nfinish\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	env := guardutil.Env{RepoRoot: root, Stdout: &out, Stderr: &errOut}
	code := Run(context.Background(), env, []string{"c0001"})
	if code != 1 {
		t.Fatalf("want exit 1, got %d stdout=%q stderr=%q", code, out.String(), errOut.String())
	}
	if !strings.Contains(out.String(), "has no explainer page") || !strings.Contains(out.String(), "contract ") {
		t.Fatalf("unexpected stdout: %q", out.String())
	}
}
