package c0291_test

import (
	"bytes"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func repoTop(t *testing.T) string {
	t.Helper()
	if envTop := strings.TrimSpace(os.Getenv("C0291_TOP")); envTop != "" {
		return envTop
	}
	cmd := exec.Command(gitBin(), "rev-parse", "--show-toplevel")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git rev-parse --show-toplevel: %v", err)
	}
	return strings.TrimSpace(string(out))
}

func gitBin() string {
	if g := strings.TrimSpace(os.Getenv("ZN_REAL_GIT")); g != "" {
		return g
	}
	return "git"
}

func buildZn(t *testing.T, top string) string {
	t.Helper()
	if envBin := strings.TrimSpace(os.Getenv("C0291_ZN_BIN")); envBin != "" {
		return envBin
	}
	bin := filepath.Join(t.TempDir(), "zn")
	cmd := exec.Command("go", "build", "-o", bin, "./cmd/zn")
	cmd.Dir = filepath.Join(top, "z-nile", "go")
	cmd.Env = append(os.Environ(), "GOTELEMETRY=off")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go build ./cmd/zn: %v\n%s", err, out)
	}
	return bin
}

func cleanEnv(extra ...string) []string {
	drop := map[string]bool{
		"ZN_DISPATCH":        true,
		"ZN_HEADLESS":        true,
		"ZN_PUBLISH_BROKER":  true,
		"ZN_PUBLISH_TOKEN":   true,
		"ZN_STAGE_DIR":       true,
		"ZN_STAGE_ROOT":      true,
		"ZN_LESSONS_HARVEST": true,
		"PICKMAN_PUBLISH":    true,
	}
	out := make([]string, 0, len(os.Environ())+len(extra))
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		if drop[k] {
			continue
		}
		out = append(out, kv)
	}
	if realGit := strings.TrimSpace(os.Getenv("ZN_REAL_GIT")); realGit != "" {
		dir := filepath.Dir(realGit)
		for i, kv := range out {
			if strings.HasPrefix(kv, "PATH=") {
				out[i] = "PATH=" + dir + string(os.PathListSeparator) + kv[len("PATH="):]
				break
			}
		}
	}
	out = append(out, "GOTELEMETRY=off", "GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.invalid", "GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.invalid")
	return append(out, extra...)
}

func runCmd(t *testing.T, dir string, env []string, bin string, args ...string) (int, string, string) {
	t.Helper()
	cmd := exec.Command(bin, args...)
	cmd.Dir = dir
	cmd.Env = env
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			t.Fatalf("exec %s %v: %v", bin, args, err)
		}
	}
	return code, stdout.String(), stderr.String()
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func copyGitAttributes(t *testing.T, top, dst string) {
	t.Helper()
	code, out, _ := runCmd(t, top, cleanEnv(), gitBin(), "ls-files", "--", ".gitattributes", "**/.gitattributes")
	if code != 0 {
		return
	}
	for _, rel := range strings.Split(strings.TrimSpace(out), "\n") {
		if rel == "" {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(top, filepath.FromSlash(rel)))
		if err != nil {
			continue
		}
		writeFile(t, filepath.Join(dst, filepath.FromSlash(rel)), string(raw))
	}
}

