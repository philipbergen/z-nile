package dispatch

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/dispatch"
	"znile/internal/modelstep"
)

func TestC0250DispatchCLIBehavior(t *testing.T) {
	t.Parallel()
	r := newRig(t, map[string]string{
		".trackers/z-nile/issues/c0010/c0010.md":      "---\nid: c0010\ntype: chore\ntitle: blocked item\nslug: blocked-item\nstatus: blocked-a-b-c\nblocked: design-gap\ndesign: draft\n---\n\n# c0010\n\n## Problem\nTest.\n",
		".trackers/z-nile/issues/c0010/escalation.md": "# Escalation: c0010\nItem: c0010\nReason: design-gap\nFrom: preparing\nStage: design\nAvoidable: not-avoidable\nAvoidable reason: surfaced during design\nActor: human:Ada\nWhen: 2026-12-20 03:00\n\n## Question\nWhich path?\n\n## What was tried\nTried A.\n\n## Open findings or error\nMissing B.\n\n## Options\n- retry: retry (recommended)\n\n## Resume\n./zn resolve c0010 retry --answer \"<your answer>\"\n",
		".trackers/z-nile/issues/c0011/c0011.md":      "---\nid: c0011\ntype: chore\ntitle: will block\nslug: will-block\nstatus: preparing-a-b-c\ndesign: draft\n---\n\n# c0011\n\n## Problem\nTest.\n",
		".trackers/z-nile/issues/c0012/c0012.md":      "---\nid: c0012\ntype: chore\ntitle: resolved carry\nslug: resolved-carry\nstatus: new-a-b-c\ndesign: draft\n---\n\n# c0012\n\n## Problem\nTest.\n",
		".trackers/z-nile/issues/c0012/escalation.md": "# Escalation: c0012\nItem: c0012\nReason: design-gap\nFrom: preparing\nStage: design\nAvoidable: not-avoidable\nAvoidable reason: surfaced during design\nActor: human:Ada\nWhen: 2026-12-20 03:00\n\n## Question\nUse X or Y?\n\n## What was tried\nTried X.\n\n## Open findings or error\nMissing Y.\n\n## Options\n- retry: retry (recommended)\n\n## Resume\n./zn resolve c0012 retry --answer \"<your answer>\"\n\n## Resolution\nDecision: retry\nAnswer: use X\nBy: human:Ada\nWhen: 2026-12-20 04:00\n",
	})

	// Chain stops with exit 3 naming resolve.
	got := r.run("c0010")
	r.expect(got, dispatch.ExitUser, "blocked", "./zn resolve c0010")

	// Retry refused while blocked (with or without --answer / --answer-file).
	for _, args := range [][]string{{"retry", "c0010"}, {"retry", "c0010", "--answer", "hi"}, {"retry", "c0010", "--answer-file", "x.md"}} {
		res := r.run(args...)
		if res.code == dispatch.ExitDone || !strings.Contains(res.out+res.err, "./zn resolve c0010") {
			t.Errorf("dispatch %v on blocked item: code=%d out=%q err=%q", args, res.code, res.out, res.err)
		}
	}

	// One-step run on blocked item starts nothing and exits 3.
	one := r.run("z-design", "c0010")
	r.expect(one, dispatch.ExitUser, "blocked", "./zn resolve c0010")

	// Dispatched step that blocks AND leaves questions.md sets questions.md aside as questions-refused-1.md.
	r.drive = func(req modelstep.RunRequest) modelstep.RunResult {
		if filepath.Base(req.StateDir) == "c0011" {
			r.push(map[string]string{
				".trackers/z-nile/issues/c0011/c0011.md":      "---\nid: c0011\ntype: chore\ntitle: will block\nslug: will-block\nstatus: blocked-a-b-c\nblocked: design-gap\ndesign: draft\n---\n\n# c0011\n\n## Problem\nTest.\n",
				".trackers/z-nile/issues/c0011/escalation.md": "# Escalation: c0011\nItem: c0011\nReason: design-gap\nFrom: preparing\nStage: design\nAvoidable: not-avoidable\nAvoidable reason: surfaced during design\nActor: agent:test\nWhen: 2026-12-20 03:00\n\n## Question\nBlocked question?\n\n## What was tried\nTried.\n\n## Open findings or error\nGap.\n\n## Options\n- retry: retry (recommended)\n\n## Resume\n./zn resolve c0011 retry --answer \"<your answer>\"\n",
			})
			qPath := filepath.Join(req.StateDir, "questions.md")
			_ = os.WriteFile(qPath, []byte("## Q1\nStale question?\n"), 0o644)
		}
		return ended(dispatch.OutcomeOK, "done", 100)
	}
	blk := r.run("z-design", "c0011", "--cli", "claude")
	r.expect(blk, dispatch.ExitUser, "blocked", "./zn resolve c0011")
	refusedPath := filepath.Join(r.main, ".cache", "dispatch", "c0011", "questions-refused-1.md")
	if _, err := os.Stat(refusedPath); err != nil {
		t.Errorf("expected stale questions.md set aside at %s: %v", refusedPath, err)
	}

	// Resolved escalation.md is carried into c0256's exchange directory on resume.
	r.drive = func(req modelstep.RunRequest) modelstep.RunResult {
		return ended(dispatch.OutcomeOK, "done", 100)
	}
	_ = r.run("z-design", "c0012", "--cli", "claude")
	exDir := filepath.Join(r.main, ".cache", "dispatch", "c0012", "exchange")
	entries, err := os.ReadDir(exDir)
	if err != nil || len(entries) == 0 {
		t.Fatalf("expected carried resolution in c0256 exchange %s: entries=%v err=%v", exDir, entries, err)
	}
	joined := ""
	for _, e := range entries {
		b, _ := os.ReadFile(filepath.Join(exDir, e.Name()))
		joined += string(b)
	}
	if !strings.Contains(joined, "use X") {
		t.Fatalf("carried exchange missing resolution answer 'use X':\n%s", joined)
	}
}
