package c0083_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
)

func repoTop(t *testing.T) string {
	t.Helper()
	if top := os.Getenv("C0083_TOP"); top != "" {
		return top
	}
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "z-nile", "projects.toml")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatalf("could not locate repository root from %s", dir)
		}
		dir = parent
	}
}

var (
	builtZnOnce sync.Once
	builtZnPath string
	builtZnErr  error
)

func znBin(t *testing.T, top string) string {
	t.Helper()
	if bin := os.Getenv("ZN_GO_BIN"); bin != "" {
		return bin
	}
	goMod := filepath.Join(top, "z-nile", "go", "go.mod")
	if _, err := os.Stat(goMod); err == nil {
		builtZnOnce.Do(func() {
			tmpDir, err := os.MkdirTemp("", "c0083-zn-*")
			if err != nil {
				builtZnErr = err
				return
			}
			outBin := filepath.Join(tmpDir, "zn")
			cmd := exec.Command("go", "build", "-buildvcs=false", "-o", outBin, "./cmd/zn")
			cmd.Dir = filepath.Join(top, "z-nile", "go")
			if out, err := cmd.CombinedOutput(); err != nil {
				builtZnErr = &buildErr{msg: string(out), err: err}
				return
			}
			builtZnPath = outBin
		})
		if builtZnErr != nil {
			t.Fatalf("build ./cmd/zn: %v", builtZnErr)
		}
		return builtZnPath
	}
	return filepath.Join(top, "zn")
}

type buildErr struct {
	msg string
	err error
}

func (e *buildErr) Error() string { return e.err.Error() + ": " + e.msg }

func cleanFixtureEnv(extraEnv []string) []string {
	var env []string
	for _, kv := range os.Environ() {
		key, val, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		switch key {
		case "ZN_TOP", "GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "ZN_DISPATCH", "ZN_PUBLISH_BROKER", "ZN_SCRATCH_DIR":
			continue
		case "PATH":
			var kept []string
			for _, p := range filepath.SplitList(val) {
				if strings.HasSuffix(filepath.Clean(p), filepath.Join("z-nile", "bin")) {
					continue
				}
				kept = append(kept, p)
			}
			env = append(env, "PATH="+strings.Join(kept, string(os.PathListSeparator)))
		default:
			env = append(env, kv)
		}
	}
	env = append(env, "ZN_SCRATCH_DIR=")
	return append(env, extraEnv...)
}

func runCmd(t *testing.T, dir string, extraEnv []string, name string, args ...string) (int, string, string) {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = cleanFixtureEnv(extraEnv)
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	err := cmd.Run()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			t.Fatalf("exec %s %v: %v", name, args, err)
		}
	}
	return code, outBuf.String(), errBuf.String()
}

func nonEmptyLines(s string) []string {
	var out []string
	for _, line := range strings.Split(strings.TrimSpace(s), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			out = append(out, line)
		}
	}
	return out
}

func parseProjectsToml(t *testing.T, top string) []string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(top, "z-nile", "projects.toml"))
	if err != nil {
		t.Fatalf("read projects.toml: %v", err)
	}
	var names []string
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if rest, ok := strings.CutPrefix(line, "name = "); ok {
			names = append(names, strings.Trim(rest, `"`))
		}
	}
	if len(names) == 0 {
		t.Fatalf("no projects parsed from projects.toml")
	}
	return names
}

func writeFile(t *testing.T, path, content string, perm os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), perm); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func copyDir(t *testing.T, src, dst string) {
	t.Helper()
	entries, err := os.ReadDir(src)
	if err != nil {
		t.Fatalf("readdir %s: %v", src, err)
	}
	if err := os.MkdirAll(dst, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", dst, err)
	}
	for _, e := range entries {
		s := filepath.Join(src, e.Name())
		d := filepath.Join(dst, e.Name())
		if e.IsDir() {
			copyDir(t, s, d)
			continue
		}
		info, err := e.Info()
		if err != nil {
			t.Fatalf("stat %s: %v", s, err)
		}
		data, err := os.ReadFile(s)
		if err != nil {
			t.Fatalf("read %s: %v", s, err)
		}
		if err := os.WriteFile(d, data, info.Mode().Perm()); err != nil {
			t.Fatalf("write %s: %v", d, err)
		}
	}
}

