package c0372_test

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

var (
	builtOnce   sync.Once
	builtBin    string
	builtBinDir string
	builtErr    error
)

func TestMain(m *testing.M) {
	code := m.Run()
	if builtBinDir != "" {
		_ = os.RemoveAll(builtBinDir)
	}
	os.Exit(code)
}

func repoTop(t *testing.T) string {
	t.Helper()
	if top := os.Getenv("C0372_TOP"); top != "" {
		return top
	}
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "AGENTS.md")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatalf("could not locate repository root containing AGENTS.md from %s", dir)
		}
		dir = parent
	}
}

func readFile(t *testing.T, top, rel string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(top, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return string(data)
}

func realGit(t *testing.T) string {
	t.Helper()
	if g := os.Getenv("ZN_REAL_GIT"); g != "" {
		return g
	}
	g, err := exec.LookPath("git")
	if err != nil {
		t.Fatalf("LookPath(git): %v", err)
	}
	return g
}

func znBin(t *testing.T, top string) string {
	t.Helper()
	if b := os.Getenv("C0372_BIN"); b != "" {
		return b
	}
	builtOnce.Do(func() {
		dir, err := os.MkdirTemp("", "c0372-zn-*")
		if err != nil {
			builtErr = fmt.Errorf("MkdirTemp: %w", err)
			return
		}
		builtBinDir = dir
		bin := filepath.Join(dir, "zn")
		cmd := exec.Command("go", "build", "-buildvcs=false", "-o", bin, "./cmd/zn")
		cmd.Dir = filepath.Join(top, "z-nile", "go")
		cmd.Env = append(os.Environ(), "GOTELEMETRY=off")
		if out, err := cmd.CombinedOutput(); err != nil {
			builtErr = fmt.Errorf("go build ./cmd/zn failed: %w\n%s", err, out)
			return
		}
		builtBin = bin
	})
	if builtErr != nil {
		t.Fatal(builtErr)
	}
	return builtBin
}

func runCmd(t *testing.T, dir string, env []string, name string, args ...string) (int, string, string) {
	t.Helper()
	cmd := exec.Command(name, args...)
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
			t.Fatalf("%s %v failed to start: %v", name, args, err)
		}
	}
	return code, stdout.String(), stderr.String()
}

func cleanEnv(t *testing.T, extra ...string) []string {
	t.Helper()
	drop := map[string]bool{
		"ZN_DISPATCH":       true,
		"ZN_HEADLESS":       true,
		"ZN_PUBLISH_BROKER": true,
		"ZN_PUBLISH_TOKEN":  true,
		"ZN_AGENT_GH_TOKEN": true,
		"ZN_REAL_GIT":       true,
		"ZN_REAL_GH":        true,
		"ZN_TOP":            true,
		"ZN_CALLER_CWD":     true,
		"ZN_LAUNCHER_TOP":   true,
	}
	var env []string
	for _, kv := range os.Environ() {
		k, v, ok := strings.Cut(kv, "=")
		if !ok || drop[k] {
			continue
		}
		if k == "PATH" {
			var kept []string
			for _, p := range filepath.SplitList(v) {
				if strings.HasSuffix(filepath.ToSlash(p), "/z-nile/bin") {
					continue
				}
				kept = append(kept, p)
			}
			v = strings.Join(kept, string(os.PathListSeparator))
		}
		env = append(env, k+"="+v)
	}
	return append(env, extra...)
}

func draftDoc(id, slug, body string) string {
	return strings.Join([]string{
		"---",
		"id: " + id,
		"type: chore",
		"title: Capture " + id,
		"slug: " + slug,
		"raft: ",
		"depends_on: []",
		"emergent: false",
		"risk: easy",
		"design: draft",
		"idea: challenged",
		"created: 2026-12-21",
		"status: new-alpha-beta-gamma",
		"---",
		"",
		"# " + id + ": Capture " + id,
		"",
		"## Problem",
		body,
		"",
		"## Non-goals",
		"None.",
		"",
		"## Solution",
		"Verify publish and land alias.",
		"",
		"## Steelman",
		"Premise: none found.",
		"",
	}, "\n")
}

