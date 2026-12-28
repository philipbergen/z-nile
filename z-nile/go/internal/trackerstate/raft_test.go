package trackerstate

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"znile/internal/projects"
)

type unitGitRepo struct {
	t   *testing.T
	dir string
}

func d719UnitRepo(t *testing.T) unitGitRepo {
	t.Helper()
	r := unitGitRepo{t: t, dir: t.TempDir()}
	r.must("init", "-q", "-b", "main")
	return r
}

func (r unitGitRepo) git(args ...string) (string, bool) {
	cmd := exec.Command("git", args...)
	cmd.Dir = r.dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=unit",
		"GIT_AUTHOR_EMAIL=unit@example.invalid",
		"GIT_COMMITTER_NAME=unit",
		"GIT_COMMITTER_EMAIL=unit@example.invalid",
	)
	out, err := cmd.Output()
	return strings.TrimSpace(string(out)), err == nil
}

func (r unitGitRepo) must(args ...string) string {
	r.t.Helper()
	out, ok := r.git(args...)
	if !ok {
		r.t.Fatalf("git %v failed", args)
	}
	return out
}

func (r unitGitRepo) commit(from, msg string, files map[string]string, modes map[string]int, deletes ...string) string {
	r.t.Helper()
	if from != "" {
		r.must("checkout", "-q", "--detach", from)
	}
	for _, rel := range deletes {
		if err := os.Remove(filepath.Join(r.dir, rel)); err != nil {
			r.t.Fatal(err)
		}
	}
	for path, text := range files {
		full := filepath.Join(r.dir, path)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			r.t.Fatal(err)
		}
		mode := os.FileMode(0o644)
		if m, ok := modes[path]; ok {
			mode = os.FileMode(m)
		}
		if err := os.WriteFile(full, []byte(text), mode); err != nil {
			r.t.Fatal(err)
		}
		if err := os.Chmod(full, mode); err != nil {
			r.t.Fatal(err)
		}
	}
	r.must("add", "-A")
	r.must("commit", "-q", "--allow-empty", "-m", msg)
	return r.must("rev-parse", "HEAD")
}

func (r unitGitRepo) commitCaseCollision(from, msg, path, text string, extra map[string]string) string {
	r.t.Helper()
	r.must("checkout", "-q", "--detach", from)
	for p, content := range extra {
		full := filepath.Join(r.dir, p)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			r.t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			r.t.Fatal(err)
		}
		r.must("add", p)
	}
	cmd := exec.Command("git", "hash-object", "-w", "--stdin")
	cmd.Dir = r.dir
	cmd.Stdin = strings.NewReader(text)
	out, err := cmd.Output()
	if err != nil {
		r.t.Fatalf("git hash-object failed: %v", err)
	}
	blob := strings.TrimSpace(string(out))
	r.must("update-index", "--add", "--cacheinfo", "100644,"+blob+","+path)
	tree := r.must("write-tree")
	sha := r.must("commit-tree", tree, "-p", from, "-m", msg)
	r.must("reset", "-q", "--hard", from)
	return sha
}