func realGit(t *testing.T) string {
	t.Helper()
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if strings.HasSuffix(filepath.Clean(dir), filepath.Join("z-nile", "bin")) {
			continue
		}
		cand := filepath.Join(dir, "git")
		if info, err := os.Stat(cand); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
			return cand
		}
	}
	return "git"
}

func initGitFixture(t *testing.T, dir string) {
	t.Helper()
	gitBin := realGit(t)
	gitEnv := []string{
		"GIT_AUTHOR_NAME=c0083-test",
		"GIT_AUTHOR_EMAIL=c0083-test@example.invalid",
		"GIT_COMMITTER_NAME=c0083-test",
		"GIT_COMMITTER_EMAIL=c0083-test@example.invalid",
	}
	for _, args := range [][]string{
		{"init", "-b", "main"},
		{"config", "user.name", "c0083-test"},
		{"config", "user.email", "c0083-test@example.invalid"},
		{"add", "."},
		{"commit", "-q", "-m", "base"},
	} {
		code, out, errOut := runCmd(t, dir, gitEnv, gitBin, args...)
		if code != 0 {
			t.Fatalf("git %v failed (%d): %s %s", args, code, out, errOut)
		}
	}
}

func buildMinimalGateFixture(t *testing.T, top string, proofLog string) (string, string) {
	t.Helper()
	dir := t.TempDir()
	bin := znBin(t, top)

	writeFile(t, filepath.Join(dir, "z-nile", "projects.toml"),
		"[[project]]\nname = \"pickman\"\nroot = \".trackers/pickman\"\n\n"+
			"[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n\n"+
			"[[project]]\nname = \"arcade\"\nroot = \".trackers/arcade\"\n", 0o644)
	writeFile(t, filepath.Join(dir, ".luaurc"), "{}\n", 0o644)

	znWrapper := "#!/usr/bin/env bash\n"
	if proofLog != "" {
		znWrapper += "if [[ ${1:-} == proof-cache ]]; then printf '%s\\n' \"$*\" >> \"" + proofLog + "\"; fi\n"
	}
	znWrapper += "exec \"" + bin + "\" \"$@\"\n"
	writeFile(t, filepath.Join(dir, "zn"), znWrapper, 0o755)

	checkData, err := os.ReadFile(filepath.Join(top, "z-nile", "check.sh"))
	if err != nil {
		t.Fatalf("read check.sh: %v", err)
	}
	writeFile(t, filepath.Join(dir, "z-nile", "check.sh"), string(checkData), 0o755)
	copyDir(t, filepath.Join(top, "z-nile", "lib"), filepath.Join(dir, "z-nile", "lib"))

	// Seed minimal z-nile/go/cmd/zn + go.mod so tracker-only commits are allowed and go_checks is exercised.
	writeFile(t, filepath.Join(dir, "z-nile", "go", "go.mod"), "module znile\n\ngo 1.24\n", 0o644)
	writeFile(t, filepath.Join(dir, "z-nile", "go", "cmd", "zn", "main.go"), "package main\nfunc main() {}\n", 0o644)

	writeFile(t, filepath.Join(dir, "pickman", "src", "A.luau"), "--!strict\nreturn 1\n", 0o644)
	writeFile(t, filepath.Join(dir, "pickman", "tests", "unit", "a.spec.luau"), "--!strict\nreturn {}\n", 0o644)
	writeFile(t, filepath.Join(dir, "pickman", "tests", "unit", "a.watch.txt"), "pickman/src/A.luau\n", 0o644)
	writeFile(t, filepath.Join(dir, "arcade", "src", "B.luau"), "--!strict\nreturn 1\n", 0o644)
	writeFile(t, filepath.Join(dir, "arcade", "tests", "unit", "b.spec.luau"), "--!strict\nreturn {}\n", 0o644)
	writeFile(t, filepath.Join(dir, "arcade", "tests", "unit", "b.watch.txt"), "arcade/src/B.luau\n", 0o644)
	writeFile(t, filepath.Join(dir, "z-nile", "tests", "tooling", "z.spec.luau"), "--!strict\nreturn {}\n", 0o644)
	writeFile(t, filepath.Join(dir, "z-nile", "tests", "tooling", "z.watch.txt"), "z-nile/check.sh\n", 0o644)

	initGitFixture(t, dir)
	return dir, bin
}

