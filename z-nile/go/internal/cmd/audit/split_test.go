package audit

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestAuditMovedGuessesRejectsUnparseableSource(t *testing.T) {
	t.Parallel()

	for name, body := range map[string]string{
		"undeclared_move": "# guesses\nG99 moved to f0011\n",
		"duplicate_move": "# guesses\n" +
			"- G1 (design, 2026-12-21): Q? Chose: A. Why: W.\n" +
			"G1 moved to f0011\n" +
			"G1 moved to f0012\n",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			mt := memTree{
				root: ".",
				files: map[string]string{
					"z-nile/projects.toml":                     "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n",
					".trackers/next":                           "issue 500 seed\nraft 500 seed\n",
					".trackers/z-nile/issues/f0010/f0010.md":   "---\nid: f0010\ntype: feature\ntitle: A\nslug: a\n---\n\n## Solution\n- A.\n",
					".trackers/z-nile/issues/f0010/guesses.md": body,
					".trackers/z-nile/issues/f0011/f0011.md":   "---\nid: f0011\ntype: feature\ntitle: B\nslug: b\n---\n\n## Solution\n- B.\n",
					".trackers/z-nile/issues/f0012/f0012.md":   "---\nid: f0012\ntype: feature\ntitle: C\nslug: c\n---\n\n## Solution\n- C.\n",
				},
			}
			probs := RunAuditTree(mt.tree())
			found := false
			for _, p := range probs {
				if p.Level == "error" && p.Code == "moved-guess" && strings.Contains(p.Message, "does not parse") {
					found = true
				}
			}
			if !found {
				t.Fatalf("%s: expected moved-guess parse error, got %+v", name, probs)
			}
		})
	}
}

