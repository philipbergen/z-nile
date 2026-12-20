// d0719 AC1: IsValidDraftToReadyPrep keeps its f0618 draft-to-ready contract while IsValidStagedPrep accepts
// both draft-to-ready preps and legitimate staged preps/re-preps of a non-closed backlog issue (draft/reviewed/ready
// -> design: ready and status: prepared-*, subject "tracker: prep <id>", doc modified, plain paths/modes, no
// deletions of doc/check.sh, single parent), and rejects forged variants including closed issues.
// SEQUESTERED: check.sh runs it inside a copy of z-nile/go, in internal/trackerstate.
package trackerstate

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const d719Items = ".trackers/z-nile/issues/"

func d719IssueDoc(id, design, status, body string) string {
	return "---\nid: " + id + "\ntype: chore\ntitle: Item " + id + "\nslug: item-" + id + "\nraft: \ndepends_on: []\nemergent: false\ndesign: " + design +
		"\ncreated: 2026-12-20\nidea: challenged\nrisk: normal\nstatus: " + status + "\n---\n\n# " + id + "\n\n" + body + "\n\n## Open to the human\nnone\n"
}

type d719Repo struct {
	t   *testing.T
	dir string
}

func (r d719Repo) git(args ...string) (string, bool) {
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

func (r d719Repo) must(args ...string) string {
	r.t.Helper()
	out, ok := r.git(args...)
	if !ok {
		r.t.Fatalf("git %v failed", args)
	}
	return out
}

func (r d719Repo) commitMsg(from, msg string, files map[string]string, modes map[string]os.FileMode, deletes ...string) string {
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

func TestD0719AC1_StagedRePrep(t *testing.T) {
	t.Parallel()
	r := d719Repo{t: t, dir: t.TempDir()}
	r.must("init", "-q", "-b", "main")
	roots := []string{".trackers/z-nile"}
	base := r.commitMsg("", "seed", map[string]string{
		"z-nile/projects.toml":                        "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n",
		".models.toml":                                "[dispatch]\nauto_merge = []\n",
		"z-nile/lib/x.sh":                             "# x\n",
		d719Items + "c0194/c0194.md":                  d719IssueDoc("c0194", "ready", "prepared-otter-toucan-raging", "v1"),
		d719Items + "c0194/check.sh":                  "#!/usr/bin/env bash\nfinish\n",
		d719Items + "c0194/acceptance/a.spec.luau":    "--!strict\nreturn 1\n",
		d719Items + "c0194/acceptance/drop.spec.luau": "--!strict\nreturn 0\n",
		d719Items + "c0195/c0195.md":                  d719IssueDoc("c0195", "draft", "new-amber-walrus-copper", "draft"),
		d719Items + "c0195/check.sh":                  "#!/usr/bin/env bash\nfinish\n",
		d719Items + "c0196/c0196.md":                  d719IssueDoc("c0196", "ready", "prepared-brisk-falcon-sunny", "other"),
		d719Items + "c0196/notes.md":                  "notes\n",
		d719Items + "c0197/c0197.md":                  d719IssueDoc("c0197", "reviewed", "preparing-heron-falcon-otter", "reviewed"),
		d719Items + "c0198/c0198.md":                  d719IssueDoc("c0198", "ready", "preparing-silver-otter-amber", "reprep"),
		d719Items + "c0199/c0199.md":                  d719IssueDoc("c0199", "ready", "closed-amber-walrus-copper", "closed"),
	}, map[string]os.FileMode{
		d719Items + "c0194/check.sh": 0o755,
		d719Items + "c0195/check.sh": 0o755,
	})

	// 1. Existing IsValidDraftToReadyPrep contract stays false for ready -> ready.
	reprep := r.commitMsg(base, "tracker: prep c0194", map[string]string{
		d719Items + "c0194/c0194.md":                   d719IssueDoc("c0194", "ready", "prepared-otter-toucan-raging", "v2"),
		d719Items + "c0194/acceptance/a.spec.luau":     "--!strict\nreturn 2\n",
		d719Items + "c0194/acceptance/added.spec.luau": "--!strict\nreturn 3\n",
		"z-nile/skills/z-design/lessons/reprep.md":     "# lesson\n",
	}, nil, d719Items+"c0194/acceptance/drop.spec.luau")
	if id, ok := IsValidDraftToReadyPrep(r.git, base, reprep, roots); ok {
		t.Fatalf("IsValidDraftToReadyPrep must keep rejecting ready->ready (accepted as %q)", id)
	}
	// IsValidStagedPrep accepts the legitimate ready -> ready re-prep with title optional.
	if id, ok := IsValidStagedPrep(r.git, base, reprep, roots); !ok || id != "c0194" {
		t.Fatalf("IsValidStagedPrep(valid re-prep) = (%q, %v), want (c0194, true)", id, ok)
	}
	reprepTitle := r.commitMsg(base, "tracker: prep c0194 Updated specs", map[string]string{
		d719Items + "c0194/c0194.md":               d719IssueDoc("c0194", "ready", "prepared-brisk-heron-silver", "v2b"),
		d719Items + "c0194/acceptance/a.spec.luau": "--!strict\nreturn 4\n",
	}, nil)
	if id, ok := IsValidStagedPrep(r.git, base, reprepTitle, roots); !ok || id != "c0194" {
		t.Fatalf("IsValidStagedPrep(re-prep with title and rotated prepared status) = (%q, %v), want (c0194, true)", id, ok)
	}
	// Legitimate non-draft parent states accepted by stagegate.Gate.Prep(): design: reviewed and status: preparing-*.
	reviewedPrep := r.commitMsg(base, "tracker: prep c0197", map[string]string{
		d719Items + "c0197/c0197.md":               d719IssueDoc("c0197", "ready", "prepared-heron-falcon-otter", "ready"),
		d719Items + "c0197/acceptance/r.spec.luau": "--!strict\n",
	}, nil)
	if id, ok := IsValidStagedPrep(r.git, base, reviewedPrep, roots); !ok || id != "c0197" {
		t.Fatalf("IsValidStagedPrep(reviewed->ready) = (%q, %v), want (c0197, true)", id, ok)
	}
	preparingReady := r.commitMsg(base, "tracker: prep c0198", map[string]string{
		d719Items + "c0198/c0198.md":               d719IssueDoc("c0198", "ready", "prepared-silver-otter-amber", "reprep-done"),
		d719Items + "c0198/acceptance/p.spec.luau": "--!strict\n",
	}, nil)
	if id, ok := IsValidStagedPrep(r.git, base, preparingReady, roots); !ok || id != "c0198" {
		t.Fatalf("IsValidStagedPrep(ready/preparing->ready/prepared) = (%q, %v), want (c0198, true)", id, ok)
	}

	// 2. IsValidStagedPrep continues to accept draft -> ready without requiring the subject prefix (f0618 parity).
	draftPrep := r.commitMsg(base, "a change", map[string]string{
		d719Items + "c0195/c0195.md":               d719IssueDoc("c0195", "ready", "prepared-amber-walrus-copper", "ready"),
		d719Items + "c0195/acceptance/b.spec.luau": "--!strict\n",
	}, nil)
	if id, ok := IsValidStagedPrep(r.git, base, draftPrep, roots); !ok || id != "c0195" {
		t.Fatalf("IsValidStagedPrep(draft->ready) = (%q, %v), want (c0195, true)", id, ok)
	}

	// 3. Reject forged/invalid ready -> ready variants.
	refuse := func(name, sha string) {
		t.Helper()
		if id, ok := IsValidStagedPrep(r.git, base, sha, roots); ok {
			t.Errorf("%s: accepted as %q, want refusal", name, id)
		}
	}
	refuse("wrong subject", r.commitMsg(base, "tracker: c0194 check", map[string]string{
		d719Items + "c0194/c0194.md":               d719IssueDoc("c0194", "ready", "prepared-otter-toucan-raging", "v3"),
		d719Items + "c0194/acceptance/a.spec.luau": "--!strict\nreturn 5\n",
	}, nil))
	refuse("check.sh modified without doc", r.commitMsg(base, "tracker: prep c0194", map[string]string{
		d719Items + "c0194/check.sh": "#!/usr/bin/env bash\ncheck \"AC1: forged\" true\nfinish\n",
	}, map[string]os.FileMode{d719Items + "c0194/check.sh": 0o755}))
	refuse("bundled source file", r.commitMsg(base, "tracker: prep c0194", map[string]string{
		d719Items + "c0194/c0194.md": d719IssueDoc("c0194", "ready", "prepared-otter-toucan-raging", "v4"),
		"z-nile/lib/x.sh":            "# evil\n",
	}, nil))
	refuse("bundled .models.toml", r.commitMsg(base, "tracker: prep c0194", map[string]string{
		d719Items + "c0194/c0194.md": d719IssueDoc("c0194", "ready", "prepared-otter-toucan-raging", "v5"),
		".models.toml":               "[dispatch]\nauto_merge = [\"prep\"]\n",
	}, nil))
	refuse("bundled other item", r.commitMsg(base, "tracker: prep c0194", map[string]string{
		d719Items + "c0194/c0194.md": d719IssueDoc("c0194", "ready", "prepared-otter-toucan-raging", "v6"),
		d719Items + "c0196/notes.md": "tampered\n",
	}, nil))
	refuse("subject names wrong item", r.commitMsg(base, "tracker: prep c0196", map[string]string{
		d719Items + "c0194/c0194.md": d719IssueDoc("c0194", "ready", "prepared-otter-toucan-raging", "v7"),
	}, nil))
	refuse("deleted check.sh", r.commitMsg(base, "tracker: prep c0194", map[string]string{
		d719Items + "c0194/c0194.md": d719IssueDoc("c0194", "ready", "prepared-otter-toucan-raging", "v8"),
	}, nil, d719Items+"c0194/check.sh"))
	refuse("non-sh executable", r.commitMsg(base, "tracker: prep c0194", map[string]string{
		d719Items + "c0194/c0194.md":                  d719IssueDoc("c0194", "ready", "prepared-otter-toucan-raging", "v9"),
		d719Items + "c0194/acceptance/exec.spec.luau": "--!strict\n",
	}, map[string]os.FileMode{d719Items + "c0194/acceptance/exec.spec.luau": 0o755}))
	refuse("status not prepared", r.commitMsg(base, "tracker: prep c0194", map[string]string{
		d719Items + "c0194/c0194.md": d719IssueDoc("c0194", "ready", "new-otter-toucan-raging", "v10"),
	}, nil))
	refuse("closed parent issue", r.commitMsg(base, "tracker: prep c0199", map[string]string{
		d719Items + "c0199/c0199.md": d719IssueDoc("c0199", "ready", "prepared-amber-walrus-copper", "reopen"),
	}, nil))
	// 2-parent merge commit must be rejected.
	side := r.commitMsg(base, "side", map[string]string{
		d719Items + "c0194/acceptance/a.spec.luau": "--!strict\nreturn 9\n",
	}, nil)
	r.must("checkout", "-q", "--detach", base)
	r.must("merge", "-q", "--no-ff", "--no-commit", side)
	if err := os.WriteFile(filepath.Join(r.dir, d719Items+"c0194/c0194.md"), []byte(d719IssueDoc("c0194", "ready", "prepared-otter-toucan-raging", "merge")), 0o644); err != nil {
		t.Fatal(err)
	}
	r.must("add", "-A")
	r.must("commit", "-q", "-m", "tracker: prep c0194")
	refuse("two-parent merge commit", r.must("rev-parse", "HEAD"))
}