// TestAC1_AffectedSuiteSelection verifies `zn affected --suite harness|game|all|changed`,
// including registry order, location-based mapping, real git `--base` reading, and exit-2 refusals.
func TestAC1_AffectedSuiteSelection(t *testing.T) {
	t.Parallel()
	top := repoTop(t)
	bin := znBin(t, top)
	regNames := parseProjectsToml(t, top)

	// 1. harness, game, all on the real registry
	code, outH, errH := runCmd(t, top, nil, bin, "affected", "--suite", "harness")
	if code != 0 {
		t.Fatalf("affected --suite harness failed (%d): %s", code, errH)
	}
	harness := nonEmptyLines(outH)

	code, outG, errG := runCmd(t, top, nil, bin, "affected", "--suite", "game")
	if code != 0 {
		t.Fatalf("affected --suite game failed (%d): %s", code, errG)
	}
	game := nonEmptyLines(outG)

	code, outA, errA := runCmd(t, top, nil, bin, "affected", "--suite", "all")
	if code != 0 {
		t.Fatalf("affected --suite all failed (%d): %s", code, errA)
	}
	all := nonEmptyLines(outA)

	if !slices.Equal(all, regNames) {
		t.Fatalf("--suite all = %v, want registry order %v", all, regNames)
	}
	if !slices.Contains(harness, "z-nile") {
		t.Fatalf("--suite harness = %v, must contain z-nile", harness)
	}
	if slices.Contains(game, "z-nile") {
		t.Fatalf("--suite game = %v, must not contain z-nile", game)
	}
	for _, g := range []string{"arcade", "pickman", "portal", "snake", "invaders", "asteroids", "artillery"} {
		if slices.Contains(regNames, g) && !slices.Contains(game, g) {
			t.Fatalf("--suite game = %v, missing game project %s", game, g)
		}
	}
	if len(harness)+len(game) != len(regNames) {
		t.Fatalf("harness (%v) + game (%v) do not partition registry (%v)", harness, game, regNames)
	}

	// 2. --suite changed with explicit paths (including root configs, hooks, workflows, and docs)
	cases := []struct {
		name  string
		paths []string
		want  []string
	}{
		{"game path", []string{"pickman/src/shared/Logic/Game/init.luau"}, game},
		{"tooling path", []string{"z-nile/check.sh"}, harness},
		{"root models", []string{".models.toml"}, harness},
		{"root zn", []string{"zn"}, harness},
		{"root luaurc", []string{".luaurc"}, harness},
		{"root selene", []string{"selene.toml"}, harness},
		{"root rokit", []string{"rokit.toml"}, harness},
		{"root stylua", []string{"stylua.toml"}, harness},
		{"root hook", []string{"scripts/hooks/pre-bash.sh"}, harness},
		{"root workflow", []string{".github/workflows/deploy.yml"}, harness},
		{"root license", []string{"LICENSE"}, harness},
		{"root notice", []string{"NOTICE"}, harness},
		{"root doc", []string{"AGENTS.md"}, harness},
		{"mixed", []string{"pickman/src/A.luau", "z-nile/check.sh"}, all},
		{"tracker doc", []string{".trackers/z-nile/issues/c0083/c0083.md"}, nil},
	}
	for _, tc := range cases {
		args := append([]string{"affected", "--suite", "changed"}, tc.paths...)
		code, out, errOut := runCmd(t, top, nil, bin, args...)
		if code != 0 {
			t.Fatalf("changed %s failed (%d): %s", tc.name, code, errOut)
		}
		got := nonEmptyLines(out)
		if !slices.Equal(got, tc.want) {
			t.Errorf("changed %s (%v) = %v, want %v", tc.name, tc.paths, got, tc.want)
		}
	}

	// 3. --suite changed without explicit paths reads git diff and honors --base
	fixDir, _ := buildMinimalGateFixture(t, top, "")
	gitBin := realGit(t)
	gitEnv := []string{
		"GIT_AUTHOR_NAME=c0083-test",
		"GIT_AUTHOR_EMAIL=c0083-test@example.invalid",
		"GIT_COMMITTER_NAME=c0083-test",
		"GIT_COMMITTER_EMAIL=c0083-test@example.invalid",
	}
	runCmd(t, fixDir, gitEnv, gitBin, "checkout", "-q", "-b", "work")
	writeFile(t, filepath.Join(fixDir, "pickman", "src", "A.luau"), "--!strict\nreturn 2\n", 0o644)
	runCmd(t, fixDir, gitEnv, gitBin, "add", "pickman/src/A.luau")
	runCmd(t, fixDir, gitEnv, gitBin, "commit", "-q", "-m", "edit pickman")

	code, out, errOut := runCmd(t, fixDir, nil, bin, "affected", "--suite", "changed")
	if code != 0 {
		t.Fatalf("fixture affected --suite changed failed (%d): %s", code, errOut)
	}
	if got := nonEmptyLines(out); !slices.Equal(got, []string{"pickman", "arcade"}) {
		t.Fatalf("fixture changed on work branch = %v, want [pickman arcade]", got)
	}

	code, out, errOut = runCmd(t, fixDir, nil, bin, "affected", "--suite", "changed", "--base", "work")
	if code != 0 {
		t.Fatalf("fixture affected --suite changed --base work failed (%d): %s", code, errOut)
	}
	if got := nonEmptyLines(out); len(got) != 0 {
		t.Fatalf("fixture changed --base work = %v, want empty", got)
	}

	// 4. Refusals exit 2
	for _, bad := range [][]string{
		{"affected", "--suite", "bogus"},
		{"affected", "--suite"},
	} {
		code, _, _ := runCmd(t, top, nil, bin, bad...)
		if code != 2 {
			t.Errorf("%v exited %d, want 2", bad, code)
		}
	}
}

