package dispatch

import (
	"strings"
	"testing"

	"znile/internal/modelstep"
)

func TestRaftFinishZeroReviewRoundsPreservesApprovalAndReworkGuards(t *testing.T) {
	t.Parallel()
	const profiles = `[profiles.zero_strict]
review_rounds = 0
raft_required = false
merge = { who = "human", when = "never" }
gate = { finish = "static", done = "static", land = "static" }
unapproved_guesses = false

[profiles.zero_relaxed]
review_rounds = 0
raft_required = false
merge = { who = "agent", when = "green" }
gate = { finish = "static", done = "static", land = "static" }
unapproved_guesses = true
`
	readyRec := "<!-- ready -->\n"
	raftMD := "---\nid: R0020\ntype: chore\ntitle: Zero test\nslug: zero-test\nissues: [c0020]\ndepends_on: []\ntributary: stewardship\ndesign: ready\ncreated: 2026-12-01\nstatus: active-a-b-c\n---\n\n# R0020: Zero test\n" + readyRec
	issueMD := "---\nid: c0020\ntype: chore\ntitle: Zero issue\nslug: zero-issue\nraft: R0020\ndepends_on: []\ntributary: stewardship\nemergent: false\ndesign: ready\nrisk: normal\ncreated: 2026-12-01\nidea: challenged\nstatus: active-a-b-c\n---\n\n# c0020: Zero issue\n\n## Problem\nP.\n\n## Solution\nS.\n"
	r := newRig(t, map[string]string{
		"z-nile/work-profiles.toml":       profiles,
		rafts + "active/R0020/R0020.md":   raftMD,
		rafts + "active/R0020/check.sh":   raftCheckR20,
		items + "active/c0020/c0020.md":   issueMD,
		items + "active/c0020/check.sh":   checkText,
		items + "active/c0020/guesses.md": "# guesses\n- G1 (design, 2026-12-01): x. Chose: y. Why: z.\n",
	})
	// Mark R0020 ready with lands=true in a commit on origin/main so readyRec.Lands holds.
	r.git(r.main, "checkout", "-q", "-b", "R0020/1/c0020", "origin/main")
	r.git(r.main, "push", "-q", "origin", "R0020/1/c0020")
	r.git(r.main, "checkout", "-q", "main")
	// Add a ready record on the raft branch with lands: true using a simple commit on R0020/1/c0020?
	// Even without lands: true, a stale approval.md must report unapproved under zero_strict.
	r.write(r.main+"/"+items+"active/c0020/approval.md", "# approval\n\n| when | actor | guesses | design | check | specs | contract |\n|---|---|---|---|---|---|---|\n| 2026-12-01 10:00 | human:t | 000000000000 | 000000000000 | 000000000000 | 000000000000 | 000000000000 |\n")
	r.git(r.main, "add", "-A")
	r.git(r.main, "commit", "-q", "-m", "stale approval")
	r.git(r.main, "push", "-q", "origin", "HEAD:refs/heads/R0020/1/c0020")
	r.git(r.main, "reset", "-q", "--hard", "origin/main")

	o := &onMain{state: "active", path: rafts + "active/R0020/R0020.md", front: map[string]string{"issues": "[c0020]"}}

	// 1. review_rounds=0, unapproved_guesses=false: must return unapproved (not bypass member loop).
	dStrict := r.dispatcher()
	dStrict.env.Environ = modelstep.WithEnv(dStrict.env.Environ, map[string]string{"ZN_WORK_PROFILE": "zero_strict"})
	ready, openHuman, unapproved := dStrict.raftFinish("R0020", o, "R0020/1/c0020")
	if !ready || len(openHuman) != 0 || len(unapproved) == 0 {
		t.Fatalf("zero_strict: got (ready=%v, open=%v, unapproved=%v), want (true, nil, non-empty unapproved)", ready, openHuman, unapproved)
	}

	// 2. review_rounds=0, unapproved_guesses=true with clean rework: returns ready with nil unapproved.
	dRelax := r.dispatcher()
	dRelax.env.Environ = modelstep.WithEnv(dRelax.env.Environ, map[string]string{"ZN_WORK_PROFILE": "zero_relaxed"})
	ready, openHuman, unapproved = dRelax.raftFinish("R0020", o, "R0020/1/c0020")
	if !ready || len(openHuman) != 0 || len(unapproved) != 0 {
		t.Fatalf("zero_relaxed clean: got (ready=%v, open=%v, unapproved=%v), want (true, nil, nil)", ready, openHuman, unapproved)
	}

	// 3. review_rounds=0, unapproved_guesses=true with open rework on origin/main: must fail closed.
	r.git(r.main, "checkout", "-q", "main")
	r.write(r.main+"/"+items+"active/c0020/rework.md", "# rework\n\n## W1 (design, open, 2026-12-01, guess=none)\n- fix it\n")
	r.git(r.main, "add", items+"active/c0020/rework.md")
	r.git(r.main, "commit", "-q", "-m", "add open rework")
	r.git(r.main, "push", "-q", "origin", "main")
	ready, _, _ = dRelax.raftFinish("R0020", o, "R0020/1/c0020")
	if ready {
		t.Fatal("zero_relaxed with open rework must fail closed (ready=false)")
	}

	// 4. review_rounds=0, unapproved_guesses=true with malformed guesses.md: must fail closed.
	r.git(r.main, "rm", "-q", items+"active/c0020/rework.md")
	r.git(r.main, "commit", "-q", "-m", "drop rework")
	r.git(r.main, "push", "-q", "origin", "main")
	r.git(r.main, "fetch", "-q", "origin", "R0020/1/c0020")
	r.git(r.main, "checkout", "-q", "-B", "R0020/1/c0020", "origin/R0020/1/c0020")
	r.write(r.main+"/"+items+"active/c0020/guesses.md", "not a guesses header\n")
	r.git(r.main, "add", items+"active/c0020/guesses.md")
	r.git(r.main, "commit", "-q", "-m", "bad guesses")
	r.git(r.main, "push", "-q", "origin", "HEAD:refs/heads/R0020/1/c0020")
	r.git(r.main, "checkout", "-q", "main")
	if !strings.Contains(r.read(r.main+"/"+rafts+"active/R0020/R0020.md"), "R0020") {
		t.Fatal("sanity check failed")
	}
	ready, _, _ = dRelax.raftFinish("R0020", o, "R0020/1/c0020")
	if ready {
		t.Fatal("zero_relaxed with malformed guesses.md must fail closed (ready=false)")
	}
}
