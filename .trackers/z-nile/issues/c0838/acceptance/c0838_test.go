// c0838 acceptance checks (black-box, standard library only).
// AC1 verifies `./zn affected --go` parity with `cmd/goaffected` (selection, flags, --base git-diff, exit codes).
// AC2 verifies `z-nile/check.sh` invokes `./zn affected --go` (never `go run ./cmd/goaffected`), handles errors,
// falls back when `z-nile/go/go.mod` is absent, and passes GOCACHE via `go_shared_cache`.
package c0838_test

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
	buildOnce     sync.Once
	builtZn       string
	builtAffected string
	buildErr      error
)

func repoRoot(t *testing.T) string {
	t.Helper()
	if top := strings.TrimSpace(os.Getenv("C0838_TOP")); top != "" {
		return top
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

func buildBinaries(t *testing.T, root string) (string, string) {
	t.Helper()
	buildOnce.Do(func() {
		outDir := filepath.Join(root, ".cache", "c0838-bin")
		if err := os.MkdirAll(outDir, 0o755); err != nil {
			buildErr = err
			return
		}
		goDir := filepath.Join(root, "z-nile", "go")
		env := append(os.Environ(), "GOTOOLCHAIN=local", "GOTELEMETRY=off")
		for _, target := range []struct {
			pkg  string
			name string
			dst  *string
		}{
			{"./cmd/zn", "zn", &builtZn},
			{"./cmd/goaffected", "goaffected", &builtAffected},
		} {
			out := filepath.Join(outDir, target.name)
			cmd := exec.Command("go", "build", "-buildvcs=false", "-o", out, target.pkg)
			cmd.Dir = goDir
			cmd.Env = env
			if msg, err := cmd.CombinedOutput(); err != nil {
				buildErr = err
				t.Errorf("go build %s failed: %v\n%s", target.pkg, err, msg)
				return
			}
			*target.dst = out
		}
	})
	if buildErr != nil || builtZn == "" || builtAffected == "" {
		t.Fatalf("binaries unavailable: %v", buildErr)
	}
	return builtZn, builtAffected
}

func runCmd(t *testing.T, dir string, env []string, name string, args ...string) (int, string, string) {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = env
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err := cmd.Run()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			t.Fatalf("exec %s %v: %v", name, args, err)
		}
	}
	return code, out.String(), errOut.String()
}

func writeFile(t *testing.T, path, body string, perm os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), perm); err != nil {
		t.Fatal(err)
	}
}

func copyDir(t *testing.T, src, dst string) {
	t.Helper()
	entries, err := os.ReadDir(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		sp := filepath.Join(src, e.Name())
		dp := filepath.Join(dst, e.Name())
		if e.IsDir() {
			copyDir(t, sp, dp)
			continue
		}
		b, err := os.ReadFile(sp)
		if err != nil {
			t.Fatal(err)
		}
		info, err := e.Info()
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dp, b, info.Mode()); err != nil {
			t.Fatal(err)
		}
	}
}

func cleanEnv(extra ...string) []string {
	var env []string
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "GOTELEMETRY=") || strings.HasPrefix(kv, "GOTOOLCHAIN=") {
			continue
		}
		env = append(env, kv)
	}
	env = append(env, "GOTOOLCHAIN=local", "GOTELEMETRY=off")
	env = append(env, extra...)
	return env
}

func filterEnvKeys(base []string, drop ...string) []string {
	dropMap := make(map[string]bool, len(drop))
	for _, k := range drop {
		dropMap[k] = true
	}
	var out []string
	for _, kv := range base {
		k, _, _ := strings.Cut(kv, "=")
		if dropMap[k] {
			continue
		}
		out = append(out, kv)
	}
	return out
}

func cleanPath() string {
	var out []string
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if dir == "" || strings.HasSuffix(filepath.ToSlash(filepath.Clean(dir)), "/z-nile/bin") {
			continue
		}
		out = append(out, dir)
	}
	return strings.Join(out, string(os.PathListSeparator))
}