// TestAC2_GateSuiteModesAndRefusals verifies `z-nile/check.sh --suite` across all modes
// (--full, --affected, --static, --plan), root configs, tracker-only changes, clean trees,
// proof_cache_active bypass, --suite all equivalence, and exit-2 refusals.
func TestAC2_GateSuiteModesAndRefusals(t *testing.T) {
	t.Parallel()
	top := repoTop(t)
	proofLog := filepath.Join(t.TempDir(), "proof-cache.log")
	fixDir, bin := buildMinimalGateFixture(t, top, proofLog)
	env := []string{
		"ZN_MEASURED=1",
		"ZN_GO_BIN=" + bin,
		"ZN_PROOF_CACHE=off",
		"ZN_STATIC_CACHE=off",
	}
	gitBin := realGit(t)
	gitEnv := []string{
		"GIT_AUTHOR_NAME=c0083-test",
		"GIT_AUTHOR_EMAIL=c0083-test@example.invalid",
		"GIT_COMMITTER_NAME=c0083-test",
		"GIT_COMMITTER_EMAIL=c0083-test@example.invalid",
	}

	// 1. Refusals exit 2 before any tool runs
	for _, args := range [][]string{
		{"z-nile/check.sh", "--plan", "--suite", "bogus"},
		{"z-nile/check.sh", "--plan", "--suite"},
		{"z-nile/check.sh", "--plan", "--suite", "game", "--project", "pickman"},
		{"z-nile/check.sh", "--plan", "--suite", "all", "--project", "pickman"},
		{"z-nile/check.sh", "--plan", "--suite", "game", "--slow"},
		{"z-nile/check.sh", "--plan", "--suite", "all", "--slow"},
	} {
		code, _, _ := runCmd(t, fixDir, env, "bash", args...)
		if code != 2 {
			t.Errorf("%v exited %d, want 2", args, code)
		}
	}

	// 2. --suite game and --suite harness narrow --plan in --full, --affected, and --static
	for _, mode := range []string{"--full", "--affected", "--static"} {
		code, outG, errG := runCmd(t, fixDir, env, "bash", "z-nile/check.sh", "--plan", mode, "--suite", "game")
		if code != 0 {
			t.Fatalf("--plan %s --suite game failed (%d): %s", mode, code, errG)
		}
		if !strings.Contains(outG, "specs: pickman, from pickman") || !strings.Contains(outG, "specs: arcade, from arcade") || strings.Contains(outG, "specs: z-nile,") {
			t.Fatalf("--plan %s --suite game unexpected:\n%s", mode, outG)
		}
		if strings.Contains(outG, "go test:") {
			t.Fatalf("--plan %s --suite game must not plan go test:\n%s", mode, outG)
		}

		code, outH, errH := runCmd(t, fixDir, env, "bash", "z-nile/check.sh", "--plan", mode, "--suite", "harness")
		if code != 0 {
			t.Fatalf("--plan %s --suite harness failed (%d): %s", mode, code, errH)
		}
		if !strings.Contains(outH, "specs: z-nile, from z-nile") || strings.Contains(outH, "specs: pickman,") || strings.Contains(outH, "specs: arcade,") {
			t.Fatalf("--plan %s --suite harness unexpected:\n%s", mode, outH)
		}
	}

	// 3. Branch with game change: --full --suite changed narrows to game; --base work prints no project changed;
	//    bare clean-tree --affected prints no project changed; --suite all and --affected/--static --suite changed match bare.
	runCmd(t, fixDir, gitEnv, gitBin, "checkout", "-q", "-b", "work")
	writeFile(t, filepath.Join(fixDir, "pickman", "src", "A.luau"), "--!strict\nreturn 2\n", 0o644)
	runCmd(t, fixDir, gitEnv, gitBin, "add", "pickman/src/A.luau")
	runCmd(t, fixDir, gitEnv, gitBin, "commit", "-q", "-m", "edit pickman")

	code, outFC, errFC := runCmd(t, fixDir, env, "bash", "z-nile/check.sh", "--plan", "--full", "--suite", "changed")
	if code != 0 {
		t.Fatalf("--plan --full --suite changed failed (%d): %s", code, errFC)
	}
	if !strings.Contains(outFC, "specs: pickman,") || !strings.Contains(outFC, "specs: arcade,") || strings.Contains(outFC, "specs: z-nile,") {
		t.Fatalf("--plan --full --suite changed on game change unexpected:\n%s", outFC)
	}

	code, outEmpty, errEmpty := runCmd(t, fixDir, env, "bash", "z-nile/check.sh", "--plan", "--full", "--suite", "changed", "--base", "work")
	if code != 0 {
		t.Fatalf("--plan --full --suite changed --base work failed (%d): %s", code, errEmpty)
	}
	if !strings.Contains(outEmpty, "no project changed") || strings.Contains(outEmpty, "specs:") {
		t.Fatalf("--plan --full --suite changed --base work unexpected:\n%s", outEmpty)
	}

	code, outBareClean, errBareClean := runCmd(t, fixDir, env, "bash", "z-nile/check.sh", "--plan", "--affected", "--base", "work")
	if code != 0 {
		t.Fatalf("bare --plan --affected --base work failed (%d): %s", code, errBareClean)
	}
	if !strings.Contains(outBareClean, "no project changed") || strings.Contains(outBareClean, "specs:") {
		t.Fatalf("bare --plan --affected --base work must print no project changed:\n%s", outBareClean)
	}

	for _, mode := range []string{"--full", "--affected", "--static"} {
		c1, bare, e1 := runCmd(t, fixDir, env, "bash", "z-nile/check.sh", "--plan", mode)
		c2, withAll, e2 := runCmd(t, fixDir, env, "bash", "z-nile/check.sh", "--plan", mode, "--suite", "all")
		if c1 != 0 || c2 != 0 {
			t.Fatalf("mode %s failed: bare=(%d %s) all=(%d %s)", mode, c1, e1, c2, e2)
		}
		if bare != withAll {
			t.Errorf("mode %s: --suite all differs from bare gate:\nbare:\n%s\nall:\n%s", mode, bare, withAll)
		}
	}

	for _, mode := range []string{"--affected", "--static"} {
		c1, bareM, e1 := runCmd(t, fixDir, env, "bash", "z-nile/check.sh", "--plan", mode)
		c2, chgM, e2 := runCmd(t, fixDir, env, "bash", "z-nile/check.sh", "--plan", mode, "--suite", "changed")
		if c1 != 0 || c2 != 0 || bareM != chgM {
			t.Errorf("%s --suite changed differs from bare: (%d %s) vs (%d %s)", mode, c1, e1, c2, e2)
		}
	}

	// 4. proof_cache_active bypass: bare --plan --affected queries proof-cache, while --suite game|harness bypasses it.
	envCacheOn := []string{
		"ZN_MEASURED=1",
		"ZN_GO_BIN=" + bin,
		"ZN_PROOF_CACHE=on",
		"ZN_STATIC_CACHE=off",
	}
	_ = os.Remove(proofLog)
	code, _, errOut := runCmd(t, fixDir, envCacheOn, "bash", "z-nile/check.sh", "--plan", "--affected")
	if code != 0 {
		t.Fatalf("bare --plan --affected with proof cache on failed (%d): %s", code, errOut)
	}
	logBytes, _ := os.ReadFile(proofLog)
	if !strings.Contains(string(logBytes), "proof-cache check-gate") {
		t.Fatalf("expected bare --plan --affected to query proof-cache check-gate, log=%q", string(logBytes))
	}
	for _, s := range []string{"game", "harness"} {
		_ = os.Remove(proofLog)
		code, _, errOut = runCmd(t, fixDir, envCacheOn, "bash", "z-nile/check.sh", "--plan", "--affected", "--suite", s)
		if code != 0 {
			t.Fatalf("--plan --affected --suite %s with proof cache on failed (%d): %s", s, code, errOut)
		}
		logBytes, _ = os.ReadFile(proofLog)
		if strings.Contains(string(logBytes), "proof-cache") {
			t.Errorf("--plan --affected --suite %s must bypass proof_cache_active, but logged: %q", s, string(logBytes))
		}
	}

	// 5. Root config (.luaurc) under --full --suite changed: static stages cover all projects, specs only z-nile.
	runCmd(t, fixDir, gitEnv, gitBin, "checkout", "-q", "-b", "rootcfg", "main")
	writeFile(t, filepath.Join(fixDir, ".luaurc"), "{\"aliases\":{}}\n", 0o644)
	runCmd(t, fixDir, gitEnv, gitBin, "add", ".luaurc")
	runCmd(t, fixDir, gitEnv, gitBin, "commit", "-q", "-m", "edit root luaurc")

	code, outRoot, errRoot := runCmd(t, fixDir, env, "bash", "z-nile/check.sh", "--plan", "--full", "--suite", "changed")
	if code != 0 {
		t.Fatalf("--plan --full --suite changed on .luaurc failed (%d): %s", code, errRoot)
	}
	if !strings.Contains(outRoot, "specs: z-nile,") || strings.Contains(outRoot, "specs: pickman,") || strings.Contains(outRoot, "specs: arcade,") {
		t.Fatalf(".luaurc --full --suite changed specs unexpected:\n%s", outRoot)
	}
	if !strings.Contains(outRoot, "pickman") {
		t.Fatalf(".luaurc --full --suite changed must keep pickman in static stages:\n%s", outRoot)
	}

	// 6. Tracker-only change under --full --suite changed runs zero specs and zero go test.
	runCmd(t, fixDir, gitEnv, gitBin, "checkout", "-q", "-b", "trackeronly", "main")
	writeFile(t, filepath.Join(fixDir, ".trackers", "z-nile", "issues", "c0001", "c0001.md"), "---\nid: c0001\n---\n", 0o644)
	runCmd(t, fixDir, gitEnv, gitBin, "add", ".trackers/z-nile/issues/c0001/c0001.md")
	runCmd(t, fixDir, gitEnv, gitBin, "commit", "-q", "-m", "tracker only")

	code, outTrk, errTrk := runCmd(t, fixDir, env, "bash", "z-nile/check.sh", "--plan", "--full", "--suite", "changed")
	if code != 0 {
		t.Fatalf("--plan --full --suite changed on tracker-only branch failed (%d): %s", code, errTrk)
	}
	if strings.Contains(outTrk, "specs:") || strings.Contains(outTrk, "go test:") {
		t.Fatalf("tracker-only --full --suite changed must plan zero specs and zero go test:\n%s", outTrk)
	}
}

