package c0517_acceptance_test

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

type statsRow struct {
	id      string
	catch   int
	defects int
	status  string
}

func repoRoot(t *testing.T) string {
	t.Helper()
	if v := os.Getenv("C0517_REPO_ROOT"); v != "" {
		return v
	}
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("git", "-C", wd, "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatalf("git rev-parse --show-toplevel: %v", err)
	}
	return strings.TrimSpace(string(out))
}

func znBinary(t *testing.T, root string) string {
	t.Helper()
	if v := os.Getenv("C0517_ZN_BIN"); v != "" {
		return v
	}
	bin := filepath.Join(t.TempDir(), "zn")
	cmd := exec.Command("go", "build", "-o", bin, "./cmd/zn")
	cmd.Dir = filepath.Join(root, "z-nile", "go")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build ./cmd/zn: %v\n%s", err, out)
	}
	return bin
}

func isGitWrapperDir(dir string) bool {
	f, err := os.Open(filepath.Join(dir, "git"))
	if err != nil {
		return false
	}
	defer f.Close()
	buf := make([]byte, 2)
	n, _ := f.Read(buf)
	return n == 2 && buf[0] == '#' && buf[1] == '!'
}

func cleanPath() string {
	parts := filepath.SplitList(os.Getenv("PATH"))
	out := make([]string, 0, len(parts)+1)
	if rg := os.Getenv("ZN_REAL_GIT"); rg != "" {
		out = append(out, filepath.Dir(rg))
	}
	for _, p := range parts {
		if p == "" || isGitWrapperDir(p) {
			continue
		}
		out = append(out, p)
	}
	return strings.Join(out, string(filepath.ListSeparator))
}

func fixtureEnv(tmp string, extra ...string) []string {
	env := []string{
		"PATH=" + cleanPath(),
		"HOME=" + tmp,
		"TMPDIR=" + tmp,
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=c0517",
		"GIT_AUTHOR_EMAIL=c0517@example.invalid",
		"GIT_COMMITTER_NAME=c0517",
		"GIT_COMMITTER_EMAIL=c0517@example.invalid",
		"NO_COLOR=1",
		"ZN_LIVE=off",
	}
	return append(env, extra...)
}

func realGitBin() string {
	if rg := os.Getenv("ZN_REAL_GIT"); rg != "" {
		return rg
	}
	for _, p := range filepath.SplitList(cleanPath()) {
		cand := filepath.Join(p, "git")
		if info, err := os.Stat(cand); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
			return cand
		}
	}
	return "git"
}

func runGit(t *testing.T, dir string, env []string, args ...string) string {
	t.Helper()
	cmd := exec.Command(realGitBin(), args...)
	cmd.Dir = dir
	cmd.Env = env
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("git %v: %v\nstdout: %s\nstderr: %s", args, err, stdout.String(), stderr.String())
	}
	return strings.TrimSpace(stdout.String())
}

