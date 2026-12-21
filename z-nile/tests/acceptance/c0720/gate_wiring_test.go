package c0720_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func ac34RepoTop(t *testing.T) string {
	t.Helper()
	if top := os.Getenv("C0720_TOP"); top != "" {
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

func ac34Read(t *testing.T, top, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(top, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return string(b)
}

func portedSpecs() []string {
	return []string{
		"tests/tooling/repo-fence.spec.luau",
		"tests/acceptance/c0049/spec-isolation.spec.luau",
		"tests/meta/architecture.spec.luau",
		"tests/acceptance/c0077/cache-paths.spec.luau",
		"tests/meta/scanning-loops.spec.luau",
		"tests/acceptance/d0603/signal-jail.spec.luau",
	}
}

// ac34CleanEnv strips ZN_LAUNCHER_TOP, ZN_STAGE_DIR, ZN_STAGE_ROOT, and dispatch markers so the compiled zn binary
// operates strictly inside the scratch fixture and never touches the real checkout.
func ac34CleanEnv(trapBin string) []string {
	strip := map[string]bool{
		"PATH":              true,
		"GOTELEMETRY":       true,
		"GOTOOLCHAIN":       true,
		"ZN_LIVE":           true,
		"ZN_TEST_POOL":      true,
		"ZN_PROOF_CACHE":    true,
		"ZN_STATIC_CACHE":   true,
		"ZN_LAUNCHER_TOP":   true,
		"ZN_STAGE_DIR":      true,
		"ZN_STAGE_ROOT":     true,
		"ZN_DISPATCH":       true,
		"ZN_PUBLISH_BROKER": true,
		"ZN_PUBLISH_TOKEN":  true,
		"PICKMAN_PUBLISH":   true,
	}
	env := make([]string, 0, len(os.Environ())+8)
	for _, kv := range os.Environ() {
		key, _, _ := strings.Cut(kv, "=")
		if strip[key] {
			continue
		}
		env = append(env, kv)
	}
	return append(env,
		"PATH="+trapBin+string(os.PathListSeparator)+os.Getenv("PATH"),
		"GOTELEMETRY=off",
		"GOTOOLCHAIN=local",
		"ZN_LIVE=off",
		"ZN_TEST_POOL=off",
		"ZN_PROOF_CACHE=off",
		"ZN_STATIC_CACHE=off",
		"PICKMAN_PUBLISH=0",
	)
}

func ac34WriteFile(t *testing.T, path, content string, perm os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), perm); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func ac34Git(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=c0720",
		"GIT_AUTHOR_EMAIL=c0720@example.invalid",
		"GIT_COMMITTER_NAME=c0720",
		"GIT_COMMITTER_EMAIL=c0720@example.invalid",
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v failed in %s: %v\n%s", args, dir, err, string(out))
	}
}

func ac34BuildZn(t *testing.T, top, binDir string) string {
	t.Helper()
	znBin := filepath.Join(binDir, "zn")
	goDir := filepath.Join(top, "z-nile", "go")
	cmd := exec.Command("go", "build", "-o", znBin, "./cmd/zn")
	cmd.Dir = goDir
	cmd.Env = append(os.Environ(), "GOTELEMETRY=off", "GOTOOLCHAIN=local")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build ./cmd/zn failed: %v\n%s", err, string(out))
	}
	return znBin
}

func ac34AssertNoPortedLune(t *testing.T, luneLog, where string, ported []string) {
	t.Helper()
	raw, err := os.ReadFile(luneLog)
	if err != nil {
		return
	}
	for _, spec := range ported {
		if strings.Contains(string(raw), spec) {
			t.Errorf("%s invoked lune for ported spec %s:\n%s", where, spec, string(raw))
		}
	}
}