// TestAC3_WatchCheckRefusesCrossings verifies `zn watch-check` fails when a watch file names a path
// from another suite (naming spec/watch and path), and passes on the real tree.
func TestAC3_WatchCheckRefusesCrossings(t *testing.T) {
	t.Parallel()
	top := repoTop(t)
	bin := znBin(t, top)

	// Real tree must pass watch-check cleanly.
	code, out, errOut := runCmd(t, top, nil, bin, "watch-check")
	if code != 0 {
		t.Fatalf("real tree watch-check failed (%d): %s %s", code, out, errOut)
	}

	// Fixture with a game spec watching a z-nile path must fail watch-check naming both.
	fixDir, _ := buildMinimalGateFixture(t, top, "")
	writeFile(t, filepath.Join(fixDir, "pickman", "tests", "unit", "a.watch.txt"), "pickman/src/A.luau\nz-nile/check.sh\n", 0o644)

	code, out, errOut = runCmd(t, fixDir, nil, bin, "watch-check")
	if code == 0 {
		t.Fatalf("watch-check passed despite suite crossing in pickman/tests/unit/a.watch.txt")
	}
	combined := out + "\n" + errOut
	if !strings.Contains(combined, "pickman/tests/unit/a.spec.luau") || !strings.Contains(combined, "z-nile/check.sh") {
		t.Fatalf("watch-check refusal did not name spec and crossing path:\n%s", combined)
	}

	// Fixture with a tooling spec watching a game path must also fail watch-check naming both.
	fixDir2, _ := buildMinimalGateFixture(t, top, "")
	writeFile(t, filepath.Join(fixDir2, "z-nile", "tests", "tooling", "z.watch.txt"), "pickman/src/A.luau\nz-nile/check.sh\n", 0o644)

	code, out, errOut = runCmd(t, fixDir2, nil, bin, "watch-check")
	if code == 0 {
		t.Fatalf("watch-check passed despite suite crossing in z-nile/tests/tooling/z.watch.txt")
	}
	combined = out + "\n" + errOut
	if !strings.Contains(combined, "z-nile/tests/tooling/z.spec.luau") || !strings.Contains(combined, "pickman/src/A.luau") {
		t.Fatalf("watch-check refusal did not name tooling spec and crossing path:\n%s", combined)
	}
}

