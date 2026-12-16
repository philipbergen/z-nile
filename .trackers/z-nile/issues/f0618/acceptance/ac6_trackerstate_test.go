// f0618 AC6 (the tripwire's fourth accept rule, design-review-002 F3): IsValidDraftToReadyPrep takes a commit that
// moves one backlog issue from design: draft to design: ready within its own folder, and names that issue; it refuses
// the same move bundled with a source file, with .models.toml, or with another item's file, and a commit whose parent
// already had the issue ready.
// SEQUESTERED: check.sh runs it inside a copy of z-nile/go, in internal/trackerstate.
package trackerstate

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const f18Items = ".trackers/z-nile/issues/"

func f18Doc(id, design, status string) string {
	return "---\nid: " + id + "\ntype: chore\ntitle: Item " + id + "\nslug: item-" + id + "\nraft: \ndepends_on: []\nemergent: false\ndesign: " + design +
		"\ncreated: 2026-01-02\nidea: challenged\nrisk: normal\nstatus: " + status + "\n---\n\n# " + id + "\n\n## Open to the human\nnone\n"
}

type f18Repo struct {
	t   *testing.T
	dir string
}

func (r f18Repo) git(args ...string) (string, bool) {
	cmd := exec.Command("git", args...)
	cmd.Dir = r.dir
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=f0618", "GIT_AUTHOR_EMAIL=f0618@example.invalid", "GIT_COMMITTER_NAME=f0618", "GIT_COMMITTER_EMAIL=f0618@example.invalid")
	out, err := cmd.Output()
	return strings.TrimSpace(string(out)), err == nil
}

func (r f18Repo) must(args ...string) string {
	r.t.Helper()
	out, ok := r.git(args...)
	if !ok {
		r.t.Fatalf("git %v failed", args)
	}
	return out
}

// commit makes a commit on from (the first commit when from is "") with files and returns it, leaving HEAD there.
func (r f18Repo) commit(from string, files map[string]string) string {
	r.t.Helper()
	if from != "" {
		r.must("checkout", "-q", "--detach", from)
	}
	for path, text := range files {
		full := filepath.Join(r.dir, path)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			r.t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(text), 0o644); err != nil {
			r.t.Fatal(err)
		}
	}
	r.must("add", "-A")
	r.must("commit", "-q", "--allow-empty", "-m", "a change")
	return r.must("rev-parse", "HEAD")
}

func TestF0618AC6_IsValidDraftToReadyPrep(t *testing.T) {
	r := f18Repo{t: t, dir: t.TempDir()}
	r.must("init", "-q", "-b", "main")
	base := r.commit("", map[string]string{
		"z-nile/projects.toml":      "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n",
		".models.toml":              "[dispatch]\nauto_merge = []\n",
		"z-nile/lib/x.sh":           "# x\n",
		f18Items + "c0010/c0010.md": f18Doc("c0010", "draft", "new-amber-walrus-copper"),
		f18Items + "c0010/check.sh": "#!/usr/bin/env bash\nfinish\n",
		f18Items + "c0011/c0011.md": f18Doc("c0011", "draft", "new-amber-lucky-otter"),
		f18Items + "c0011/notes.md": "notes\n",
	})
	roots := []string{".trackers/z-nile"}
	prep := map[string]string{
		f18Items + "c0010/c0010.md":                f18Doc("c0010", "ready", "prepared-amber-walrus-copper"),
		f18Items + "c0010/acceptance/ok.spec.luau": "--!strict\n",
	}
	with := func(extra map[string]string) map[string]string {
		files := map[string]string{}
		for k, v := range prep {
			files[k] = v
		}
		for k, v := range extra {
			files[k] = v
		}
		return files
	}
	sha := r.commit(base, prep)
	if id, ok := IsValidDraftToReadyPrep(r.git, base, sha, roots); !ok || id != "c0010" {
		t.Fatalf("a plain draft-to-ready prep of c0010: %q %v", id, ok)
	}
	for name, extra := range map[string]map[string]string{
		"a source file":       {"z-nile/lib/x.sh": "# changed\n"},
		".models.toml":        {".models.toml": "[dispatch]\nauto_merge = [\"prep\"]\n"},
		"another item's file": {f18Items + "c0011/notes.md": "changed\n"},
	} {
		sha := r.commit(base, with(extra))
		if id, ok := IsValidDraftToReadyPrep(r.git, base, sha, roots); ok {
			t.Errorf("a draft-to-ready prep bundled with %s was taken (as %q)", name, id)
		}
	}
	ready := r.commit(base, prep)
	sha = r.commit(ready, map[string]string{f18Items + "c0010/notes.md": "more\n"})
	if id, ok := IsValidDraftToReadyPrep(r.git, ready, sha, roots); ok {
		t.Errorf("a change of an issue already ready on its parent was taken as a prep (as %q)", id)
	}
}
