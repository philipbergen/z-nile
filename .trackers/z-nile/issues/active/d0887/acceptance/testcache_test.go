package acceptance

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

const testLogMagic = "# test log\n"

func repoTop(t *testing.T) string {
	t.Helper()
	if v := strings.TrimSpace(os.Getenv("D0887_TOP")); v != "" {
		return v
	}
	cmd := exec.Command("git", "rev-parse", "--show-toplevel")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git rev-parse --show-toplevel: %v", err)
	}
	return strings.TrimSpace(string(out))
}

func znBin(t *testing.T) string {
	t.Helper()
	if v := strings.TrimSpace(os.Getenv("D0887_ZN")); v != "" {
		return v
	}
	return filepath.Join(repoTop(t), "zn")
}

func cleanEnv(extra ...string) []string {
	drop := map[string]bool{
		"GOCACHE":              true,
		"ZN_GOCACHE":           true,
		"ZN_GO_TEST_CACHE":     true,
		"ZN_GO_TEST_CACHE_DIR": true,
		"XDG_CACHE_HOME":       true,
		"HOME":                 true,
		"TMPDIR":               true,
		"GOTMPDIR":             true,
		"PICKMAN_TEST_JAIL":    true,
		"PICKMAN_FENCE_SPECS":  true,
		"ZN_BIND_MEMBERS":      true,
		"ZN_BIND_EARLY":        true,
		"GOFLAGS":              true,
	}
	var out []string
	for _, kv := range os.Environ() {
		k, _, ok := strings.Cut(kv, "=")
		if !ok || drop[k] || strings.HasPrefix(k, "ZN_TEST_") {
			continue
		}
		out = append(out, kv)
	}
	out = append(out, "GOTOOLCHAIN=local", "GOTELEMETRY=off", "ZN_LIVE=off")
	out = append(out, extra...)
	return out
}

func runCmd(t *testing.T, dir string, env []string, stdin string, name string, args ...string) (string, string, int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	cmd.Env = env
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	if err == nil {
		return stdout.String(), stderr.String(), 0
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return stdout.String(), stderr.String(), exitErr.ExitCode()
	}
	t.Fatalf("exec %s %v: %v", name, args, err)
	return "", "", 1
}

func writeFile(t *testing.T, path, content string, perm os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), perm); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func extractShellFunc(t *testing.T, text, name string) string {
	t.Helper()
	lines := strings.Split(text, "\n")
	var fn []string
	in := false
	prefix := name + "() {"
	for _, line := range lines {
		if strings.HasPrefix(line, prefix) {
			in = true
		}
		if in {
			fn = append(fn, line)
			if line == "}" {
				break
			}
		}
	}
	if len(fn) < 2 {
		t.Fatalf("could not extract %s() from z-nile/check.sh", name)
	}
	return strings.Join(fn, "\n")
}

func scanGoCache(t *testing.T, cacheDir string) (dataEntries int, testLogFiles int, testLogBytes int64) {
	t.Helper()
	err := filepath.WalkDir(cacheDir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(d.Name(), "-d") {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		buf := make([]byte, len(testLogMagic))
		n, _ := f.Read(buf)
		_ = f.Close()
		if bytes.Equal(buf[:n], []byte(testLogMagic)) {
			testLogFiles++
			testLogBytes += info.Size()
		} else {
			dataEntries++
		}
		return nil
	})
	if err != nil {
		t.Fatalf("scanGoCache %s: %v", cacheDir, err)
	}
	return dataEntries, testLogFiles, testLogBytes
}

