package budget_test

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"znile/internal/budget"
	cmdbudget "znile/internal/cmd/budget"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/ready"
	"znile/internal/gittest"
)

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	return gittest.Run(t, dir, nil, args...)
}

func TestAC2AC3EndToEndWithValidRFC3339(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	base := t.TempDir()
	origin := filepath.Join(base, "origin.git")
	mainDir := filepath.Join(base, "main")
	runGit(t, base, "init", "--bare", "-q", "-b", "main", origin)
	runGit(t, base, "init", "-q", "-b", "main", mainDir)
	runGit(t, mainDir, "config", "user.name", "Budget Tester")
	runGit(t, mainDir, "config", "user.email", "budget@example.invalid")
	runGit(t, mainDir, "remote", "add", "origin", origin)

	now := time.Now().UTC()
	curMonth := fmt.Sprintf("%04d-%02d", now.Year(), now.Month())
	prev := time.Date(now.Year(), now.Month(), 1, 12, 0, 0, 0, time.UTC).AddDate(0, -1, 0)
	prevMonth := fmt.Sprintf("%04d-%02d", prev.Year(), prev.Month())

	write := func(rel, body string, perm os.FileMode) {
		p := filepath.Join(mainDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), perm); err != nil {
			t.Fatal(err)
		}
	}
	write("z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n", 0o644)
	write(".trackers/z-nile/tributaries.toml", "[[tributary]]\nname = \"pipeline\"\npurpose = \"Pipeline work.\"\n", 0o644)
	write("z-nile/settings.toml", "[tracker]\nmode = \"in-repo\"\n\n[gate]\npre_code_approval = \"off\"\n", 0o644)
	write("z-nile/lib/fence.sh", "pickman_guarded() { echo unguarded; return 0; }\n", 0o644)
	write("z-nile/budgets.toml", `[pricing."claude-heavy"]
input_per_mtok = 10.0
cache_write_per_mtok = 12.5
cache_read_per_mtok = 1.0
output_per_mtok = 50.0

[tributaries.pipeline]
envelope_usd = 100.0
period = "monthly"
hard_cap_usd = 2.0
warn_pct = 85
board_warning = true
`, 0o644)
	write(".trackers/z-nile/issues/f0060/f0060.md", `---
id: f0060
type: feature
title: wall
slug: wall
raft: 
depends_on: []
tributary: pipeline
risk: easy
emergent: false
design: ready
created: 2026-12-14
idea: challenged
status: prepared-one-two-three
---

# f0060: wall

## Problem
- Test problem.

## Solution
- Test solution.

## Design
### Short note
Problem: test.
Change: test.
Files: `+"`z-nile/go/foo.go`"+`
Test: `+"`z-nile/tests/tooling/foo.spec.luau`"+`
Risk: low.

## Regression guard
Overrides: none

## Acceptance criteria
### Checked
- AC1: `+"`z-nile/tests/tooling/foo.spec.luau`"+`

## Open to the human
none
`, 0o644)
	write(".trackers/z-nile/issues/f0060/check.sh", "#!/usr/bin/env bash\ncheck \"AC1: ok\" true\nfinish\n", 0o755)
	runGit(t, mainDir, "add", "-A")
	runGit(t, mainDir, "commit", "-qm", "seed")
	runGit(t, mainDir, "push", "-q", "-u", "origin", "main")
	runGit(t, mainDir, "fetch", "-q", "origin", "main")

	// Seed previous-month row ($100) and current-month row ($12.50).
	if _, err := budget.AppendLedger(ctx, mainDir, nil, []budget.LedgerRow{
		{When: prev, Tributary: "pipeline", Period: prevMonth, RunID: "r1", ItemID: "f0010", Phase: "design", Model: "claude-heavy", CostUSD: 100.0, Tokens: 1000, Outcome: "ok"},
		{When: now, Tributary: "pipeline", Period: curMonth, RunID: "r2", ItemID: "f0011", Phase: "design", Model: "claude-heavy", CostUSD: 12.5, Tokens: 500, Outcome: "ok"},
	}, "seed budget"); err != nil {
		t.Fatal(err)
	}

	// Verify budget CLI shows current month $12.50 (no previous-month leak) and state=review.
	var out, errBuf bytes.Buffer
	code := cmdbudget.Run(ctx, guardutil.Env{RepoRoot: mainDir, Stdout: &out, Stderr: &errBuf}, []string{"pipeline"})
	if code != 0 || !strings.Contains(out.String(), curMonth) || !strings.Contains(out.String(), "12.50") || !strings.Contains(out.String(), "state=review") {
		t.Fatalf("unexpected budget output: code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}

	// Verify ready refuses while unreviewed previous period exists.
	out.Reset()
	errBuf.Reset()
	code = ready.Run(ctx, guardutil.Env{RepoRoot: mainDir, Stdout: &out, Stderr: &errBuf}, []string{"f0060"})
	combined := strings.ToLower(out.String() + errBuf.String())
	if code == 0 || !strings.Contains(combined, "pipeline") || !strings.Contains(combined, "review") {
		t.Fatalf("expected ready blocked by review gate: code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}
}