func setupCaptureFixture(t *testing.T, top string) (mainDir, originDir string, baseEnv []string) {
	t.Helper()
	git := realGit(t)
	root := t.TempDir()
	originDir = filepath.Join(root, "origin.git")
	mainDir = filepath.Join(root, "main")
	home := filepath.Join(root, "home")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	baseEnv = cleanEnv(t,
		"HOME="+home,
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=Test",
		"GIT_COMMITTER_NAME=Test",
		"GIT_AUTHOR_EMAIL=test@example.invalid",
		"GIT_COMMITTER_EMAIL=test@example.invalid",
		"ZN_LIVE=off",
		"PICKMAN_WATCH_NET=off",
		"PICKMAN_LAND_GATE=true",
	)
	if code, _, errOut := runCmd(t, root, baseEnv, git, "init", "--bare", "-q", "-b", "main", originDir); code != 0 {
		t.Fatalf("git init bare: %s", errOut)
	}
	if code, _, errOut := runCmd(t, root, baseEnv, git, "clone", "-q", originDir, mainDir); code != 0 {
		t.Fatalf("git clone: %s", errOut)
	}
	// Copy real z-nile/lib/fence.sh so stateutil.Guarded runs normally (returns unguarded for this throwaway repo).
	fenceSrc := filepath.Join(top, "z-nile", "lib", "fence.sh")
	fenceData, err := os.ReadFile(fenceSrc)
	if err != nil {
		t.Fatalf("read fence.sh from %s: %v", fenceSrc, err)
	}
	files := map[string]struct {
		body string
		mode os.FileMode
	}{
		"z-nile/projects.toml":                   {"[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n", 0o644},
		"z-nile/lib/fence.sh":                    {string(fenceData), 0o755},
		".trackers/next":                         {"issue 12 alpha-beta-gamma\nraft 1 delta-epsilon-zeta\n", 0o644},
		".trackers/z-nile/issues/.gitkeep":       {"", 0o644},
		".trackers/z-nile/rafts/.gitkeep":        {"", 0o644},
		".trackers/z-nile/issues/c0010/c0010.md": {draftDoc("c0010", "alpha", "Initial stub."), 0o644},
		".trackers/z-nile/issues/c0010/check.sh": {"#!/usr/bin/env bash\nexit 0\n", 0o755},
		".trackers/z-nile/issues/c0011/c0011.md": {draftDoc("c0011", "beta", "Initial stub."), 0o644},
		".trackers/z-nile/issues/c0011/check.sh": {"#!/usr/bin/env bash\nexit 0\n", 0o755},
	}
	for rel, entry := range files {
		full := filepath.Join(mainDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(entry.body), entry.mode); err != nil {
			t.Fatal(err)
		}
	}
	if code, _, errOut := runCmd(t, mainDir, baseEnv, git, "add", "-A"); code != 0 {
		t.Fatalf("git add: %s", errOut)
	}
	if code, _, errOut := runCmd(t, mainDir, baseEnv, git, "commit", "-q", "-m", "seed"); code != 0 {
		t.Fatalf("git commit: %s", errOut)
	}
	if code, _, errOut := runCmd(t, mainDir, baseEnv, git, "push", "-q", "-u", "origin", "main"); code != 0 {
		t.Fatalf("git push: %s", errOut)
	}
	return mainDir, originDir, baseEnv
}