func initFixtureModule(t *testing.T) (string, string) {
	t.Helper()
	tmp := t.TempDir()
	mod := filepath.Join(tmp, "custom-go")
	writeFile(t, filepath.Join(tmp, "z-nile", "projects.toml"), "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n", 0o644)
	writeFile(t, filepath.Join(mod, "go.mod"), "module example.com/fix\n\ngo 1.24\n", 0o644)
	writeFile(t, filepath.Join(mod, "shared", "shared.go"), "package shared\n\nfunc V() int { return 1 }\n", 0o644)
	writeFile(t, filepath.Join(mod, "dep", "dep.go"), "package dep\n\nimport \"example.com/fix/shared\"\n\nfunc D() int { return shared.V() }\n", 0o644)
	writeFile(t, filepath.Join(mod, "leaf", "leaf.go"), "package leaf\n\nfunc L() int { return 2 }\n", 0o644)

	gitEnv := cleanEnv(
		"PATH="+cleanPath(),
		"GIT_AUTHOR_NAME=c0838",
		"GIT_AUTHOR_EMAIL=c0838@example.invalid",
		"GIT_COMMITTER_NAME=c0838",
		"GIT_COMMITTER_EMAIL=c0838@example.invalid",
	)
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"add", "-A"},
		{"commit", "-qm", "seed fixture"},
	} {
		if code, out, errOut := runCmd(t, tmp, gitEnv, "git", args...); code != 0 {
			t.Fatalf("git %v failed (%d): %s%s", args, code, out, errOut)
		}
	}
	return tmp, mod
}

func TestC0838AC1_AffectedGoParity(t *testing.T) {
	root := repoRoot(t)
	znBin, gaBin := buildBinaries(t, root)
	env := cleanEnv("PATH=" + cleanPath())

	fixRoot, fixMod := initFixtureModule(t)

	// 1. Parity on explicit path args: reverse closure, ./..., empty output, and --flag=value syntax.
	for _, tc := range []struct {
		name      string
		extraArgs []string
		wantOut   string
	}{
		{
			name:      "reverse closure",
			extraArgs: []string{"--repo-root", fixRoot, "--go-dir", fixMod, "--go-prefix", "custom-go", "--", "custom-go/shared/shared.go"},
			wantOut:   "./dep\n./shared\n",
		},
		{
			name:      "go.mod selects all",
			extraArgs: []string{"--repo-root=" + fixRoot, "--go-dir=" + fixMod, "--go-prefix=custom-go", "--", "custom-go/go.mod"},
			wantOut:   "./...\n",
		},
		{
			name:      "unrelated path selects nothing",
			extraArgs: []string{"--repo-root", fixRoot, "--go-dir", fixMod, "--go-prefix", "custom-go", "--", "docs/readme.md"},
			wantOut:   "",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			gaCode, gaOut, gaErr := runCmd(t, fixRoot, env, gaBin, tc.extraArgs...)
			znArgs := append([]string{"affected", "--go"}, tc.extraArgs...)
			znCode, znOut, znErr := runCmd(t, fixRoot, env, znBin, znArgs...)
			if gaCode != 0 || znCode != 0 {
				t.Fatalf("exit mismatch: goaffected=%d (%q) zn=%d (%q)", gaCode, gaErr, znCode, znErr)
			}
			if znOut != gaOut || znOut != tc.wantOut {
				t.Fatalf("output mismatch: got=%q goaffected=%q want=%q", znOut, gaOut, tc.wantOut)
			}
		})
	}

	// 2. --base git-diff mode with no positional files.
	writeFile(t, filepath.Join(fixMod, "leaf", "leaf.go"), "package leaf\n\nfunc L() int { return 3 }\n", 0o644)
	gitEnv := cleanEnv(
		"PATH="+cleanPath(),
		"GIT_AUTHOR_NAME=c0838",
		"GIT_AUTHOR_EMAIL=c0838@example.invalid",
		"GIT_COMMITTER_NAME=c0838",
		"GIT_COMMITTER_EMAIL=c0838@example.invalid",
	)
	if code, out, errOut := runCmd(t, fixRoot, gitEnv, "git", "add", "-A"); code != 0 {
		t.Fatalf("git add: %d %s%s", code, out, errOut)
	}
	baseArgs := []string{"--repo-root", fixRoot, "--go-dir", fixMod, "--go-prefix", "custom-go", "--base", "HEAD"}
	gaCode, gaOut, gaErr := runCmd(t, fixRoot, env, gaBin, baseArgs...)
	znCode, znOut, znErr := runCmd(t, fixRoot, env, znBin, append([]string{"affected", "--go"}, baseArgs...)...)
	if gaCode != 0 || znCode != 0 || znOut != gaOut || znOut != "./leaf\n" {
		t.Fatalf("--base mode mismatch: ga=(%d,%q,%q) zn=(%d,%q,%q) want=./leaf", gaCode, gaOut, gaErr, znCode, znOut, znErr)
	}

	// 3. Unknown flag exits 2 with empty stdout and goaffected: on stderr.
	badCode, badOut, badErr := runCmd(t, fixRoot, env, znBin, "affected", "--go", "--bogus-flag")
	if badCode != 2 || badOut != "" || !strings.Contains(badErr, "goaffected:") {
		t.Fatalf("unknown flag: code=%d out=%q err=%q (want exit 2, empty stdout, goaffected: stderr)", badCode, badOut, badErr)
	}

	// 4. -- --go stays in normal affected mode (not treated as --go mode).
	passCode, passOut, passErr := runCmd(t, fixRoot, env, znBin, "affected", "--", "--go")
	if passCode != 0 || strings.Contains(passErr, "goaffected:") || passOut != "" {
		t.Fatalf("-- --go passthrough failed: code=%d out=%q err=%q", passCode, passOut, passErr)
	}

	// 5. LoadGraph error exits 1 with goaffected: on stderr.
	missingMod := filepath.Join(t.TempDir(), "does-not-exist")
	errCode, errOut, errErr := runCmd(t, fixRoot, env, znBin, "affected", "--go", "--repo-root", fixRoot, "--go-dir", missingMod, "--go-prefix", "custom-go", "--", "custom-go/leaf/leaf.go")
	if errCode != 1 || errOut != "" || !strings.Contains(errErr, "goaffected:") || !strings.Contains(errErr, "go list -deps") {
		t.Fatalf("LoadGraph error mismatch: code=%d out=%q err=%q", errCode, errOut, errErr)
	}
}

