package c0691_acceptance_test

// Black-box acceptance tests for c0691 (Rename pickman env vars to ZN_*).
// Standard library only. One top-level TestC0691ACn_ function per Checked
// acceptance criterion covered by this file (AC1, AC2).
// All mutating commands run inside throwaway temp directories committing only as @example.invalid.

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"
)

const cmdTimeout = 60 * time.Second

// Dynamic prefix construction so this test file neither matches its own scan
// nor embeds legacy fence literals directly.
var (
	oldPrefix      = "PICK" + "MAN_"
	oldTestFence   = oldPrefix + "TEST_FENCE"
	oldFencePre    = oldPrefix + "FENCE_"
	newFenceSpecs  = "ZN_" + "FENCE_SPECS"
	newTestFence   = "ZN_" + "TEST_FENCE"
	newFencePre    = "ZN_" + "FENCE_"
	oldTokRe       = regexp.MustCompile(oldPrefix + `[A-Z0-9_]*`)
	splitLegacyRe1 = regexp.MustCompile(`"PICK` + `MAN_"\s*[+.]+`)
	splitLegacyRe2 = regexp.MustCompile(`"PICK` + `MAN"\s*\.\.\s*"_FENCE_"`)
)

func repoRoot(t *testing.T) string {
	t.Helper()
	if top := strings.TrimSpace(os.Getenv("C0691_TOP")); top != "" {
		return top
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatalf("git rev-parse --show-toplevel: %v", err)
	}
	return strings.TrimSpace(string(out))
}

func fixtureTempDir(t *testing.T, top, prefix string) string {
	t.Helper()
	cacheDir := filepath.Join(top, "z-nile", ".cache")
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", cacheDir, err)
	}
	dir, err := os.MkdirTemp(cacheDir, prefix+"-*")
	if err != nil {
		t.Fatalf("mkdirtemp in %s: %v", cacheDir, err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return dir
}

func resolveZnBin(t *testing.T, top string) string {
	t.Helper()
	if v := strings.TrimSpace(os.Getenv("C0691_ZN")); v != "" {
		if st, err := os.Stat(v); err != nil || st.IsDir() {
			t.Fatalf("C0691_ZN points to missing binary: %s", v)
		}
		return v
	}
	binDir := fixtureTempDir(t, top, "c0691-zn")
	outBin := filepath.Join(binDir, "zn")
	goDir := filepath.Join(top, "z-nile", "go")
	buildEnv := mergeEnv(cleanGitEnv(os.Environ()), map[string]string{
		"TMPDIR":      binDir,
		"GOTMPDIR":    binDir,
		"GOTELEMETRY": "off",
		"GOTOOLCHAIN": "local",
		"GOFLAGS":     "-buildvcs=false",
	})
	code, out, errOut := runCmd(goDir, buildEnv, "", "go", "build", "-o", outBin, "./cmd/zn")
	if code != 0 {
		t.Fatalf("go build ./cmd/zn in %s failed (exit %d):\n%s\n%s", goDir, code, out, errOut)
	}
	return outBin
}

func gitBin() string {
	if g := strings.TrimSpace(os.Getenv("ZN_REAL_GIT")); g != "" {
		return g
	}
	return "git"
}

func stripWrapperPath(pathList string) string {
	var kept []string
	for _, dir := range filepath.SplitList(pathList) {
		clean := filepath.ToSlash(filepath.Clean(dir))
		if dir == "" || strings.HasSuffix(clean, "/z-nile/bin") || clean == "z-nile/bin" {
			continue
		}
		kept = append(kept, dir)
	}
	return strings.Join(kept, string(filepath.ListSeparator))
}

func runCmd(dir string, env []string, stdin string, name string, args ...string) (int, string, string) {
	ctx, cancel := context.WithTimeout(context.Background(), cmdTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	if env != nil {
		cmd.Env = env
	}
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	if ctx.Err() == context.DeadlineExceeded {
		return 124, stdout.String(), stderr.String() + "\ntimed out"
	}
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			return ee.ExitCode(), stdout.String(), stderr.String()
		}
		return 1, stdout.String(), stderr.String() + "\n" + err.Error()
	}
	return 0, stdout.String(), stderr.String()
}