// TestC0720AC3_CoreGatesDoNotInvokeLuneForPortedGuards checks both the structural contract (check.sh, suspend.GUARDS,
// zn preflight --list) and behavioural execution of a freshly built standalone zn binary (preflight, regular
// promote-check, and staged promote-check fenceScan) in scratch fixtures with a logging trap lune binary.
func TestC0720AC3_CoreGatesDoNotInvokeLuneForPortedGuards(t *testing.T) {
	t.Parallel()
	top := ac34RepoTop(t)
	ported := portedSpecs()

	// 1. z-nile/check.sh no longer force-appends the ported Lune guard specs.
	checkSh := ac34Read(t, top, "z-nile/check.sh")
	if strings.Contains(checkSh, "for guard_spec in") {
		t.Errorf("z-nile/check.sh still contains a Lune guard_spec append loop")
	}
	for _, spec := range ported {
		if strings.Contains(checkSh, spec) {
			t.Errorf("z-nile/check.sh still references ported spec %s", spec)
		}
	}

	// 2. z-nile/tests/lib/suspend.luau omits all six ported specs from suspend.GUARDS.
	suspend := ac34Read(t, top, "z-nile/tests/lib/suspend.luau")
	guardsBlock := regexp.MustCompile(`(?s)suspend\.GUARDS\s*=\s*\{(.*?)\}`).FindStringSubmatch(suspend)
	if guardsBlock == nil {
		t.Fatalf("z-nile/tests/lib/suspend.luau missing suspend.GUARDS table")
	}
	for _, spec := range ported {
		if strings.Contains(guardsBlock[1], `"`+spec+`"`) {
			t.Errorf("suspend.GUARDS still lists ported spec %s", spec)
		}
	}

	// 3. Build a standalone zn binary (never running top/zn shim, which sets ZN_LAUNCHER_TOP=top).
	tmp := t.TempDir()
	binDir := filepath.Join(tmp, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatalf("mkdir bin: %v", err)
	}
	znBin := ac34BuildZn(t, top, binDir)
	luneLog := filepath.Join(tmp, "lune.log")
	ac34WriteFile(t, filepath.Join(binDir, "lune"), "#!/bin/sh\necho \"$*\" >> '"+luneLog+"'\nif [ \"$1\" = \"--version\" ]; then echo 'lune 0.10.5'; fi\nexit 0\n", 0o755)
	ac34WriteFile(t, filepath.Join(binDir, "luau-lsp"), "#!/bin/sh\nexit 0\n", 0o755)
	env := ac34CleanEnv(binDir)

	// 4. zn preflight --list schedules zero Lune spec steps for the six ported specs and includes go-guard steps.
	listCmd := exec.Command(znBin, "preflight", "--list")
	listCmd.Dir = top
	listCmd.Env = env
	var out, errBuf bytes.Buffer
	listCmd.Stdout = &out
	listCmd.Stderr = &errBuf
	if err := listCmd.Run(); err != nil {
		t.Fatalf("zn preflight --list failed: %v\n%s", err, errBuf.String())
	}
	preflightOut := out.String()
	goGuardCount := 0
	for _, line := range strings.Split(strings.TrimSpace(preflightOut), "\n") {
		cols := strings.Split(line, "\t")
		if len(cols) >= 2 && cols[1] == "go-guard" {
			goGuardCount++
		}
		if len(cols) >= 3 && cols[1] == "spec" {
			for _, spec := range ported {
				if strings.HasSuffix(cols[2], spec) {
					t.Errorf("zn preflight --list still runs %s via Lune (%s)", spec, line)
				}
			}
		}
	}
	if goGuardCount == 0 {
		t.Errorf("zn preflight --list has no go-guard step:\n%s", preflightOut)
	}

	// 5. Build a self-contained scratch git fixture with bare origin so both regular and staged promote-check work.
	bare := filepath.Join(tmp, "origin.git")
	fx := filepath.Join(tmp, "fx")
	ac34WriteFile(t, filepath.Join(fx, "z-nile", "projects.toml"), "retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n", 0o644)
	ac34WriteFile(t, filepath.Join(fx, ".trackers", "next"), "issue 10 alpha-bravo-charlie\nraft 10 delta-echo-foxtrot\n", 0o644)
	ac34WriteFile(t, filepath.Join(fx, "z-nile", "check.sh"), "#!/bin/sh\n: pickman_fence_all\nexit 0\n", 0o755)
	ac34WriteFile(t, filepath.Join(fx, "z-nile", "lib", "ac.sh"), "#!/bin/sh\n: pickman_fence_all\n", 0o644)
	ac34WriteFile(t, filepath.Join(fx, "z-nile", "tests", "lib", "fence.luau"), "--!strict\n-- pickman_fence_all\nreturn {}\n", 0o644)
	ac34WriteFile(t, filepath.Join(fx, "z-nile", ".luaurc"), "{\"aliases\":{\"tests\":\"./tests\"}}\n", 0o644)
	ac34WriteFile(t, filepath.Join(fx, ".luaurc"), "{\"aliases\":{}}\n", 0o644)
	ac34WriteFile(t, filepath.Join(fx, "zn"), "#!/bin/sh\nexit 0\n", 0o755)
	ac34WriteFile(t, filepath.Join(fx, ".trackers", "z-nile", "issues", "c0001", "c0001.md"),
		"---\nid: c0001\ntype: chore\ntitle: Bad strict\nslug: bad-strict\nraft:\ndepends_on: []\nemergent: false\ndesign: ready\ncreated: 2026-12-20\nstatus: prepared-a-b-c\n---\n\n# c0001\n", 0o644)
	ac34WriteFile(t, filepath.Join(fx, ".trackers", "z-nile", "issues", "c0001", "check.sh"),
		"#!/bin/sh\nexit 0\n", 0o755)
	ac34WriteFile(t, filepath.Join(fx, ".trackers", "z-nile", "issues", "c0001", "acceptance", "nostrict.spec.luau"),
		"return {}\n", 0o644)
	bannedTok := "GIT_" + "DIR"
	ac34WriteFile(t, filepath.Join(fx, "z-nile", "tests", "lib", "fencerules.luau"),
		"--!strict\nlocal fencerules = {}\nfencerules.NAMES = { \""+bannedTok+"\" }\nfencerules.ALLOWED = {}\nlocal EXEMPT: { [string]: boolean } = { [\"z-nile/tests/lib/fencerules.luau\"] = true, [\"z-nile/tests/lib/fence.luau\"] = true }\nfencerules.EXEMPT = EXEMPT\nreturn fencerules\n", 0o644)
	ac34WriteFile(t, filepath.Join(fx, "z-nile", "tests", "lib", "cachepaths.luau"),
		"--!strict\nlocal cachepaths = {}\ncachepaths.ALLOWED = {}\ncachepaths.EXTERNAL_DIRS = {}\nreturn cachepaths\n", 0o644)
	ac34WriteFile(t, filepath.Join(fx, "z-nile", "tests", "lib", "loops.luau"),
		"--!strict\nlocal loops = {}\nloops.ALLOWED = {}\nreturn loops\n", 0o644)
	ac34WriteFile(t, filepath.Join(fx, "z-nile", "tests", "lib", "scanners.luau"),
		"--!strict\nlocal scanners = {}\nscanners.CASES = {}\nreturn scanners\n", 0o644)
	ac34Git(t, fx, "init", "-q", "-b", "main")
	ac34Git(t, fx, "add", "-A")
	ac34Git(t, fx, "commit", "-qm", "seed")
	// Clone bare instead of `git push` so dispatch's git wrapper never intercepts fixture setup.
	ac34Git(t, tmp, "clone", "--bare", "-q", fx, bare)
	ac34Git(t, fx, "remote", "add", "origin", bare)
	ac34Git(t, fx, "fetch", "-q", "origin")

	// 5a. Regular promote-check c0001 fails specifically on missing --!strict (nostrict.spec.luau) without Lune.
	pCmd := exec.Command(znBin, "promote-check", "c0001")
	pCmd.Dir = fx
	pCmd.Env = env
	pOut, pErr := pCmd.CombinedOutput()
	if pErr == nil {
		t.Fatalf("zn promote-check c0001 unexpectedly passed on missing --!strict spec:\n%s", string(pOut))
	}
	if !strings.Contains(string(pOut), "nostrict.spec.luau") && !strings.Contains(string(pOut), "--!strict") {
		t.Errorf("zn promote-check c0001 failed without naming nostrict.spec.luau or --!strict:\n%s", string(pOut))
	}
	ac34AssertNoPortedLune(t, luneLog, "zn promote-check", ported)

	// 5b. zn preflight fails specifically on a real scanning-loops violation without Lune for ported specs.
	_ = os.Remove(luneLog)
	spinFile := filepath.Join(fx, "z-nile", "tests", "lib", "spin.luau")
	ac34WriteFile(t, spinFile, "--!strict\nlocal i = 1\nwhile i < 5 do\n\tprint(i)\nend\n", 0o644)
	pfCmd := exec.Command(znBin, "preflight")
	pfCmd.Dir = fx
	pfCmd.Env = env
	pfOut, pfErr := pfCmd.CombinedOutput()
	_ = os.Remove(spinFile)
	if pfErr == nil {
		t.Fatalf("zn preflight unexpectedly passed on fixture with scanning-loops violation:\n%s", string(pfOut))
	}
	if !strings.Contains(string(pfOut), "preflight scanning-loops: failed") {
		t.Errorf("zn preflight failed without naming preflight scanning-loops: failed:\n%s", string(pfOut))
	}
	ac34AssertNoPortedLune(t, luneLog, "zn preflight", ported)

	// 5c. Staged promote-check fenceScan rejects a banned token without invoking Lune for repo-fence.spec.luau.
	_ = os.Remove(luneLog)
	headCmd := exec.Command("git", "-C", fx, "rev-parse", "HEAD")
	headBytes, err := headCmd.Output()
	if err != nil {
		t.Fatalf("git rev-parse HEAD in fx: %v", err)
	}
	baseSHA := strings.TrimSpace(string(headBytes))
	stageBase := filepath.Join(fx, "."+"cache", "plumbing", "c0002")
	itemRel := filepath.Join(".trackers", "z-nile", "issues", "c0002")
	ac34WriteFile(t, filepath.Join(stageBase, ".zn-stage.json"),
		"{\"version\":1,\"kind\":\"prep\",\"id\":\"c0002\",\"base_sha\":\""+baseSHA+"\",\"root\":\".trackers/z-nile\",\"item_dir\":\".trackers/z-nile/issues/c0002\",\"stage_ref\":\"refs/zn/stage/c0002\"}\n", 0o644)
	ac34WriteFile(t, filepath.Join(stageBase, itemRel, "c0002.md"),
		"---\nid: c0002\ntype: chore\ntitle: Staged fence\nslug: staged-fence\nraft:\ndepends_on: []\nemergent: false\ndesign: ready\ncreated: 2026-12-20\nstatus: prepared-a-b-d\n---\n\n# c0002\n", 0o644)
	ac34WriteFile(t, filepath.Join(stageBase, itemRel, "check.sh"), "#!/bin/sh\nexit 0\n", 0o755)
	ac34WriteFile(t, filepath.Join(stageBase, itemRel, "acceptance", "bad.spec.luau"),
		"--!strict\nlocal x = \""+bannedTok+"\"\nreturn x\n", 0o644)
	spCmd := exec.Command(znBin, "promote-check", "c0002")
	spCmd.Dir = fx
	spCmd.Env = append(append([]string(nil), env...), "ZN_STAGE_DIR="+stageBase, "ZN_STAGE_ROOT="+fx)
	spOut, spErr := spCmd.CombinedOutput()
	if spErr == nil {
		t.Fatalf("staged zn promote-check c0002 unexpectedly passed with banned token:\n%s", string(spOut))
	}
	if !strings.Contains(string(spOut), "bad.spec.luau") || !strings.Contains(string(spOut), bannedTok) {
		t.Errorf("staged zn promote-check c0002 failed without naming both bad.spec.luau and banned token %s:\n%s", bannedTok, string(spOut))
	}
	ac34AssertNoPortedLune(t, luneLog, "staged zn promote-check", ported)
}