func TestAuditMovedGuessesFailsClosedWhenUnreadable(t *testing.T) {
	t.Parallel()

	mt := memTree{
		root: ".",
		files: map[string]string{
			"z-nile/projects.toml":                     "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n",
			".trackers/next":                           "issue 500 seed\nraft 500 seed\n",
			".trackers/z-nile/issues/f0010/f0010.md":   "---\nid: f0010\ntype: feature\ntitle: A\nslug: a\n---\n\n## Solution\n- A.\n",
			".trackers/z-nile/issues/f0010/guesses.md": "# guesses\n",
		},
	}
	tr := mt.tree()
	tr.ReadFile = func(rel string) ([]byte, bool) {
		if strings.HasSuffix(rel, "/guesses.md") {
			return nil, false
		}
		s, ok := mt.files[strings.TrimSuffix(rel, "/")]
		return []byte(s), ok
	}
	probs := RunAuditTree(tr)
	found := false
	for _, p := range probs {
		if p.Level == "error" && p.Code == "moved-guess" && strings.Contains(p.Message, "unreadable guesses.md") {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected unreadable guesses.md error, got %+v", probs)
	}
}

func TestOpenTreeAuditsSplitsAndMovedGuesses(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	runGit := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	write := func(rel, body string) {
		t.Helper()
		abs := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(abs, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	runGit("init", "-b", "main")
	runGit("config", "user.name", "audit-test")
	runGit("config", "user.email", "audit-test@example.invalid")

	write("z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	write(".trackers/next", "issue 500 seed\nraft 500 seed\n")
	write(".trackers/z-nile/issues/f0010/f0010.md", "---\nid: f0010\ntype: feature\ntitle: A\nslug: a\n---\n\n## Solution\n- Alpha runs.\n- Beta runs.\n")
	write(".trackers/z-nile/issues/f0011/f0011.md", "---\nid: f0011\ntype: feature\ntitle: B\nslug: b\n---\n\n## Solution\n- B.\n")
	runGit("add", "-A")
	runGit("-c", "commit.gpgsign=false", "commit", "-m", "pre-split baseline")

	// Commit 1: broken split (drops Beta runs.) + moved guess missing on target + unparseable guesses.md on f0011.
	write(".trackers/z-nile/issues/f0010/f0010.md", "---\nid: f0010\ntype: feature\ntitle: A\nslug: a\n---\n\nSplit: f0011\n\n## Solution\n- Alpha runs.\n")
	write(".trackers/z-nile/issues/f0010/guesses.md", "# guesses\n- G1 (design, 2026-12-21): Q? Chose: A. Why: W.\nG1 moved to f0011\n")
	write(".trackers/z-nile/issues/f0011/f0011.md", "---\nid: f0011\ntype: feature\ntitle: B\nslug: b\n---\n\nSplit: f0010\n\n## Solution\n- Other.\n")
	write(".trackers/z-nile/issues/f0011/guesses.md", "# guesses\nG99 moved to f0010\n")
	runGit("add", "-A")
	runGit("-c", "commit.gpgsign=false", "commit", "-m", "broken split and moved guesses")
	badSHA := runGit("rev-parse", "HEAD")
	badTree := runGit("rev-parse", "HEAD^{tree}")

	for name, rev := range map[string]string{"commit": badSHA, "raw_tree": badTree} {
		t.Run("bad_"+name, func(t *testing.T) {
			t.Parallel()
			gt, err := OpenTree(context.Background(), dir, os.Environ(), rev, NewTreeCache())
			if err != nil {
				t.Fatalf("OpenTree(%s): %v", rev, err)
			}
			probs := gt.RunAudit()
			hasSplit, hasMoved, hasBadParse := false, false, false
			for _, p := range probs {
				if p.Level == "error" && p.Code == "split" && strings.Contains(p.Message, "Beta runs.") {
					hasSplit = true
				}
				if p.Level == "error" && p.Code == "moved-guess" && strings.Contains(p.Message, "f0011") {
					hasMoved = true
				}
				if p.Level == "error" && p.Code == "moved-guess" && strings.Contains(p.Message, "does not parse") {
					hasBadParse = true
				}
			}
			if !hasSplit || !hasMoved || !hasBadParse {
				t.Fatalf("%s: want split+moved+parse errors, got %+v", name, probs)
			}
		})
	}

	// Subdirectory OpenTree invocations must still find the pre-split baseline via :(top) pathspecs.
	subdir := filepath.Join(dir, "z-nile")
	for name, rev := range map[string]string{"subdir_commit": badSHA, "subdir_raw_tree": badTree} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			gt, err := OpenTree(context.Background(), subdir, os.Environ(), rev, NewTreeCache())
			if err != nil {
				t.Fatalf("OpenTree(%s, %s): %v", subdir, rev, err)
			}
			hasSplit := false
			for _, p := range gt.RunAudit() {
				if p.Level == "error" && p.Code == "split" && strings.Contains(p.Message, "Beta runs.") {
					hasSplit = true
				}
			}
			if !hasSplit {
				t.Fatalf("%s: expected error split finding for Beta runs. from subdirectory, got %+v", name, gt.RunAudit())
			}
		})
	}

	// Commit 2: unquoted duplicate sentence fails on OpenTree commit and raw tree.
	write(".trackers/z-nile/issues/f0011/f0011.md", "---\nid: f0011\ntype: feature\ntitle: B\nslug: b\n---\n\nSplit: f0010\n\n## Solution\n- Alpha runs.\n- Beta runs.\n")
	write(".trackers/z-nile/issues/f0011/guesses.md", "# guesses\n- G1 (design, 2026-12-21): Q? Chose: A. Why: Moved.\n")
	runGit("add", "-A")
	runGit("-c", "commit.gpgsign=false", "commit", "-m", "duplicate sentence without Scope decision")
	dupSHA := runGit("rev-parse", "HEAD")
	dupTree := runGit("rev-parse", "HEAD^{tree}")
	for name, rev := range map[string]string{"commit": dupSHA, "raw_tree": dupTree} {
		t.Run("dup_"+name, func(t *testing.T) {
			t.Parallel()
			gt, err := OpenTree(context.Background(), dir, os.Environ(), rev, NewTreeCache())
			if err != nil {
				t.Fatalf("OpenTree(%s): %v", rev, err)
			}
			probs := gt.RunAudit()
			hasDup := false
			for _, p := range probs {
				if p.Level == "error" && p.Code == "split" && strings.Contains(p.Message, "Scope decision") {
					hasDup = true
				}
			}
			if !hasDup {
				t.Fatalf("%s: want duplicate-sentence Scope decision error, got %+v", name, probs)
			}
		})
	}

	// Commit 3: valid split + valid moved guess passes on both commit SHA and raw tree SHA.
	write(".trackers/z-nile/issues/f0010/f0010.md", "---\nid: f0010\ntype: feature\ntitle: A\nslug: a\n---\n\nSplit: f0011\nScope decision (user, 2026-12-21): \"Alpha runs.\"\n\n## Solution\n- Alpha runs.\n")
	write(".trackers/z-nile/issues/f0011/f0011.md", "---\nid: f0011\ntype: feature\ntitle: B\nslug: b\n---\n\nSplit: f0010\nScope decision (user, 2026-12-21): \"Alpha runs.\"\n\n## Solution\n- Alpha runs.\n- Beta runs.\n- B.\n")
	runGit("add", "-A")
	runGit("-c", "commit.gpgsign=false", "commit", "-m", "valid split and moved guess")
	okSHA := runGit("rev-parse", "HEAD")
	okTree := runGit("rev-parse", "HEAD^{tree}")
	for name, rev := range map[string]string{"commit": okSHA, "raw_tree": okTree} {
		t.Run("ok_"+name, func(t *testing.T) {
			t.Parallel()
			gt, err := OpenTree(context.Background(), dir, os.Environ(), rev, NewTreeCache())
			if err != nil {
				t.Fatalf("OpenTree(%s): %v", rev, err)
			}
			for _, p := range gt.RunAudit() {
				if p.Level == "error" {
					t.Fatalf("%s: unexpected error %+v", name, p)
				}
			}
		})
	}
}
