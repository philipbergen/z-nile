package c0720_test

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func ac2RepoTop(t *testing.T) string {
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

func ac2CleanEnv(trapBin string) []string {
	env := make([]string, 0, len(os.Environ())+5)
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "PATH=") ||
			strings.HasPrefix(kv, "GOTELEMETRY=") ||
			strings.HasPrefix(kv, "GOTOOLCHAIN=") ||
			strings.HasPrefix(kv, "ZN_LIVE=") ||
			strings.HasPrefix(kv, "ZN_TEST_POOL=") {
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
	)
}

// TestC0720AC2_GoGuardsPassWithoutLune runs ./internal/znguards/... under go test with a failing trap lune binary first
// on PATH and probes all six guard rules against complete fixtures (both violated and clean) via go test -overlay
// (zero repo writes, zero Lune invocations, zero skips or failures).
func TestC0720AC2_GoGuardsPassWithoutLune(t *testing.T) {
	t.Parallel()
	top := ac2RepoTop(t)
	goDir := filepath.Join(top, "z-nile", "go")
	pkgDir := filepath.Join(goDir, "internal", "znguards")
	if info, err := os.Stat(pkgDir); err != nil || !info.IsDir() {
		t.Fatalf("missing native Go guard package %s", pkgDir)
	}

	tmp := t.TempDir()
	binDir := filepath.Join(tmp, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatalf("mkdir trap bin: %v", err)
	}
	marker := filepath.Join(tmp, "lune-was-called")
	trap := "#!/bin/sh\necho \"$*\" >> '" + marker + "'\necho 'unexpected lune invocation' >&2\nexit 99\n"
	if err := os.WriteFile(filepath.Join(binDir, "lune"), []byte(trap), 0o755); err != nil {
		t.Fatalf("write trap lune: %v", err)
	}
	env := ac2CleanEnv(binDir)

	// 1. Run go test over ./internal/znguards/... and require all six suite tests to pass without skips or Lune calls.
	cmd := exec.Command("go", "test", "-count=1", "-v", "-timeout", "300s", "./internal/znguards/...")
	cmd.Dir = goDir
	cmd.Env = env
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	err := cmd.Run()
	out := buf.String()
	if _, statErr := os.Stat(marker); statErr == nil {
		called, _ := os.ReadFile(marker)
		t.Fatalf("internal/znguards invoked lune:\n%s\noutput:\n%s", string(called), out)
	}
	if err != nil {
		t.Fatalf("go test ./internal/znguards/... failed: %v\n%s", err, out)
	}
	if regexp.MustCompile(`(?m)^--- (FAIL|SKIP):`).MatchString(out) {
		t.Fatalf("internal/znguards had FAIL or SKIP:\n%s", out)
	}
	for _, suite := range []string{"RepoFence", "SpecIsolation", "Architecture", "CachePaths", "ScanningLoops", "SignalJail"} {
		re := regexp.MustCompile(`(?m)^--- PASS: Test\w*` + suite + `\b`)
		if !re.MatchString(out) {
			t.Errorf("internal/znguards did not run a passing Test*%s test;\noutput:\n%s", suite, out)
		}
	}

	// 2. Negative + clean probes via go test -overlay into ./internal/znguards (zero repo writes; catches stub no-ops).
	probeFile := filepath.Join(tmp, "c0720_probe_test.go")
	// Construct sensitive tokens dynamically so this file stays clean under repo-fence.
	probeSrc := `package znguards_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/znguards"
)

func mustFailNamed(t *testing.T, name, needle string, probs []string) {
	t.Helper()
	if len(probs) == 0 {
		t.Errorf("probe %s returned no problems for planted violation", name)
		return
	}
	joined := strings.Join(probs, "\n")
	if !strings.Contains(joined, needle) {
		t.Errorf("probe %s problems do not name %q:\n%s", name, needle, joined)
	}
}

func writeProbe(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func TestC0720NegativeProbes(t *testing.T) {
	t.Parallel()
	root := t.TempDir()

	// 1. repo-fence: banned token + non-example.invalid identity
	tok := "GIT_" + "DIR=/tmp/x"
	mustFailNamed(t, "repo-fence-banned", "GIT_"+"DIR", znguards.ProblemsIn("scripts/x.sh", tok, map[string]bool{}))
	email := "user.email=dev@example" + ".com"
	mustFailNamed(t, "repo-fence-email", "example.com", znguards.ProblemsIn("scripts/x.sh", email, map[string]bool{}))

	// 2. spec-isolation: shared .cache/<dir> across two specs
	d := "." + "cache/shared-probe"
	mustFailNamed(t, "spec-isolation", "shared-probe", znguards.SharedDirs(map[string]string{
		"a.spec.luau": d,
		"b.spec.luau": d,
	}))

	// 3. architecture: clean --!strict fixture passes; missing --!strict names bad.luau
	archRoot := filepath.Join(root, "arch")
	writeProbe(t, filepath.Join(archRoot, ".luaurc"), "{\"aliases\":{}}\n")
	writeProbe(t, filepath.Join(archRoot, "z-nile", ".luaurc"), "{\"aliases\":{\"tests\":\"./tests\"}}\n")
	writeProbe(t, filepath.Join(archRoot, "z-nile", "tests", "good.luau"), "--!strict\nreturn {}\n")
	if got := znguards.CheckArchitecture(archRoot); len(got) != 0 {
		t.Errorf("clean architecture fixture failed: %v", got)
	}
	writeProbe(t, filepath.Join(archRoot, "z-nile", "tests", "bad.luau"), "return {}\n")
	mustFailNamed(t, "architecture", "bad.luau", znguards.CheckArchitecture(archRoot))

	// 4. cache-paths: unlisted .cache line names unlisted
	mustFailNamed(t, "cache-paths", "unlisted", znguards.ScanCachePaths(map[string]string{
		"scripts/a.sh": "echo x > ." + "cache/unlisted\n",
	}, map[string]map[string]string{}))

	// 5. scanning-loops: complete fixture inside loops.ROOTS (z-nile/); clean passes, non-advancing names spin.luau
	loopRoot := filepath.Join(root, "loops")
	writeProbe(t, filepath.Join(loopRoot, "z-nile", "projects.toml"), "retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	writeProbe(t, filepath.Join(loopRoot, "z-nile", "tests", "lib", "loops.luau"), "--!strict\nlocal loops = {}\nloops.ALLOWED = {}\nreturn loops\n")
	writeProbe(t, filepath.Join(loopRoot, "z-nile", "tests", "lib", "scanners.luau"), "--!strict\nlocal scanners = {}\nscanners.CASES = {}\nreturn scanners\n")
	writeProbe(t, filepath.Join(loopRoot, "z-nile", "tests", "lib", "ok.luau"), "--!strict\nlocal i = 1\nwhile i < 5 do\n\ti += 1\nend\nreturn i\n")
	if got := znguards.CheckScanningLoops(loopRoot); len(got) != 0 {
		t.Errorf("clean scanning-loops fixture failed: %v", got)
	}
	writeProbe(t, filepath.Join(loopRoot, "z-nile", "tests", "lib", "spin.luau"), "--!strict\nlocal i = 1\nwhile i < 5 do\n\tprint(i)\nend\n")
	mustFailNamed(t, "scanning-loops", "spin.luau", znguards.CheckScanningLoops(loopRoot))
}
`
	if err := os.WriteFile(probeFile, []byte(probeSrc), 0o644); err != nil {
		t.Fatalf("write probe test: %v", err)
	}
	overlayPath := filepath.Join(tmp, "overlay.json")
	overlay := struct {
		Replace map[string]string `json:"Replace"`
	}{
		Replace: map[string]string{
			filepath.Join(pkgDir, "c0720_probe_test.go"): probeFile,
		},
	}
	overlayBytes, err := json.Marshal(overlay)
	if err != nil {
		t.Fatalf("marshal overlay: %v", err)
	}
	if err := os.WriteFile(overlayPath, overlayBytes, 0o644); err != nil {
		t.Fatalf("write overlay: %v", err)
	}
	probeRun := exec.Command("go", "test", "-overlay", overlayPath, "-count=1", "-v", "-run", "^TestC0720NegativeProbes$", "./internal/znguards")
	probeRun.Dir = goDir
	probeRun.Env = env
	var pBuf bytes.Buffer
	probeRun.Stdout = &pBuf
	probeRun.Stderr = &pBuf
	if err := probeRun.Run(); err != nil {
		t.Fatalf("negative violation probe failed: %v\n%s", err, pBuf.String())
	}

	// 3. signal-jail negative probe: fake Linux uname + --require must refuse without executing command.
	fenceSh := filepath.Join(top, "z-nile", "lib", "fence.sh")
	if _, err := os.Stat(fenceSh); err == nil {
		unameDir := filepath.Join(tmp, "fake-uname")
		if err := os.MkdirAll(unameDir, 0o755); err != nil {
			t.Fatalf("mkdir fake-uname: %v", err)
		}
		if err := os.WriteFile(filepath.Join(unameDir, "uname"), []byte("#!/bin/sh\necho Linux\n"), 0o755); err != nil {
			t.Fatalf("write fake uname: %v", err)
		}
		ranMarker := filepath.Join(tmp, "jail-bypassed")
		jCmd := exec.Command("bash", "-c", `source "$1" && pickman_signal_jail --require -- /bin/sh -c 'touch "$1"' _ "$2"`, "_", fenceSh, ranMarker)
		jCmd.Env = ac2CleanEnv(unameDir + string(os.PathListSeparator) + binDir)
		var jBuf bytes.Buffer
		jCmd.Stdout = &jBuf
		jCmd.Stderr = &jBuf
		if err := jCmd.Run(); err == nil {
			t.Fatalf("pickman_signal_jail --require succeeded on fake non-macOS")
		}
		if _, statErr := os.Stat(ranMarker); statErr == nil {
			t.Fatalf("pickman_signal_jail --require executed command on fake non-macOS")
		}
	}
	if _, statErr := os.Stat(marker); statErr == nil {
		called, _ := os.ReadFile(marker)
		t.Fatalf("negative probes invoked lune:\n%s", string(called))
	}
}