// TestAC4_RealTreeSuiteIsolation verifies that on the real tree a game change selects zero tooling specs
// and a tooling/root change selects zero game specs.
func TestAC4_RealTreeSuiteIsolation(t *testing.T) {
	t.Parallel()
	top := repoTop(t)
	bin := znBin(t, top)

	gamePaths := []string{
		"pickman/src/shared/Logic/Game/init.luau",
		"pickman/default.project.json",
		"artillery/default.project.json",
	}
	for _, p := range gamePaths {
		code, out, errOut := runCmd(t, top, nil, bin, "affected", p)
		if code != 0 {
			t.Fatalf("affected %s failed (%d): %s", p, code, errOut)
		}
		for _, spec := range nonEmptyLines(out) {
			if strings.HasPrefix(spec, "z-nile/") {
				t.Errorf("game path %s selected tooling spec %s", p, spec)
			}
		}
	}

	toolingPaths := []string{
		"z-nile/go/cmd/zn/main.go",
		"z-nile/check.sh",
		"zn",
		".luaurc",
		"selene.toml",
		".models.toml",
	}
	for _, p := range toolingPaths {
		code, out, errOut := runCmd(t, top, nil, bin, "affected", p)
		if code != 0 {
			t.Fatalf("affected %s failed (%d): %s", p, code, errOut)
		}
		for _, spec := range nonEmptyLines(out) {
			if !strings.HasPrefix(spec, "z-nile/") {
				t.Errorf("tooling/root path %s selected non-tooling spec %s", p, spec)
			}
		}
	}
}