// AC1: 2,000-stat t.TempDir() fixture run twice through go_test_guarded with go_test_cache = "on" writes 0 # test log files/bytes, keeps .a entries, and hits the cache on run 2.
func TestD0887AC1_GoTestGuardedCachesWithoutTestLog(t *testing.T) {
	t.Parallel()
	top := repoTop(t)
	zn := znBin(t)
	checkRaw, err := os.ReadFile(filepath.Join(top, "z-nile", "check.sh"))
	if err != nil {
		t.Fatalf("read check.sh: %v", err)
	}
	guardedFn := extractShellFunc(t, string(checkRaw), "go_test_guarded")

	base := t.TempDir()
	home := filepath.Join(base, "home")
	mod := filepath.Join(base, "mod")
	gocache := filepath.Join(base, "gocache")
	testcache := filepath.Join(base, "testcache")
	tmp := filepath.Join(base, "tmp")
	for _, d := range []string{home, mod, gocache, tmp} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	physTmp, err := filepath.EvalSymlinks(tmp)
	if err != nil {
		physTmp = tmp
	}
	counterFile := filepath.Join(base, "runs.txt")
	jailLog := filepath.Join(base, "jail-args.txt")

	writeFile(t, filepath.Join(mod, "go.mod"), "module example.invalid/d0887ac1\n\ngo 1.24\n", 0o644)
	writeFile(t, filepath.Join(mod, "probe_test.go"), fmt.Sprintf(`package probe

import (
	"os"
	"path/filepath"
	"testing"
)

func TestTempStats2000(t *testing.T) {
	f, err := os.OpenFile(%q, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString("run\n")
	_ = f.Close()

	dir := t.TempDir()
	p := filepath.Join(dir, "f.txt")
	if err := os.WriteFile(p, []byte("ok"), 0o644); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2000; i++ {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("stat %%d: %%v", i, err)
		}
		if i%%20 == 0 {
			h, err := os.Open(p)
			if err != nil {
				t.Fatalf("open %%d: %%v", i, err)
			}
			_ = h.Close()
		}
	}
}
`, counterFile), 0o644)

	harness := guardedFn + `
go_test_pkgs=(.)
go_test_flags() { printf '%s\n' -timeout 300s .; }
pickman_signal_jail() {
  [ "$1" = -- ] && shift
  printf '%s\n' "$*" >> "$JAIL_LOG"
  "$@"
}
go_in() {
  if [ "$1" = go ] && [ "$2" = run ] && [ "$3" = ./cmd/sigguard ]; then
    return 0
  fi
  (cd "$PROBE_DIR" && "$@")
}
go_test_guarded
`
	env := cleanEnv(
		"HOME="+home,
		"GOCACHE="+gocache,
		"ZN_GO_TEST_CACHE_DIR="+testcache,
		"TMPDIR="+physTmp,
		"GOTMPDIR="+physTmp,
		"PROBE_DIR="+mod,
		"JAIL_LOG="+jailLog,
		"ZN_BIN="+zn,
	)

	// Run 1: cold miss, executes test binary once with -count=1, writes 0 # test log bytes, populates .a cache.
	out1, err1, code1 := runCmd(t, base, env, "", "bash", "-euo", "pipefail", "-c", harness)
	if code1 != 0 {
		t.Fatalf("run 1 go_test_guarded failed (%d):\nstdout=%s\nstderr=%s", code1, out1, err1)
	}
	entries1, logs1, logBytes1 := scanGoCache(t, gocache)
	if logs1 != 0 || logBytes1 != 0 {
		t.Fatalf("run 1 wrote %d # test log files (%d bytes) into GOCACHE, want 0 files and 0 bytes", logs1, logBytes1)
	}
	if entries1 == 0 {
		t.Fatalf("run 1 left 0 compiled .a data entries in GOCACHE")
	}
	runs1, err := os.ReadFile(counterFile)
	if err != nil {
		t.Fatalf("read counter after run 1: %v", err)
	}
	if got := len(strings.Fields(string(runs1))); got != 1 {
		t.Fatalf("run 1 executed test binary %d times, want 1", got)
	}
	jailArgs, err := os.ReadFile(jailLog)
	if err != nil {
		t.Fatalf("read jail log after run 1: %v", err)
	}
	if !strings.Contains(string(jailArgs), "go test -count=1") {
		t.Fatalf("run 1 pickman_signal_jail command %q missing 'go test -count=1'", strings.TrimSpace(string(jailArgs)))
	}

	// Run 2: warm hit, does not re-execute test binary, still 0 # test log bytes and .a entries present.
	out2, err2, code2 := runCmd(t, base, env, "", "bash", "-euo", "pipefail", "-c", harness)
	if code2 != 0 {
		t.Fatalf("run 2 go_test_guarded failed (%d):\nstdout=%s\nstderr=%s", code2, out2, err2)
	}
	runs2, err := os.ReadFile(counterFile)
	if err != nil {
		t.Fatalf("read counter after run 2: %v", err)
	}
	if got := len(strings.Fields(string(runs2))); got != 1 {
		t.Fatalf("run 2 re-executed test binary (total runs=%d, want 1 cache hit)\nstdout=%s\nstderr=%s", got, out2, err2)
	}
	if !strings.Contains(out2, "(cached)") {
		t.Fatalf("run 2 stdout missing '(cached)' hit line:\n%s", out2)
	}
	entries2, logs2, logBytes2 := scanGoCache(t, gocache)
	if logs2 != 0 || logBytes2 != 0 {
		t.Fatalf("run 2 wrote %d # test log files (%d bytes) into GOCACHE, want 0", logs2, logBytes2)
	}
	if entries2 == 0 {
		t.Fatalf("run 2 left 0 compiled .a data entries in GOCACHE")
	}
}

