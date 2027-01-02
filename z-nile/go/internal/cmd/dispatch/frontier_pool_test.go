package dispatch

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	internaldispatch "znile/internal/dispatch"
	"znile/internal/modelstep"
)

func TestFrontierPoolEdgeCases(t *testing.T) {
	t.Parallel()

	modelsEasy := `
[dispatch]
stall_seconds = 60
tool_seconds = 60
fallthrough = false
fallbacks = ["claude", "agy"]

[clis.claude]
light = { model = "claude-sonnet-5-6", effort = "medium" }
heavy = { model = "claude-opus-5-5", effort = "high" }

[clis.agy]
light = { model = "gemini-helium-xhigh" }
heavy = { model = "gemini-4-neon-high" }

[activities.idea]
max_tokens = 1000
all = "light"
[activities.idea-challenge]
max_tokens = 1000
all = "light"
[activities.design]
max_tokens = 1000
all = "light"
[activities.design-review]
max_tokens = 1000
all = "light"
[activities.raft]
max_tokens = 1000
all = "light"
[activities.raft-review]
max_tokens = 1000
all = "light"
[activities.code]
max_tokens = 1000
all = "light"
[activities.final-review]
max_tokens = 1000
easy = "light"
normal = "heavy"
risky = "heavy"
[activities.approve]
max_tokens = 1000
all = "heavy"

[families]
opus = ["claude-opus-"]
sonnet = ["claude-sonnet-"]
gemini-helium = ["gemini-helium"]
gemini-neon = ["gemini-4-neon"]

[review]
frontier = ["claude-opus-5-5", "gemini-4-neon"]
`
	validApproved := "# Review 001: R0010 (final mode)\n\nVerdict: approve\n"
	r := newRig(t, map[string]string{
		".models.toml": modelsEasy,
		".trackers/z-nile/rafts/active/R0010/R0010.md":            "---\nid: R0010\ntype: chore\nslug: r\nissues: [c0100]\nstatus: active-a-b-c\n---\n\n# R0010\n",
		".trackers/z-nile/issues/active/c0100/c0100.md":           "---\nid: c0100\ntype: chore\nslug: f\nraft: R0010\nrisk: easy\nstatus: active-a-b-c\n---\n\n# c0100\n",
		".trackers/z-nile/rafts/active/R0010/final-review-001.md": validApproved,
	})
	tree := r.author("R0010/1/c0100")

	// 1. --frontier on risk: easy escalates past light to heavy and includes sibling agy even when fallthrough = false (F2).
	r.expect(r.in(tree, nil, "zz-review", "R0010", "--cli", "claude", "--mode", "final", "--frontier", "--dry-run"),
		0, "pool:", "claude-opus-5-5-high", "gemini-4-neon-high")

	// 2. When candidate 0 (claude) hits quota and the last pool candidate (agy) is uninstalled, --frontier still returns ExitQuota (7) (F2).
	r.drive = func(req modelstep.RunRequest) modelstep.RunResult {
		return ended("quota", "rate limited", 10)
	}
	res := r.in(tree, nil, "zz-review", "R0010", "--cli", "claude", "--mode", "final", "--frontier")
	if res.code != internaldispatch.ExitQuota {
		t.Fatalf("quota followed by uninstalled last candidate: code=%d, want ExitQuota (%d)\nstdout:\n%s\nstderr:\n%s",
			res.code, internaldispatch.ExitQuota, res.out, res.err)
	}

	// 3. landRunWithState under an already-held top-level flock does not self-block and propagates ExitQuota and st.Outcome="quota" (F1).
	head := strings.TrimSpace(r.git(tree, "rev-parse", "HEAD"))
	r.write(filepath.Join(tree, "zn"), "#!/bin/sh\necho 'no-frontier-review: R0010 needs a frontier review' >&2\nexit 1\n")
	d := r.dispatcher()
	defer d.end()
	d.cli = "claude"
	stDir := d.dirOf("R0010")
	if refusal := d.lock(stDir); refusal != "" {
		t.Fatalf("acquire parent lock: %s", refusal)
	}
	st := loadAt("R0010", stDir)
	st.Mode = modeChain
	code, err := d.landRunWithState(st, "R0010", internaldispatch.Action{Head: head}, internaldispatch.PR{Branch: "R0010/1/c0100", Head: head})
	if err != nil || code != internaldispatch.ExitQuota {
		t.Fatalf("landRunWithState under held lock = (%d, %v), want (ExitQuota=%d, nil)", code, err, internaldispatch.ExitQuota)
	}
	if st.Outcome != "quota" || st.Mode != modeChain {
		t.Fatalf("parent state after frontier quota = (mode=%q outcome=%q), want (chain, quota)", st.Mode, st.Outcome)
	}

	// 4. landRunWithState with Verdict: approve preserves modeChain + Step=z-run/Outcome=ok and returns ExitGate (F1).
	r.drive = func(req modelstep.RunRequest) modelstep.RunResult {
		r.write(req.StateDir+"/review.md", "# Review 002: R0010 (final mode)\n\nVerdict: approve\n")
		r.write(req.StateDir+"/trace.md", "# Trace\n")
		return ended("ok", "done", 10)
	}
	r.write(filepath.Join(tree, "zn"), "#!/bin/sh\nif [ \"$1\" = done ]; then echo 'no-frontier-review: R0010' >&2; exit 1; fi\nexit 0\n")
	code, err = d.landRunWithState(st, "R0010", internaldispatch.Action{Head: head}, internaldispatch.PR{Branch: "R0010/1/c0100", Head: head})
	if err != nil || code != internaldispatch.ExitGate {
		t.Fatalf("landRunWithState approve = (%d, %v), want (ExitGate=%d, nil)", code, err, internaldispatch.ExitGate)
	}
	if st.Mode != modeChain || st.Step != "z-run" || st.Outcome != internaldispatch.OutcomeOK {
		t.Fatalf("parent state after frontier approve = (mode=%q step=%q outcome=%q), want (chain, z-run, ok)", st.Mode, st.Step, st.Outcome)
	}

	// 5. landRunWithState with Verdict: changes clears Step/Outcome under modeChain so next run hands back to z-run (F1).
	_ = os.Remove(filepath.Join(tree, ".trackers/z-nile/rafts/active/R0010/final-review-002.md"))
	r.drive = func(req modelstep.RunRequest) modelstep.RunResult {
		r.write(req.StateDir+"/review.md", "# Review 002: R0010 (final mode)\n\n### F1 [high] fix it\nErred: zz-execute\nUpstream: none\n\nVerdict: changes\n")
		r.write(req.StateDir+"/trace.md", "# Trace\n")
		return ended("ok", "done", 10)
	}
	code, err = d.landRunWithState(st, "R0010", internaldispatch.Action{Head: head}, internaldispatch.PR{Branch: "R0010/1/c0100", Head: head})
	if err != nil || code != internaldispatch.ExitGate {
		t.Fatalf("landRunWithState changes = (%d, %v), want (ExitGate=%d, nil)", code, err, internaldispatch.ExitGate)
	}
	if st.Mode != modeChain || st.Step != "" || st.Outcome != "" {
		t.Fatalf("parent state after frontier changes = (mode=%q step=%q outcome=%q), want (chain, \"\", \"\")", st.Mode, st.Step, st.Outcome)
	}
}
