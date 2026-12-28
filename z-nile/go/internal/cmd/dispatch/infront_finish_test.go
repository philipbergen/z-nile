package dispatch

import (
	"testing"
)

func TestRunBranch_InFrontHigherPositionSelectsOrderedTop(t *testing.T) {
	t.Parallel()
	r := newRig(t, map[string]string{
		rafts + "active/R0020/R0020.md":    "---\nid: R0020\ntype: chore\ntitle: In-front\nslug: in-front\nissues: [c0020, c0100]\ndepends_on: []\ntributary: pipeline\ndesign: ready\ncreated: 2026-12-26\nstatus: active-a-b-c\n---\n\n# R0020\n\n## Order & dependencies\nc0020\n",
		rafts + "active/R0020/check.sh":    raftCheckR20,
		items + "active/c0020/c0020.md":    "---\nid: c0020\ntype: chore\ntitle: Back\nslug: back\nraft: R0020\nrisk: normal\ndesign: ready\ncreated: 2026-12-26\nstatus: active-a-b-c\n---\n\n# c0020\n",
		items + "active/c0100/c0100.md":    "---\nid: c0100\ntype: chore\ntitle: Front\nslug: front\nraft: R0020\nwaits: approval\nbefore: c0020\nfound: rev\nrisk: normal\ndesign: ready\ncreated: 2026-12-26\nstatus: active-a-b-c\n---\n\n# c0100\n",
		items + "active/c0100/approval.md": "# approval\n",
	})
	r.git(r.main, "checkout", "-q", "-b", "R0020/2/c0100", "origin/main")
	r.write(r.main+"/c0100.txt", "front\n")
	r.git(r.main, "add", "c0100.txt")
	r.git(r.main, "commit", "-qm", "c0100: Front")
	r.git(r.main, "push", "-q", "origin", "R0020/2/c0100")

	r.git(r.main, "checkout", "-q", "-b", "R0020/1/c0020")
	r.write(r.main+"/c0020.txt", "back\n")
	r.git(r.main, "add", "c0020.txt")
	r.git(r.main, "commit", "-qm", "c0020: Back")
	r.git(r.main, "push", "-q", "origin", "R0020/1/c0020")
	r.git(r.main, "checkout", "-q", "main")

	d := r.dispatcher()
	got := d.runBranch("R0020", "[c0020, c0100]")
	if got != "R0020/1/c0020" {
		t.Fatalf("runBranch = %q, want R0020/1/c0020", got)
	}
}

func TestRaftFinish_PartialLandingWithTailWaiterAndBranchLesson(t *testing.T) {
	t.Parallel()
	r := newRig(t, map[string]string{
		rafts + "active/R0020/R0020.md": "---\nid: R0020\ntype: chore\ntitle: Partial\nslug: partial\nissues: [c0020, c0100]\ndepends_on: []\ntributary: pipeline\ndesign: ready\ncreated: 2026-12-26\nstatus: active-a-b-c\n---\n\n# R0020\n\n## Order & dependencies\nc0020\n",
		rafts + "active/R0020/check.sh": raftCheckR20,
		items + "active/c0020/c0020.md": "---\nid: c0020\ntype: chore\ntitle: Ready one\nslug: ready-one\nraft: R0020\nrisk: normal\ndesign: ready\ncreated: 2026-12-26\nstatus: active-a-b-c\n---\n\n# c0020\n\n## Problem\nP.\n\n## Solution\nS.\n",
		items + "active/c0020/check.sh": checkText,
	})
	// Build R0020/1/c0020 WITHOUT c0100 folder, with a dropped finding citing a lesson only on topSHA.
	r.git(r.main, "checkout", "-q", "-b", "R0020/1/c0020", "origin/main")
	r.write(r.main+"/z-nile/skills/zz-rules/lessons/skip-x.md", "---\ntags: [not-worth-doing]\nwhen: build\n---\n\n# Skip X\n\nDon't worry about X.\n")
	r.write(r.main+"/"+rafts+"active/R0020/trace.md", "# Trace: R0020\n")
	r.write(r.main+"/"+rafts+"active/R0020/final-review-001.md", "# Review 001: R0020 (final mode)\n\n### F1 [low] minor\n\nVerdict: approve\n")
	r.write(r.main+"/"+rafts+"active/R0020/final-refute-001.md", "# Final refute 001: R0020\n\n- F1: dropped zz-rules/skip-x: minor\n")
	r.git(r.main, "add", "-A")
	r.git(r.main, "commit", "-qm", "c0020: finish with lesson and review")
	r.git(r.main, "push", "-q", "origin", "R0020/1/c0020")

	// Publish tail waiting issue c0100 ONLY on origin/main (absent from R0020/1/c0020).
	r.git(r.main, "checkout", "-q", "main")
	r.write(r.main+"/"+items+"active/c0100/c0100.md", "---\nid: c0100\ntype: chore\ntitle: Tail waiter\nslug: tail-waiter\nraft: R0020\nwaits: approval\nfound: rev\nrisk: normal\ndesign: draft\ncreated: 2026-12-26\nstatus: active-a-b-c\n---\n\n# c0100\n")
	r.git(r.main, "add", items+"active/c0100/c0100.md")
	r.git(r.main, "commit", "-qm", "add waiting c0100")
	r.git(r.main, "push", "-q", "origin", "main")

	o := &onMain{state: "active", path: rafts + "active/R0020/R0020.md", front: map[string]string{"issues": "[c0020, c0100]"}}
	d := r.dispatcher()
	ready, openHuman, unapproved := d.raftFinish("R0020", o, "R0020/1/c0020")
	if !ready || len(openHuman) != 0 || len(unapproved) != 0 {
		t.Fatalf("raftFinish = (ready=%v, open=%v, unapproved=%v), want (true, nil, nil)", ready, openHuman, unapproved)
	}
}