type planRow struct {
	status     string
	pattern    string
	importPath string
	key        string
}

func parsePlan(t *testing.T, out string) map[string]planRow {
	t.Helper()
	rows := map[string]planRow{}
	for _, line := range strings.Split(strings.TrimRight(out, "\r\n"), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		parts := strings.Split(line, "\t")
		if len(parts) != 4 {
			t.Fatalf("unexpected test-plan line %q (want 4 tab fields)", line)
		}
		rows[parts[1]] = planRow{
			status:     parts[0],
			pattern:    parts[1],
			importPath: parts[2],
			key:        parts[3],
		}
	}
	return rows
}

// AC2: test-plan and test-record invalidate on source/test/testdata/dep/go.mod/flag/env changes, ignore TMPDIR changes, and fail closed on disabled/jail/symlink/corrupt states.
func TestD0887AC2_TestCacheInvalidationAndFailClosed(t *testing.T) {
	t.Parallel()
	zn := znBin(t)
	base := t.TempDir()
	home := filepath.Join(base, "home")
	mod := filepath.Join(base, "mod")
	testcache := filepath.Join(base, "testcache")
	tmpA := filepath.Join(base, "tmp-a")
	tmpB := filepath.Join(base, "tmp-b")
	for _, d := range []string{home, mod, tmpA, tmpB} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	writeFile(t, filepath.Join(mod, "go.mod"), "module example.invalid/d0887ac2\n\ngo 1.24\n", 0o644)
	writeFile(t, filepath.Join(mod, "dep", "dep.go"), "package dep\n\nfunc Val() int { return 1 }\n", 0o644)
	writeFile(t, filepath.Join(mod, "pkg", "pkg.go"), "package pkg\n\nimport \"example.invalid/d0887ac2/dep\"\n\nfunc Get() int { return dep.Val() }\n", 0o644)
	writeFile(t, filepath.Join(mod, "pkg", "pkg_test.go"), "package pkg\n\nimport \"testing\"\n\nfunc TestGet(t *testing.T) { if Get() != 1 { t.Fatal(\"bad\") } }\n", 0o644)
	writeFile(t, filepath.Join(mod, "pkg", "testdata", "in.txt"), "v1\n", 0o644)

	baseEnv := cleanEnv("HOME="+home, "ZN_GO_TEST_CACHE_DIR="+testcache, "TMPDIR="+tmpA, "GOTMPDIR="+tmpA)
	hex64 := regexp.MustCompile(`^[0-9a-f]{64}$`)

	plan := func(env []string, flags string) map[string]planRow {
		t.Helper()
		out, stderr, code := runCmd(t, mod, env, "", zn, "gocache", "test-plan", "--flags", flags, "--", "./dep", "./pkg")
		if code != 0 {
			t.Fatalf("test-plan failed (%d): stdout=%q stderr=%q", code, out, stderr)
		}
		return parsePlan(t, out)
	}
	record := func(env []string, rows map[string]planRow) {
		t.Helper()
		var buf strings.Builder
		for _, r := range rows {
			fmt.Fprintf(&buf, "%s\t%s\n", r.importPath, r.key)
		}
		out, stderr, code := runCmd(t, mod, env, buf.String(), zn, "gocache", "test-record")
		if code != 0 {
			t.Fatalf("test-record failed (%d): stdout=%q stderr=%q", code, out, stderr)
		}
	}

	// 1. Cold miss -> record -> warm hit.
	r1 := plan(baseEnv, "-count=1 -timeout 300s")
	for _, p := range []string{"./dep", "./pkg"} {
		row, ok := r1[p]
		if !ok || row.status != "MISS" || !hex64.MatchString(row.key) {
			t.Fatalf("cold plan[%s] = %+v, want MISS with 64-hex key", p, row)
		}
	}
	record(baseEnv, r1)
	r2 := plan(baseEnv, "-count=1 -timeout 300s")
	if r2["./dep"].status != "HIT" || r2["./pkg"].status != "HIT" {
		t.Fatalf("warm plan = %+v, want HIT for both", r2)
	}

	// 2. TMPDIR/GOTMPDIR change stays HIT.
	tmpEnv := cleanEnv("HOME="+home, "ZN_GO_TEST_CACHE_DIR="+testcache, "TMPDIR="+tmpB, "GOTMPDIR="+tmpB)
	rTmp := plan(tmpEnv, "-count=1 -timeout 300s")
	if rTmp["./dep"].status != "HIT" || rTmp["./pkg"].status != "HIT" {
		t.Fatalf("TMPDIR change invalidated cache: %+v", rTmp)
	}

	// 3. Flag change -> MISS.
	rFlag := plan(baseEnv, "-count=1 -timeout 300s -short")
	if rFlag["./pkg"].status != "MISS" || rFlag["./pkg"].key == r1["./pkg"].key {
		t.Fatalf("flag change did not invalidate ./pkg: %+v", rFlag["./pkg"])
	}

	// 4. Tracked test env change -> MISS.
	saltEnv := cleanEnv("HOME="+home, "ZN_GO_TEST_CACHE_DIR="+testcache, "TMPDIR="+tmpA, "GOTMPDIR="+tmpA, "ZN_TEST_SALT=changed")
	rEnv := plan(saltEnv, "-count=1 -timeout 300s")
	if rEnv["./pkg"].status != "MISS" || rEnv["./pkg"].key == r1["./pkg"].key {
		t.Fatalf("tracked env change did not invalidate ./pkg: %+v", rEnv["./pkg"])
	}

	// 5. Own testdata change invalidates ./pkg only; ./dep stays HIT.
	writeFile(t, filepath.Join(mod, "pkg", "testdata", "in.txt"), "v2\n", 0o644)
	rTD := plan(baseEnv, "-count=1 -timeout 300s")
	if rTD["./pkg"].status != "MISS" || rTD["./dep"].status != "HIT" {
		t.Fatalf("testdata change: pkg=%+v dep=%+v, want pkg=MISS dep=HIT", rTD["./pkg"], rTD["./dep"])
	}
	record(baseEnv, map[string]planRow{"./pkg": rTD["./pkg"]})

	// 6. Own test file change invalidates ./pkg only; ./dep stays HIT.
	writeFile(t, filepath.Join(mod, "pkg", "pkg_test.go"), "package pkg\n\nimport \"testing\"\n\nfunc TestGet(t *testing.T) { if Get() != 1 { t.Fatal(\"bad2\") } }\n", 0o644)
	rTest := plan(baseEnv, "-count=1 -timeout 300s")
	if rTest["./pkg"].status != "MISS" || rTest["./dep"].status != "HIT" {
		t.Fatalf("test file change: pkg=%+v dep=%+v, want pkg=MISS dep=HIT", rTest["./pkg"], rTest["./dep"])
	}
	record(baseEnv, map[string]planRow{"./pkg": rTest["./pkg"]})

	// 7. Transitive dep change invalidates BOTH ./dep and ./pkg.
	writeFile(t, filepath.Join(mod, "dep", "dep.go"), "package dep\n\nfunc Val() int { return 2 }\n", 0o644)
	rDep := plan(baseEnv, "-count=1 -timeout 300s")
	if rDep["./dep"].status != "MISS" || rDep["./pkg"].status != "MISS" {
		t.Fatalf("transitive dep change: dep=%+v pkg=%+v, want both MISS", rDep["./dep"], rDep["./pkg"])
	}
	record(baseEnv, rDep)

	// 8. go.mod change invalidates BOTH.
	writeFile(t, filepath.Join(mod, "go.mod"), "module example.invalid/d0887ac2\n\ngo 1.24.0\n", 0o644)
	rMod := plan(baseEnv, "-count=1 -timeout 300s")
	if rMod["./dep"].status != "MISS" || rMod["./pkg"].status != "MISS" {
		t.Fatalf("go.mod change: dep=%+v pkg=%+v, want both MISS", rMod["./dep"], rMod["./pkg"])
	}
	record(baseEnv, rMod)

	// 9. ZN_GO_TEST_CACHE=off and PICKMAN_TEST_JAIL (without explicit dir) fail closed as uncacheable MISS.
	offEnv := cleanEnv("HOME="+home, "ZN_GO_TEST_CACHE_DIR="+testcache, "ZN_GO_TEST_CACHE=off")
	rOff := plan(offEnv, "-count=1 -timeout 300s")
	if rOff["./pkg"].status != "MISS" || rOff["./pkg"].key != "" {
		t.Fatalf("ZN_GO_TEST_CACHE=off: got %+v, want MISS with empty key", rOff["./pkg"])
	}
	jailEnv := cleanEnv("HOME="+home, "PICKMAN_TEST_JAIL=sandbox-exec")
	rJail := plan(jailEnv, "-count=1 -timeout 300s")
	if rJail["./pkg"].status != "MISS" || rJail["./pkg"].key != "" {
		t.Fatalf("PICKMAN_TEST_JAIL without explicit dir: got %+v, want MISS with empty key", rJail["./pkg"])
	}

	// 10. Symlinked cache dir fails closed on test-plan and refuses test-record.
	symDir := filepath.Join(base, "sym-testcache")
	if err := os.Symlink(testcache, symDir); err != nil {
		t.Fatal(err)
	}
	symEnv := cleanEnv("HOME="+home, "ZN_GO_TEST_CACHE_DIR="+symDir)
	rSym := plan(symEnv, "-count=1 -timeout 300s")
	if rSym["./pkg"].status != "MISS" || rSym["./pkg"].key != "" {
		t.Fatalf("symlink cache dir: got %+v, want MISS with empty key", rSym["./pkg"])
	}
	_, _, symRecCode := runCmd(t, mod, symEnv, fmt.Sprintf("%s\t%s\n", rMod["./pkg"].importPath, rMod["./pkg"].key), zn, "gocache", "test-record")
	if symRecCode == 0 {
		t.Fatalf("test-record accepted symlinked cache dir %s", symDir)
	}

	// 11. Corrupt receipt fails closed as MISS.
	receiptPath := filepath.Join(testcache, rMod["./pkg"].key[:2], rMod["./pkg"].key+".json")
	writeFile(t, receiptPath, `{"version":1,"key":"`+rMod["./pkg"].key+`","pkg":"`+rMod["./pkg"].importPath+`","ok":true,"extra":1}`, 0o644)
	rCorrupt := plan(baseEnv, "-count=1 -timeout 300s")
	if rCorrupt["./pkg"].status != "MISS" {
		t.Fatalf("corrupt receipt with unknown field hit cache: %+v", rCorrupt["./pkg"])
	}
}