func seedLessonFixture(t *testing.T, top, dir string) {
	t.Helper()
	writeFile(t, filepath.Join(dir, "z-nile/projects.toml"), "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	writeFile(t, filepath.Join(dir, "z-nile/skills/zz-test/SKILL.md"), "---\nname: zz-test\ndescription: test\n---\n")
	writeFile(t, filepath.Join(dir, "z-nile/skills/zz-test/lessons/merge-rule.md"), "---\ntitle: Merge rule\nwhen: design\ntags: [merge]\ncheck: Do notes merge cleanly?\nfrom: c0010\n---\nOriginal rule line.\n")
	writeFile(t, filepath.Join(dir, "z-nile/skills/zz-test/lessons/plain-rule.md"), "---\ntitle: Plain rule\nwhen: design\ntags: [plain]\ncheck: Is plain unchanged?\nfrom: c0010\n---\nPlain body without trailing newline")
	writeFile(t, filepath.Join(dir, "z-nile/skills/legacy-lessons.txt"), "zz-test/merge-rule\nzz-test/plain-rule\n")
	copyGitAttributes(t, top, dir)
}

func initGitRepo(t *testing.T, dir string, env []string) {
	t.Helper()
	g := gitBin()
	for _, args := range [][]string{
		{"init", "-b", "main"},
		{"add", "-A"},
		{"commit", "-qm", "seed"},
	} {
		if code, out, errOut := runCmd(t, dir, env, g, args...); code != 0 {
			t.Fatalf("git %v failed (%d): %s%s", args, code, out, errOut)
		}
	}
}

func TestC0291AC1_NotesMergeAndRead(t *testing.T) {
	top := repoTop(t)
	zn := buildZn(t, top)
	env := cleanEnv("ZN_LESSONS_HARVEST=run")
	g := gitBin()

	base := t.TempDir()
	origin := filepath.Join(base, "origin.git")
	if code, out, errOut := runCmd(t, base, env, g, "init", "--bare", "-b", "main", origin); code != 0 {
		t.Fatalf("init bare origin: %s%s", out, errOut)
	}
	mainWT := filepath.Join(base, "main")
	seedLessonFixture(t, top, mainWT)
	initGitRepo(t, mainWT, env)
	if code, out, errOut := runCmd(t, mainWT, env, g, "remote", "add", "origin", origin); code != 0 {
		t.Fatalf("add origin: %s%s", out, errOut)
	}
	if code, out, errOut := runCmd(t, mainWT, env, g, "push", "-qu", "origin", "main"); code != 0 {
		t.Fatalf("push seed: %s%s", out, errOut)
	}
	otherWT := filepath.Join(base, "other")
	if code, out, errOut := runCmd(t, base, env, g, "clone", "-q", origin, otherWT); code != 0 {
		t.Fatalf("clone other: %s%s", out, errOut)
	}

	const lessonRel = "z-nile/skills/zz-test/lessons/merge-rule.md"
	const notesRel = "z-nile/skills/zz-test/lessons/merge-rule"
	noteA := notesRel + "/2026-11-10-c0030-review-001-f1.md"
	noteB := notesRel + "/2026-11-09-c0040-review-001-f2.md"

	// Distinct notes on both branches merge cleanly and preserve name order.
	writeFile(t, filepath.Join(mainWT, noteA), "Second chronological note with zirconneedle.")
	writeFile(t, filepath.Join(mainWT, notesRel, ".DS_Store"), "junk\n")
	if code, out, errOut := runCmd(t, mainWT, env, g, "add", "-A"); code != 0 {
		t.Fatalf("add noteA: %s%s", out, errOut)
	}
	if code, out, errOut := runCmd(t, mainWT, env, g, "commit", "-qm", "noteA"); code != 0 {
		t.Fatalf("commit noteA: %s%s", out, errOut)
	}
	writeFile(t, filepath.Join(otherWT, noteB), "First chronological note.")
	if code, out, errOut := runCmd(t, otherWT, env, g, "add", "-A"); code != 0 {
		t.Fatalf("add noteB: %s%s", out, errOut)
	}
	if code, out, errOut := runCmd(t, otherWT, env, g, "commit", "-qm", "noteB"); code != 0 {
		t.Fatalf("commit noteB: %s%s", out, errOut)
	}
	if code, out, errOut := runCmd(t, mainWT, env, g, "fetch", "-q", otherWT, "HEAD:refs/heads/other"); code != 0 {
		t.Fatalf("fetch other: %s%s", out, errOut)
	}
	if code, out, errOut := runCmd(t, mainWT, env, g, "merge-tree", "--write-tree", "HEAD", "other"); code != 0 {
		t.Fatalf("distinct notes conflicted in merge-tree (%d): %s%s", code, out, errOut)
	}
	if code, out, errOut := runCmd(t, mainWT, env, g, "merge", "--no-edit", "other"); code != 0 {
		t.Fatalf("distinct notes conflicted in merge (%d): %s%s", code, out, errOut)
	}
	if code, out, errOut := runCmd(t, mainWT, env, zn, "lessons", "--check"); code != 0 {
		t.Fatalf("zn lessons --check failed after clean note merge (%d): %s%s", code, out, errOut)
	}
	code, fullOut, fullErr := runCmd(t, mainWT, env, zn, "lessons", "--full", "zz-test/merge-rule")
	if code != 0 {
		t.Fatalf("zn lessons --full failed (%d): %s%s", code, fullOut, fullErr)
	}
	wantFull := "== " + lessonRel + "\nsources: c0010\n---\ntitle: Merge rule\nwhen: design\ntags: [merge]\ncheck: Do notes merge cleanly?\nfrom: c0010\n---\nOriginal rule line.\n\nFirst chronological note.\n\nSecond chronological note with zirconneedle.\n"
	if fullOut != wantFull {
		t.Fatalf("unexpected --full output:\ngot:\n%q\nwant:\n%q", fullOut, wantFull)
	}
	code, plainOut, plainErr := runCmd(t, mainWT, env, zn, "lessons", "--full", "zz-test/plain-rule")
	if code != 0 {
		t.Fatalf("zn lessons --full plain-rule failed (%d): %s%s", code, plainOut, plainErr)
	}
	wantPlain := "== z-nile/skills/zz-test/lessons/plain-rule.md\nsources: c0010\n---\ntitle: Plain rule\nwhen: design\ntags: [plain]\ncheck: Is plain unchanged?\nfrom: c0010\n---\nPlain body without trailing newline"
	if plainOut != wantPlain {
		t.Fatalf("lesson without notes must be byte-for-byte unchanged:\ngot:\n%q\nwant:\n%q", plainOut, wantPlain)
	}
	code, searchOut, searchErr := runCmd(t, mainWT, env, zn, "lessons", "zirconneedle")
	if code != 0 || !strings.Contains(searchOut, "zz-test/merge-rule") {
		t.Fatalf("search for note-only word failed (%d): out=%q err=%q", code, searchOut, searchErr)
	}

	// Realign clones, verify check: edits still conflict and same note name conflicts add/add.
	runCmd(t, otherWT, env, g, "fetch", "-q", mainWT, "main")
	if code, out, errOut := runCmd(t, otherWT, env, g, "reset", "--hard", "FETCH_HEAD"); code != 0 {
		t.Fatalf("reset otherWT: %s%s", out, errOut)
	}
	origBytes, err := os.ReadFile(filepath.Join(mainWT, lessonRel))
	if err != nil {
		t.Fatalf("read lesson: %v", err)
	}
	writeFile(t, filepath.Join(mainWT, lessonRel), strings.Replace(string(origBytes), "Do notes merge cleanly?", "Do main edits win?", 1))
	runCmd(t, mainWT, env, g, "commit", "-aqm", "edit-main")
	writeFile(t, filepath.Join(otherWT, lessonRel), strings.Replace(string(origBytes), "Do notes merge cleanly?", "Do other edits win?", 1))
	runCmd(t, otherWT, env, g, "commit", "-aqm", "edit-other")
	runCmd(t, mainWT, env, g, "fetch", "-q", otherWT, "HEAD:refs/heads/edit-other")
	if code, out, _ := runCmd(t, mainWT, env, g, "merge-tree", "--write-tree", "HEAD", "edit-other"); code == 0 {
		t.Fatalf("conflicting check: edits unexpectedly merged cleanly in merge-tree:\n%s", out)
	}
	if code, out, errOut := runCmd(t, mainWT, env, g, "merge", "--no-edit", "edit-other"); code == 0 {
		t.Fatalf("conflicting check: edits unexpectedly merged cleanly in merge:\n%s%s", out, errOut)
	}
	runCmd(t, mainWT, env, g, "merge", "--abort")

	// Reset both to base merge commit for same-note-name tests.
	runCmd(t, mainWT, env, g, "reset", "--hard", "HEAD~1")
	runCmd(t, otherWT, env, g, "reset", "--hard", "FETCH_HEAD")
	sameNote := notesRel + "/2026-11-12-c0060-review-001-f1.md"
	writeFile(t, filepath.Join(mainWT, sameNote), "Ours.\n")
	runCmd(t, mainWT, env, g, "add", "-A")
	runCmd(t, mainWT, env, g, "commit", "-qm", "same-ours")
	writeFile(t, filepath.Join(otherWT, sameNote), "Theirs.\n")
	runCmd(t, otherWT, env, g, "add", "-A")
	runCmd(t, otherWT, env, g, "commit", "-qm", "same-theirs")
	runCmd(t, mainWT, env, g, "fetch", "-q", otherWT, "HEAD:refs/heads/same-theirs")
	if code, out, _ := runCmd(t, mainWT, env, g, "merge-tree", "--write-tree", "HEAD", "same-theirs"); code == 0 {
		t.Fatalf("same note name with different texts unexpectedly merged cleanly in merge-tree:\n%s", out)
	}
	if code, out, errOut := runCmd(t, mainWT, env, g, "merge", "--no-edit", "same-theirs"); code == 0 || !strings.Contains(out+errOut, "add/add") {
		t.Fatalf("same note name with different texts must fail add/add (code=%d): %s%s", code, out, errOut)
	}
	runCmd(t, mainWT, env, g, "merge", "--abort")

	writeFile(t, filepath.Join(otherWT, sameNote), "Ours.\n")
	runCmd(t, otherWT, env, g, "commit", "-aqm", "same-identical")
	runCmd(t, mainWT, env, g, "fetch", "-q", otherWT, "HEAD:refs/heads/same-identical")
	if code, out, errOut := runCmd(t, mainWT, env, g, "merge-tree", "--write-tree", "HEAD", "same-identical"); code != 0 {
		t.Fatalf("identical note text must merge cleanly in merge-tree (%d): %s%s", code, out, errOut)
	}
	if code, out, errOut := runCmd(t, mainWT, env, g, "merge", "--no-edit", "same-identical"); code != 0 {
		t.Fatalf("identical note text must merge cleanly (%d): %s%s", code, out, errOut)
	}
}

func TestC0291AC2_NotesCheckValidation(t *testing.T) {
	top := repoTop(t)
	zn := buildZn(t, top)
	env := cleanEnv("ZN_LESSONS_HARVEST=run")

	dir := t.TempDir()
	seedLessonFixture(t, top, dir)
	// Valid note passes alongside plain lesson.
	writeFile(t, filepath.Join(dir, "z-nile/skills/zz-test/lessons/merge-rule/2026-11-09-valid-note.md"), "Valid note.\n")
	if code, out, errOut := runCmd(t, dir, env, zn, "lessons", "--check"); code != 0 {
		t.Fatalf("expected valid notes tree to pass --check (%d): %s%s", code, out, errOut)
	}

	// Introduce every invalid notes state and confirm --check names each.
	writeFile(t, filepath.Join(dir, "z-nile/skills/zz-test/lessons/gone/2026-11-09-a.md"), "Orphan.\n")
	if err := os.MkdirAll(filepath.Join(dir, "z-nile/skills/zz-test/lessons/empty-gone"), 0o755); err != nil {
		t.Fatalf("mkdir empty-gone: %v", err)
	}
	writeFile(t, filepath.Join(dir, "z-nile/skills/zz-test/lessons/merge-rule/deeper/2026-11-09-a.md"), "Nested.\n")
	writeFile(t, filepath.Join(dir, "z-nile/skills/zz-test/lessons/merge-rule/also.md"), "Misnamed.\n")
	writeFile(t, filepath.Join(dir, "z-nile/skills/zz-test/lessons/merge-rule/2026-13-01-a.md"), "Bad month.\n")
	writeFile(t, filepath.Join(dir, "z-nile/skills/zz-test/lessons/merge-rule/2026-11-09-Upper.md"), "Bad case.\n")
	writeFile(t, filepath.Join(dir, "z-nile/skills/zz-test/lessons/merge-rule/2026-11-09-a--b.md"), "Double dash.\n")
	writeFile(t, filepath.Join(dir, "z-nile/skills/zz-test/lessons/merge-rule/2026-11-09-a-.md"), "Trailing dash.\n")
	writeFile(t, filepath.Join(dir, "z-nile/skills/zz-test/lessons/merge-rule/2026-11-11-c0050-review-001-f1.md"), "   \n")
	// Empty lesson body with a valid note must still be refused.
	writeFile(t, filepath.Join(dir, "z-nile/skills/zz-test/lessons/empty-body.md"), "---\ntitle: Empty body\nwhen: design\ntags: [merge]\ncheck: Is it empty?\nfrom: c0010\n---\n\n")
	writeFile(t, filepath.Join(dir, "z-nile/skills/zz-test/lessons/empty-body/2026-11-09-note.md"), "Has a note.\n")
	writeFile(t, filepath.Join(dir, "z-nile/skills/legacy-lessons.txt"), "zz-test/merge-rule\nzz-test/plain-rule\nzz-test/empty-body\n")

	code, out, errOut := runCmd(t, dir, env, zn, "lessons", "--check")
	if code == 0 {
		t.Fatalf("expected invalid notes tree to fail --check, got exit 0:\n%s%s", out, errOut)
	}
	wantSubstrings := []string{
		"z-nile/skills/zz-test/lessons/gone/: notes with no lesson gone.md",
		"z-nile/skills/zz-test/lessons/empty-gone/: notes with no lesson empty-gone.md",
		"z-nile/skills/zz-test/lessons/merge-rule/deeper: not a note file",
		"z-nile/skills/zz-test/lessons/merge-rule/also.md: not a note file",
		"z-nile/skills/zz-test/lessons/merge-rule/2026-13-01-a.md: not a note file",
		"z-nile/skills/zz-test/lessons/merge-rule/2026-11-09-Upper.md: not a note file",
		"z-nile/skills/zz-test/lessons/merge-rule/2026-11-09-a--b.md: not a note file",
		"z-nile/skills/zz-test/lessons/merge-rule/2026-11-09-a-.md: not a note file",
		"z-nile/skills/zz-test/lessons/merge-rule/2026-11-11-c0050-review-001-f1.md: the note is empty",
		"zz-test/empty-body: the body is empty",
	}
	for _, want := range wantSubstrings {
		if !strings.Contains(out, want) {
			t.Errorf("--check output missing %q:\n%s", want, out)
		}
	}
}

func TestC0291AC3_PrepGateLessonPaths(t *testing.T) {
	top := repoTop(t)
	zn := buildZn(t, top)
	env := cleanEnv()
	g := gitBin()

	base := t.TempDir()
	origin := filepath.Join(base, "origin.git")
	if code, out, errOut := runCmd(t, base, env, g, "init", "--bare", "-b", "main", origin); code != 0 {
		t.Fatalf("init bare origin: %s%s", out, errOut)
	}
	repo := filepath.Join(base, "repo")
	writeFile(t, filepath.Join(repo, "z-nile/projects.toml"), "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n\n[[project]]\nname = \"pickman\"\nroot = \".trackers/pickman\"\n")
	writeFile(t, filepath.Join(repo, ".trackers/next"), "issue 11 amber-walrus-copper\nraft 1 amber-walrus-copper\n")
	writeFile(t, filepath.Join(repo, "z-nile/settings.toml"), "[tracker]\nmode = \"in-repo\"\n\n[gate]\nluau_specs = \"suspended\"\nmutants = \"suspended\"\nlessons_harvest = \"suspended\"\npre_code_approval = \"off\"\n")
	writeFile(t, filepath.Join(repo, "z-nile/check.sh"), "#!/usr/bin/env bash\nexit 0\n")
	if err := os.Chmod(filepath.Join(repo, "z-nile/check.sh"), 0o755); err != nil {
		t.Fatalf("chmod check.sh: %v", err)
	}
	fenceRaw, err := os.ReadFile(filepath.Join(top, "z-nile/lib/fence.sh"))
	if err != nil {
		t.Fatalf("read fence.sh: %v", err)
	}
	writeFile(t, filepath.Join(repo, "z-nile/lib/fence.sh"), string(fenceRaw))
	writeFile(t, filepath.Join(repo, "z-nile/skills/zz-test/SKILL.md"), "---\nname: zz-test\ndescription: test\n---\n")
	writeFile(t, filepath.Join(repo, "pickman/skills/pickman-arch/SKILL.md"), "---\nname: pickman-arch\ndescription: test\n---\n")
	writeFile(t, filepath.Join(repo, "z-nile/skills/zz-test/lessons/a-lesson.md"), "---\ntitle: A lesson\nwhen: design\ntags: [merge]\ncheck: Is it valid?\nfrom: c0010\n---\nBody.\n")
	writeFile(t, filepath.Join(repo, "pickman/skills/pickman-arch/lessons/a-lesson.md"), "---\ntitle: Arch lesson\nwhen: design\ntags: [merge]\ncheck: Is it valid?\nfrom: c0010\n---\nBody.\n")
	writeFile(t, filepath.Join(repo, "z-nile/skills/legacy-lessons.txt"), "zz-test/a-lesson\npickman-arch/a-lesson\n")
	writeFile(t, filepath.Join(repo, ".trackers/z-nile/issues/c0010/c0010.md"), "---\nid: c0010\ntype: chore\ntitle: Test chore\nslug: test-chore\nraft:\ndepends_on: []\nemergent: false\nrisk: easy\ndesign: ready\ncreated: 2026-12-24\nstatus: prepared-amber-walrus-copper\n---\n\n# c0010: Test chore\n\n## Problem\nTest problem.\n\n## Solution\nTest solution.\n\n## Design\n### Short note\n- Problem: p\n- Change: c\n- Files: `x`\n- Test: `tests/unit/a.spec.luau`\n- Risk: low\n\n## Regression guard\nOverrides: none\n\n## Acceptance criteria\n### Checked\n- AC1: `tests/unit/a.spec.luau`\n")
	writeFile(t, filepath.Join(repo, ".trackers/z-nile/issues/c0010/check.sh"), "#!/usr/bin/env bash\nHERE=\"$(cd \"$(dirname \"${BASH_SOURCE[0]}\")\" && pwd -P)\"\nsource \"$(git -C \"$HERE\" rev-parse --show-toplevel)/z-nile/lib/ac.sh\"\ncheck \"AC1: tests/unit/a.spec.luau\" true\nfinish\n")
	initGitRepo(t, repo, env)
	if code, out, errOut := runCmd(t, repo, env, g, "remote", "add", "origin", origin); code != 0 {
		t.Fatalf("add origin: %s%s", out, errOut)
	}
	if code, out, errOut := runCmd(t, repo, env, g, "push", "-qu", "origin", "main"); code != 0 {
		t.Fatalf("push seed: %s%s", out, errOut)
	}
	if code, out, errOut := runCmd(t, repo, env, zn, "stage", "c0010", "--kind", "prep"); code != 0 {
		t.Fatalf("zn stage c0010 failed (%d): %s%s", code, out, errOut)
	}
	stageDir := filepath.Join(repo, ".cache", "plumbing", "c0010")

	refusedPaths := []string{
		"z-nile/skills/zz-test/lessons/a-lesson/sub/2026-11-09-a.md",
		"z-nile/skills/zz-test/lessons/a-lesson/2026-11-09-a.txt",
		"z-nile/skills/zz-test/lessons/a-lesson/CLAUDE.md",
		"z-nile/skills/zz-test/lessons/a-lesson/also.md",
		"z-nile/skills/zz-test/lessons/Upper/2026-11-09-a.md",
		"z-nile/skills/zz-test/lessons/CLAUDE.md",
		"z-nile/skills/zz-test/lessons/AGENTS.md",
		"z-nile/skills/zz-test/lessons/a-lesson/2026-11-09-a--b.md",
	}
	for _, rel := range refusedPaths {
		abs := filepath.Join(stageDir, filepath.FromSlash(rel))
		writeFile(t, abs, "bad note\n")
		code, out, errOut := runCmd(t, repo, env, zn, "land", "--prep", "c0010")
		_ = os.Remove(abs)
		if code == 0 {
			t.Errorf("expected prep gate to refuse %s, but land succeeded", rel)
			continue
		}
		combined := out + errOut
		if !strings.Contains(combined, rel) || !strings.Contains(combined, "outside the issue's own folder and skill lessons") {
			t.Errorf("unexpected refusal for %s (code=%d): %s", rel, code, combined)
		}
	}

	// Valid notes in z-nile and a project's skills must pass the path gate (and never trip the outside-folder refusal).
	allowedPaths := []string{
		"z-nile/skills/zz-test/lessons/a-lesson/2026-11-09-c0010-note.md",
		"pickman/skills/pickman-arch/lessons/a-lesson/2026-11-09-c0010-note.md",
	}
	for _, rel := range allowedPaths {
		writeFile(t, filepath.Join(stageDir, filepath.FromSlash(rel)), "Good note.\n")
	}
	code, out, errOut := runCmd(t, repo, env, zn, "land", "--prep", "c0010")
	combined := out + errOut
	if strings.Contains(combined, "outside the issue's own folder and skill lessons") {
		t.Fatalf("prep gate wrongly refused valid note paths (code=%d): %s", code, combined)
	}
	if code != 0 {
		t.Fatalf("zn land --prep with valid note paths failed (code=%d): %s", code, combined)
	}
}

func TestC0291AC4_DocsStateNoteFormat(t *testing.T) {
	top := repoTop(t)
	rulesPath := filepath.Join(top, "z-nile/skills/zz-rules/SKILL.md")
	raw, err := os.ReadFile(rulesPath)
	if err != nil {
		t.Fatalf("read %s: %v", rulesPath, err)
	}
	text := string(raw)

	// Items section carries the Lesson notes bullet.
	var notesBullet string
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, "- **Lesson notes**:") {
			notesBullet = line
			break
		}
	}
	if notesBullet == "" {
		t.Fatalf("zz-rules/SKILL.md is missing '- **Lesson notes**:' bullet under Items")
	}
	for _, want := range []string{
		"<skills folder>/<skill>/lessons/<slug>/<YYYY-MM-DD>-<label>.md",
		"never a paragraph",
		"merge without a conflict",
		"--full",
		"under the file's path",
		"still conflict",
	} {
		if !strings.Contains(notesBullet, want) {
			t.Errorf("Lesson notes bullet missing %q:\n%s", want, notesBullet)
		}
	}
	if !regexp.MustCompile(`(?:\./)?zn lessons`).MatchString(notesBullet) {
		t.Errorf("Lesson notes bullet must mention zn lessons:\n%s", notesBullet)
	}

	// ## Lessons lead bullet describes note files; no SKILL.md retains the old sentence.
	idx := strings.Index(text, "\n## Lessons\n")
	if idx < 0 {
		t.Fatalf("zz-rules/SKILL.md missing ## Lessons section")
	}
	lessonsSec := text[idx:]
	if !strings.Contains(lessonsSec, "a file of its own in the lesson's notes folder") {
		t.Errorf("## Lessons section must state a note is a file of its own in the lesson's notes folder")
	}
	if !strings.Contains(lessonsSec, "writes a new lesson only when none does") {
		t.Errorf("## Lessons section must say 'writes a new lesson only when none does'")
	}

	var skillFiles []string
	entries, err := os.ReadDir(top)
	if err != nil {
		t.Fatalf("readdir %s: %v", top, err)
	}
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		skillsDir := filepath.Join(top, e.Name(), "skills")
		info, serr := os.Stat(skillsDir)
		if serr != nil || !info.IsDir() {
			continue
		}
		_ = filepath.WalkDir(skillsDir, func(p string, d fs.DirEntry, werr error) error {
			if werr == nil && !d.IsDir() && d.Name() == "SKILL.md" {
				skillFiles = append(skillFiles, p)
			}
			return nil
		})
	}
	slices.Sort(skillFiles)
	if len(skillFiles) == 0 {
		t.Fatalf("found no SKILL.md files under %s", top)
	}
	for _, p := range skillFiles {
		b, rerr := os.ReadFile(p)
		if rerr != nil {
			t.Fatalf("read %s: %v", p, rerr)
		}
		if strings.Contains(string(b), "writes a new file only when none does") {
			t.Errorf("%s still contains old sentence 'writes a new file only when none does'", p)
		}
	}
}
