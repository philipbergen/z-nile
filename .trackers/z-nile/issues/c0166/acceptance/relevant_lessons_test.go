package c0166_test

// c0166 acceptance tests (sequestered, strictly black-box over the compiled `zn` binary in throwaway git fixtures).
// Standard library only; one test per checked acceptance criterion (c0665).

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
)

var (
	buildOnce sync.Once
	builtZn   string
	builtDir  string
	buildErr  error
)

func TestMain(m *testing.M) {
	code := m.Run()
	if builtDir != "" {
		_ = os.RemoveAll(builtDir)
	}
	os.Exit(code)
}

func znBin(t *testing.T) string {
	t.Helper()
	if override := os.Getenv("C0166_TEST_ZN_BIN"); override != "" {
		return override
	}
	buildOnce.Do(func() {
		dir, err := os.MkdirTemp("", "c0166-bin-*")
		if err != nil {
			buildErr = err
			return
		}
		builtDir = dir
		out := filepath.Join(dir, "zn")
		cmd := exec.Command("go", "build", "-buildvcs=false", "-o", out, "./cmd/zn")
		if znRoot := os.Getenv("ZN_ROOT"); znRoot != "" {
			cmd.Dir = filepath.Join(znRoot, "z-nile", "go")
		}
		cmd.Env = append(os.Environ(), "GOTOOLCHAIN=local", "GOTELEMETRY=off")
		if b, err := cmd.CombinedOutput(); err != nil {
			buildErr = fmt.Errorf("go build ./cmd/zn: %w\n%s", err, b)
			return
		}
		builtZn = out
	})
	if buildErr != nil {
		t.Fatal(buildErr)
	}
	return builtZn
}

func realGitPath() string {
	if p := os.Getenv("ZN_REAL_GIT"); p != "" {
		return p
	}
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		sl := filepath.ToSlash(dir)
		if strings.HasSuffix(sl, "/z-nile/bin") || sl == "z-nile/bin" {
			continue
		}
		cand := filepath.Join(dir, "git")
		if fi, err := os.Stat(cand); err == nil && !fi.IsDir() {
			return cand
		}
	}
	return "git"
}

func cleanPath() string {
	var out []string
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		sl := filepath.ToSlash(dir)
		if strings.HasSuffix(sl, "/z-nile/bin") || sl == "z-nile/bin" {
			continue
		}
		out = append(out, dir)
	}
	return strings.Join(out, string(os.PathListSeparator))
}

func cleanEnv(base string, extra ...string) []string {
	home := filepath.Join(base, "home")
	_ = os.MkdirAll(home, 0o755)
	out := []string{
		"PATH=" + cleanPath(),
		"HOME=" + home,
		"TMPDIR=" + base,
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CEILING_DIRECTORIES=" + base,
		"GIT_AUTHOR_NAME=Test",
		"GIT_AUTHOR_EMAIL=test@example.invalid",
		"GIT_COMMITTER_NAME=Test",
		"GIT_COMMITTER_EMAIL=test@example.invalid",
		"ZN_LIVE=off",
		"ZN_LESSONS_HARVEST=on",
		"PICKMAN_PUBLISH=0",
		"PICKMAN_WATCH_NET=off",
	}
	if gc := os.Getenv("GOCACHE"); gc != "" {
		out = append(out, "GOCACHE="+gc)
	}
	out = append(out, extra...)
	return out
}

func runCmd(t *testing.T, dir string, env []string, name string, args ...string) (int, string, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	cmd.Env = env
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	err := cmd.Run()
	if err == nil {
		return 0, outBuf.String(), errBuf.String()
	}
	if ee, ok := err.(*exec.ExitError); ok {
		return ee.ExitCode(), outBuf.String(), errBuf.String()
	}
	t.Fatalf("exec %s %v failed: %v", name, args, err)
	return -1, "", ""
}

func writeFiles(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for rel, content := range files {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", p, err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", p, err)
		}
	}
}