func mergeEnv(base []string, overrides map[string]string) []string {
	out := make([]string, 0, len(base)+len(overrides))
	for _, kv := range base {
		k, _, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		if _, replaced := overrides[k]; replaced {
			continue
		}
		out = append(out, kv)
	}
	for k, v := range overrides {
		if v == "\x00UNSET" {
			continue
		}
		out = append(out, k+"="+v)
	}
	return out
}

func cleanGitEnv(base []string) []string {
	out := make([]string, 0, len(base))
	for _, kv := range base {
		k, v, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		if strings.HasPrefix(k, "GIT_") {
			continue
		}
		if k == "PATH" {
			out = append(out, "PATH="+stripWrapperPath(v))
			continue
		}
		out = append(out, kv)
	}
	return append(out, "GIT_CONFIG_NOSYSTEM=1")
}

func copyTree(t *testing.T, srcRoot, dstRoot, rel string) {
	t.Helper()
	src := filepath.Join(srcRoot, filepath.FromSlash(rel))
	info, err := os.Stat(src)
	if err != nil {
		t.Fatalf("stat %s: %v", src, err)
	}
	if info.IsDir() {
		dstDir := filepath.Join(dstRoot, filepath.FromSlash(rel))
		if err := os.MkdirAll(dstDir, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", dstDir, err)
		}
		entries, err := os.ReadDir(src)
		if err != nil {
			t.Fatalf("readdir %s: %v", src, err)
		}
		for _, e := range entries {
			copyTree(t, srcRoot, dstRoot, rel+"/"+e.Name())
		}
		return
	}
	dst := filepath.Join(dstRoot, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(dst), err)
	}
	in, err := os.Open(src)
	if err != nil {
		t.Fatalf("open %s: %v", src, err)
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, info.Mode().Perm())
	if err != nil {
		t.Fatalf("create %s: %v", dst, err)
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		t.Fatalf("copy %s -> %s: %v", src, dst, err)
	}
	if err := out.Close(); err != nil {
		t.Fatalf("close %s: %v", dst, err)
	}
}

func mustWriteFile(t *testing.T, path, content string, perm os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), perm); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func mustGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	code, out, errOut := runCmd(dir, cleanGitEnv(os.Environ()), "", gitBin(), args...)
	if code != 0 {
		t.Fatalf("git %v in %s failed (exit %d):\n%s\n%s", args, dir, code, out, errOut)
	}
	return out
}

func physicalDir(t *testing.T, dir string) string {
	t.Helper()
	p, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatalf("EvalSymlinks(%s): %v", dir, err)
	}
	return p
}

func ownAcceptancePrefix() string {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return "z-nile/tests/" + "acceptance/c0691/"
	}
	dir := filepath.ToSlash(filepath.Dir(file))
	parts := strings.Split(dir, "/")
	for i := 0; i+1 < len(parts); i++ {
		if parts[i] == "acceptance" && i+1 < len(parts) && parts[i+1] != "" {
			return "z-nile/tests/" + "acceptance/" + parts[i+1] + "/"
		}
		if parts[i] == "issues" && i+2 < len(parts) && parts[i+2] == "acceptance" {
			return "z-nile/tests/" + "acceptance/" + parts[i+1] + "/"
		}
		if parts[i] == "active" && i+2 < len(parts) && parts[i+2] == "acceptance" {
			return "z-nile/tests/" + "acceptance/" + parts[i+1] + "/"
		}
	}
	return "z-nile/tests/" + "acceptance/c0691/"
}

type lineRule struct {
	marker string
	tokens []string
}