func TestC0838AC2_GateUsesZnAffectedGo(t *testing.T) {
	root := repoRoot(t)
	checkPath := filepath.Join(root, "z-nile", "check.sh")
	checkRaw, err := os.ReadFile(checkPath)
	if err != nil {
		t.Fatalf("read z-nile/check.sh: %v", err)
	}
	checkSrc := string(checkRaw)
	for _, rawLine := range strings.Split(checkSrc, "\n") {
		trimmed := strings.TrimSpace(rawLine)
		if strings.HasPrefix(trimmed, "#") {
			continue
		}
		if strings.Contains(trimmed, "go run ./cmd/goaffected") {
			t.Errorf("z-nile/check.sh still runs go run ./cmd/goaffected: %s", trimmed)
		}
	}
	if !strings.Contains(checkSrc, `mktemp "${TMPDIR:-/tmp}/zn-goaffected.XXXXXX"`) {
		t.Errorf("z-nile/check.sh must preserve mktemp zn-goaffected.XXXXXX allowlisted by c0194/c0764")
	}
	if !strings.Contains(checkSrc, "< <(printf '%s\\n' \"$go_sel\")") {
		t.Errorf("z-nile/check.sh must preserve process substitution for go_sel (d0785)")
	}

	tmp := t.TempDir()
	repo := filepath.Join(tmp, "repo")
	stubBin := filepath.Join(tmp, "stub-bin")
	fakeHome := filepath.Join(tmp, "home")
	znLog := filepath.Join(tmp, "zn.log")
	goLog := filepath.Join(tmp, "go.log")
	realCache := filepath.Join(fakeHome, ".cache")
	symCache := filepath.Join(tmp, "xdg-link")
	for _, d := range []string{repo, stubBin, realCache, filepath.Join(fakeHome, ".lune", ".typedefs", "0.10.5")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(realCache, symCache); err != nil {
		t.Fatal(err)
	}

	writeFile(t, filepath.Join(repo, "z-nile", "check.sh"), checkSrc, 0o755)
	copyDir(t, filepath.Join(root, "z-nile", "lib"), filepath.Join(repo, "z-nile", "lib"))
	writeFile(t, filepath.Join(repo, "z-nile", "projects.toml"), "[projects.z-nile]\nroot = \".trackers/z-nile\"\n", 0o644)
	writeFile(t, filepath.Join(repo, "z-nile", "settings.toml"), "[gate]\nluau_specs = \"suspended\"\n", 0o644)
	writeFile(t, filepath.Join(repo, ".luaurc"), "{}\n", 0o644)
	writeFile(t, filepath.Join(repo, "z-nile", "go", "go.mod"), "module znile\n\ngo 1.24\n", 0o644)

	znStub := `#!/bin/sh
printf 'ARGS=%s GOCACHE=%s\n' "$*" "${GOCACHE:-}" >> "$C0838_ZN_LOG"
case "${1:-}" in
  roots)
    if [ "${2:-}" = --projects ]; then
      printf 'z-nile\tz-nile\t.trackers/z-nile\n'
    else
      echo z-nile
    fi
    exit 0
    ;;
  affected)
    if [ "${2:-}" = --go ]; then
      if [ "${C0838_FAIL_GO:-}" = 1 ]; then
        echo "goaffected: go list -deps failed" >&2
        exit 1
      fi
      printf './internal/alpha\n./internal/beta\n'
      exit 0
    fi
    if [ "${2:-}" = --touches ]; then
      echo "${C0838_TOUCHED:-no}"
      exit 0
    fi
    echo no
    exit 0
    ;;
  *)
    exit 0
    ;;
esac
`
	writeFile(t, filepath.Join(repo, "zn"), znStub, 0o755)
	writeFile(t, filepath.Join(stubBin, "zn"), znStub, 0o755)

	goStub := `#!/bin/sh
printf 'GO=%s\n' "$*" >> "$C0838_GO_LOG"
if [ "${1:-}" = version ]; then echo "go version go1.24.0 darwin/arm64"; exit 0; fi
if [ "${1:-}" = env ] && [ "${2:-}" = GOVERSION ]; then echo "go1.24.0"; exit 0; fi
exit 0
`
	writeFile(t, filepath.Join(stubBin, "go"), goStub, 0o755)
	for _, tool := range []string{"stylua", "selene", "luau-lsp", "curl", "lune"} {
		body := "#!/bin/sh\nexit 0\n"
		if tool == "lune" {
			body = "#!/bin/sh\nif [ \"${1:-}\" = --version ]; then echo \"lune 0.10.5\"; fi\nexit 0\n"
		}
		writeFile(t, filepath.Join(stubBin, tool), body, 0o755)
	}

	gitEnv := cleanEnv(
		"PATH="+cleanPath(),
		"GIT_AUTHOR_NAME=c0838",
		"GIT_AUTHOR_EMAIL=c0838@example.invalid",
		"GIT_COMMITTER_NAME=c0838",
		"GIT_COMMITTER_EMAIL=c0838@example.invalid",
	)
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"add", "-A"},
		{"commit", "-qm", "seed"},
	} {
		if code, out, errOut := runCmd(t, repo, gitEnv, "git", args...); code != 0 {
			t.Fatalf("git %v failed (%d): %s%s", args, code, out, errOut)
		}
	}

	baseEnv := func(extra ...string) []string {
		base := filterEnvKeys(cleanEnv(), "ZN_SCRATCH_DIR", "GOCACHE", "GOTMPDIR", "HOME", "XDG_CACHE_HOME", "PATH", "ZN_GO_BIN", "ZN_PREBUILT_ZN", "ZN_MEASURED")
		return append(base, append([]string{
			"PATH=" + stubBin + string(os.PathListSeparator) + cleanPath(),
			"HOME=" + fakeHome,
			"XDG_CACHE_HOME=" + symCache,
			"ZN_GO_BIN=" + filepath.Join(stubBin, "zn"),
			"ZN_MEASURED=1",
			"ZN_PROOF_CACHE=off",
			"ZN_STATIC_CACHE=off",
			"ZN_LIVE=off",
			"PICKMAN_WATCH_NET=off",
			"C0838_ZN_LOG=" + znLog,
			"C0838_GO_LOG=" + goLog,
		}, extra...)...)
	}

	// 1. Normal --affected --plan calls ./zn affected --go with non-empty GOCACHE, never go run ./cmd/goaffected.
	_ = os.Remove(znLog)
	_ = os.Remove(goLog)
	code, out, errOut := runCmd(t, repo, baseEnv(), "bash", "z-nile/check.sh", "--project", "z-nile", "--affected", "--plan")
	if code != 0 {
		t.Fatalf("normal plan exit %d:\nstdout=%s\nstderr=%s", code, out, errOut)
	}
	if want := "go test: pickman_signal_jail -- go test ./internal/alpha ./internal/beta in z-nile/go"; !strings.Contains(out, want) {
		t.Fatalf("normal plan missing %q:\nstdout=%s\nstderr=%s", want, out, errOut)
	}
	znLogBytes, err := os.ReadFile(znLog)
	if err != nil {
		t.Fatalf("read zn.log: %v", err)
	}
	foundGoCall := false
	for _, line := range strings.Split(string(znLogBytes), "\n") {
		if strings.Contains(line, "ARGS=affected --go --repo-root ") {
			foundGoCall = true
			if strings.HasSuffix(strings.TrimSpace(line), "GOCACHE=") {
				t.Errorf("./zn affected --go called with empty GOCACHE: %s", line)
			}
		}
	}
	if !foundGoCall {
		t.Fatalf("z-nile/check.sh did not invoke ./zn affected --go; zn.log:\n%s", znLogBytes)
	}
	if goLogBytes, err := os.ReadFile(goLog); err == nil && strings.Contains(string(goLogBytes), "goaffected") {
		t.Errorf("z-nile/check.sh still invoked goaffected via go:\n%s", goLogBytes)
	}

	// 2. Selector failure exits non-zero -> falls back to ./... and prints error once on stderr.
	code, out, errOut = runCmd(t, repo, baseEnv("C0838_FAIL_GO=1", "C0838_TOUCHED=yes"), "bash", "z-nile/check.sh", "--project", "z-nile", "--affected", "--plan")
	if code != 0 {
		t.Fatalf("failing selector plan exit %d:\nstdout=%s\nstderr=%s", code, out, errOut)
	}
	if want := "go test: pickman_signal_jail -- go test ./... in z-nile/go"; !strings.Contains(out, want) {
		t.Fatalf("failing selector plan missing %q:\nstdout=%s\nstderr=%s", want, out, errOut)
	}
	wantMsg := "check.sh: goaffected failed (goaffected: go list -deps failed): testing ./... when z-nile/go changed"
	if n := strings.Count(errOut, wantMsg); n != 1 {
		t.Fatalf("expected stderr message %q once, got %d:\n%s", wantMsg, n, errOut)
	}

	// 3. Missing z-nile/go/go.mod -> silent fallback to ./... when z-nile/go touched, none when untouched.
	if err := os.Remove(filepath.Join(repo, "z-nile", "go", "go.mod")); err != nil {
		t.Fatal(err)
	}
	code, out, errOut = runCmd(t, repo, baseEnv("C0838_TOUCHED=yes"), "bash", "z-nile/check.sh", "--project", "z-nile", "--affected", "--plan")
	if code != 0 || !strings.Contains(out, "go test: pickman_signal_jail -- go test ./... in z-nile/go") || strings.Contains(errOut, "goaffected failed") {
		t.Fatalf("missing go.mod (touched=yes): code=%d out=%s err=%s", code, out, errOut)
	}
	code, out, errOut = runCmd(t, repo, baseEnv("C0838_TOUCHED=no"), "bash", "z-nile/check.sh", "--project", "z-nile", "--affected", "--plan")
	if code != 0 || strings.Contains(out, "go test:") || strings.Contains(errOut, "goaffected failed") {
		t.Fatalf("missing go.mod (touched=no): code=%d out=%s err=%s", code, out, errOut)
	}
}