func newGitFixture(t *testing.T, files map[string]string) (workDir, originDir string, env []string) {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatalf("eval temp dir: %v", err)
	}
	originDir = filepath.Join(base, "origin.git")
	workDir = filepath.Join(base, "repo")
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		t.Fatalf("mkdir workDir: %v", err)
	}
	git := realGitPath()
	env = cleanEnv(base)
	if code, out, errOut := runCmd(t, base, env, git, "init", "--bare", "-b", "main", originDir); code != 0 {
		t.Fatalf("git init bare: %d %s %s", code, out, errOut)
	}
	if code, out, errOut := runCmd(t, workDir, env, git, "init", "-b", "main"); code != 0 {
		t.Fatalf("git init: %d %s %s", code, out, errOut)
	}
	if code, out, errOut := runCmd(t, workDir, env, git, "remote", "add", "origin", originDir); code != 0 {
		t.Fatalf("git remote add: %d %s %s", code, out, errOut)
	}
	writeFiles(t, workDir, files)
	if _, hasSettings := files["z-nile/settings.toml"]; !hasSettings {
		writeFiles(t, workDir, map[string]string{
			"z-nile/settings.toml": "[tracker]\nmode = \"in-repo\"\n",
		})
	}
	if _, hasNext := files[".trackers/next"]; !hasNext {
		writeFiles(t, workDir, map[string]string{
			".trackers/next": "issue 100 alpha-bravo\nraft 100 alpha-bravo\n",
		})
	}
	if code, out, errOut := runCmd(t, workDir, env, git, "add", "-A"); code != 0 {
		t.Fatalf("git add: %d %s %s", code, out, errOut)
	}
	if code, out, errOut := runCmd(t, workDir, env, git, "commit", "-m", "seed"); code != 0 {
		t.Fatalf("git commit: %d %s %s", code, out, errOut)
	}
	if code, out, errOut := runCmd(t, workDir, env, git, "push", "-u", "origin", "main"); code != 0 {
		t.Fatalf("git push: %d %s %s", code, out, errOut)
	}
	return workDir, originDir, env
}

func commitAll(t *testing.T, workDir string, env []string, msg string) {
	t.Helper()
	git := realGitPath()
	if code, out, errOut := runCmd(t, workDir, env, git, "add", "-A"); code != 0 {
		t.Fatalf("git add: %d %s %s", code, out, errOut)
	}
	if code, out, errOut := runCmd(t, workDir, env, git, "commit", "-m", msg); code != 0 {
		t.Fatalf("git commit: %d %s %s", code, out, errOut)
	}
}

func baseProjects() string {
	return "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n\n[[project]]\nname = \"pickman\"\nroot = \".trackers/pickman\"\n"
}

func skillDoc(name string) string {
	return "---\nname: " + name + "\ndescription: test\n---\n\n# " + name + "\n"
}

func lessonDoc(title, when, tags, check, extra, body string) string {
	var b strings.Builder
	b.WriteString("---\n")
	b.WriteString("title: " + title + "\n")
	b.WriteString("when: " + when + "\n")
	b.WriteString("tags: [" + tags + "]\n")
	b.WriteString("check: " + check + "\n")
	if extra != "" {
		b.WriteString(extra + "\n")
	}
	b.WriteString("---\n")
	b.WriteString(body + "\n")
	return b.String()
}

func issueDoc(id, risk, touched string) string {
	return fmt.Sprintf("---\nid: %s\ntype: chore\ntitle: Test %s\nslug: test-%s\ndesign: ready\nrisk: %s\ncreated: 2026-12-01\nstatus: prepared-calm-amber-otter\n---\n\n# %s\n\n## Design\n\n### Touched modules\n%s\n", id, id, id, risk, id, touched)
}