// AC3: z-nile/settings.toml omits go_test_cache = "on", go_test_flags preserves c0609/d0760, and go_test_guarded strips bind env and falls back fail-closed to -count=1 on test-plan failure.
func TestD0887AC3_SettingsAndFallbackContracts(t *testing.T) {
	t.Parallel()
	top := repoTop(t)
	settingsRaw, err := os.ReadFile(filepath.Join(top, "z-nile", "settings.toml"))
	if err != nil {
		t.Fatalf("read settings.toml: %v", err)
	}
	if regexp.MustCompile(`(?m)^\s*go_test_cache\s*=`).Match(settingsRaw) {
		t.Fatalf("z-nile/settings.toml must omit go_test_cache:\n%s", settingsRaw)
	}

	checkRaw, err := os.ReadFile(filepath.Join(top, "z-nile", "check.sh"))
	if err != nil {
		t.Fatalf("read check.sh: %v", err)
	}
	checkText := string(checkRaw)
	if !strings.Contains(checkText, "pickman_signal_jail -- go test") {
		t.Fatalf("z-nile/check.sh missing 'pickman_signal_jail -- go test'")
	}
	guardedFn := extractShellFunc(t, checkText, "go_test_guarded")

	base := t.TempDir()
	home := filepath.Join(base, "home")
	mod := filepath.Join(base, "mod")
	gocache := filepath.Join(base, "gocache")
	tmp := filepath.Join(base, "tmp")
	for _, d := range []string{home, mod, gocache, tmp} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	seenFile := filepath.Join(base, "seen.txt")
	brokenZn := filepath.Join(base, "broken-zn")
	writeFile(t, brokenZn, "#!/usr/bin/env bash\nexit 1\n", 0o755)
	writeFile(t, filepath.Join(mod, "go.mod"), "module example.invalid/d0887ac3\n\ngo 1.24\n", 0o644)
	writeFile(t, filepath.Join(mod, "fallback_test.go"), fmt.Sprintf(`package fallback

import (
	"os"
	"testing"
)

func TestFallbackEnv(t *testing.T) {
	got := "BM=" + os.Getenv("ZN_BIND_MEMBERS") + ";BE=" + os.Getenv("ZN_BIND_EARLY") + ";K=" + os.Getenv("KEEP_D0887")
	if err := os.WriteFile(%q, []byte(got), 0o644); err != nil {
		t.Fatal(err)
	}
	if os.Getenv("ZN_BIND_MEMBERS") != "" || os.Getenv("ZN_BIND_EARLY") != "" {
		t.Fatalf("leaked bind env: %%s", got)
	}
}
`, seenFile), 0o644)

	harness := guardedFn + `
go_test_pkgs=(.)
go_test_flags() { printf '%s\n' -timeout 300s .; }
pickman_signal_jail() { [ "$1" = -- ] && shift; "$@"; }
go_in() {
  if [ "$1" = go ] && [ "$2" = run ] && [ "$3" = ./cmd/sigguard ]; then
    return 0
  fi
  (cd "$PROBE_DIR" && "$@")
}
go_test_guarded
`
	env := cleanEnv(
		"HOME="+home,
		"GOCACHE="+gocache,
		"TMPDIR="+tmp,
		"GOTMPDIR="+tmp,
		"PROBE_DIR="+mod,
		"ZN_BIN="+brokenZn,
		"ZN_BIND_MEMBERS=c0999",
		"ZN_BIND_EARLY=1",
		"KEEP_D0887=ok",
	)
	out, stderr, code := runCmd(t, base, env, "", "bash", "-euo", "pipefail", "-c", harness)
	if code != 0 {
		t.Fatalf("go_test_guarded fallback failed (%d):\nstdout=%s\nstderr=%s", code, out, stderr)
	}
	seen, err := os.ReadFile(seenFile)
	if err != nil {
		t.Fatalf("read seen.txt: %v", err)
	}
	if string(seen) != "BM=;BE=;K=ok" {
		t.Fatalf("fallback child saw %q, want %q", string(seen), "BM=;BE=;K=ok")
	}
	_, logs, logBytes := scanGoCache(t, gocache)
	if logs != 0 || logBytes != 0 {
		t.Fatalf("fallback path wrote %d # test log files (%d bytes), want 0 (must keep -count=1)", logs, logBytes)
	}
}
