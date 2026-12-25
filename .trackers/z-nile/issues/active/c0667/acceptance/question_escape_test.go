package c0667_acceptance_test

// Acceptance tests for c0667: question escape harvest format, validation, and skill wording.
// Black-box tests running the compiled Go `zn lessons` binary against throwaway temp fixtures
// (under TMPDIR, which check.sh points into z-nile/.cache), plus read-only reads of
// zz-execute/SKILL.md and zz-rules/SKILL.md. Zero writes to any real repository.

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

var (
	buildOnce sync.Once
	builtDir  string
	builtZn   string
	buildErr  error
)

func TestMain(m *testing.M) {
	code := m.Run()
	if builtDir != "" {
		_ = os.RemoveAll(builtDir)
	}
	os.Exit(code)
}

func repoRoot(t *testing.T) string {
	t.Helper()
	if root := os.Getenv("ZN_ROOT"); root != "" {
		return root
	}
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	return filepath.Clean(filepath.Join(wd, "..", ".."))
}

func readRepoFile(t *testing.T, rel string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(repoRoot(t), filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return string(raw)
}

func znBin(t *testing.T) string {
	t.Helper()
	buildOnce.Do(func() {
		builtDir, buildErr = os.MkdirTemp("", "c0667-zn-*")
		if buildErr != nil {
			return
		}
		builtZn = filepath.Join(builtDir, "zn")
		cmd := exec.Command("go", "build", "-o", builtZn, "./cmd/zn")
		cmd.Dir = filepath.Join(repoRoot(t), "z-nile", "go")
		cmd.Env = append(os.Environ(), "GOTELEMETRY=off")
		if out, err := cmd.CombinedOutput(); err != nil {
			buildErr = &buildFailure{err: err, out: string(out)}
		}
	})
	if buildErr != nil {
		t.Fatalf("build zn: %v", buildErr)
	}
	return builtZn
}

type buildFailure struct {
	err error
	out string
}

func (e *buildFailure) Error() string {
	return e.err.Error() + ": " + e.out
}

func writeFile(t *testing.T, root, rel, content string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", p, err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", p, err)
	}
}

func sampleLesson(when, from, recurs string) string {
	var b strings.Builder
	b.WriteString("---\ntitle: Sample\nwhen: ")
	b.WriteString(when)
	b.WriteString("\ntags: [harvest]\ncheck: Did you check it?\n")
	if from != "" {
		b.WriteString("from: ")
		b.WriteString(from)
		b.WriteByte('\n')
	}
	if recurs != "" {
		b.WriteString("recurs: ")
		b.WriteString(recurs)
		b.WriteByte('\n')
	}
	b.WriteString("---\nBody text.\n")
	return b.String()
}

func realGit(t *testing.T) string {
	t.Helper()
	if rg := os.Getenv("ZN_REAL_GIT"); rg != "" {
		return rg
	}
	for _, d := range filepath.SplitList(cleanPath(os.Getenv("PATH"))) {
		cand := filepath.Join(d, "git")
		if st, err := os.Stat(cand); err == nil && !st.IsDir() && st.Mode()&0o111 != 0 {
			return cand
		}
	}
	t.Fatal("git not found on cleaned PATH")
	return ""
}

func seedFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	writeFile(t, dir, "z-nile/settings.toml", "[tracker]\nmode = \"in-repo\"\n")
	writeFile(t, dir, "z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	writeFile(t, dir, ".trackers/next", "issue 100 alpha-beta-gamma\nraft 100 delta-epsilon-zeta\n")
	for _, sk := range []string{"z-idea", "z-design", "z-raft", "zz-execute", "zz-review"} {
		writeFile(t, dir, "z-nile/skills/"+sk+"/SKILL.md", "---\nname: "+sk+"\ndescription: test\n---\n")
	}
	writeFile(t, dir, "z-nile/skills/z-design/lessons/design-rule.md", sampleLesson("both", "R0001", ""))
	writeFile(t, dir, "z-nile/skills/z-design/lessons/build-only.md", sampleLesson("build", "R0001", ""))
	writeFile(t, dir, "z-nile/skills/zz-execute/lessons/exec-rule.md", sampleLesson("build", "R0001", ""))
	writeFile(t, dir, "z-nile/skills/z-idea/lessons/idea-rule.md", sampleLesson("design", "R0001", ""))
	writeFile(t, dir, "z-nile/skills/legacy-lessons.txt",
		"z-design/design-rule\nz-design/build-only\nzz-execute/exec-rule\nz-idea/idea-rule\n")
	git := realGit(t)
	for _, args := range [][]string{
		{"init", "-q"},
		{"config", "user.name", "Fixture"},
		{"config", "user.email", "fixture@example.invalid"},
		{"add", "z-nile/settings.toml", "z-nile/projects.toml"},
		{"commit", "-q", "-m", "seed"},
	} {
		cmd := exec.Command(git, args...)
		cmd.Dir = dir
		cmd.Env = fixtureEnv()
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v in %s: %v: %s", args, dir, err, out)
		}
	}
	return dir
}

