package d0760_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const testLogMagic = "# test log\n"

func topDir(t *testing.T) string {
	t.Helper()
	if v := strings.TrimSpace(os.Getenv("D0760_TOP")); v != "" {
		return v
	}
	t.Fatal("D0760_TOP is not set")
	return ""
}

func znBin(t *testing.T) string {
	t.Helper()
	if v := strings.TrimSpace(os.Getenv("D0760_ZN")); v != "" {
		return v
	}
	t.Fatal("D0760_ZN is not set")
	return ""
}

func writeFile(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func copyFile(t *testing.T, src, dst string, mode os.FileMode) {
	t.Helper()
	data, err := os.ReadFile(src)
	if err != nil {
		t.Fatalf("read %s: %v", src, err)
	}
	writeFile(t, dst, string(data), mode)
}

func runCmd(t *testing.T, dir string, env []string, name string, args ...string) (string, string, int) {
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
			t.Fatalf("exec %s %v failed: %v", name, args, err)
		}
	}
	return stdout.String(), stderr.String(), code
}

func cleanEnv(extra ...string) []string {
	var out []string
	for _, kv := range os.Environ() {
		k, _, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		switch k {
		case "GOCACHE", "ZN_GOCACHE", "XDG_CACHE_HOME", "ZN_GO_TEST_CACHE", "HOME", "GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR":
			continue
		}
		out = append(out, kv)
	}
	out = append(out, "GIT_CONFIG_NOSYSTEM=1", "GOTELEMETRY=off", "GOTOOLCHAIN=local")
	out = append(out, extra...)
	return out
}

func scanGoCache(t *testing.T, cacheDir string) (totalEntries, testLogFiles int) {
	t.Helper()
	entries, err := os.ReadDir(cacheDir)
	if err != nil {
		t.Fatalf("readdir %s: %v", cacheDir, err)
	}
	for _, ent := range entries {
		if !ent.IsDir() || len(ent.Name()) != 2 {
			continue
		}
		shard := filepath.Join(cacheDir, ent.Name())
		files, err := os.ReadDir(shard)
		if err != nil {
			t.Fatalf("readdir shard %s: %v", shard, err)
		}
		for _, f := range files {
			if f.IsDir() {
				continue
			}
			name := f.Name()
			if strings.HasSuffix(name, "-a") || strings.HasSuffix(name, "-d") {
				totalEntries++
			}
			if !strings.HasSuffix(name, "-d") {
				continue
			}
			fp, err := os.Open(filepath.Join(shard, name))
			if err != nil {
				t.Fatalf("open %s: %v", name, err)
			}
			var buf [len(testLogMagic)]byte
			n, _ := io.ReadFull(fp, buf[:])
			_ = fp.Close()
			if n == len(testLogMagic) && string(buf[:]) == testLogMagic {
				testLogFiles++
			}
		}
	}
	return totalEntries, testLogFiles
}