func runZN(t *testing.T, bin, dir string, env []string, args ...string) (int, string, string) {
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

func writeFixtureFile(t *testing.T, root, rel, content string) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func initFixtureRepo(t *testing.T, files map[string]string, commitDate string) (string, []string) {
	t.Helper()
	tmp := t.TempDir()
	repo := filepath.Join(tmp, "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	env := fixtureEnv(tmp)
	runGit(t, repo, env, "init", "-q", "-b", "main")
	writeFixtureFile(t, repo, "z-nile/settings.toml", "[tracker]\nmode = \"in-repo\"\n")
	writeFixtureFile(t, repo, "z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	writeFixtureFile(t, repo, "z-nile/go/cmd/zn/main.go", "package main\n")
	writeFixtureFile(t, repo, ".trackers/next", "issue 1000 a-b-c\nraft 1000 d-e-f\n")
	writeFixtureFile(t, repo, "z-nile/skills/zz-arch/SKILL.md", "---\nname: zz-arch\ndescription: arch\n---\n\n# zz-arch\n")
	for rel, content := range files {
		writeFixtureFile(t, repo, rel, content)
	}
	commitEnv := env
	if commitDate != "" {
		commitEnv = fixtureEnv(tmp, "GIT_AUTHOR_DATE="+commitDate, "GIT_COMMITTER_DATE="+commitDate)
	}
	runGit(t, repo, env, "add", "-A")
	runGit(t, repo, commitEnv, "commit", "-qm", "seed fixture")
	return repo, env
}

func mkLesson(title, tags, check, paths string) string {
	var b strings.Builder
	b.WriteString("---\n")
	b.WriteString("title: " + title + "\n")
	b.WriteString("when: design\n")
	b.WriteString("tags: [" + tags + "]\n")
	b.WriteString("check: " + check + "\n")
	if paths != "" {
		b.WriteString("paths: [" + paths + "]\n")
	}
	b.WriteString("from: user 2026-11-01: seeded\n")
	b.WriteString("---\nBody.\n")
	return b.String()
}

func mkDefect(id, created string, touched []string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "---\nid: %s\ntype: defect\ntitle: Defect %s\nslug: defect-%s\nraft: \ndepends_on: []\nemergent: false\ndesign: ready\nrisk: normal\ncreated: %s\nstatus: done\n---\n\n# %s: Defect\n\n## Design\n", id, id, id, created, id)
	if len(touched) > 0 {
		b.WriteString("### Touched modules\n")
		for _, p := range touched {
			fmt.Fprintf(&b, "- `%s`\n", p)
		}
	}
	return b.String()
}

func parseStatsTSV(t *testing.T, out string) []statsRow {
	t.Helper()
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	if len(lines) == 0 {
		t.Fatalf("empty output")
	}
	const wantHeader = "lesson_id\tcatch_citations\tpost_lesson_defects\tstatus"
	if lines[0] != wantHeader {
		t.Fatalf("header = %q, want %q", lines[0], wantHeader)
	}
	rows := make([]statsRow, 0, len(lines)-1)
	for _, line := range lines[1:] {
		if line == "" {
			continue
		}
		parts := strings.Split(line, "\t")
		if len(parts) != 4 {
			t.Fatalf("malformed TSV row %q (want 4 columns)", line)
		}
		c, err := strconv.Atoi(parts[1])
		if err != nil {
			t.Fatalf("invalid catch_citations in %q: %v", line, err)
		}
		d, err := strconv.Atoi(parts[2])
		if err != nil {
			t.Fatalf("invalid post_lesson_defects in %q: %v", line, err)
		}
		rows = append(rows, statsRow{id: parts[0], catch: c, defects: d, status: parts[3]})
	}
	return rows
}

func TestAC1_StatsClassifiesCommittedLessons(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	bin := znBinary(t, root)

	areas := strings.Join([]string{
		"core: process, review",
		"mode design: z-design, zz-review",
		"mode raft: z-design, z-raft, zz-review",
		"mode final: zz-execute, zz-review",
		"skill zz-arch: z-nile/go",
		"process: @skill",
		"review: @skill",
		"engine: z-nile/go/internal/cmd/lessons",
		"unmapped-meta: @skill",
		"",
	}, "\n")

	seed := map[string]string{
		"z-nile/lesson-areas.md": areas,
		"z-nile/skills/legacy-lessons.txt": strings.Join([]string{
			"zz-arch/grad-lesson",
			"zz-arch/ineff-lesson",
			"zz-arch/active-lesson",
			"zz-arch/unused-lesson",
			"zz-arch/no-path-lesson",
			"",
		}, "\n"),
		"z-nile/skills/zz-arch/lessons/grad-lesson.md": mkLesson(
			"Grad candidate", "engine", "Does grad lesson catch repeated issues?", "z-nile/lib/grad",
		),
		"z-nile/skills/zz-arch/lessons/ineff-lesson.md": mkLesson(
			"Ineffective lesson", "engine", "Does ineff lesson stop defects in main?", "z-nile/go/cmd/zn/main.go",
		),
		"z-nile/skills/zz-arch/lessons/active-lesson.md": mkLesson(
			"Active lesson", "engine", "Does active lesson guide lessons parsers?", "",
		),
		"z-nile/skills/zz-arch/lessons/unused-lesson.md": mkLesson(
			"Unused lesson", "engine", "Does unused lesson prevent rare edge bugs?", "z-nile/go/internal/unused",
		),
		"z-nile/skills/zz-arch/lessons/no-path-lesson.md": mkLesson(
			"No path metadata lesson", "unmapped-meta", "Does a lesson without path metadata count zero defects?", "",
		),
	}

	repo, env := initFixtureRepo(t, seed, "2026-11-10T12:00:00Z")

	// Seed 5 distinct items citing grad-lesson, 2 citing ineff-lesson, 1 citing active-lesson.
	for i := 1; i <= 5; i++ {
		id := fmt.Sprintf("c%04d", 100+i)
		writeFixtureFile(t, repo, fmt.Sprintf(".trackers/z-nile/issues/done/%s/design-review-001.md", id),
			"# Review 001\n\n### F1 [low] x\nErred: zz-arch\nUpstream: none\n\nVerdict: approve\n")
		var hl []string
		hl = append(hl, "- design-review-001 F1 (erred zz-arch): zz-arch/grad-lesson")
		if i <= 2 {
			hl = append(hl, "- note extra (erred zz-arch): zz-arch/ineff-lesson")
		}
		if i == 1 {
			hl = append(hl, "- note one (erred zz-arch): zz-arch/active-lesson")
		}
		writeFixtureFile(t, repo, fmt.Sprintf(".trackers/z-nile/issues/done/%s/harvest.md", id), strings.Join(hl, "\n")+"\n")
	}

	// Shipped defects:
	// d0201 (2026-11-10, same day as lesson -> NOT strictly after -> must NOT count)
	// d0202 (2026-11-11, strictly after, touches z-nile/go/cmd/zn/main.go -> counts for ineff-lesson)
	// d0203 (2026-11-12, strictly after, NO Touched modules -> must NOT count)
	// d0204 (2026-11-12, backlog not done/ -> must NOT count as shipped)
	writeFixtureFile(t, repo, ".trackers/z-nile/issues/done/d0201/d0201.md", mkDefect("d0201", "2026-11-10", []string{"z-nile/go/cmd/zn/main.go"}))
	writeFixtureFile(t, repo, ".trackers/z-nile/issues/done/d0202/d0202.md", mkDefect("d0202", "2026-11-11", []string{"z-nile/go/cmd/zn/main.go"}))
	writeFixtureFile(t, repo, ".trackers/z-nile/issues/done/d0203/d0203.md", mkDefect("d0203", "2026-11-12", nil))
	writeFixtureFile(t, repo, ".trackers/z-nile/issues/d0204/d0204.md", mkDefect("d0204", "2026-11-12", []string{"z-nile/lib/grad/x.sh"}))

	runGit(t, repo, env, "add", "-A")
	runGit(t, repo, env, "commit", "-qm", "seed harvests and defects")

	code, stdout, stderr := runZN(t, bin, repo, env, "lessons", "--stats")
	if code != 0 {
		t.Fatalf("zn lessons --stats exited %d\nstdout: %s\nstderr: %s", code, stdout, stderr)
	}
	rows := parseStatsTSV(t, stdout)
	want := []statsRow{
		{id: "zz-arch/ineff-lesson", catch: 2, defects: 1, status: "ineffective"},
		{id: "zz-arch/grad-lesson", catch: 5, defects: 0, status: "graduate-candidate"},
		{id: "zz-arch/active-lesson", catch: 1, defects: 0, status: "active"},
		{id: "zz-arch/no-path-lesson", catch: 0, defects: 0, status: "unused"},
		{id: "zz-arch/unused-lesson", catch: 0, defects: 0, status: "unused"},
	}
	if len(rows) != len(want) {
		t.Fatalf("got %d rows %+v, want %d rows %+v", len(rows), rows, len(want), want)
	}
	for i := range want {
		if rows[i] != want[i] {
			t.Errorf("row[%d] = %+v, want %+v", i, rows[i], want[i])
		}
	}
}

func TestAC2_StatsIsolationFlagsGraduateAndDocs(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	bin := znBinary(t, root)

	seed := map[string]string{
		"z-nile/lesson-areas.md": "core: review\nmode design: zz-review\nmode raft: zz-review\nmode final: zz-review\nreview: @skill\nengine: z-nile/go/internal/cmd/lessons\n",
		"z-nile/skills/zz-arch/lessons/stable-lesson.md": mkLesson(
			"Stable lesson", "engine", "Does the stable lesson stay committed?", "z-nile/go/internal/cmd/lessons",
		),
		"z-nile/skills/legacy-lessons.txt": "zz-arch/stable-lesson\n",
	}
	repo, env := initFixtureRepo(t, seed, "2026-11-10T12:00:00Z")

	code, beforeOut, stderr := runZN(t, bin, repo, env, "lessons", "--stats")
	if code != 0 {
		t.Fatalf("initial zn lessons --stats exited %d\nstderr: %s", code, stderr)
	}
	if !strings.Contains(beforeOut, "zz-arch/stable-lesson\t0\t0\tunused\n") {
		t.Fatalf("unexpected initial output:\n%s", beforeOut)
	}

	// Write uncommitted untracked lesson, uncommitted shipped defect, and uncommitted harvest on disk.
	uncommittedLesson := filepath.Join(repo, "z-nile/skills/zz-arch/lessons/uncommitted-lesson.md")
	writeFixtureFile(t, repo, "z-nile/skills/zz-arch/lessons/uncommitted-lesson.md",
		mkLesson("Dirty", "engine", "Should dirty files be ignored?", "z-nile/go/internal/cmd/lessons"))
	dirtyDefectDir := filepath.Join(repo, ".trackers/z-nile/issues/done/d0999")
	writeFixtureFile(t, repo, ".trackers/z-nile/issues/done/d0999/d0999.md",
		mkDefect("d0999", "2026-12-30", []string{"z-nile/go/internal/cmd/lessons/lessons.go"}))
	writeFixtureFile(t, repo, ".trackers/z-nile/issues/done/d0999/harvest.md",
		"- note dirty (erred zz-arch): zz-arch/stable-lesson\n")

	code, afterOut, stderr := runZN(t, bin, repo, env, "lessons", "--stats")
	if code != 0 {
		t.Fatalf("dirty-tree zn lessons --stats exited %d\nstderr: %s", code, stderr)
	}
	if afterOut != beforeOut {
		t.Fatalf("uncommitted working-tree state changed --stats output:\nbefore:\n%s\nafter:\n%s", beforeOut, afterOut)
	}
	if strings.Contains(afterOut, "uncommitted-lesson") {
		t.Fatalf("uncommitted lesson leaked into --stats output:\n%s", afterOut)
	}

	// Clean up dirty files and verify zn modified nothing.
	_ = os.Remove(uncommittedLesson)
	_ = os.RemoveAll(dirtyDefectDir)
	if st := runGit(t, repo, env, "status", "--porcelain"); st != "" {
		t.Fatalf("working tree not clean after --stats: %q", st)
	}

	// Exclusive mode refusals (exit 2).
	for _, args := range [][]string{
		{"lessons", "--stats", "--when", "design"},
		{"lessons", "--stats", "extra"},
		{"lessons", "--stats", "--graduate"},
	} {
		if rc, _, _ := runZN(t, bin, repo, env, args...); rc != 2 {
			t.Errorf("zn %v exited %d, want 2", args, rc)
		}
	}

	// --graduate stays intact.
	if rc, _, gradErr := runZN(t, bin, repo, env, "lessons", "--graduate"); rc != 0 {
		t.Fatalf("zn lessons --graduate exited %d: %s", rc, gradErr)
	}

	// Docs and CLI usage/help name --stats.
	rulesRaw, err := os.ReadFile(filepath.Join(root, "z-nile/skills/zz-rules/SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(rulesRaw), "--stats") {
		t.Errorf("z-nile/skills/zz-rules/SKILL.md does not document --stats")
	}
	lessonsGoRaw, err := os.ReadFile(filepath.Join(root, "z-nile/go/internal/cmd/lessons/lessons.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(lessonsGoRaw), "--stats") {
		t.Errorf("z-nile/go/internal/cmd/lessons/lessons.go does not document --stats")
	}
	mainGoRaw, err := os.ReadFile(filepath.Join(root, "z-nile/go/cmd/zn/main.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(mainGoRaw), "--stats") {
		t.Errorf("z-nile/go/cmd/zn/main.go does not document --stats")
	}
}
