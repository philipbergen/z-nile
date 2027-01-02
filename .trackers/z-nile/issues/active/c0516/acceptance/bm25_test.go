package c0516_test

// c0516 acceptance tests (sequestered, strictly black-box over the compiled `zn` binary in throwaway git fixtures).
// Standard library only; one test per checked acceptance criterion (c0665).

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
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
	if override := strings.TrimSpace(os.Getenv("C0516_ZN")); override != "" {
		return override
	}
	buildOnce.Do(func() {
		dir, err := os.MkdirTemp("", "c0516-bin-*")
		if err != nil {
			buildErr = err
			return
		}
		builtDir = dir
		out := filepath.Join(dir, "zn")
		cmd := exec.Command("go", "build", "-buildvcs=false", "-o", out, "./cmd/zn")
		if znRoot := repoRoot(t); znRoot != "" {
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

func repoRoot(t *testing.T) string {
	t.Helper()
	for _, key := range []string{"C0516_TOP", "ZN_ROOT"} {
		if top := strings.TrimSpace(os.Getenv(key)); top != "" {
			return top
		}
	}
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for d := wd; ; d = filepath.Dir(d) {
		if _, err := os.Stat(filepath.Join(d, "z-nile", "go", "go.mod")); err == nil {
			return d
		}
		if filepath.Dir(d) == d {
			t.Fatalf("could not locate z-nile/go/go.mod above %s", wd)
		}
	}
}

func realGitPath() string {
	if p := strings.TrimSpace(os.Getenv("ZN_REAL_GIT")); p != "" {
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
		"GIT_AUTHOR_NAME=c0516",
		"GIT_AUTHOR_EMAIL=c0516@example.invalid",
		"GIT_COMMITTER_NAME=c0516",
		"GIT_COMMITTER_EMAIL=c0516@example.invalid",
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

func newGitFixture(t *testing.T, files map[string]string) (workDir string, env []string) {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatalf("eval temp dir: %v", err)
	}
	originDir := filepath.Join(base, "origin.git")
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
	if _, ok := files["z-nile/settings.toml"]; !ok {
		writeFiles(t, workDir, map[string]string{
			"z-nile/settings.toml": "[tracker]\nmode = \"in-repo\"\n",
		})
	}
	if _, ok := files[".trackers/next"]; !ok {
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
	return workDir, env
}

var lessonLineRe = regexp.MustCompile(`^- ([^\s]+) \(`)

func lessonIDs(stdout string) []string {
	var ids []string
	for _, line := range strings.Split(stdout, "\n") {
		if m := lessonLineRe.FindStringSubmatch(line); m != nil {
			ids = append(ids, m[1])
		}
	}
	return ids
}

func skillDoc(name string) string {
	return "---\nname: " + name + "\ndescription: test\n---\n\n# " + name + "\n"
}

func lessonDoc(title, tags, check, body string) string {
	return fmt.Sprintf(
		"---\ntitle: %s\nwhen: design\ntags: [%s]\ncheck: %s\npaths: [z-nile/go/internal/cmd/lessons]\nfrom: user 2026-12-31: seeded\n---\n%s\n",
		title, tags, check, body,
	)
}

func TestC0516AC1_BM25RankingAndCap(t *testing.T) {
	zn := znBin(t)
	areas := strings.Join([]string{
		"core: process, review",
		"mode design: z-design, zz-review",
		"mode raft: z-design, z-raft, zz-review",
		"mode final: zz-execute, zz-review",
		"skill zz-arch: z-nile/go/internal/cmd/lessons",
		"process: @skill",
		"review: @skill",
		"area-match: z-nile/go/internal/cmd/lessons",
	}, "\n") + "\n"

	seed := map[string]string{
		"z-nile/projects.toml":             "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n",
		"z-nile/lesson-areas.md":           areas,
		"z-nile/skills/z-design/SKILL.md":  skillDoc("z-design"),
		"z-nile/skills/zz-review/SKILL.md": skillDoc("zz-review"),
		"z-nile/skills/zz-arch/SKILL.md":   skillDoc("zz-arch"),
		"z-nile/skills/zz-review/lessons/core-alpha.md": lessonDoc(
			"Core alpha rule",
			"review",
			"Did the review verify every core scope requirement?",
			"Always read core lesson alpha.",
		),
		"z-nile/skills/zz-review/lessons/core-beta.md": lessonDoc(
			"Core beta rule",
			"process",
			"Did the process keep all guard invariants intact?",
			"Always read core lesson beta.",
		),
		"z-nile/skills/zz-arch/lessons/top-bm25-hit.md": lessonDoc(
			"Quartz checksum verifier",
			"area-match",
			"Does the quartz checksum verifier reject corrupted digest frames?",
			"Quartz checksum digest verification prevents corrupted frames in streams.",
		),
		"z-nile/skills/zz-arch/lessons/second-bm25-hit.md": lessonDoc(
			"Checksum frame parser",
			"area-match",
			"Does the frame parser validate header lengths cleanly?",
			"Checksum parsing for frame headers.",
		),
		"z-nile/skills/zz-arch/lessons/nongoal-trap.md": lessonDoc(
			"Unrelated zebra telemetry",
			"area-match",
			"Does zebra telemetry flush metrics before shutdown?",
			"Zebra telemetry unicorn widgets.",
		),
	}
	legacy := []string{
		"zz-review/core-alpha",
		"zz-review/core-beta",
		"zz-arch/top-bm25-hit",
		"zz-arch/second-bm25-hit",
		"zz-arch/nongoal-trap",
	}
	// Seed 18 filler path-matched non-core lessons (21 total non-core > default cap 15).
	for i := 1; i <= 18; i++ {
		slug := fmt.Sprintf("filler-%02d", i)
		seed["z-nile/skills/zz-arch/lessons/"+slug+".md"] = lessonDoc(
			"Generic filler "+slug,
			"area-match",
			fmt.Sprintf("Does generic module %s follow style rules?", slug),
			"Ordinary boilerplate advice with no special tokens.",
		)
		legacy = append(legacy, "zz-arch/"+slug)
	}
	seed["z-nile/skills/legacy-lessons.txt"] = strings.Join(legacy, "\n") + "\n"
	seed["z-nile/go/internal/cmd/lessons/lessons.go"] = "package lessons\n"
	seed[".trackers/z-nile/issues/c0010/c0010.md"] = strings.Join([]string{
		"---",
		"id: c0010",
		"type: chore",
		"title: Quartz checksum verifier",
		"slug: quartz-checksum-verifier",
		"raft: ",
		"depends_on: []",
		"emergent: false",
		"design: draft",
		"risk: normal",
		"created: 2026-12-31",
		"status: new-quiet-copper-falcon",
		"---",
		"",
		"# c0010: Quartz checksum verifier",
		"",
		"## Problem",
		"- Corrupted quartz checksum digest frames slip through the package.",
		"",
		"## Non-goals",
		"- Zebra telemetry unicorn widgets are out of scope.",
		"",
		"## Solution",
		"- Add quartz checksum validation.",
		"",
		"## Design",
		"- Validate quartz checksum digest frames in `z-nile/go/internal/cmd/lessons/lessons.go`.",
		"",
		"### Touched modules",
		"- `z-nile/go/internal/cmd/lessons/lessons.go`",
		"",
	}, "\n")

	work, env := newGitFixture(t, seed)

	// 1. Default cap: 2 core + 15 non-core = 17 total; core first, then top BM25 hits.
	code, out, errOut := runCmd(t, work, env, zn, "lessons", "--for", "c0010", "--when", "design")
	if code != 0 {
		t.Fatalf("default --for c0010 exited %d: stdout=%q stderr=%q", code, out, errOut)
	}
	defIDs := lessonIDs(out)
	if len(defIDs) != 17 {
		t.Fatalf("default --for c0010 returned %d lessons, want 17 (2 core + 15 non-core):\n%s", len(defIDs), out)
	}
	wantPrefix := []string{
		"zz-review/core-alpha",
		"zz-review/core-beta",
		"zz-arch/top-bm25-hit",
		"zz-arch/second-bm25-hit",
	}
	if !slices.Equal(defIDs[:4], wantPrefix) {
		t.Fatalf("default top-4 order = %v, want %v", defIDs[:4], wantPrefix)
	}
	if !strings.Contains(errOut, "lessons: 17 for c0010 (2 core)") {
		t.Errorf("stderr missing summary 'lessons: 17 for c0010 (2 core)', got %q", errOut)
	}

	// 2. --limit 2 returns 2 core + 2 highest BM25 non-core; Non-goals trap must NOT rank above top hits.
	code, out, errOut = runCmd(t, work, env, zn, "lessons", "--for", "c0010", "--when", "design", "--limit", "2")
	if code != 0 {
		t.Fatalf("--limit 2 exited %d: stdout=%q stderr=%q", code, out, errOut)
	}
	if got := lessonIDs(out); !slices.Equal(got, wantPrefix) {
		t.Fatalf("--limit 2 IDs = %v, want %v", got, wantPrefix)
	}
	if strings.Contains(out, "nongoal-trap") {
		t.Errorf("--limit 2 unexpectedly included nongoal-trap:\n%s", out)
	}

	// 3. --limit 0 returns core lessons only.
	code, out, errOut = runCmd(t, work, env, zn, "lessons", "--for", "c0010", "--when", "design", "--limit", "0")
	if code != 0 {
		t.Fatalf("--limit 0 exited %d: stdout=%q stderr=%q", code, out, errOut)
	}
	wantCore := []string{"zz-review/core-alpha", "zz-review/core-beta"}
	if got := lessonIDs(out); !slices.Equal(got, wantCore) {
		t.Fatalf("--limit 0 IDs = %v, want %v", got, wantCore)
	}
	if !strings.Contains(errOut, "lessons: 2 for c0010 (2 core)") {
		t.Errorf("--limit 0 stderr missing 'lessons: 2 for c0010 (2 core)', got %q", errOut)
	}

	// 4. Deterministic tie-break on zero-score fillers (ascending ID order).
	code, out, errOut = runCmd(t, work, env, zn, "lessons", "--for", "c0010", "--when", "design", "--limit", "5")
	if code != 0 {
		t.Fatalf("--limit 5 exited %d: stdout=%q stderr=%q", code, out, errOut)
	}
	lim5IDs := lessonIDs(out)
	wantLim5 := []string{
		"zz-review/core-alpha",
		"zz-review/core-beta",
		"zz-arch/top-bm25-hit",
		"zz-arch/second-bm25-hit",
		"zz-arch/filler-01",
		"zz-arch/filler-02",
		"zz-arch/filler-03",
	}
	if !slices.Equal(lim5IDs, wantLim5) {
		t.Fatalf("--limit 5 IDs = %v, want %v", lim5IDs, wantLim5)
	}
}

func TestC0516AC2_LimitFlagValidationAndDocs(t *testing.T) {
	zn := znBin(t)
	top := repoRoot(t)

	work, env := newGitFixture(t, map[string]string{
		"z-nile/projects.toml":   "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n",
		"z-nile/lesson-areas.md": "core: process\nprocess: @skill\n",
	})

	cases := []struct {
		name string
		args []string
	}{
		{"standalone --limit", []string{"lessons", "--limit", "5"}},
		{"negative --limit", []string{"lessons", "--for", "c0010", "--limit", "-1"}},
		{"non-integer --limit", []string{"lessons", "--for", "c0010", "--limit", "abc"}},
		{"decimal --limit", []string{"lessons", "--for", "c0010", "--limit", "1.5"}},
		{"missing --limit value", []string{"lessons", "--for", "c0010", "--limit"}},
		{"repeated --limit", []string{"lessons", "--for", "c0010", "--limit", "3", "--limit", "4"}},
		{"--limit with exclusive mode", []string{"lessons", "--check", "--limit", "5"}},
	}
	for _, tc := range cases {
		code, _, errOut := runCmd(t, work, env, zn, tc.args...)
		if code != 2 {
			t.Errorf("%s: exited %d, want 2 (stderr=%q)", tc.name, code, errOut)
		}
		if strings.Contains(errOut, "unknown option") {
			t.Errorf("%s: --limit was rejected as unknown option (stderr=%q)", tc.name, errOut)
		}
		if !strings.Contains(errOut, "--limit") {
			t.Errorf("%s: usage stderr should mention --limit, got %q", tc.name, errOut)
		}
	}

	// Verify `zn --help` lessons line and `z-nile/skills/zz-rules/SKILL.md` document `--limit`.
	helpCode, helpOut, helpErr := runCmd(t, work, env, zn, "--help")
	if helpCode != 0 {
		t.Errorf("zn --help: exited %d (stderr=%q)", helpCode, helpErr)
	}
	foundLessonsHelp := false
	for _, line := range strings.Split(helpOut, "\n") {
		if strings.Contains(line, "lessons ") && strings.Contains(line, "--limit") {
			foundLessonsHelp = true
			break
		}
	}
	if !foundLessonsHelp {
		t.Errorf("zn --help: lessons usage line missing --limit")
	}
	rulesBytes, err := os.ReadFile(filepath.Join(top, "z-nile", "skills", "zz-rules", "SKILL.md"))
	if err != nil {
		t.Fatalf("read zz-rules/SKILL.md: %v", err)
	}
	if !strings.Contains(string(rulesBytes), "--limit") {
		t.Errorf("z-nile/skills/zz-rules/SKILL.md does not document --limit")
	}
}
