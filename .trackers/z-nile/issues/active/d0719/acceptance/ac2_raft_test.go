// d0719 AC2: IsValidStagedRaft accepts legitimate staged raft landings (./zn land --raft <R-id>, f0618) of a
// backlog raft matching the raft broker validation rules (single parent, "tracker: raft <R-id>" subject, raft
// folder without provenance.md or deleted check.sh, template-valid check.sh and acceptance/ only while draft,
// members' raft:-only edits and append-only provenance.md, retired/carried backlog rafts, and skill lessons),
// returns the affected item IDs, and rejects forged variants.
// SEQUESTERED: check.sh runs it inside a copy of z-nile/go, in internal/trackerstate.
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

const (
	d719RaftItems = ".trackers/z-nile/issues/"
	d719RaftDir   = ".trackers/z-nile/rafts/"
	d719RaftTpl   = "#!/usr/bin/env bash\n# {{ID}} ({{PROJECT}})\ncheck \"RC0: specs pass\" true\nfinish\n"
)

func d719RaftDoc(id, design, status, issues, extra string) string {
	return "---\nid: " + id + "\ntype: chore\ntitle: Raft " + id + "\nslug: raft-" + id + "\nsingle: false\nissues: [" + issues + "]\ntributary: velocity\ndesign: " + design +
		"\ncreated: 2026-12-20\nstatus: " + status + "\n" + extra + "---\n\n# " + id + "\n\n## Theme\nOne.\n\n## Order & dependencies\n1. first\n"
}

func d719MemberDoc(id, raft, design, status string) string {
	return "---\nid: " + id + "\ntype: chore\ntitle: Member " + id + "\nslug: member-" + id + "\nraft: " + raft + "\ndepends_on: []\nemergent: false\ndesign: " + design +
		"\ncreated: 2026-12-20\nidea: challenged\nrisk: normal\nstatus: " + status + "\n---\n\n# " + id + "\n"
}

func d719Prov(id, raft string) string {
	return "# Provenance: " + id + "\n\n| when | event | actor | detail |\n|---|---|---|---|\n| 2026-12-20 06:00 | rafted | agent:test effort high | raft=" + raft + " |\n"
}

type d719RaftRepo struct {
	t   *testing.T
	dir string
}

func (r d719RaftRepo) git(args ...string) (string, bool) {
	cmd := exec.Command("git", args...)
	cmd.Dir = r.dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=d0719",
		"GIT_AUTHOR_EMAIL=d0719@example.invalid",
		"GIT_COMMITTER_NAME=d0719",
		"GIT_COMMITTER_EMAIL=d0719@example.invalid",
	)
	out, err := cmd.Output()
	return strings.TrimSpace(string(out)), err == nil
}

func (r d719RaftRepo) must(args ...string) string {
	r.t.Helper()
	out, ok := r.git(args...)
	if !ok {
		r.t.Fatalf("git %v failed", args)
	}
	return out
}