func TestAC1_RelevantLessonSelection(t *testing.T) {
	zn := znBin(t)
	areas := strings.Join([]string{
		"core: process, review",
		"mode design: zz-review",
		"mode raft: z-raft",
		"mode final: zz-execute",
		"skill pickman-arch: pickman/src",
		"gate: z-nile/check.sh",
		"lessons: z-nile/go/internal/cmd/lessons",
		"process: @skill",
		"review: @skill",
		"wiring: @skill",
	}, "\n") + "\n"

	seed := map[string]string{
		"z-nile/projects.toml":                             baseProjects(),
		"z-nile/lesson-areas.md":                           areas,
		"z-nile/skills/z-design/SKILL.md":                  skillDoc("z-design"),
		"z-nile/skills/zz-review/SKILL.md":                 skillDoc("zz-review"),
		"z-nile/skills/z-raft/SKILL.md":                    skillDoc("z-raft"),
		"z-nile/skills/zz-execute/SKILL.md":                skillDoc("zz-execute"),
		"pickman/skills/pickman-arch/SKILL.md":             skillDoc("pickman-arch"),
		"z-nile/skills/z-design/lessons/core-rule.md":      lessonDoc("Core rule", "both", "process", "Is the core process rule satisfied?", "", "Always applies."),
		"z-nile/skills/z-design/lessons/explicit-path.md":  lessonDoc("Explicit path", "design", "gate", "Does explicit path match lessons pkg?", "paths: [z-nile/go/internal/cmd/lessons]", "Explicit overrides tags."),
		"z-nile/skills/z-design/lessons/gate-only.md":      lessonDoc("Gate only", "design", "gate", "Did you check the gate script?", "", "Gate area."),
		"z-nile/skills/zz-review/lessons/review-mode.md":   lessonDoc("Review mode", "design", "wiring", "Are review mode checks complete?", "", "Mode exercised."),
		"pickman/skills/pickman-arch/lessons/game-only.md": lessonDoc("Game only", "both", "wiring", "Are game pure logic layers clean?", "", "Other project."),
		"z-nile/skills/legacy-lessons.txt":                 "z-design/core-rule\nz-design/explicit-path\nz-design/gate-only\nzz-review/review-mode\npickman-arch/game-only\n",
		".trackers/z-nile/issues/c0010/c0010.md":           issueDoc("c0010", "normal", "- `z-nile/go/internal/cmd/lessons/lessons.go`\n"),
		".trackers/z-nile/issues/c0011/c0011.md":           issueDoc("c0011", "normal", ""),
		".trackers/z-nile/issues/c0012/c0012.md":           issueDoc("c0012", "normal", "- `../outside/escape.go`\n"),
		"z-nile/check.sh":                                  "#!/usr/bin/env bash\n",
		"z-nile/go/internal/cmd/lessons/lessons.go":        "package lessons\n",
	}
	work, _, env := newGitFixture(t, seed)

	code, out, errOut := runCmd(t, work, env, zn, "lessons", "--for", "c0010", "--mode", "design", "--when", "design")
	if code != 0 {
		t.Fatalf("--for c0010 exited %d: stdout=%q stderr=%q", code, out, errOut)
	}
	for _, want := range []string{"z-design/core-rule", "z-design/explicit-path", "zz-review/review-mode"} {
		if !strings.Contains(out, want) {
			t.Errorf("--for c0010 missing %s in stdout:\n%s", want, out)
		}
	}
	for _, unwant := range []string{"z-design/gate-only", "pickman-arch/game-only"} {
		if strings.Contains(out, unwant) {
			t.Errorf("--for c0010 unexpectedly included %s in stdout:\n%s", unwant, out)
		}
	}
	if !regexp.MustCompile(`lessons:\s+\d+\s+for\s+c0010\s+\(\d+\s+core\)`).MatchString(errOut) {
		t.Errorf("expected stderr summary matching lessons: <n> for c0010 (<k> core), got %q", errOut)
	}

	// --paths matches area tag directly.
	code, out, errOut = runCmd(t, work, env, zn, "lessons", "--paths", "z-nile/check.sh")
	if code != 0 || !strings.Contains(out, "z-design/gate-only") || strings.Contains(out, "z-design/explicit-path") {
		t.Errorf("--paths z-nile/check.sh: code=%d stdout=%q stderr=%q", code, out, errOut)
	}

	// --diff includes changed paths relative to origin/main.
	writeFiles(t, work, map[string]string{"z-nile/check.sh": "#!/usr/bin/env bash\n# changed\n"})
	commitAll(t, work, env, "touch gate")
	code, out, errOut = runCmd(t, work, env, zn, "lessons", "--for", "c0010", "--diff")
	if code != 0 || !strings.Contains(out, "z-design/gate-only") {
		t.Errorf("--for c0010 --diff should include gate-only: code=%d stdout=%q stderr=%q", code, out, errOut)
	}

	// Empty and non-repo-relative Touched modules warn and fall back without crashing.
	code, _, errOut = runCmd(t, work, env, zn, "lessons", "--for", "c0011")
	if code != 0 || !strings.Contains(errOut, "has no Touched modules") {
		t.Errorf("empty Touched modules: code=%d stderr=%q", code, errOut)
	}
	code, _, errOut = runCmd(t, work, env, zn, "lessons", "--for", "c0012")
	if code != 0 || !strings.Contains(errOut, "not repository-relative") {
		t.Errorf("non-repo-relative Touched path: code=%d stderr=%q", code, errOut)
	}

	// Unsupported modes exit 2.
	for _, badMode := range []string{"code", "stream"} {
		code, _, _ = runCmd(t, work, env, zn, "lessons", "--mode", badMode)
		if code != 2 {
			t.Errorf("--mode %s exited %d, want 2", badMode, code)
		}
	}
}