// TestC0720AC4_GoAffectedSelectsZnGuards verifies cmd/goaffected selects the leaf repo-guard test package
// (./internal/znguards/repoguards) for guard-watched paths without cascading into ./cmd/zn or ./internal/porttest
// on paths outside the existing z-nile/lib row.
func TestC0720AC4_GoAffectedSelectsZnGuards(t *testing.T) {
	t.Parallel()
	top := ac34RepoTop(t)
	goDir := filepath.Join(top, "z-nile", "go")
	cases := []struct {
		path    string
		noBlast bool
	}{
		{"z-nile/lib/fence.sh", false},
		{"z-nile/lib/git-hooks/pre-push", false},
		{"z-nile/tests/lib/fencerules.luau", false},
		{"z-nile/tests/tooling/sample.spec.luau", true},
		{"scripts/hooks/pre-bash.sh", true},
	}
	for _, tc := range cases {
		cmd := exec.Command("go", "run", "./cmd/goaffected", "--repo-root", top, "--", tc.path)
		cmd.Dir = goDir
		cmd.Env = append(os.Environ(), "GOTELEMETRY=off", "GOTOOLCHAIN=local")
		var out, errBuf bytes.Buffer
		cmd.Stdout = &out
		cmd.Stderr = &errBuf
		if err := cmd.Run(); err != nil {
			t.Fatalf("goaffected %s failed: %v\n%s", tc.path, err, errBuf.String())
		}
		lines := strings.Split(strings.TrimSpace(out.String()), "\n")
		found := false
		for _, line := range lines {
			if line == "./internal/znguards/repoguards" || line == "./..." {
				found = true
			}
			if tc.noBlast && (line == "./cmd/zn" || line == "./internal/porttest") {
				t.Errorf("goaffected %s caused reverse-dependency blast into %s:\n%s", tc.path, line, out.String())
			}
		}
		if !found {
			t.Errorf("goaffected %s did not select ./internal/znguards/repoguards; got:\n%s", tc.path, out.String())
		}
	}
	// Go changes continue to select ./internal/modtest (which runs the guard twins) without expanding AlwaysOn.
	cmd := exec.Command("go", "run", "./cmd/goaffected", "--repo-root", top, "--", "z-nile/go/cmd/sigguard/main.go")
	cmd.Dir = goDir
	cmd.Env = append(os.Environ(), "GOTELEMETRY=off", "GOTOOLCHAIN=local")
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		t.Fatalf("goaffected sigguard failed: %v\n%s", err, errBuf.String())
	}
	if !strings.Contains(out.String(), "./internal/modtest") {
		t.Errorf("goaffected sigguard did not select ./internal/modtest:\n%s", out.String())
	}
}