func TestIsValidStagedRaftEdgeCases(t *testing.T) {
	t.Parallel()
	const (
		itemsDir = ".trackers/z-nile/issues/"
		raftsDir = ".trackers/z-nile/rafts/"
		tpl      = "#!/usr/bin/env bash\n# {{ID}} ({{PROJECT}})\ncheck \"RC0: specs pass\" true\nfinish\n"
	)
	raftDoc := func(id, design, status, issues, extra string) string {
		return "---\nid: " + id + "\ntype: chore\ntitle: Raft " + id + "\nslug: raft-" + id +
			"\nsingle: false\nissues: [" + issues + "]\ntributary: velocity\ndesign: " + design +
			"\ncreated: 2026-12-20\nstatus: " + status + "\n" + extra + "---\n\n# " + id + "\n"
	}
	memberDoc := func(id, raft, design, status string) string {
		return "---\nid: " + id + "\ntype: chore\ntitle: Member " + id + "\nslug: member-" + id +
			"\nraft: " + raft + "\ndepends_on: []\nemergent: false\ndesign: " + design +
			"\ncreated: 2026-12-20\nidea: challenged\nrisk: normal\nstatus: " + status + "\n---\n\n# " + id + "\n"
	}
	checkSh := func(id string) string {
		return "#!/usr/bin/env bash\n# " + id + " (z-nile)\ncheck \"RC0: specs pass\" true\ncheck \"RC1: ok\" true\nfinish\n"
	}
	provHeader := func(id string) string {
		return "# Provenance: " + id + "\n\n| when | event | actor | detail |\n|---|---|---|---|\n"
	}
	provRow := func(when, event, actor, detail string) string {
		return "| " + when + " | " + event + " | " + actor + " | " + detail + " |\n"
	}

	r := d719UnitRepo(t)
	reg := projects.Registry{Projects: []projects.Project{{Name: "z-nile", Root: ".trackers/z-nile", Home: "z-nile"}}}
	regAt := func(string) (projects.Registry, bool) { return reg, true }

	base := r.commit("", "seed", map[string]string{
		"z-nile/templates/raft/check.sh":   tpl,
		raftsDir + "R0401/R0401.md":        raftDoc("R0401", "draft", "preparing-a-b-c", "", ""),
		raftsDir + "R0401/check.sh":        "#!/usr/bin/env bash\n# R0401 (z-nile)\ncheck \"RC0: specs pass\" true\nfinish\n",
		raftsDir + "R0402/R0402.md":        raftDoc("R0402", "ready", "prepared-a-b-c", "c0301", ""),
		raftsDir + "R0402/check.sh":        checkSh("R0402"),
		raftsDir + "R0403/R0403.md":        raftDoc("R0403", "draft", "preparing-a-b-c", "", ""),
		raftsDir + "active/R0404/R0404.md": raftDoc("R0404", "ready", "active-a-b-c", "", ""),
		raftsDir + "active/R0404/check.sh": checkSh("R0404"),
		raftsDir + "R0405/R0405.md":        raftDoc("R0405", "ready", "prepared-a-b-c", "c0303, c0304", ""),
		raftsDir + "R0405/check.sh":        checkSh("R0405"),
		raftsDir + "R0406/R0406.md":        raftDoc("R0406", "ready", "prepared-a-b-c", "c0306", ""),
		raftsDir + "R0406/check.sh":        checkSh("R0406"),
		itemsDir + "c0300/c0300.md":        memberDoc("c0300", "", "ready", "prepared-a-b-c"),
		itemsDir + "c0300/provenance.md":   provHeader("c0300") + provRow("2026-12-20 05:00", "approved", "human:phil", "design=abc123"),
		itemsDir + "c0301/c0301.md":        memberDoc("c0301", "R0402", "ready", "prepared-a-b-c"),
		itemsDir + "c0302/c0302.md":        memberDoc("c0302", "", "draft", "new-a-b-c"),
		itemsDir + "c0303/c0303.md":        memberDoc("c0303", "R0405", "ready", "prepared-a-b-c"),
		itemsDir + "c0304/c0304.md":        memberDoc("c0304", "R0405", "ready", "prepared-a-b-c"),
		itemsDir + "active/c0305/c0305.md": memberDoc("c0305", "", "ready", "active-a-b-c"),
		itemsDir + "c0306/c0306.md":        memberDoc("c0306", "R0406", "ready", "prepared-a-b-c"),
		raftsDir + "R0401/notes.md":        "notes\n",
	}, map[string]int{
		raftsDir + "R0401/check.sh":        0o755,
		raftsDir + "R0402/check.sh":        0o755,
		raftsDir + "active/R0404/check.sh": 0o755,
		raftsDir + "R0405/check.sh":        0o755,
		raftsDir + "R0406/check.sh":        0o755,
	})

	// Symbolic parent accepted for valid raft landing with appended provenance row.
	good := r.commit(base, "tracker: raft R0401", map[string]string{
		raftsDir + "R0401/R0401.md":      raftDoc("R0401", "ready", "prepared-x-y-z", "c0300", ""),
		raftsDir + "R0401/check.sh":      checkSh("R0401"),
		itemsDir + "c0300/c0300.md":      memberDoc("c0300", "R0401", "ready", "prepared-a-b-c"),
		itemsDir + "c0300/provenance.md": provHeader("c0300") + provRow("2026-12-20 05:00", "approved", "human:phil", "design=abc123") + provRow("2026-12-20 06:00", "rafted", "agent:test effort high", "raft=R0401; via=dispatch:z-raft"),
	}, map[string]int{raftsDir + "R0401/check.sh": 0o755})
	if id, affected, ok := IsValidStagedRaft(r.git, good+"^", good, regAt); !ok || id != "R0401" || !slices.Equal(affected, []string{"c0300"}) {
		t.Fatalf("symbolic parent = (%q, %v, %v), want (R0401, [c0300], true)", id, affected, ok)
	}

	// Unrelated parent SHA rejected.
	other := r.commit(base, "unrelated", map[string]string{raftsDir + "R0401/notes.md": "x\n"}, nil)
	if id, _, ok := IsValidStagedRaft(r.git, other, good, regAt); ok {
		t.Fatalf("unrelated parent accepted as %q", id)
	}

	refuse := func(name, sha string) {
		t.Helper()
		if id, _, ok := IsValidStagedRaft(r.git, base, sha, regAt); ok {
			t.Errorf("%s: accepted as %q, want refusal", name, id)
		}
	}

	// provenance.md modified with zero new rows rejected.
	refuse("provenance zero new rows", r.commit(base, "tracker: raft R0401", map[string]string{
		raftsDir + "R0401/R0401.md":      raftDoc("R0401", "ready", "prepared-x-y-z", "c0300", ""),
		itemsDir + "c0300/c0300.md":      memberDoc("c0300", "R0401", "ready", "prepared-a-b-c"),
		itemsDir + "c0300/provenance.md": provHeader("c0300") + provRow("2026-12-20 05:00", "approved", "human:phil", "design=abc123") + "\n",
	}, nil))

	// provenance.md malformed trailing line rejected.
	refuse("provenance malformed line", r.commit(base, "tracker: raft R0401", map[string]string{
		raftsDir + "R0401/R0401.md":      raftDoc("R0401", "ready", "prepared-x-y-z", "c0300", ""),
		itemsDir + "c0300/c0300.md":      memberDoc("c0300", "R0401", "ready", "prepared-a-b-c"),
		itemsDir + "c0300/provenance.md": provHeader("c0300") + provRow("2026-12-20 05:00", "approved", "human:phil", "design=abc123") + "garbage\n",
	}, nil))

	// provenance.md wrong event when newly rafted rejected.
	refuse("provenance wrong event on rafted", r.commit(base, "tracker: raft R0401", map[string]string{
		raftsDir + "R0401/R0401.md":      raftDoc("R0401", "ready", "prepared-x-y-z", "c0300", ""),
		itemsDir + "c0300/c0300.md":      memberDoc("c0300", "R0401", "ready", "prepared-a-b-c"),
		itemsDir + "c0300/provenance.md": provHeader("c0300") + provRow("2026-12-20 05:00", "approved", "human:phil", "design=abc123") + provRow("2026-12-20 06:00", "approved", "agent:test effort high", "raft=R0401"),
	}, nil))

	// provenance.md wrong raft detail rejected.
	refuse("provenance wrong raft detail", r.commit(base, "tracker: raft R0401", map[string]string{
		raftsDir + "R0401/R0401.md":      raftDoc("R0401", "ready", "prepared-x-y-z", "c0300", ""),
		itemsDir + "c0300/c0300.md":      memberDoc("c0300", "R0401", "ready", "prepared-a-b-c"),
		itemsDir + "c0300/provenance.md": provHeader("c0300") + provRow("2026-12-20 05:00", "approved", "human:phil", "design=abc123") + provRow("2026-12-20 06:00", "rafted", "agent:test effort high", "raft=R9999"),
	}, nil))

	// Setting member raft: to a retiring raft rejected (asymmetric: only was may name retiring).
	// Unfold c0306 out of R0406 so c0306 is in knownSet (via had) and absent from members, exercising vetRaftMemberEntry directly.
	refuse("became retiring raft", r.commit(base, "tracker: raft R0406", map[string]string{
		raftsDir + "R0406/R0406.md":         raftDoc("R0406", "ready", "prepared-a-b-c", "", ""),
		raftsDir + "retired/R0402/R0402.md": raftDoc("R0402", "ready", "prepared-a-b-c", "c0301", "retired: R0406\n"),
		raftsDir + "retired/R0402/check.sh": checkSh("R0402"),
		itemsDir + "c0306/c0306.md":         memberDoc("c0306", "R0402", "ready", "prepared-a-b-c"),
	}, map[string]int{raftsDir + "retired/R0402/check.sh": 0o755}, raftsDir+"R0402/R0402.md", raftsDir+"R0402/check.sh"))

	// Setting member raft: to a carried raft rejected (asymmetric: only was may name carried).
	refuse("became carried raft", r.commit(base, "tracker: raft R0406", map[string]string{
		raftsDir + "R0406/R0406.md": raftDoc("R0406", "ready", "prepared-a-b-c", "", ""),
		raftsDir + "R0405/R0405.md": raftDoc("R0405", "ready", "prepared-a-b-c", "c0304", ""),
		itemsDir + "c0306/c0306.md": memberDoc("c0306", "R0405", "ready", "prepared-a-b-c"),
	}, nil))

	// Whitespace-only edit to check.sh on a design: ready raft is rejected (matches stagegate.Gate.Raft).
	refuse("whitespace-changed check.sh on ready raft", r.commit(base, "tracker: raft R0402", map[string]string{
		raftsDir + "R0402/R0402.md": raftDoc("R0402", "ready", "prepared-a-b-c", "", ""),
		raftsDir + "R0402/check.sh": checkSh("R0402") + "\n",
		itemsDir + "c0301/c0301.md": memberDoc("c0301", "", "ready", "prepared-a-b-c"),
	}, map[string]int{raftsDir + "R0402/check.sh": 0o755}))

	// Raft missing check.sh in afterTree rejected even when check.sh not touched.
	refuse("missing check.sh in afterTree", r.commit(base, "tracker: raft R0403", map[string]string{
		raftsDir + "R0403/R0403.md": raftDoc("R0403", "ready", "prepared-x-y-z", "c0300", ""),
		itemsDir + "c0300/c0300.md": memberDoc("c0300", "R0403", "ready", "prepared-a-b-c"),
	}, nil))

	// Non-backlog (active) raft rejected.
	refuse("active raft", r.commit(base, "tracker: raft R0404", map[string]string{
		raftsDir + "active/R0404/R0404.md": raftDoc("R0404", "ready", "prepared-x-y-z", "c0300", ""),
		itemsDir + "c0300/c0300.md":        memberDoc("c0300", "R0404", "ready", "prepared-a-b-c"),
	}, nil))

	// Non-backlog (active) member issue rejected.
	refuse("active member issue", r.commit(base, "tracker: raft R0401", map[string]string{
		raftsDir + "R0401/R0401.md":        raftDoc("R0401", "ready", "prepared-x-y-z", "c0305", ""),
		itemsDir + "active/c0305/c0305.md": memberDoc("c0305", "R0401", "ready", "active-a-b-c"),
	}, nil))

	// Draft member rejected when raft has members.
	refuse("draft member", r.commit(base, "tracker: raft R0401", map[string]string{
		raftsDir + "R0401/R0401.md": raftDoc("R0401", "ready", "prepared-x-y-z", "c0302", ""),
		itemsDir + "c0302/c0302.md": memberDoc("c0302", "R0401", "draft", "new-a-b-c"),
	}, nil))

	// Case collision on added file rejected.
	refuse("case collision", r.commitCaseCollision(base, "tracker: raft R0401", raftsDir+"R0401/Notes.md", "collide\n", map[string]string{
		raftsDir + "R0401/R0401.md": raftDoc("R0401", "ready", "prepared-x-y-z", "c0300", ""),
		itemsDir + "c0300/c0300.md": memberDoc("c0300", "R0401", "ready", "prepared-a-b-c"),
	}))

	// Unreadable template rejected when check.sh changes.
	noTpl := r.commit(base, "drop template", nil, nil, "z-nile/templates/raft/check.sh")
	changedCheck := r.commit(noTpl, "tracker: raft R0401", map[string]string{
		raftsDir + "R0401/R0401.md": raftDoc("R0401", "ready", "prepared-x-y-z", "c0300", ""),
		raftsDir + "R0401/check.sh": checkSh("R0401"),
		itemsDir + "c0300/c0300.md": memberDoc("c0300", "R0401", "ready", "prepared-a-b-c"),
	}, map[string]int{raftsDir + "R0401/check.sh": 0o755})
	if id, _, ok := IsValidStagedRaft(r.git, noTpl, changedCheck, regAt); ok {
		t.Errorf("unreadable template accepted as %q, want refusal", id)
	}

	// Unreadable registry rejected.
	if id, _, ok := IsValidStagedRaft(r.git, base, good, func(string) (projects.Registry, bool) {
		return projects.Registry{}, false
	}); ok {
		t.Errorf("unreadable registry accepted as %q, want refusal", id)
	}
}