func (r d719RaftRepo) commit(from, msg string, files map[string]string, modes map[string]os.FileMode, deletes ...string) string {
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
			mode = m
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

func d719Check(id string) string {
	return "#!/usr/bin/env bash\n# " + id + " (z-nile)\ncheck \"RC0: specs pass\" true\ncheck \"RC1: end to end\" true\nfinish\n"
}

func TestD0719AC2_StagedRaft(t *testing.T) {
	t.Parallel()
	r := d719RaftRepo{t: t, dir: t.TempDir()}
	r.must("init", "-q", "-b", "main")
	reg := projects.Registry{Projects: []projects.Project{{Name: "z-nile", Root: ".trackers/z-nile", Home: "z-nile"}}}
	regAt := func(string) (projects.Registry, bool) { return reg, true }

	base := r.commit("", "seed", map[string]string{
		"z-nile/projects.toml":             "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n",
		"z-nile/templates/raft/check.sh":   d719RaftTpl,
		"z-nile/lib/x.sh":                  "# x\n",
		".models.toml":                     "[dispatch]\nauto_merge = []\n",
		d719RaftDir + "R0371/R0371.md":     d719RaftDoc("R0371", "draft", "preparing-a-b-c", "", ""),
		d719RaftDir + "R0371/check.sh":     "#!/usr/bin/env bash\n# R0371 (z-nile)\ncheck \"RC0: specs pass\" true\nfinish\n",
		d719RaftDir + "R0372/R0372.md":     d719RaftDoc("R0372", "ready", "prepared-d-e-f", "c0010", ""),
		d719RaftDir + "R0372/check.sh":     d719Check("R0372"),
		d719RaftDir + "R0373/R0373.md":     d719RaftDoc("R0373", "ready", "prepared-g-h-i", "c0012, c0013", ""),
		d719RaftDir + "R0373/check.sh":     d719Check("R0373"),
		d719RaftDir + "R0374/R0374.md":     d719RaftDoc("R0374", "ready", "prepared-j-k-l", "c0014", ""),
		d719RaftDir + "R0374/check.sh":     d719Check("R0374"),
		d719RaftItems + "c0010/c0010.md":   d719MemberDoc("c0010", "R0372", "ready", "prepared-a-b-c"),
		d719RaftItems + "c0011/c0011.md":   d719MemberDoc("c0011", "", "ready", "prepared-a-b-c"),
		d719RaftItems + "c0012/c0012.md":   d719MemberDoc("c0012", "R0373", "ready", "prepared-a-b-c"),
		d719RaftItems + "c0013/c0013.md":   d719MemberDoc("c0013", "R0373", "ready", "prepared-a-b-c"),
		d719RaftItems + "c0014/c0014.md":   d719MemberDoc("c0014", "R0374", "ready", "prepared-a-b-c"),
		d719RaftItems + "c0015/c0015.md":   d719MemberDoc("c0015", "", "ready", "prepared-a-b-c"),
		d719RaftItems + "c0015/notes.md":   "notes\n",
		d719RaftItems + "c0011/notes.md":   "notes\n",
		d719RaftItems + "c0011/check.sh":   "#!/usr/bin/env bash\nfinish\n",
		d719RaftDir + "R0372/design-01.md": "keep\n",
	}, map[string]os.FileMode{
		d719RaftDir + "R0371/check.sh":   0o755,
		d719RaftDir + "R0372/check.sh":   0o755,
		d719RaftDir + "R0373/check.sh":   0o755,
		d719RaftDir + "R0374/check.sh":   0o755,
		d719RaftItems + "c0011/check.sh": 0o755,
	})

	// 1. Valid draft -> prepared raft landing with check.sh, acceptance spec, member raft: + provenance, and lesson.
	valid := r.commit(base, "tracker: raft R0371", map[string]string{
		d719RaftDir + "R0371/R0371.md":                       d719RaftDoc("R0371", "ready", "prepared-lynx-raging-mellow", "c0011", ""),
		d719RaftDir + "R0371/check.sh":                       d719Check("R0371"),
		d719RaftDir + "R0371/acceptance/rc1-smoke.spec.luau": "--!strict\n",
		d719RaftDir + "R0371/design-review-001.md":           "# Review\n",
		d719RaftItems + "c0011/c0011.md":                     d719MemberDoc("c0011", "R0371", "ready", "prepared-a-b-c"),
		d719RaftItems + "c0011/provenance.md":                d719Prov("c0011", "R0371"),
		"z-nile/skills/z-raft/lessons/ok.md":                 "# lesson\n",
	}, map[string]os.FileMode{
		d719RaftDir + "R0371/check.sh": 0o755,
	})
	id, affected, ok := IsValidStagedRaft(r.git, base, valid, regAt)
	if !ok || id != "R0371" || !slices.Contains(affected, "c0011") {
		t.Fatalf("IsValidStagedRaft(valid draft->prepared) = (%q, %v, %v), want (R0371, [c0011], true)", id, affected, ok)
	}

	// 2. Valid retiring (R0372) and carried partial recombine (R0373).
	recombine := r.commit(base, "tracker: raft R0371", map[string]string{
		d719RaftDir + "R0371/R0371.md":                d719RaftDoc("R0371", "ready", "prepared-lynx-raging-mellow", "c0010, c0012", ""),
		d719RaftDir + "retired/R0372/R0372.md":        d719RaftDoc("R0372", "ready", "prepared-d-e-f", "c0010", "retired: R0371\n"),
		d719RaftDir + "retired/R0372/check.sh":        d719Check("R0372"),
		d719RaftDir + "retired/R0372/design-01.md":    "keep\n",
		d719RaftDir + "R0373/R0373.md":                d719RaftDoc("R0373", "ready", "prepared-g-h-i", "c0013", ""),
		d719RaftItems + "c0010/c0010.md":              d719MemberDoc("c0010", "R0371", "ready", "prepared-a-b-c"),
		d719RaftItems + "c0010/provenance.md":         d719Prov("c0010", "R0371"),
		d719RaftItems + "c0012/c0012.md":              d719MemberDoc("c0012", "R0371", "ready", "prepared-a-b-c"),
		d719RaftItems + "c0012/provenance.md":         d719Prov("c0012", "R0371"),
		d719RaftDir + "R0371/acceptance/rc.spec.luau": "--!strict\n",
	}, map[string]os.FileMode{
		d719RaftDir + "retired/R0372/check.sh": 0o755,
	}, d719RaftDir+"R0372/R0372.md", d719RaftDir+"R0372/check.sh", d719RaftDir+"R0372/design-01.md")
	id, affected, ok = IsValidStagedRaft(r.git, base, recombine, regAt)
	if !ok || id != "R0371" || !slices.Contains(affected, "c0010") || !slices.Contains(affected, "c0012") || !slices.Contains(affected, "R0372") || !slices.Contains(affected, "R0373") {
		t.Fatalf("IsValidStagedRaft(recombine/retire) = (%q, %v, %v), want R0371 with c0010,c0012,R0372,R0373", id, affected, ok)
	}

	// 3. Valid unfold of last member (emptying R0374).
	unfold := r.commit(base, "tracker: raft R0374", map[string]string{
		d719RaftDir + "R0374/R0374.md":   d719RaftDoc("R0374", "ready", "prepared-j-k-l", "", ""),
		d719RaftItems + "c0014/c0014.md": d719MemberDoc("c0014", "", "ready", "prepared-a-b-c"),
	}, nil)
	if id, affected, ok := IsValidStagedRaft(r.git, base, unfold, regAt); !ok || id != "R0374" || !slices.Contains(affected, "c0014") {
		t.Fatalf("IsValidStagedRaft(unfold last member) = (%q, %v, %v), want (R0374, [c0014], true)", id, affected, ok)
	}

	// 4. Reject forged variants.
	refuse := func(name, sha string) {
		t.Helper()
		if id, _, ok := IsValidStagedRaft(r.git, base, sha, regAt); ok {
			t.Errorf("%s: accepted as %q, want refusal", name, id)
		}
	}
	refuse("wrong subject", r.commit(base, "tracker: R0371", map[string]string{
		d719RaftDir + "R0371/R0371.md":   d719RaftDoc("R0371", "ready", "prepared-lynx-raging-mellow", "c0011", ""),
		d719RaftItems + "c0011/c0011.md": d719MemberDoc("c0011", "R0371", "ready", "prepared-a-b-c"),
	}, nil))
	refuse("source file bundled", r.commit(base, "tracker: raft R0371", map[string]string{
		d719RaftDir + "R0371/R0371.md":   d719RaftDoc("R0371", "ready", "prepared-lynx-raging-mellow", "c0011", ""),
		d719RaftItems + "c0011/c0011.md": d719MemberDoc("c0011", "R0371", "ready", "prepared-a-b-c"),
		"z-nile/lib/x.sh":                "# evil\n",
	}, nil))
	refuse("raft provenance.md written", r.commit(base, "tracker: raft R0371", map[string]string{
		d719RaftDir + "R0371/R0371.md":      d719RaftDoc("R0371", "ready", "prepared-lynx-raging-mellow", "c0011", ""),
		d719RaftDir + "R0371/provenance.md": d719Prov("R0371", "R0371"),
		d719RaftItems + "c0011/c0011.md":    d719MemberDoc("c0011", "R0371", "ready", "prepared-a-b-c"),
	}, nil))
	refuse("check.sh diverging from template", r.commit(base, "tracker: raft R0371", map[string]string{
		d719RaftDir + "R0371/R0371.md":   d719RaftDoc("R0371", "ready", "prepared-lynx-raging-mellow", "c0011", ""),
		d719RaftDir + "R0371/check.sh":   "#!/usr/bin/env bash\necho pwned\nfinish\n",
		d719RaftItems + "c0011/c0011.md": d719MemberDoc("c0011", "R0371", "ready", "prepared-a-b-c"),
	}, map[string]os.FileMode{d719RaftDir + "R0371/check.sh": 0o755}))
	refuse("sequestered file edited on already-ready raft", r.commit(base, "tracker: raft R0374", map[string]string{
		d719RaftDir + "R0374/R0374.md":               d719RaftDoc("R0374", "ready", "prepared-j-k-l", "c0014", ""),
		d719RaftDir + "R0374/acceptance/new.spec.go": "package x\n",
	}, nil))
	refuse("member edited beyond raft line", r.commit(base, "tracker: raft R0371", map[string]string{
		d719RaftDir + "R0371/R0371.md":   d719RaftDoc("R0371", "ready", "prepared-lynx-raging-mellow", "c0011", ""),
		d719RaftItems + "c0011/c0011.md": d719MemberDoc("c0011", "R0371", "ready", "prepared-x-y-z"),
	}, nil))
	refuse("non-member issue touched", r.commit(base, "tracker: raft R0371", map[string]string{
		d719RaftDir + "R0371/R0371.md":   d719RaftDoc("R0371", "ready", "prepared-lynx-raging-mellow", "c0011", ""),
		d719RaftItems + "c0011/c0011.md": d719MemberDoc("c0011", "R0371", "ready", "prepared-a-b-c"),
		d719RaftItems + "c0015/notes.md": "hijacked\n",
	}, nil))
	refuse("member sequestered file edited", r.commit(base, "tracker: raft R0371", map[string]string{
		d719RaftDir + "R0371/R0371.md":   d719RaftDoc("R0371", "ready", "prepared-lynx-raging-mellow", "c0011", ""),
		d719RaftItems + "c0011/c0011.md": d719MemberDoc("c0011", "R0371", "ready", "prepared-a-b-c"),
		d719RaftItems + "c0011/check.sh": "#!/usr/bin/env bash\ncheck \"AC1: forged\" true\nfinish\n",
	}, map[string]os.FileMode{d719RaftItems + "c0011/check.sh": 0o755}))
}