func addCaptureWorktree(t *testing.T, mainDir, slug, id string, baseEnv []string) string {
	t.Helper()
	git := realGit(t)
	wt := filepath.Join(mainDir, ".worktree", "capture-"+slug)
	if code, _, errOut := runCmd(t, mainDir, baseEnv, git, "worktree", "add", "-q", "-b", "capture-"+slug, wt, "origin/main"); code != 0 {
		t.Fatalf("git worktree add: %s", errOut)
	}
	// Modify only the already-seeded draft issue document (status M) to satisfy CaptureScope.
	docPath := filepath.Join(wt, ".trackers", "z-nile", "issues", id, id+".md")
	if err := os.WriteFile(docPath, []byte(draftDoc(id, slug, "Updated capture problem.")), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, errOut := runCmd(t, wt, baseEnv, git, "add", "-A"); code != 0 {
		t.Fatalf("git add in wt: %s", errOut)
	}
	if code, _, errOut := runCmd(t, wt, baseEnv, git, "commit", "-q", "-m", "tracker: new "+id+" "+slug); code != 0 {
		t.Fatalf("git commit in wt: %s", errOut)
	}
	return wt
}

func extractSection(t *testing.T, text, heading string) string {
	t.Helper()
	needle := "\n" + heading + "\n"
	idx := strings.Index(text, needle)
	if idx < 0 {
		t.Fatalf("missing heading %q", heading)
	}
	rest := text[idx+len(needle):]
	if end := strings.Index(rest, "\n## "); end >= 0 {
		rest = rest[:end]
	}
	return rest
}

func TestC0372AC1_ZzRulesDefinitions(t *testing.T) {
	t.Parallel()
	top := repoTop(t)
	rules := readFile(t, top, "z-nile/skills/zz-rules/SKILL.md")

	if strings.Contains(rules, "Landing a change") {
		t.Errorf("zz-rules/SKILL.md still contains 'Landing a change'")
	}
	if !strings.Contains(rules, "\n## Merging\n") {
		t.Errorf("zz-rules/SKILL.md must keep '## Merging' distinct from '## Merging a change'")
	}
	sec := extractSection(t, rules, "## Merging a change")
	lower := strings.ToLower(sec)
	if !strings.Contains(lower, "land") || !strings.Contains(lower, "./zn done") || !strings.Contains(lower, "final merge") {
		t.Errorf("## Merging a change must define 'land' as the final merge of a raft's implementation (./zn done)")
	}
	if !strings.Contains(lower, "merge") || !strings.Contains(lower, "every other merge") {
		t.Errorf("## Merging a change must define 'merge' as every other merge to main")
	}
}

func TestC0372AC2_DocsAndSkillsTerminology(t *testing.T) {
	t.Parallel()
	top := repoTop(t)

	docFiles := []string{
		"AGENTS.md",
		"SETUP.md",
		"z-nile/README.md",
		"z-nile/check.sh",
		"z-nile/templates/issue/doc.md",
	}
	skillPaths, err := filepath.Glob(filepath.Join(top, "z-nile", "skills", "*", "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	if len(skillPaths) == 0 {
		t.Fatalf("no SKILL.md files found under %s/z-nile/skills", top)
	}
	for _, p := range skillPaths {
		rel, err := filepath.Rel(top, p)
		if err != nil {
			t.Fatal(err)
		}
		docFiles = append(docFiles, filepath.ToSlash(rel))
	}

	for _, rel := range docFiles {
		text := readFile(t, top, rel)
		if strings.Contains(text, "Landing a change") {
			t.Errorf("%s still references 'Landing a change'", rel)
		}
		for i, line := range strings.Split(text, "\n") {
			if strings.Contains(line, "./zn land") && !strings.Contains(strings.ToLower(line), "alias") {
				t.Errorf("%s:%d references './zn land' without noting it as an alias: %s", rel, i+1, strings.TrimSpace(line))
			}
		}
	}

	// Representative non-done "land" phrases must be updated; implementation-merge "land" wording must stay.
	banned := map[string][]string{
		"AGENTS.md":                       {"lands by pull request", "a capture lands with"},
		"SETUP.md":                        {"land it on `origin/main`"},
		"z-nile/README.md":                {"tracker state landed on `main`", "the issue lands on `main`"},
		"z-nile/templates/issue/doc.md":   {"before a capture whose risk is not easy lands"},
		"z-nile/skills/z-idea/SKILL.md":   {"6. **Land it.**"},
		"z-nile/skills/z-raft/SKILL.md":   {"5. Prepare and land"},
		"z-nile/skills/zz-rules/SKILL.md": {"A capture lands with"},
		"z-nile/app/live.js":              {"every landing"},
	}
	for rel, phrases := range banned {
		text := readFile(t, top, rel)
		for _, p := range phrases {
			if strings.Contains(text, p) {
				t.Errorf("%s still contains stale non-done phrase %q", rel, p)
			}
		}
	}

	agents := readFile(t, top, "AGENTS.md")
	for _, want := range []string{"./zn publish", "Merging a change", "nothing unapproved lands"} {
		if !strings.Contains(agents, want) {
			t.Errorf("AGENTS.md missing required phrase %q", want)
		}
	}
}

func TestC0372AC3_CliUsageAndAlias(t *testing.T) {
	t.Parallel()
	top := repoTop(t)
	bin := znBin(t, top)
	env := cleanEnv(t, "ZN_LAUNCHER_TOP="+top, "ZN_CALLER_CWD="+top, "ZN_LIVE=off")

	_, helpOut, helpErr := runCmd(t, top, env, bin, "--help")
	usage := helpOut + helpErr
	if !strings.Contains(usage, "publish") {
		t.Errorf("zn --help missing 'publish' command:\n%s", usage)
	}
	if !strings.Contains(strings.ToLower(usage), "alias") || !strings.Contains(usage, "land") {
		t.Errorf("zn --help must list 'land' as an alias pointing to 'publish':\n%s", usage)
	}
	if strings.Contains(usage, "landed by the branch's pull request") {
		t.Errorf("zn --help close --carry still says 'landed by the branch's pull request'")
	}
	if !strings.Contains(usage, "done <R-id>") || !strings.Contains(usage, "land the stack") {
		t.Errorf("zn --help done must keep 'land the stack'")
	}

	pubCode, _, pubErr := runCmd(t, top, env, bin, "publish")
	if pubCode != 1 || !strings.Contains(pubErr, "publish is for capture worktrees") {
		t.Errorf("zn publish outside capture worktree: exit=%d stderr=%q", pubCode, pubErr)
	}
	aliasCode, _, aliasErr := runCmd(t, top, env, bin, "land")
	if aliasCode != 1 {
		t.Errorf("zn land alias outside capture worktree: exit=%d stderr=%q", aliasCode, aliasErr)
	}
	if !strings.Contains(aliasErr, "publish") || !strings.Contains(aliasErr, "publish is for capture worktrees") {
		t.Errorf("zn land alias stderr must name 'publish' and delegate to publish: %q", aliasErr)
	}
}

func TestC0372AC4_CapturePublishAndLegacyAlias(t *testing.T) {
	t.Parallel()
	top := repoTop(t)
	bin := znBin(t, top)
	mainDir, _, baseEnv := setupCaptureFixture(t, top)

	wt1 := addCaptureWorktree(t, mainDir, "alpha", "c0010", baseEnv)
	env1 := append(append([]string(nil), baseEnv...), "ZN_LAUNCHER_TOP="+wt1, "ZN_CALLER_CWD="+wt1)
	code1, out1, err1 := runCmd(t, wt1, env1, bin, "publish")
	if code1 != 0 || !strings.Contains(out1, "merged ") || !strings.Contains(out1, " on main") || strings.Contains(out1, "landed ") {
		t.Fatalf("zn publish capture failed: exit=%d stdout=%q stderr=%q", code1, out1, err1)
	}

	wt2 := addCaptureWorktree(t, mainDir, "beta", "c0011", baseEnv)
	env2 := append(append([]string(nil), baseEnv...), "ZN_LAUNCHER_TOP="+wt2, "ZN_CALLER_CWD="+wt2)
	code2, out2, err2 := runCmd(t, wt2, env2, bin, "land")
	if code2 != 0 || !strings.Contains(out2, "merged ") || !strings.Contains(out2, " on main") || !strings.Contains(err2, "./zn publish") {
		t.Fatalf("zn land alias capture failed: exit=%d stdout=%q stderr=%q", code2, out2, err2)
	}

	envMain := append(append([]string(nil), baseEnv...), "ZN_LAUNCHER_TOP="+mainDir, "ZN_CALLER_CWD="+mainDir)
	code3, _, err3 := runCmd(t, mainDir, envMain, bin, "publish", "--capture", "c0012")
	if code3 != 1 || !strings.Contains(err3, "no stage to publish") || strings.Contains(err3, "no stage to land") {
		t.Fatalf("zn publish --capture missing stage: exit=%d stderr=%q", code3, err3)
	}
}

func TestC0372AC5_GoldenParity(t *testing.T) {
	t.Parallel()
	top := repoTop(t)

	owned := []string{
		"golden-land__a-design.txt",
		"golden-land__behind.txt",
		"golden-land__capture.txt",
		"golden-land__message.txt",
		"golden-land__red-gate.txt",
		"golden-land__refused.txt",
		"golden-dispatch__chain-design.txt",
		"golden-dispatch__design-step.txt",
		"golden-dispatch__new.txt",
		"golden-dispatch__new-in-a-project.txt",
	}
	for _, name := range owned {
		want := readFile(t, top, filepath.ToSlash(filepath.Join("z-nile", "go", "internal", "porttest", "testdata", "port", name)))
		got := readFile(t, top, filepath.ToSlash(filepath.Join("z-nile", "tests", "acceptance", "c0594", name)))
		if want != got {
			t.Errorf("golden mismatch for %s between porttest/testdata/port and tests/acceptance/c0594", name)
		}
	}

	capGolden := readFile(t, top, "z-nile/tests/acceptance/c0594/golden-land__capture.txt")
	if !strings.Contains(capGolden, "merged <SHA> on main") || strings.Contains(capGolden, "landed <SHA> on main") {
		t.Errorf("golden-land__capture.txt must expect 'merged <SHA> on main':\n%s", capGolden)
	}
	designGolden := readFile(t, top, "z-nile/tests/acceptance/c0594/golden-dispatch__design-step.txt")
	if !strings.Contains(designGolden, "./zn publish --prep") || strings.Contains(designGolden, "./zn land --prep") {
		t.Errorf("golden-dispatch__design-step.txt must expect './zn publish --prep':\n%s", designGolden)
	}
}