func TestAC2_LessonsCheckActionableAndReachable(t *testing.T) {
	zn := znBin(t)

	// Without z-nile/lesson-areas.md, legacy fixtures stay green.
	noAreas, _, env := newGitFixture(t, map[string]string{
		"z-nile/projects.toml":                        baseProjects(),
		"z-nile/skills/z-design/SKILL.md":             skillDoc("z-design"),
		"z-nile/skills/z-design/lessons/good-rule.md": lessonDoc("Good rule", "both", "custom-unlisted", "Did you verify the good rule?", "from: test fixture", "Always verify."),
		"z-nile/skills/legacy-lessons.txt":            "z-design/good-rule\n",
	})
	if code, out, errOut := runCmd(t, noAreas, env, zn, "lessons", "--check"); code != 0 {
		t.Fatalf("fixture without lesson-areas.md should pass --check: code=%d out=%q err=%q", code, out, errOut)
	}

	// With z-nile/lesson-areas.md, invalid paths, reserved/unlisted tags, title repeats, and short checks fail.
	badWork, _, badEnv := newGitFixture(t, map[string]string{
		"z-nile/projects.toml":                        baseProjects(),
		"z-nile/lesson-areas.md":                      "core: process\nprocess: @skill\n",
		"z-nile/skills/z-design/SKILL.md":             skillDoc("z-design"),
		"z-nile/skills/z-design/lessons/bad-paths.md": lessonDoc("Bad paths", "both", "process", "Is this path list valid?", "from: test fixture\npaths: [../escape]", "Bad path."),
		"z-nile/skills/z-design/lessons/reserved.md":  lessonDoc("Reserved tag", "both", "core", "Is reserved tag rejected properly?", "from: test fixture", "Bad tag."),
		"z-nile/skills/z-design/lessons/unlisted.md":  lessonDoc("Unlisted tag", "both", "orphan-tag", "Is unlisted tag flagged properly?", "from: test fixture", "No row."),
		"z-nile/skills/z-design/lessons/repeat.md":    lessonDoc("Did you check this rule", "both", "process", "Did you check this rule?", "from: test fixture", "Repeats title."),
		"z-nile/skills/z-design/lessons/short.md":     lessonDoc("Short check", "both", "process", "Is it ok?", "from: test fixture", "Too short."),
		"z-nile/skills/legacy-lessons.txt":            "z-design/bad-paths\nz-design/reserved\nz-design/unlisted\nz-design/repeat\nz-design/short\n",
	})
	code, out, errOut := runCmd(t, badWork, badEnv, zn, "lessons", "--check")
	combined := out + "\n" + errOut
	if code != 1 {
		t.Fatalf("expected --check exit 1 on bad tree, got %d:\n%s", code, combined)
	}
	for _, want := range []string{
		"not a repository path",
		"reserved tag",
		"unlisted tag",
		"check repeats the title",
		"check is not concrete",
	} {
		if !strings.Contains(combined, want) {
			t.Errorf("--check output missing %q:\n%s", want, combined)
		}
	}

	// Clean tree with lesson-areas.md passes.
	goodWork, _, goodEnv := newGitFixture(t, map[string]string{
		"z-nile/projects.toml":                        baseProjects(),
		"z-nile/lesson-areas.md":                      "core: process\nprocess: @skill\n",
		"z-nile/skills/z-design/SKILL.md":             skillDoc("z-design"),
		"z-nile/skills/z-design/lessons/good-rule.md": lessonDoc("Good rule", "both", "process", "Did you verify the good rule?", "from: test fixture\npaths: [z-nile/go/internal/cmd/lessons]", "Concrete."),
		"z-nile/skills/legacy-lessons.txt":            "z-design/good-rule\n",
	})
	if code, out, errOut := runCmd(t, goodWork, goodEnv, zn, "lessons", "--check"); code != 0 {
		t.Fatalf("clean tree with lesson-areas.md should pass --check: code=%d out=%q err=%q", code, out, errOut)
	}
}