// AC1: z-nile/settings.toml omits go_test_cache = "on" so zn settings prints "off" and check.sh emits -count=1.
func TestD0760AC1_SettingsDisablesGoTestCache(t *testing.T) {
	t.Parallel()
	top := topDir(t)
	zn := znBin(t)

	settingsBytes, err := os.ReadFile(filepath.Join(top, "z-nile", "settings.toml"))
	if err != nil {
		t.Fatalf("read z-nile/settings.toml: %v", err)
	}
	settingsText := string(settingsBytes)
	if !strings.Contains(settingsText, `mode = "in-repo"`) {
		t.Fatalf("z-nile/settings.toml missing mode = \"in-repo\":\n%s", settingsText)
	}
	goTestCacheLineRe := regexp.MustCompile(`(?m)^\s*go_test_cache\s*=`)
	if goTestCacheLineRe.MatchString(settingsText) {
		t.Fatalf("z-nile/settings.toml must omit go_test_cache = \"on\":\n%s", settingsText)
	}

	checkBytes, err := os.ReadFile(filepath.Join(top, "z-nile", "check.sh"))
	if err != nil {
		t.Fatalf("read z-nile/check.sh: %v", err)
	}
	helperRe := regexp.MustCompile(`(?s)\ngo_test_flags\(\) \{\n(.*?)\n\}\n`)
	m := helperRe.FindStringSubmatch(string(checkBytes))
	if m == nil {
		t.Fatal("z-nile/check.sh missing go_test_flags() helper")
	}

	base := t.TempDir()
	home := filepath.Join(base, "home")
	repo := filepath.Join(base, "repo")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	env := cleanEnv("HOME=" + home)

	if _, stderr, code := runCmd(t, base, env, "git", "init", "-q", "-b", "main", repo); code != 0 {
		t.Fatalf("git init repo failed (%d): %s", code, stderr)
	}
	runCmd(t, repo, env, "git", "config", "user.name", "d0760")
	runCmd(t, repo, env, "git", "config", "user.email", "d0760@example.invalid")

	writeFile(t, filepath.Join(repo, "z-nile", "settings.toml"), settingsText, 0o644)
	copyFile(t, zn, filepath.Join(repo, "zn"), 0o755)
	if _, stderr, code := runCmd(t, repo, env, "git", "add", "z-nile/settings.toml"); code != 0 {
		t.Fatalf("git add failed (%d): %s", code, stderr)
	}
	if _, stderr, code := runCmd(t, repo, env, "git", "commit", "-q", "-m", "seed settings"); code != 0 {
		t.Fatalf("git commit failed (%d): %s", code, stderr)
	}
	if _, stderr, code := runCmd(t, repo, env, "git", "update-ref", "refs/remotes/origin/main", "HEAD"); code != 0 {
		t.Fatalf("git update-ref origin/main failed (%d): %s", code, stderr)
	}

	out, stderr, code := runCmd(t, repo, env, zn, "settings", "--gate", "go_test_cache")
	if code != 0 || strings.TrimSpace(out) != "off" {
		t.Fatalf("zn settings --gate go_test_cache = (%d, %q, %q), want (0, \"off\", _)", code, out, stderr)
	}

	script := filepath.Join(base, "run-flags.sh")
	writeFile(t, script, fmt.Sprintf("#!/usr/bin/env bash\nmode=affected\nunset ZN_GO_TEST_CACHE\ngo_test_flags() {\n%s\n}\ngo_test_flags\n", m[1]), 0o755)
	flagsOut, flagsErr, flagsCode := runCmd(t, repo, env, "bash", script)
	if flagsCode != 0 {
		t.Fatalf("go_test_flags failed (%d): %s", flagsCode, flagsErr)
	}
	if !strings.Contains(flagsOut, "-count=1") {
		t.Fatalf("go_test_flags output missing -count=1:\n%s", flagsOut)
	}
}

// AC2: -count=1 test runs with heavy t.TempDir() stat/open activity write zero # test log files while reusing compiled cache entries.
func TestD0760AC2_CountOneWritesNoTestLogAndKeepsBuildCache(t *testing.T) {
	t.Parallel()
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
	writeFile(t, filepath.Join(mod, "go.mod"), "module example.invalid/d0760probe\n\ngo 1.24\n", 0o644)
	writeFile(t, filepath.Join(mod, "probe_test.go"), `package probe

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestTempStats(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "f.txt")
	if err := os.WriteFile(p, []byte("ok"), 0o644); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2000; i++ {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("stat %d: %v", i, err)
		}
		if i%20 == 0 {
			f, err := os.Open(p)
			if err != nil {
				t.Fatalf("open %d: %v", i, err)
			}
			_ = f.Close()
		}
	}
	fmt.Sprintf("%d", 2000)
}
`, 0o644)

	env := cleanEnv("HOME="+home, "GOCACHE="+gocache, "TMPDIR="+tmp, "GOTMPDIR="+tmp)
	for run := 1; run <= 2; run++ {
		out, stderr, code := runCmd(t, mod, env, "go", "test", "-count=1", "./...")
		if code != 0 {
			t.Fatalf("run %d go test -count=1 failed (%d): %s%s", run, code, out, stderr)
		}
		entries, testlogs := scanGoCache(t, gocache)
		if testlogs != 0 {
			t.Fatalf("run %d wrote %d # test log files into GOCACHE (want 0)", run, testlogs)
		}
		if entries == 0 {
			t.Fatalf("run %d left 0 compiled/action cache entries in GOCACHE", run)
		}
	}
}

type pruneJSON struct {
	Dir             string `json:"dir"`
	DryRun          bool   `json:"dry_run"`
	MinBytes        int64  `json:"min_bytes"`
	ShardsScanned   int    `json:"shards_scanned"`
	MatchedFiles    int64  `json:"matched_files"`
	MatchedBytes    int64  `json:"matched_bytes"`
	RemovedFiles    int64  `json:"removed_files"`
	RemovedBytes    int64  `json:"removed_bytes"`
	SkippedSymlinks int    `json:"skipped_symlinks"`
}