func TestC0691AC1_NoLegacyEnvVarsAndMirrorsMatch(t *testing.T) {
	top := repoRoot(t)
	ownPrefix := ownAcceptancePrefix()

	preservedFiles := map[string]bool{
		"z-nile/tests/fixtures/units-real.served.json":      true,
		"z-nile/tests/acceptance/c0239/docs.spec.luau":      true,
		"z-nile/tests/acceptance/c0055/setup-run.spec.luau": true,
		"z-nile/tests/acceptance/c0441/narrow.py":           true,
		"z-nile/tests/acceptance/c0720/pin_overrides.py":    true,
	}

	preservedLessonLines := map[string][]lineRule{
		"z-nile/skills/zz-arch/lessons/child-env-passes-through-exec.md": {
			{marker: "**Why:**", tokens: []string{oldPrefix + "WORKER_LANES"}},
		},
		"z-nile/skills/zz-test/lessons/runner-knobs-are-flags.md": {
			{marker: "**Why:**", tokens: []string{oldPrefix + "SPEC_BUDGET"}},
			{marker: "**Note** (c0178", tokens: []string{oldPrefix + "FIXTURE_VOLUME"}},
		},
		"z-nile/skills/zz-test/lessons/derive-after-stripping-overrides.md": {
			{marker: "**Why:**", tokens: []string{oldPrefix + "FENCE_REAL_GIT"}},
		},
		"z-nile/skills/zz-test/lessons/narrow-guard-allowances.md": {
			{marker: "**Why:**", tokens: []string{oldPrefix + "TEST_FENCE"}},
		},
		"z-nile/skills/zz-test/lessons/specs-set-host-markers-explicitly.md": {
			{marker: "**Why:**", tokens: []string{oldPrefix + "TEST_JAIL"}},
		},
	}

	localConstants := map[string][]string{
		"z-nile/tests/acceptance/c0120/homes.spec.luau":       {oldPrefix + "CHECK"},
		"z-nile/tests/acceptance/c0120/runner-home.spec.luau": {oldPrefix + "SPEC"},
	}

	isAllowedTokenOnLine := func(rel, line, tok string) bool {
		for _, c := range localConstants[rel] {
			if tok == c {
				return true
			}
		}
		for _, rule := range preservedLessonLines[rel] {
			if strings.Contains(line, rule.marker) {
				for _, wt := range rule.tokens {
					if tok == wt {
						return true
					}
				}
			}
		}
		return false
	}

	// 1. Scan all tracked files under z-nile/ and scripts/hooks/post-steps.sh.
	code, lsOut, lsErr := runCmd(top, cleanGitEnv(os.Environ()), "", gitBin(), "ls-files", "--", "z-nile/", "scripts/hooks/post-steps.sh")
	if code != 0 {
		t.Fatalf("git ls-files failed (exit %d): %s", code, lsErr)
	}
	var offenders []string
	scanned := 0
	for _, rel := range strings.Split(lsOut, "\n") {
		rel = strings.TrimSpace(rel)
		if rel == "" || preservedFiles[rel] || strings.HasPrefix(rel, ownPrefix) {
			continue
		}
		full := filepath.Join(top, filepath.FromSlash(rel))
		raw, err := os.ReadFile(full)
		if err != nil {
			continue
		}
		scanned++
		text := string(raw)
		if splitLegacyRe1.MatchString(text) || splitLegacyRe2.MatchString(text) {
			offenders = append(offenders, rel+": split legacy prefix literal")
		}
		if !strings.Contains(text, oldPrefix) {
			continue
		}
		for idx, line := range strings.Split(text, "\n") {
			if !strings.Contains(line, oldPrefix) {
				continue
			}
			for _, tok := range oldTokRe.FindAllString(line, -1) {
				if !isAllowedTokenOnLine(rel, line, tok) {
					offenders = append(offenders, fmt.Sprintf("%s:%d: %s", rel, idx+1, tok))
				}
			}
		}
	}
	if scanned == 0 {
		t.Fatalf("git ls-files scanned 0 files under %s", top)
	}
	if len(offenders) > 0 {
		limit := len(offenders)
		if limit > 40 {
			limit = 40
		}
		t.Fatalf("%d legacy env var occurrence(s) remain:\n%s", len(offenders), strings.Join(offenders[:limit], "\n"))
	}

	// 2. scripts/hooks/post-steps.sh reads the renamed ZN_ fence markers.
	postStepsBytes, err := os.ReadFile(filepath.Join(top, "scripts", "hooks", "post-steps.sh"))
	if err != nil {
		t.Fatalf("read scripts/hooks/post-steps.sh: %v", err)
	}
	postSteps := string(postStepsBytes)
	if !strings.Contains(postSteps, newFenceSpecs) || !strings.Contains(postSteps, newTestFence) {
		t.Fatalf("scripts/hooks/post-steps.sh missing %s or %s", newFenceSpecs, newTestFence)
	}
	if strings.Contains(postSteps, oldPrefix+"FENCE_SPECS") || strings.Contains(postSteps, oldTestFence) {
		t.Fatalf("scripts/hooks/post-steps.sh still references legacy fence markers")
	}

	// 3. fencerules.luau and znguards/fencerules.go ban renamed ZN_ fence markers, and fencerules.luau drops dead ALLOWED entries.
	frLuauBytes, err := os.ReadFile(filepath.Join(top, "z-nile", "tests", "lib", "fencerules.luau"))
	if err != nil {
		t.Fatalf("read fencerules.luau: %v", err)
	}
	frLuau := string(frLuauBytes)
	if !strings.Contains(frLuau, `"`+newTestFence+`"`) || !strings.Contains(frLuau, `"`+newFencePre+`"`) {
		t.Fatalf("fencerules.luau missing renamed banned tokens %q / %q", newTestFence, newFencePre)
	}
	if strings.Contains(frLuau, oldTestFence) || strings.Contains(frLuau, oldFencePre) {
		t.Fatalf("fencerules.luau still contains legacy banned tokens")
	}
	if strings.Contains(frLuau, `["z-nile/check.sh"]`) {
		t.Fatalf("fencerules.luau still contains dead ALLOWED[\"z-nile/check.sh\"] entry")
	}
	if strings.Contains(frLuau, `["z-nile/tests/`+`acceptance/c0613/check-and-finish-reuse.spec.luau"]`) {
		t.Fatalf("fencerules.luau still contains dead ALLOWED entry for c0613/check-and-finish-reuse.spec.luau")
	}
	if !strings.Contains(frLuau, `["z-nile/lib/ac.sh"]`) {
		t.Fatalf("fencerules.luau must retain ALLOWED[\"z-nile/lib/ac.sh\"] for %s", newFenceSpecs)
	}

	frGoBytes, err := os.ReadFile(filepath.Join(top, "z-nile", "go", "internal", "znguards", "fencerules.go"))
	if err != nil {
		t.Fatalf("read znguards/fencerules.go: %v", err)
	}
	frGo := string(frGoBytes)
	if !strings.Contains(frGo, `"`+newTestFence+`"`) || !strings.Contains(frGo, `"`+newFencePre+`"`) {
		t.Fatalf("znguards/fencerules.go missing renamed DefaultNames %q / %q", newTestFence, newFencePre)
	}
	if strings.Contains(frGo, oldTestFence) || strings.Contains(frGo, oldFencePre) {
		t.Fatalf("znguards/fencerules.go still contains legacy DefaultNames")
	}

	// 4. Mirrored port_*.go files stay byte-for-byte identical between internal/porttest and tests/acceptance/c0594.
	mirrored := []string{
		"port_cases_run_test.go",
		"port_cases_test.go",
		"port_golden_test.go",
	}
	for _, name := range mirrored {
		srcPath := filepath.Join(top, "z-nile", "go", "internal", "porttest", name)
		dstPath := filepath.Join(top, "z-nile", "tests", "acceptance", "c0594", name)
		srcData, err := os.ReadFile(srcPath)
		if err != nil {
			t.Fatalf("read %s: %v", srcPath, err)
		}
		dstData, err := os.ReadFile(dstPath)
		if err != nil {
			t.Fatalf("read %s: %v", dstPath, err)
		}
		if !bytes.Equal(srcData, dstData) {
			t.Fatalf("mirrored file %s differs between internal/porttest and tests/acceptance/c0594", name)
		}
	}
}