// TestAC6_DocsSuitesAndMergeFull verifies zz-test documents --suite, ## Suites, the watch-check crossing rule,
// and when both suites run, while zz-rules keeps Merging's clean-clone gate as bare --full.
func TestAC6_DocsSuitesAndMergeFull(t *testing.T) {
	t.Parallel()
	top := repoTop(t)

	zzTestRaw, err := os.ReadFile(filepath.Join(top, "z-nile", "skills", "zz-test", "SKILL.md"))
	if err != nil {
		t.Fatalf("read zz-test/SKILL.md: %v", err)
	}
	zzTest := string(zzTestRaw)
	for _, needle := range []string{"--suite", "## Suites", "harness", "game", "watch-check", "When both suites run"} {
		if !strings.Contains(zzTest, needle) {
			t.Errorf("zz-test/SKILL.md missing %q", needle)
		}
	}

	zzRulesRaw, err := os.ReadFile(filepath.Join(top, "z-nile", "skills", "zz-rules", "SKILL.md"))
	if err != nil {
		t.Fatalf("read zz-rules/SKILL.md: %v", err)
	}
	zzRules := string(zzRulesRaw)
	if !strings.Contains(zzRules, "z-nile/check.sh --full") {
		t.Errorf("zz-rules/SKILL.md must keep bare z-nile/check.sh --full for game PR merges")
	}
	if strings.Contains(zzRules, "--full --suite changed") {
		t.Errorf("zz-rules/SKILL.md must not narrow Merging to --full --suite changed (owner ruling 2026-12-28)")
	}
}