func cleanPath(p string) string {
	parts := filepath.SplitList(p)
	out := make([]string, 0, len(parts))
	for _, d := range parts {
		norm := filepath.ToSlash(filepath.Clean(d))
		if norm == "z-nile/bin" || strings.HasSuffix(norm, "/z-nile/bin") {
			continue
		}
		out = append(out, d)
	}
	return strings.Join(out, string(os.PathListSeparator))
}

func fixtureEnv() []string {
	drop := map[string]bool{
		"ZN_TOP":              true,
		"ZN_CWD":              true,
		"ZN_LAUNCHER_TOP":     true,
		"ZN_GO_BIN":           true,
		"ZN_PREBUILT_ZN":      true,
		"ZN_LIVE":             true,
		"ZN_LIVE_DIR":         true,
		"ZN_LIVE_ROOT":        true,
		"ZN_LIVE_BIN":         true,
		"ZN_REAL_GIT":         true,
		"ZN_REAL_GH":          true,
		"ZN_STAGE_DIR":        true,
		"ZN_STAGE_ROOT":       true,
		"ZN_DISPATCH":         true,
		"ZN_DISPATCH_DIR":     true,
		"ZN_DISPATCH_HOME":    true,
		"ZN_DISPATCH_CLI":     true,
		"ZN_PUBLISH_BROKER":   true,
		"ZN_PUBLISH_TOKEN":    true,
		"ZN_AGENT_GH_TOKEN":   true,
		"ZN_LESSONS_HARVEST":  true,
		"GIT_CONFIG_GLOBAL":   true,
		"GIT_CONFIG_NOSYSTEM": true,
	}
	out := make([]string, 0, len(os.Environ())+4)
	for _, kv := range os.Environ() {
		k, v, ok := strings.Cut(kv, "=")
		if !ok || drop[k] {
			continue
		}
		if k == "PATH" {
			out = append(out, "PATH="+cleanPath(v))
			continue
		}
		out = append(out, kv)
	}
	return append(out,
		"ZN_LESSONS_HARVEST=on",
		"GOTELEMETRY=off",
		"ZN_LIVE=off",
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_NOSYSTEM=1",
	)
}

func runLessons(t *testing.T, dir string, args ...string) (int, string, string) {
	t.Helper()
	full := append([]string{"lessons"}, args...)
	cmd := exec.Command(znBin(t), full...)
	cmd.Dir = dir
	cmd.Env = fixtureEnv()
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			t.Fatalf("exec zn %v: %v", full, err)
		}
	}
	return code, stdout.String(), stderr.String()
}

// TestC0667ParseAndIndexing pins AC1.
func TestC0667ParseAndIndexing(t *testing.T) {
	t.Parallel()

	dir := seedFixture(t)
	harvest := strings.Join([]string{
		"# Harvest: R0010",
		"- questions.md Q10 (erred z-design): z-design/design-rule",
		"- questions.md Q2 (erred z-design): z-design/design-rule",
		"- questions.md Q3 (erred z-idea): one-off: missing capture constraint",
		"- questions.md Q4 (erred zz-execute, upstream z-design): one-off: ambiguous retry rule",
		"- questions.md Q5 (erred host): one-off: missing local credential",
		"- questions.md Q6 (erred none): one-off: genuinely emergent runtime quirk",
	}, "\n") + "\n"
	writeFile(t, dir, ".trackers/z-nile/rafts/R0010/harvest.md", harvest)

	code, out, errOut := runLessons(t, dir, "--full", "z-design/design-rule")
	if code != 0 {
		t.Fatalf("lessons --full failed: code=%d stdout=%q stderr=%q", code, out, errOut)
	}
	wantSrc := "sources: R0010 questions.md Q2, R0010 questions.md Q10"
	if !strings.Contains(out, wantSrc) {
		t.Fatalf("lessons --full output lacks %q:\n%s", wantSrc, out)
	}

	if code, out, errOut := runLessons(t, dir, "--uncovered", "R0010"); code != 0 {
		t.Fatalf("--uncovered should ignore questions.md: code=%d stdout=%q stderr=%q", code, out, errOut)
	}
	if code, out, errOut := runLessons(t, dir, "--unattributed", "R0010"); code != 0 {
		t.Fatalf("--unattributed should pass for attributed entries: code=%d stdout=%q stderr=%q", code, out, errOut)
	}

	// Ungrouped questions.md entry parses and is reported by --unattributed.
	writeFile(t, dir, ".trackers/z-nile/rafts/R0011/harvest.md", "- questions.md Q7: one-off: missing attribution\n")
	code, out, errOut = runLessons(t, dir, "--unattributed", "R0011")
	if code != 1 || strings.TrimSpace(out) != "R0011 questions.md Q7" {
		t.Fatalf("--unattributed R0011: code=%d stdout=%q stderr=%q, want exit 1 and 'R0011 questions.md Q7'", code, out, errOut)
	}

	// Mismatched references and duplicates are refused by --check.
	for _, tc := range []struct {
		name string
		text string
		want string
	}{
		{"questions with F ref", "- questions.md F1 (erred z-design): one-off: wrong prefix\n", "not an entry"},
		{"review stem with Q ref", "- design-review-001 Q1 (erred z-design): one-off: wrong prefix\n", "not an entry"},
		{"duplicate question", "- questions.md Q1 (erred z-design): one-off: first\n- questions.md Q1 (erred z-design): one-off: second\n", "second entry"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := seedFixture(t)
			writeFile(t, d, ".trackers/z-nile/rafts/R0012/harvest.md", tc.text)
			code, out, errOut := runLessons(t, d, "--check")
			if code != 1 || !strings.Contains(out, tc.want) {
				t.Fatalf("--check (%s): code=%d stdout=%q stderr=%q, want exit 1 with %q", tc.name, code, out, errOut, tc.want)
			}
		})
	}
}

