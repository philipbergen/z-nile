package metrics

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/gitx"
	"znile/internal/store"
)

func TestLessonRecurrenceSinceCheck(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	env := cleanTestEnv(t)
	runGit := func(args ...string) {
		t.Helper()
		if _, stderr, err := gitx.Run(context.Background(), dir, nil, args...); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, stderr)
		}
	}
	write := func(rel, content string) {
		t.Helper()
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	runGit("init", "-b", "main")
	write("z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	write("z-nile/lesson-areas.md", "core: process\nprocess: @skill\n")
	write("z-nile/skills/z-idea/SKILL.md", "---\nname: z-idea\n---\n")
	write("z-nile/skills/z-idea/lessons/clear-goal.md", "---\ntitle: Clear goal\nwhen: both\ntags: [process]\ncheck: Is the goal clear enough?\n---\nBody.\n")
	write(".trackers/z-nile/issues/done/c0001/c0001.md", "---\nid: c0001\ntype: chore\ntitle: One\nslug: one\n---\n")
	write(".trackers/z-nile/issues/done/c0001/design-review-001.md", "### F1 [low] vague\nErred: z-idea\nUpstream: none\n")
	write(".trackers/z-nile/issues/done/c0001/harvest.md", "- design-review-001 F1 (erred z-idea): z-idea/clear-goal\n")
	write(".trackers/z-nile/issues/done/c0002/c0002.md", "---\nid: c0002\ntype: chore\ntitle: Two\nslug: two\n---\n")
	write(".trackers/z-nile/issues/done/c0002/design-review-001.md", "### F1 [low] vague\nErred: z-idea\nUpstream: none\n")
	write(".trackers/z-nile/issues/done/c0002/harvest.md", "- design-review-001 F1 (erred z-idea): z-idea/clear-goal\n")
	runGit("add", "-A")
	runGit("commit", "-m", "seed with 2 sources")

	// Rewrite check: line — existing sources should give since check 0.
	write("z-nile/skills/z-idea/lessons/clear-goal.md", "---\ntitle: Clear goal\nwhen: both\ntags: [process]\ncheck: Is every captured goal concrete and testable?\n---\nSharpened.\n")
	runGit("add", "-A")
	runGit("commit", "-m", "rewrite check line")

	tr, err := store.OpenTracker(dir)
	if err != nil {
		t.Fatal(err)
	}
	issues, err := tr.All(store.KindIssue)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	r := &report{
		m:      &metricsRunner{ctx: context.Background(), tr: tr, e: guardutil.Env{RepoRoot: dir, Environ: env, Stdout: &out, Stderr: &bytes.Buffer{}}},
		issues: issues,
	}
	if err := printLessonRecurrence(r); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "- z-idea/clear-goal: later 1, since check 0") {
		t.Fatalf("after check rewrite want since check 0, got:\n%s", out.String())
	}

	// Add a 3rd source AFTER the check rewrite — since check should become 1.
	write(".trackers/z-nile/issues/done/c0003/c0003.md", "---\nid: c0003\ntype: chore\ntitle: Three\nslug: three\n---\n")
	write(".trackers/z-nile/issues/done/c0003/design-review-001.md", "### F1 [low] vague\nErred: z-idea\nUpstream: none\n")
	write(".trackers/z-nile/issues/done/c0003/harvest.md", "- design-review-001 F1 (erred z-idea): z-idea/clear-goal\n")
	runGit("add", "-A")
	runGit("commit", "-m", "third source after rewrite")

	issues, _ = tr.All(store.KindIssue)
	out.Reset()
	r = &report{
		m:      &metricsRunner{ctx: context.Background(), tr: tr, e: guardutil.Env{RepoRoot: dir, Environ: env, Stdout: &out, Stderr: &bytes.Buffer{}}},
		issues: issues,
	}
	if err := printLessonRecurrence(r); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "- z-idea/clear-goal: later 2, since check 1") {
		t.Fatalf("after third source want later 2 since check 1, got:\n%s", out.String())
	}

	// Move c0001 from active/ to done/ after a check: rewrite and ensure moved items stay since check 0.
	if err := os.MkdirAll(filepath.Join(dir, ".trackers/z-nile/issues/active"), 0o755); err != nil {
		t.Fatal(err)
	}
	runGit("mv", ".trackers/z-nile/issues/done/c0001", ".trackers/z-nile/issues/active/c0001")
	write("z-nile/skills/z-idea/lessons/clear-goal.md", "---\ntitle: Clear goal\nwhen: both\ntags: [process]\ncheck: Is every captured goal concrete, testable, and scoped?\n---\nRewritten again.\n")
	runGit("add", "-A")
	runGit("commit", "-m", "rewrite check while c0001 in active")
	runGit("mv", ".trackers/z-nile/issues/active/c0001", ".trackers/z-nile/issues/done/c0001")
	runGit("add", "-A")
	runGit("commit", "-m", "move c0001 back to done")

	issues, _ = tr.All(store.KindIssue)
	out.Reset()
	r = &report{
		m:      &metricsRunner{ctx: context.Background(), tr: tr, e: guardutil.Env{RepoRoot: dir, Environ: env, Stdout: &out, Stderr: &bytes.Buffer{}}},
		issues: issues,
	}
	if err := printLessonRecurrence(r); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "- z-idea/clear-goal: later 2, since check 0") {
		t.Fatalf("after lifecycle move want later 2 since check 0, got:\n%s", out.String())
	}
}