func makeRunnerFixture(t *testing.T, top, okSpec string) string {
	t.Helper()
	repo := filepath.Join(fixtureTempDir(t, top, "c0691-runner"), "runner-repo")
	for _, rel := range []string{
		"z-nile/tests/run.luau",
		"z-nile/tests/lib",
		"z-nile/.luaurc",
		"z-nile/lib/ac.sh",
		"z-nile/lib/cpu.sh",
		"z-nile/lib/fence.sh",
		"z-nile/lib/git-hooks",
		"z-nile/lib/scratch.sh",
		".luaurc",
		"rokit.toml",
		".gitignore",
	} {
		if _, err := os.Stat(filepath.Join(top, filepath.FromSlash(rel))); err == nil {
			copyTree(t, top, repo, rel)
		}
	}
	mustWriteFile(t, filepath.Join(repo, "z-nile", "tests", "probe", "ok.spec.luau"), okSpec, 0o644)
	mustGit(t, repo, "init", "-q", "-b", "main")
	mustGit(t, repo, "add", ".")
	mustGit(t, repo, "-c", "user.name=c0691", "-c", "user.email=c0691@example.invalid", "commit", "-qm", "init")
	return repo
}

func TestC0691AC2_RenamedVarsWorkWithoutShims(t *testing.T) {
	top := repoRoot(t)
	znBin := resolveZnBin(t, top)
	req := "req" + "uire"
	okSpec := fmt.Sprintf("--!strict\nlocal t = %s(\"@tests/lib/t\")\nreturn t.spec(\"ok\", function(it)\n\tit(\"passes\", function()\n\t\tt.expect(1).toBe(1)\n\tend)\nend)\n", req)

	// 1. Runner validates ZN_JOBS and ignores legacy JOBS env var.
	t.Run("ZN_JOBS_no_shim", func(t *testing.T) {
		repo := makeRunnerFixture(t, top, okSpec)
		zHome := physicalDir(t, filepath.Join(repo, "z-nile"))
		baseEnv := cleanGitEnv(os.Environ())

		badEnv := mergeEnv(baseEnv, map[string]string{
			newTestFence:                   zHome,
			oldTestFence:                   "",
			"GIT_CEILING_" + "DIRECTORIES": filepath.Join(zHome, ".cache"),
			"ZN_SCRATCH_DIR":               "",
			"ZN_SPEC_CACHE":                "off",
			"ZN_GO_BIN":                    znBin,
			"ZN_JOBS":                      "lots",
			oldPrefix + "JOBS":             "",
		})
		code, out, errOut := runCmd(zHome, badEnv, "", "lune", "run", "tests/run", "--", "tests/probe/ok.spec.luau")
		if code != 2 || !strings.Contains(out+errOut, "ZN_JOBS") {
			t.Fatalf("bad ZN_JOBS: got exit=%d out=%q err=%q; want exit 2 naming ZN_JOBS", code, out, errOut)
		}

		legacyEnv := mergeEnv(baseEnv, map[string]string{
			newTestFence:                   zHome,
			oldTestFence:                   "",
			"GIT_CEILING_" + "DIRECTORIES": filepath.Join(zHome, ".cache"),
			"ZN_SCRATCH_DIR":               "",
			"ZN_SPEC_CACHE":                "off",
			"ZN_GO_BIN":                    znBin,
			"ZN_JOBS":                      "",
			oldPrefix + "JOBS":             "lots",
		})
		code, out, errOut = runCmd(zHome, legacyEnv, "", "lune", "run", "tests/run", "--", "tests/probe/ok.spec.luau")
		if code != 0 || !strings.Contains(out+errOut, "1 passed, 0 failed") {
			t.Fatalf("legacy JOBS must be ignored: got exit=%d out=%q err=%q", code, out, errOut)
		}
	})

	// 2. Runner validates ZN_SPEC_CPU and ignores legacy SPEC_CPU env var.
	t.Run("ZN_SPEC_CPU_no_shim", func(t *testing.T) {
		repo := makeRunnerFixture(t, top, okSpec)
		zHome := physicalDir(t, filepath.Join(repo, "z-nile"))
		probe := filepath.Join(zHome, "tests", "probe", "cpu_probe.luau")
		mustWriteFile(t, probe, fmt.Sprintf("--!strict\nlocal fence = %s(\"../lib/fence\")\nprint(\"CPU=\" .. tostring(fence.specCpu()))\n", req), 0o644)

		baseOverrides := map[string]string{
			newTestFence:              "",
			oldTestFence:              "",
			newFenceSpecs:             "",
			oldPrefix + "FENCE_SPECS": "",
			"ZN_SCRATCH_DIR":          "",
			"ZN_TEST_POOL":            "off",
			"ZN_GO_BIN":               znBin,
		}
		withOv := func(extra map[string]string) []string {
			m := make(map[string]string, len(baseOverrides)+len(extra))
			for k, v := range baseOverrides {
				m[k] = v
			}
			for k, v := range extra {
				m[k] = v
			}
			return mergeEnv(cleanGitEnv(os.Environ()), m)
		}

		// End-to-end tests/run preflight rejects bad ZN_SPEC_CPU with exit 2 naming ZN_SPEC_CPU.
		code, out, errOut := runCmd(zHome, withOv(map[string]string{
			"ZN_SPEC_CPU":          "notanumber",
			oldPrefix + "SPEC_CPU": "",
		}), "", "lune", "run", "tests/run", "--", "tests/probe/ok.spec.luau")
		if code != 2 || !strings.Contains(out+errOut, "ZN_SPEC_CPU") {
			t.Fatalf("bad ZN_SPEC_CPU via tests/run: got exit=%d out=%q err=%q; want exit 2 naming ZN_SPEC_CPU", code, out, errOut)
		}

		// fence.specCpu() honors valid ZN_SPEC_CPU=300 and ignores legacy SPEC_CPU=notanumber (returning default 1200).
		code, out, errOut = runCmd(zHome, withOv(map[string]string{
			"ZN_SPEC_CPU":          "300",
			oldPrefix + "SPEC_CPU": "999",
		}), "", "lune", "run", "tests/probe/cpu_probe.luau")
		if code != 0 || !strings.Contains(out, "CPU=300") {
			t.Fatalf("valid ZN_SPEC_CPU=300: got exit=%d out=%q err=%q", code, out, errOut)
		}

		code, out, errOut = runCmd(zHome, withOv(map[string]string{
			"ZN_SPEC_CPU":          "",
			oldPrefix + "SPEC_CPU": "notanumber",
		}), "", "lune", "run", "tests/probe/cpu_probe.luau")
		if code != 0 || !strings.Contains(out, "CPU=1200") || strings.Contains(out+errOut, "SPEC_CPU must be") {
			t.Fatalf("legacy SPEC_CPU must be ignored: got exit=%d out=%q err=%q", code, out, errOut)
		}
	})

	// 3. zn spend honors ZN_PUBLISH=0 and ignores legacy PUBLISH=0 in a linked worktree fixture.
	t.Run("ZN_PUBLISH_no_shim", func(t *testing.T) {
		base := fixtureTempDir(t, top, "c0691-publish")
		bare := filepath.Join(base, "origin.git")
		repo := filepath.Join(base, "repo")
		wt := filepath.Join(base, "wt")
		if err := os.MkdirAll(bare, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(repo, 0o755); err != nil {
			t.Fatal(err)
		}
		mustGit(t, bare, "init", "--bare", "-b", "main")
		mustGit(t, repo, "init", "-b", "main")
		mustWriteFile(t, filepath.Join(repo, "z-nile", "projects.toml"), "retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n", 0o644)
		mustWriteFile(t, filepath.Join(repo, "z-nile", "go", "cmd", "zn", "main.go"), "package main\n", 0o644)
		mustWriteFile(t, filepath.Join(repo, "z-nile", "lib", "fence.sh"), "pickman_guarded() { echo unguarded; }\n", 0o644)
		mustWriteFile(t, filepath.Join(repo, ".gitignore"), ".cache/\n.worktree/\n", 0o644)
		mustWriteFile(t, filepath.Join(repo, ".trackers", "z-nile", "issues", "c0001", "c0001.md"),
			"---\nid: c0001\ntype: chore\ntitle: t\nslug: t\nraft:\ndepends_on: []\nstatus: prepared-a-b-c\n---\n# c0001\n", 0o644)
		mustGit(t, repo, "add", ".")
		mustGit(t, repo, "-c", "user.name=c0691", "-c", "user.email=c0691@example.invalid", "commit", "-qm", "init")
		mustGit(t, repo, "remote", "add", "origin", bare)
		mustGit(t, repo, "push", "-u", "origin", "main")
		mustGit(t, repo, "worktree", "add", "-b", "work", wt, "main")

		baseEnv := cleanGitEnv(os.Environ())
		offEnv := mergeEnv(baseEnv, map[string]string{
			"ZN_PUBLISH":          "0",
			oldPrefix + "PUBLISH": "",
			"ZN_LIVE":             "off",
			"ZN_TOP":              "",
			"ZN_ROOT":             "",
			"ZN_LAUNCHER_TOP":     "",
			"ZN_STAGE_DIR":        "",
			"ZN_STAGE_ROOT":       "",
		})
		code, out, errOut := runCmd(wt, offEnv, "", znBin, "spend", "c0001", "--phase", "prep")
		offCombined := out + errOut
		if code != 1 || !strings.Contains(offCombined, "ZN_PUBLISH=0") || strings.Contains(offCombined, "not the main checkout") || strings.Contains(offCombined, oldPrefix+"PUBLISH") {
			t.Fatalf("ZN_PUBLISH=0: got exit=%d out=%q err=%q", code, out, errOut)
		}

		legEnv := mergeEnv(baseEnv, map[string]string{
			"ZN_PUBLISH":          "",
			oldPrefix + "PUBLISH": "0",
			"ZN_LIVE":             "off",
			"ZN_TOP":              "",
			"ZN_ROOT":             "",
			"ZN_LAUNCHER_TOP":     "",
			"ZN_STAGE_DIR":        "",
			"ZN_STAGE_ROOT":       "",
		})
		code, out, errOut = runCmd(wt, legEnv, "", znBin, "spend", "c0001", "--phase", "prep")
		legCombined := out + errOut
		if code != 0 || !strings.Contains(legCombined, "c0001 prep") || strings.Contains(legCombined, "origin remote") || strings.Contains(legCombined, oldPrefix+"PUBLISH") {
			t.Fatalf("legacy PUBLISH=0 must be ignored: got exit=%d out=%q err=%q", code, out, errOut)
		}
	})

	// 4. fence.sh excludes ZN_TEST_POOL and ZN_TEST_GO from its ZN_TEST_* prefix refusal while refusing all other ZN_TEST_* / ZN_FENCE_*.
	t.Run("fence_sh_ZN_TEST_prefix_guard", func(t *testing.T) {
		fencePath := filepath.Join(top, "z-nile", "lib", "fence.sh")
		raw, err := os.ReadFile(fencePath)
		if err != nil {
			t.Fatalf("read fence.sh: %v", err)
		}
		text := string(raw)
		if !strings.Contains(text, "ZN_TEST_POOL") || !strings.Contains(text, "ZN_TEST_GO") {
			t.Fatalf("fence.sh must explicitly exclude ZN_TEST_POOL and ZN_TEST_GO from ZN_TEST_* refusal")
		}
		if strings.Contains(text, oldPrefix+"TEST_*") || strings.Contains(text, oldPrefix+"FENCE_*") {
			t.Fatalf("fence.sh still matches legacy TEST_* or FENCE_* prefix")
		}
		if runtime.GOOS != "darwin" {
			return
		}
		base := fixtureTempDir(t, top, "c0691-jail")
		home := filepath.Join(base, "z-nile")
		mustWriteFile(t, filepath.Join(home, "lib", "fence.sh"), text, 0o644)
		mustWriteFile(t, filepath.Join(home, "tests", "lib", "fence.luau"),
			"--!strict\nlocal _a = \"(deny signal (with no-log))\"\nlocal _b = \"(allow signal (target same-sandbox))\"\nreturn {}\n", 0o644)
		mustWriteFile(t, filepath.Join(home, "tests", "run.luau"),
			fmt.Sprintf("--!strict\n%s(\"./lib/fence\").enter()\n", req), 0o644)

		fakeBin := filepath.Join(base, "bin")
		marker := filepath.Join(base, "lune-ran")
		mustWriteFile(t, filepath.Join(fakeBin, "lune"), fmt.Sprintf("#!/bin/sh\necho ran > %q\nexit 0\n", marker), 0o755)

		baseEnv := mergeEnv(os.Environ(), map[string]string{
			"PATH": fakeBin + ":" + os.Getenv("PATH"),
		})
		runJail := func(cmdArgs string) (int, string, string) {
			os.Remove(marker)
			return runCmd(home, baseEnv, "", "bash", "-c",
				fmt.Sprintf(`source "$1" && pickman_signal_jail --require -- %s`, cmdArgs),
				"_", filepath.Join(home, "lib", "fence.sh"))
		}
		runJailUnjailed := func(cmdArgs string) (int, string, string) {
			os.Remove(marker)
			uEnv := mergeEnv(baseEnv, map[string]string{"ZN_TEST_POOL": "off"})
			harness := strings.Join([]string{
				`source "$1"`,
				`_pickman_signal_jail_outer_confined() { return 1; }`,
				`_pickman_signal_jail_sandbox_exec() { return 0; }`,
				fmt.Sprintf(`pickman_signal_jail --require -- %s`, cmdArgs),
			}, "\n")
			return runCmd(home, uEnv, "", "bash", "-c", harness, "_", filepath.Join(home, "lib", "fence.sh"))
		}

		if c, _, e := runJail("env ZN_TEST_POOL=off ZN_TEST_GO=1 lune run tests/run -- tests/x.spec.luau"); c != 0 {
			t.Fatalf("allowed env-prefixed command failed (exit %d): %s", c, e)
		}
		if _, err := os.Stat(marker); err != nil {
			t.Fatalf("allowed env-prefixed command did not invoke lune stub")
		}

		if c, _, e := runJailUnjailed("ZN_TEST_POOL=off ZN_TEST_GO=1 lune run tests/run -- tests/x.spec.luau"); c != 0 {
			t.Fatalf("allowed bare command failed (exit %d): %s", c, e)
		}
		if _, err := os.Stat(marker); err != nil {
			t.Fatalf("allowed bare command did not invoke lune stub")
		}

		refusedCases := []string{
			"ZN_TEST_JAIL=none lune run tests/run -- tests/x.spec.luau",
			"env ZN_TEST_JAIL=none lune run tests/run -- tests/x.spec.luau",
			"ZN_TEST_POOL_WORKER=w1 lune run tests/run -- tests/x.spec.luau",
			"env ZN_TEST_POOL_WORKER=w1 lune run tests/run -- tests/x.spec.luau",
			"ZN_TEST_SCRATCH_BASE=/x lune run tests/run -- tests/x.spec.luau",
			"env ZN_TEST_SCRATCH_BASE=/x lune run tests/run -- tests/x.spec.luau",
			newFenceSpecs + "=1 lune run tests/run -- tests/x.spec.luau",
			"env " + newFenceSpecs + "=1 lune run tests/run -- tests/x.spec.luau",
		}
		for _, cmdArgs := range refusedCases {
			c, _, e := runJail(cmdArgs)
			if c == 0 || !strings.Contains(e, "refusing fence/jail variable") {
				t.Fatalf("expected refusal for %q: got exit=%d stderr=%q", cmdArgs, c, e)
			}
			if _, err := os.Stat(marker); err == nil {
				t.Fatalf("refused command %q still executed lune stub", cmdArgs)
			}
		}
	})

	// 5. scripts/hooks/post-steps.sh stands down on ZN_ fence markers and ignores legacy markers.
	t.Run("post_steps_hook_no_shim", func(t *testing.T) {
		base := fixtureTempDir(t, top, "c0691-poststeps")
		hookSrc, err := os.ReadFile(filepath.Join(top, "scripts", "hooks", "post-steps.sh"))
		if err != nil {
			t.Fatalf("read post-steps.sh: %v", err)
		}
		hookPath := filepath.Join(base, "scripts", "hooks", "post-steps.sh")
		mustWriteFile(t, hookPath, string(hookSrc), 0o755)
		logPath := filepath.Join(base, "zn.log")
		stubZn := filepath.Join(base, ".cache", "bin", "zn")
		mustWriteFile(t, stubZn, fmt.Sprintf("#!/bin/sh\necho \"$*\" >> %q\nprintf '{}\\n'\n", logPath), 0o755)

		baseMap := map[string]string{
			"ZN_LIVE":                 "",
			"ZN_DISPATCH":             "",
			"ZN_BOUNDED_DEADLINE":     "",
			newFenceSpecs:             "",
			newTestFence:              "",
			oldPrefix + "FENCE_SPECS": "",
			oldTestFence:              "",
		}
		runHook := func(extra map[string]string) (int, string, string) {
			os.Remove(logPath)
			ov := make(map[string]string, len(baseMap)+len(extra))
			for k, v := range baseMap {
				ov[k] = v
			}
			for k, v := range extra {
				ov[k] = v
			}
			return runCmd(base, mergeEnv(os.Environ(), ov), "{}", "bash", hookPath)
		}

		for _, sd := range []map[string]string{
			{newFenceSpecs: "1"},
			{newTestFence: "/x"},
		} {
			c, out, errOut := runHook(sd)
			if c != 0 || strings.TrimSpace(out) != "{}" {
				t.Fatalf("stand-down case %v: got exit=%d out=%q err=%q", sd, c, out, errOut)
			}
			if _, err := os.Stat(logPath); err == nil {
				t.Fatalf("stand-down case %v unexpectedly invoked zn stub", sd)
			}
		}

		for _, leg := range []map[string]string{
			{oldPrefix + "FENCE_SPECS": "1"},
			{oldTestFence: "/x"},
		} {
			c, out, errOut := runHook(leg)
			if c != 0 || strings.TrimSpace(out) != "{}" {
				t.Fatalf("legacy case %v: got exit=%d out=%q err=%q", leg, c, out, errOut)
			}
			rawLog, err := os.ReadFile(logPath)
			if err != nil {
				t.Fatalf("legacy case %v wrongly stood down (zn stub never called)", leg)
			}
			if !strings.Contains(string(rawLog), "hook post-steps") {
				t.Fatalf("legacy case %v log=%q, want 'hook post-steps'", leg, string(rawLog))
			}
		}
	})
}