func TestAC3_StaleRecurrenceMaxRoundsAndMetrics(t *testing.T) {
	zn := znBin(t)
	lessonPath := "z-nile/skills/z-idea/lessons/clear-goal.md"
	base := map[string]string{
		"z-nile/projects.toml": baseProjects(),
		".models.toml":         "[rounds]\n[rounds.design]\nnormal = 2\n[rounds.code]\nnormal = 2\n",
		"z-nile/lesson-areas.md": strings.Join([]string{
			"core: process",
			"mode design: z-design",
			"process: @skill",
		}, "\n") + "\n",
		"z-nile/skills/z-idea/SKILL.md":                            skillDoc("z-idea"),
		"z-nile/skills/z-design/SKILL.md":                          skillDoc("z-design"),
		lessonPath:                                                 lessonDoc("Clear goal", "both", "process", "Is the captured goal clear enough?", "", "Original rule."),
		".trackers/z-nile/issues/c0001/c0001.md":                   issueDoc("c0001", "normal", "- `z-nile/check.sh`\n"),
		".trackers/z-nile/issues/c0001/design-review-001.md":       "# Review 001\n\n### F1 [medium] vague\nErred: z-idea\nUpstream: none\n\nVerdict: changes\n",
		".trackers/z-nile/issues/c0001/harvest.md":                 "- design-review-001 F1 (erred z-idea): z-idea/clear-goal\n",
		".trackers/z-nile/issues/c0010/c0010.md":                   issueDoc("c0010", "normal", "- `z-nile/check.sh`\n"),
		".trackers/z-nile/issues/c0010/design-review-001.md":       "# Review 001\n\n### F1 [medium] vague\nErred: z-idea\nUpstream: none\n\nVerdict: changes\n",
		".trackers/z-nile/issues/c0010/design-review-002.md":       "# Review 002\n\n### F1 [low] unclear\nErred: z-idea\nUpstream: none\n\nVerdict: changes\n",
		".trackers/z-nile/issues/c0010/stream-review-c0010-001.md": "# Stream 001\n\nVerdict: approve\n",
		".trackers/z-nile/issues/c0010/harvest.md":                 "- design-review-001 F1 (erred z-idea): one-off: first\n- design-review-002 F1 (erred z-idea): one-off: second\n",
	}
	work, _, env := newGitFixture(t, base)

	// Adding a later source without rewriting check: fails --stale and --uncovered.
	writeFiles(t, work, map[string]string{
		".trackers/z-nile/issues/c0010/harvest.md": "- design-review-001 F1 (erred z-idea): z-idea/clear-goal\n- design-review-002 F1 (erred z-idea): one-off: second\n",
	})
	commitAll(t, work, env, "add later source without check update")

	code, out, errOut := runCmd(t, work, env, zn, "lessons", "--stale")
	if code != 1 || !strings.Contains(out+errOut, "z-idea/clear-goal") || !strings.Contains(out+errOut, "gained a source") {
		t.Errorf("--stale should fail on unchanged check line: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runCmd(t, work, env, zn, "lessons", "--uncovered", "c0010")
	if code != 1 || !strings.Contains(out+errOut, "gained a source") {
		t.Errorf("--uncovered should also flag stale source: code=%d out=%q err=%q", code, out, errOut)
	}

	// Updating check: clears --stale.
	writeFiles(t, work, map[string]string{
		lessonPath: lessonDoc("Clear goal", "both", "process", "Is every captured goal concrete and testable?", "", "Sharpened rule."),
	})
	commitAll(t, work, env, "sharpen check line")
	if code, out, errOut := runCmd(t, work, env, zn, "lessons", "--stale"); code != 0 {
		t.Errorf("--stale should pass after check update: code=%d out=%q err=%q", code, out, errOut)
	}

	// Reaching configured max without ## Prompt failure bullet and grouped harvest note fails --rounds.
	code, out, errOut = runCmd(t, work, env, zn, "lessons", "--rounds", "c0010")
	combined := out + "\n" + errOut
	if code != 1 || !strings.Contains(combined, "design 2/2") || !strings.Contains(combined, "reached max") {
		t.Errorf("--rounds should fail at max without prompt-failure note: code=%d out=%q err=%q", code, out, errOut)
	}

	// Adding matching ## Prompt failure bullet and grouped c0136 harvest note clears --rounds.
	writeFiles(t, work, map[string]string{
		".trackers/z-nile/issues/c0010/c0010.md": issueDoc("c0010", "normal", "- `z-nile/check.sh`\n") +
			"\n## Prompt failure\n- design rounds reached max (2) at design-review-002.md: the capture prompt was unclear: \"unclear goal\".\n",
		".trackers/z-nile/issues/c0010/harvest.md": "- design-review-001 F1 (erred z-idea): z-idea/clear-goal\n" +
			"- design-review-002 F1 (erred z-idea): one-off: second\n" +
			"- note max design rounds (2), capture prompt unclear (erred z-idea): z-idea/clear-goal\n",
	})
	if code, out, errOut := runCmd(t, work, env, zn, "lessons", "--rounds", "c0010"); code != 0 {
		t.Errorf("--rounds should pass once bullet and grouped note exist: code=%d out=%q err=%q", code, out, errOut)
	}

	// ./zn metrics reports both sections.
	code, out, errOut = runCmd(t, work, env, zn, "metrics")
	if code != 0 {
		t.Fatalf("metrics exited %d: stdout=%q stderr=%q", code, out, errOut)
	}
	for _, want := range []string{"## Review rounds at max", "## Lesson recurrence", "c0010", "z-idea/clear-goal"} {
		if !strings.Contains(out, want) {
			t.Errorf("metrics output missing %q:\n%s", want, out)
		}
	}
}

func TestAC4_SkillsAndCheckShWiring(t *testing.T) {
	znRoot := os.Getenv("ZN_ROOT")
	if znRoot == "" {
		t.Fatal("ZN_ROOT must be set")
	}
	read := func(rel string) string {
		b, err := os.ReadFile(filepath.Join(znRoot, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		return string(b)
	}

	// Skill anchor phrases (not full prose).
	skillChecks := map[string][]string{
		"z-nile/skills/zz-review/SKILL.md":  {"--for", "--mode design", "--mode raft", "--mode final", "--diff"},
		"z-nile/skills/zz-rules/SKILL.md":   {"--for", "--diff", "--paths", "--mode", "--rounds", "--stale", "lesson-areas.md", "paths:"},
		"z-nile/skills/z-design/SKILL.md":   {"--rounds"},
		"z-nile/skills/z-raft/SKILL.md":     {"--rounds"},
		"z-nile/skills/zz-execute/SKILL.md": {"--rounds"},
		"z-nile/skills/zz-stats/SKILL.md":   {"Review rounds at max", "Lesson recurrence"},
	}
	for rel, needles := range skillChecks {
		text := read(rel)
		for _, needle := range needles {
			if !strings.Contains(text, needle) {
				t.Errorf("%s missing anchor %q", rel, needle)
			}
		}
	}

	// Area table exists and check.sh --plan reports the stale-sources stage.
	if _, err := os.Stat(filepath.Join(znRoot, "z-nile", "lesson-areas.md")); err != nil {
		t.Fatalf("z-nile/lesson-areas.md missing: %v", err)
	}
	env := cleanEnv(t.TempDir(), "ZN_GO_BIN="+znBin(t))
	code, out, errOut := runCmd(t, znRoot, env, filepath.Join(znRoot, "z-nile", "check.sh"), "--project", "z-nile", "--plan")
	if code != 0 || !strings.Contains(out, "lessons: stale sources") {
		t.Errorf("check.sh --project z-nile --plan: code=%d stdout=%q stderr=%q", code, out, errOut)
	}
}