func TestIsValidStagedRaftMemberGuesses(t *testing.T) {
	t.Parallel()
	const (
		itemsDir = ".trackers/z-nile/issues/"
		raftsDir = ".trackers/z-nile/rafts/"
		tpl      = "#!/usr/bin/env bash\n# {{ID}} ({{PROJECT}})\ncheck \"RC0: specs pass\" true\nfinish\n"
	)
	checkSh := func(id string) string {
		return "#!/usr/bin/env bash\n# " + id + " (z-nile)\ncheck \"RC0: specs pass\" true\nfinish\n"
	}
	raftDoc := func(id, issues string) string {
		return "---\nid: " + id + "\ntype: chore\ntitle: Raft " + id + "\nslug: raft-" + id +
			"\nsingle: false\nissues: [" + issues + "]\ntributary: velocity\ndesign: ready\ncreated: 2026-12-20\nstatus: prepared-a-b-c\n---\n\n# " + id + "\n"
	}
	memberDoc := func(id, raft string) string {
		return "---\nid: " + id + "\ntype: chore\ntitle: Member " + id + "\nslug: member-" + id +
			"\nraft: " + raft + "\ndesign: ready\ncreated: 2026-12-20\nstatus: prepared-a-b-c\n---\n\n# " + id + "\n"
	}
	regAt := func(string) (projects.Registry, bool) {
		return projects.Registry{Projects: []projects.Project{{Name: "z-nile", Root: ".trackers/z-nile"}}}, true
	}
	existingGuess := "# guesses\n- G1 (design, 2026-12-20): prior. Chose: a. Why: b.\n"
	r := d719UnitRepo(t)
	base := r.commit("", "seed", map[string]string{
		"z-nile/templates/raft/check.sh": tpl,
		raftsDir + "R0401/R0401.md":      raftDoc("R0401", "c0300"),
		raftsDir + "R0401/check.sh":      checkSh("R0401"),
		itemsDir + "c0300/c0300.md":      memberDoc("c0300", "R0401"),
		itemsDir + "c0300/guesses.md":    existingGuess,
		itemsDir + "c0301/c0301.md":      memberDoc("c0301", ""),
	}, map[string]int{raftsDir + "R0401/check.sh": 0o755})

	// Valid create on c0301 + valid append on c0300.
	okCommit := r.commit(base, "tracker: raft R0401", map[string]string{
		raftsDir + "R0401/R0401.md":   raftDoc("R0401", "c0300, c0301"),
		itemsDir + "c0300/guesses.md": existingGuess + "- G2 (raft, 2026-12-27): sub. Chose: a. Why: b.\n",
		itemsDir + "c0301/c0301.md":   memberDoc("c0301", "R0401"),
		itemsDir + "c0301/guesses.md": "# guesses\n- G1 (raft, 2026-12-27): sub. Chose: a. Why: b.\n",
	}, nil)
	if _, _, ok := IsValidStagedRaft(r.git, base, okCommit, regAt); !ok {
		t.Fatal("valid member guesses.md create/append rejected")
	}

	refuse := func(name, sha string) {
		t.Helper()
		if _, _, ok := IsValidStagedRaft(r.git, base, sha, regAt); ok {
			t.Errorf("%s: accepted, want refusal", name)
		}
	}
	refuse("delete guesses.md", r.commit(base, "tracker: raft R0401", nil, nil, itemsDir+"c0300/guesses.md"))
	refuse("modify prior guess", r.commit(base, "tracker: raft R0401", map[string]string{
		itemsDir + "c0300/guesses.md": "# guesses\n- G1 (design, 2026-12-20): changed. Chose: a. Why: b.\n- G2 (raft, 2026-12-27): sub. Chose: a. Why: b.\n",
	}, nil))
	refuse("non-raft step", r.commit(base, "tracker: raft R0401", map[string]string{
		itemsDir + "c0300/guesses.md": existingGuess + "- G2 (design, 2026-12-27): sub. Chose: a. Why: b.\n",
	}, nil))
	refuse("executable mode", r.commit(base, "tracker: raft R0401", map[string]string{
		itemsDir + "c0300/guesses.md": existingGuess + "- G2 (raft, 2026-12-27): sub. Chose: a. Why: b.\n",
	}, map[string]int{itemsDir + "c0300/guesses.md": 0o755}))
	refuse("malformed guesses.md", r.commit(base, "tracker: raft R0401", map[string]string{
		itemsDir + "c0300/guesses.md": "not guesses\n",
	}, nil))
}