func hexName(prefix string, fill byte, suffix string) string {
	var b strings.Builder
	b.WriteString(prefix)
	for b.Len() < 64 {
		b.WriteByte(fill)
	}
	b.WriteString(suffix)
	return b.String()
}

// AC3: zn gocache prune validates flags/paths, skips symlinks, and deletes only regular <64-hex>-d # test log files meeting --min-bytes.
func TestD0760AC3_GoCachePruneContractAndSafety(t *testing.T) {
	t.Parallel()
	zn := znBin(t)
	base := t.TempDir()
	home := filepath.Join(base, "home")
	work := filepath.Join(base, "work")
	outside := filepath.Join(base, "outside")
	for _, d := range []string{home, work, outside} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	env := cleanEnv("HOME=" + home)

	// --help exits 0 outside any git repository.
	if out, stderr, code := runCmd(t, work, env, zn, "gocache", "--help"); code != 0 || !strings.Contains(strings.ToLower(out+stderr), "usage:") {
		t.Fatalf("gocache --help = (%d, %q, %q), want exit 0 with usage", code, out, stderr)
	}
	// Invalid subcommand / flag / negative --min-bytes exit 2 naming the offending token.
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"gocache", "bogus"}, "bogus"},
		{[]string{"gocache", "prune", "--bad-flag"}, "--bad-flag"},
		{[]string{"gocache", "prune", "--min-bytes", "-1"}, "--min-bytes"},
	} {
		_, stderr, code := runCmd(t, work, env, zn, tc.args...)
		if code != 2 || !strings.Contains(stderr, tc.want) {
			t.Fatalf("zn %v = exit %d stderr=%q, want exit 2 naming %q", tc.args, code, stderr, tc.want)
		}
	}

	// Build fixture GOCACHE plus outside symlink targets.
	cacheDir := filepath.Join(base, "cache")
	shard00 := filepath.Join(cacheDir, "00")
	nonShard := filepath.Join(cacheDir, "zz")
	outsideShard := filepath.Join(outside, "0f")
	outsideLog := filepath.Join(outside, "target.log")
	smallLog := filepath.Join(shard00, hexName("00", '1', "-d"))
	largeLog := filepath.Join(shard00, hexName("00", '2', "-d"))
	compiledData := filepath.Join(shard00, hexName("00", '3', "-d"))
	actionFile := filepath.Join(shard00, hexName("00", '4', "-a"))
	nonShardLog := filepath.Join(nonShard, hexName("zz", '5', "-d"))
	symData := filepath.Join(shard00, hexName("00", '6', "-d"))
	symShard := filepath.Join(cacheDir, "0f")
	readmeFile := filepath.Join(cacheDir, "README")
	trimFile := filepath.Join(cacheDir, "trim.txt")

	smallContent := testLogMagic + strings.Repeat("s", 39)   // 50 bytes
	largeContent := testLogMagic + strings.Repeat("l", 2037) // 2048 bytes
	outsideTargetInShard := filepath.Join(outsideShard, hexName("0f", '9', "-d"))

	writeFile(t, smallLog, smallContent, 0o644)
	writeFile(t, largeLog, largeContent, 0o644)
	writeFile(t, compiledData, "!<arch>\ncompiled-object-bytes", 0o644)
	writeFile(t, actionFile, "v1 action entry\n", 0o644)
	writeFile(t, nonShardLog, testLogMagic+"non-shard\n", 0o644)
	writeFile(t, outsideLog, testLogMagic+strings.Repeat("x", 500), 0o644)
	writeFile(t, outsideTargetInShard, testLogMagic+strings.Repeat("y", 500), 0o644)
	writeFile(t, readmeFile, "Go build cache\n", 0o644)
	writeFile(t, trimFile, "1700000000\n", 0o644)
	if err := os.Symlink(outsideLog, symData); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outsideShard, symShard); err != nil {
		t.Fatal(err)
	}
	symRoot := filepath.Join(base, "sym-cache")
	if err := os.Symlink(cacheDir, symRoot); err != nil {
		t.Fatal(err)
	}

	// Refuse relative, missing, and symlinked --dir without deleting anything.
	for _, badDir := range []string{"relative/cache", filepath.Join(base, "does-not-exist"), symRoot} {
		_, _, code := runCmd(t, work, env, zn, "gocache", "prune", "--dir", badDir)
		if code == 0 {
			t.Fatalf("expected non-zero exit for bad --dir %q", badDir)
		}
	}

	// Dry-run with --min-bytes 100 reports only largeLog and removes nothing.
	out, stderr, code := runCmd(t, work, env, zn, "gocache", "prune", "--dir", cacheDir, "--min-bytes", "100", "--dry-run", "--json")
	if code != 0 {
		t.Fatalf("dry-run failed (%d): %s%s", code, out, stderr)
	}
	var dry pruneJSON
	if err := json.Unmarshal([]byte(out), &dry); err != nil {
		t.Fatalf("parse dry-run json %q: %v", out, err)
	}
	if !dry.DryRun || dry.MatchedFiles != 1 || dry.MatchedBytes != int64(len(largeContent)) || dry.RemovedFiles != 0 || dry.SkippedSymlinks < 2 {
		t.Fatalf("unexpected dry-run result: %+v", dry)
	}
	if _, err := os.Stat(largeLog); err != nil {
		t.Fatalf("dry-run deleted largeLog: %v", err)
	}

	// Apply with --min-bytes 100 removes only largeLog.
	out, stderr, code = runCmd(t, work, env, zn, "gocache", "prune", "--dir", cacheDir, "--min-bytes", "100", "--json")
	if code != 0 {
		t.Fatalf("apply min-bytes=100 failed (%d): %s%s", code, out, stderr)
	}
	var res1 pruneJSON
	if err := json.Unmarshal([]byte(out), &res1); err != nil {
		t.Fatalf("parse apply1 json %q: %v", out, err)
	}
	if res1.RemovedFiles != 1 || res1.RemovedBytes != int64(len(largeContent)) {
		t.Fatalf("unexpected apply1 result: %+v", res1)
	}
	if _, err := os.Stat(largeLog); !os.IsNotExist(err) {
		t.Fatalf("expected largeLog removed, err=%v", err)
	}
	for _, keep := range []string{smallLog, compiledData, actionFile, nonShardLog, outsideLog, outsideTargetInShard, readmeFile, trimFile} {
		if _, err := os.Stat(keep); err != nil {
			t.Fatalf("expected %s preserved after min-bytes=100 prune: %v", keep, err)
		}
	}

	// Apply with --min-bytes 0 removes only the remaining smallLog.
	out, stderr, code = runCmd(t, work, env, zn, "gocache", "prune", "--dir", cacheDir, "--min-bytes", "0", "--json")
	if code != 0 {
		t.Fatalf("apply min-bytes=0 failed (%d): %s%s", code, out, stderr)
	}
	var res2 pruneJSON
	if err := json.Unmarshal([]byte(out), &res2); err != nil {
		t.Fatalf("parse apply2 json %q: %v", out, err)
	}
	if res2.RemovedFiles != 1 || res2.RemovedBytes != int64(len(smallContent)) {
		t.Fatalf("unexpected apply2 result: %+v", res2)
	}
	if _, err := os.Stat(smallLog); !os.IsNotExist(err) {
		t.Fatalf("expected smallLog removed, err=%v", err)
	}
	for _, keep := range []string{compiledData, actionFile, nonShardLog, outsideLog, outsideTargetInShard, readmeFile, trimFile} {
		if _, err := os.Stat(keep); err != nil {
			t.Fatalf("expected %s preserved after min-bytes=0 prune: %v", keep, err)
		}
	}

	// Default cache resolution uses $HOME/.cache/zn/go-build when --dir/GOCACHE/ZN_GOCACHE are unset.
	defaultCache := filepath.Join(home, ".cache", "zn", "go-build")
	defaultLog := filepath.Join(defaultCache, "ab", hexName("ab", 'c', "-d"))
	writeFile(t, defaultLog, testLogMagic+"default\n", 0o644)
	out, stderr, code = runCmd(t, work, env, zn, "gocache", "prune", "--dry-run", "--json")
	if code != 0 {
		t.Fatalf("default-dir dry-run failed (%d): %s%s", code, out, stderr)
	}
	var defRes pruneJSON
	if err := json.Unmarshal([]byte(out), &defRes); err != nil {
		t.Fatalf("parse default dry-run json %q: %v", out, err)
	}
	if defRes.MatchedFiles != 1 {
		t.Fatalf("expected default-dir dry-run to match 1 testlog in %s, got %+v", defaultCache, defRes)
	}
}