// TestC0667CheckValidation pins AC2.
func TestC0667CheckValidation(t *testing.T) {
	t.Parallel()

	// Valid tree with no questions.md file inside R0010/R0020 and a recurs: pointing at R0010 questions.md Q3.
	dir := seedFixture(t)
	writeFile(t, dir, "z-nile/skills/z-design/lessons/recurred-rule.md", sampleLesson("design", "", "R0010 questions.md Q3"))
	writeFile(t, dir, ".trackers/z-nile/rafts/R0010/harvest.md", strings.Join([]string{
		"- questions.md Q1 (erred z-design): z-design/design-rule",
		"- questions.md Q2 (erred z-idea): z-idea/idea-rule",
		"- questions.md Q3 (erred z-design): one-off: repeated question gap",
		"- questions.md Q4 (erred zz-execute, upstream z-design): z-design/design-rule",
		"- questions.md Q5 (erred host): one-off: host credential missing",
		"- questions.md Q6 (erred host, upstream z-design): z-design/design-rule",
		"- questions.md Q7 (erred none): one-off: genuinely emergent runtime quirk",
	}, "\n")+"\n")
	writeFile(t, dir, ".trackers/z-nile/rafts/R0020/harvest.md", "- questions.md Q1 (erred z-design): z-design/recurred-rule\n")

	if code, out, errOut := runLessons(t, dir, "--check"); code != 0 {
		t.Fatalf("expected valid questions.md harvest to pass --check: code=%d stdout=%q stderr=%q", code, out, errOut)
	}

	cases := []struct {
		name    string
		harvest string
		review  string
		want    string
	}{
		{
			name:    "ungrouped questions.md entry",
			harvest: "- questions.md Q1: one-off: missing step group\n",
			want:    "must carry an (erred",
		},
		{
			name:    "upstream host forbidden",
			harvest: "- questions.md Q1 (erred zz-execute, upstream host): one-off: bad upstream\n",
			want:    "upstream is a skill name",
		},
		{
			name:    "erred host with lesson and no upstream",
			harvest: "- questions.md Q1 (erred host): z-design/design-rule\n",
			want:    "erred host names no lesson",
		},
		{
			name:    "erred host with host lesson and valid upstream",
			harvest: "- questions.md Q1 (erred host, upstream z-design): host/bad-lesson\n",
			want:    "erred host names no lesson",
		},
		{
			name:    "erred host still rejected on review findings",
			harvest: "- review-001 F1 (erred host): one-off: bad review attribution\n",
			review:  "### F1 [low] x\n",
			want:    "no skill host",
		},
		{
			name:    "erred host still rejected on notes",
			harvest: "- note bad note (erred host): one-off: bad note attribution\n",
			want:    "no skill host",
		},
		{
			name:    "erred none with upstream",
			harvest: "- questions.md Q1 (erred none, upstream z-design): one-off: invalid\n",
			want:    "erred none",
		},
		{
			name:    "erred none with lesson",
			harvest: "- questions.md Q1 (erred none): z-design/design-rule\n",
			want:    "erred none",
		},
		{
			name:    "design step rejects when build lesson",
			harvest: "- questions.md Q1 (erred z-design): z-design/build-only\n",
			want:    "when: build",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := seedFixture(t)
			writeFile(t, d, ".trackers/z-nile/rafts/R0010/harvest.md", tc.harvest)
			if tc.review != "" {
				writeFile(t, d, ".trackers/z-nile/rafts/R0010/review-001.md", tc.review)
			}
			code, out, errOut := runLessons(t, d, "--check")
			if code != 1 || !strings.Contains(out, tc.want) {
				t.Fatalf("--check (%s): code=%d stdout=%q stderr=%q, want exit 1 with %q", tc.name, code, out, errOut, tc.want)
			}
		})
	}
}

// TestC0667SkillWording pins AC3.
func TestC0667SkillWording(t *testing.T) {
	t.Parallel()

	for _, rel := range []string{"z-nile/skills/zz-execute/SKILL.md", "z-nile/skills/zz-rules/SKILL.md"} {
		text := readRepoFile(t, rel)
		for _, want := range []string{
			"Escape: z-idea | z-design | zz-execute | host | none",
			"questions.md Q<n> (erred <phase>",
			"awaiting-approval",
			"awaiting-land",
		} {
			if !strings.Contains(text, want) {
				t.Errorf("%s lacks required wording %q", rel, want)
			}
		}
	}
}
