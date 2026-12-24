package guardutil_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"znile/internal/cmd/guardutil"
)

const testAgyCatalog = "gemini-4-neon-high\tGemini 4 Neon (High)\ngemini-4-carbon-high\tGemini 4 Carbon (High)\n"

func writeFakeAgy(t *testing.T, dir, countFile, stdout string, exitCode int) string {
	t.Helper()
	bin := filepath.Join(dir, "agy")
	script := "#!/bin/sh\n" +
		"printf x >> " + shellQuote(countFile) + "\n" +
		"printf '%s' " + shellQuote(stdout) + "\n" +
		"exit " + itoa(exitCode) + "\n"
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return bin
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'"
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var neg bool
	if n < 0 {
		neg = true
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

func readCount(t *testing.T, countFile string) int {
	t.Helper()
	data, err := os.ReadFile(countFile)
	if os.IsNotExist(err) {
		return 0
	}
	if err != nil {
		t.Fatal(err)
	}
	return len(data)
}

func jsonCacheFiles(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".json") {
			out = append(out, filepath.Join(dir, e.Name()))
		}
	}
	return out
}

func rewriteJSONField(t *testing.T, path string, mutate func(map[string]any)) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("cache file %s is not valid JSON: %v", path, err)
	}
	mutate(m)
	out, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, out, 0o600); err != nil {
		t.Fatal(err)
	}
}

func cacheEnv(cacheDir string, extra ...string) []string {
	env := []string{
		"PATH=/usr/bin:/bin",
		"ZN_MODEL_PREFLIGHT_CACHE_DIR=" + cacheDir,
	}
	return append(env, extra...)
}

func TestC0754AC1_TimeoutAndTTLContract(t *testing.T) {
	t.Parallel()
	if guardutil.PreflightTimeout != 60*time.Second {
		t.Fatalf("PreflightTimeout = %v, want 60s", guardutil.PreflightTimeout)
	}
	if guardutil.PreflightCacheTTL != 5*time.Minute {
		t.Fatalf("PreflightCacheTTL = %v, want 5m", guardutil.PreflightCacheTTL)
	}
	entries := []guardutil.ConfiguredEntry{{CLI: "agy", Key: "[clis.agy].heavy", Model: "gemini-4-neon-high"}}
	check := guardutil.EvaluateCLI("agy", entries, true, &guardutil.ProbeResult{TimedOut: true})
	if check.Status != "fail" || !strings.Contains(check.Detail, "timed out after 60s") {
		t.Fatalf("EvaluateCLI timeout = (%q, %q), want fail containing 'timed out after 60s'", check.Status, check.Detail)
	}
}

func TestC0754AC2_CacheReuseExpiryAndInvalidation(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	binDir := filepath.Join(tmp, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	cacheDir := filepath.Join(tmp, "cache")
	countFile := filepath.Join(tmp, "count")
	bin := writeFakeAgy(t, binDir, countFile, testAgyCatalog, 0)
	env := cacheEnv(cacheDir)

	// Cold call invokes CLI and writes one cache entry.
	r1 := guardutil.ProbeCLI(context.Background(), "agy", bin, env, nil)
	if !r1.OK || r1.Stdout != testAgyCatalog {
		t.Fatalf("cold ProbeCLI = %+v", r1)
	}
	if got := readCount(t, countFile); got != 1 {
		t.Fatalf("invocations after cold call = %d, want 1", got)
	}
	files := jsonCacheFiles(t, cacheDir)
	if len(files) != 1 {
		t.Fatalf("cache JSON files = %v, want 1", files)
	}
	cf := files[0]

	// Warm call within TTL reuses cached stdout without invoking CLI.
	r2 := guardutil.ProbeCLI(context.Background(), "agy", bin, env, nil)
	if !r2.OK || r2.Stdout != testAgyCatalog {
		t.Fatalf("warm ProbeCLI = %+v", r2)
	}
	if got := readCount(t, countFile); got != 1 {
		t.Fatalf("invocations after warm call = %d, want 1", got)
	}

	// Just inside 5m TTL still hits cache.
	rewriteJSONField(t, cf, func(m map[string]any) {
		m["created_at"] = time.Now().Add(-guardutil.PreflightCacheTTL + 30*time.Second).UnixNano()
	})
	rInside := guardutil.ProbeCLI(context.Background(), "agy", bin, env, nil)
	if !rInside.OK || rInside.Stdout != testAgyCatalog {
		t.Fatalf("inside-TTL ProbeCLI = %+v", rInside)
	}
	if got := readCount(t, countFile); got != 1 {
		t.Fatalf("invocations inside TTL = %d, want 1", got)
	}

	// Just past 5m TTL misses cache and re-invokes CLI.
	rewriteJSONField(t, cf, func(m map[string]any) {
		m["created_at"] = time.Now().Add(-guardutil.PreflightCacheTTL - time.Second).UnixNano()
	})
	rExpired := guardutil.ProbeCLI(context.Background(), "agy", bin, env, nil)
	if !rExpired.OK || rExpired.Stdout != testAgyCatalog {
		t.Fatalf("expired ProbeCLI = %+v", rExpired)
	}
	if got := readCount(t, countFile); got != 2 {
		t.Fatalf("invocations after TTL expiry = %d, want 2", got)
	}

	// Updating binary mtime/content invalidates cache key and re-invokes CLI.
	updatedCatalog := testAgyCatalog + "gemini-4-hydrogen-high\tGemini 4 Hydrogen (High)\n"
	bin = writeFakeAgy(t, binDir, countFile, updatedCatalog, 0)
	future := time.Now().Add(2 * time.Second)
	if err := os.Chtimes(bin, future, future); err != nil {
		t.Fatal(err)
	}
	rUpdated := guardutil.ProbeCLI(context.Background(), "agy", bin, env, nil)
	if !rUpdated.OK || rUpdated.Stdout != updatedCatalog {
		t.Fatalf("updated-binary ProbeCLI = %+v", rUpdated)
	}
	if got := readCount(t, countFile); got != 3 {
		t.Fatalf("invocations after binary update = %d, want 3", got)
	}

	// Failed exit and unparseable stdout are never cached.
	errDir := filepath.Join(tmp, "err")
	errCache := filepath.Join(tmp, "err-cache")
	if err := os.MkdirAll(errDir, 0o755); err != nil {
		t.Fatal(err)
	}
	errBin := writeFakeAgy(t, errDir, filepath.Join(tmp, "err-count"), "Fetching available models...\n", 1)
	rFail := guardutil.ProbeCLI(context.Background(), "agy", errBin, cacheEnv(errCache), nil)
	if rFail.OK {
		t.Fatalf("expected failure for exit 1 probe, got %+v", rFail)
	}
	if files := jsonCacheFiles(t, errCache); len(files) != 0 {
		t.Fatalf("failed probe wrote cache files: %v", files)
	}

	emptyDir := filepath.Join(tmp, "empty")
	emptyCache := filepath.Join(tmp, "empty-cache")
	if err := os.MkdirAll(emptyDir, 0o755); err != nil {
		t.Fatal(err)
	}
	emptyBin := writeFakeAgy(t, emptyDir, filepath.Join(tmp, "empty-count"), "Fetching available models...\n", 0)
	rEmpty := guardutil.ProbeCLI(context.Background(), "agy", emptyBin, cacheEnv(emptyCache), nil)
	if !rEmpty.OK {
		t.Fatalf("expected OK raw probe for unparseable stdout, got %+v", rEmpty)
	}
	if files := jsonCacheFiles(t, emptyCache); len(files) != 0 {
		t.Fatalf("unparseable probe wrote cache files: %v", files)
	}
}

func TestC0754AC3_GuardBypassAndFailClosedCache(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	binDir := filepath.Join(tmp, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	cacheDir := filepath.Join(tmp, "cache")
	countFile := filepath.Join(tmp, "count")
	bin := writeFakeAgy(t, binDir, countFile, testAgyCatalog, 0)
	env := cacheEnv(cacheDir)

	// Seed a valid cache entry.
	r1 := guardutil.ProbeCLI(context.Background(), "agy", bin, env, nil)
	if !r1.OK {
		t.Fatalf("seed ProbeCLI failed: %+v", r1)
	}
	files := jsonCacheFiles(t, cacheDir)
	if len(files) != 1 {
		t.Fatalf("seed cache files = %v, want 1", files)
	}
	cf := files[0]
	wantCount := 1

	// Guard runs before cache lookup and refuses even when cache is warm.
	rGuard := guardutil.ProbeCLI(context.Background(), "agy", bin, env, func(string) string {
		return "blocked by guard"
	})
	if rGuard.OK || rGuard.GuardError != "blocked by guard" {
		t.Fatalf("guarded ProbeCLI = %+v, want GuardError='blocked by guard'", rGuard)
	}
	if got := readCount(t, countFile); got != wantCount {
		t.Fatalf("invocations after guard refusal = %d, want %d", got, wantCount)
	}

	// ZN_MODEL_PREFLIGHT_CACHE=off bypasses warm cache.
	rOff := guardutil.ProbeCLI(context.Background(), "agy", bin, cacheEnv(cacheDir, "ZN_MODEL_PREFLIGHT_CACHE=off"), nil)
	if !rOff.OK || rOff.Stdout != testAgyCatalog {
		t.Fatalf("cache-off ProbeCLI = %+v", rOff)
	}
	wantCount++
	if got := readCount(t, countFile); got != wantCount {
		t.Fatalf("invocations with ZN_MODEL_PREFLIGHT_CACHE=off = %d, want %d", got, wantCount)
	}

	// PICKMAN_TEST_JAIL without ZN_MODEL_PREFLIGHT_CACHE_DIR disables default HOME cache.
	jailHome := filepath.Join(tmp, "jail-home")
	jailEnv := []string{"PATH=/usr/bin:/bin", "HOME=" + jailHome, "PICKMAN_TEST_JAIL=1"}
	rJail := guardutil.ProbeCLI(context.Background(), "agy", bin, jailEnv, nil)
	if !rJail.OK {
		t.Fatalf("jail ProbeCLI failed: %+v", rJail)
	}
	wantCount++
	if got := readCount(t, countFile); got != wantCount {
		t.Fatalf("invocations under PICKMAN_TEST_JAIL = %d, want %d", got, wantCount)
	}
	if files := jsonCacheFiles(t, filepath.Join(jailHome, ".cache", "zn", "model-preflight")); len(files) != 0 {
		t.Fatalf("PICKMAN_TEST_JAIL wrote default HOME cache: %v", files)
	}

	// Fail-closed cases: each must miss cache and fall back to a live probe without failing.
	validRaw, err := os.ReadFile(cf)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name  string
		setup func()
	}{
		{"corrupt JSON", func() {
			if err := os.WriteFile(cf, []byte("{not-json"), 0o600); err != nil {
				t.Fatal(err)
			}
		}},
		{"wrong cli", func() {
			if err := os.WriteFile(cf, validRaw, 0o600); err != nil {
				t.Fatal(err)
			}
			rewriteJSONField(t, cf, func(m map[string]any) { m["cli"] = "grok" })
		}},
		{"wrong bin", func() {
			if err := os.WriteFile(cf, validRaw, 0o600); err != nil {
				t.Fatal(err)
			}
			rewriteJSONField(t, cf, func(m map[string]any) { m["bin"] = "/other/agy" })
		}},
		{"wrong key", func() {
			if err := os.WriteFile(cf, validRaw, 0o600); err != nil {
				t.Fatal(err)
			}
			rewriteJSONField(t, cf, func(m map[string]any) { m["key"] = strings.Repeat("0", 64) })
		}},
		{"future created_at", func() {
			if err := os.WriteFile(cf, validRaw, 0o600); err != nil {
				t.Fatal(err)
			}
			rewriteJSONField(t, cf, func(m map[string]any) {
				m["created_at"] = time.Now().Add(10 * time.Second).UnixNano()
			})
		}},
		{"oversized file", func() {
			big := make([]byte, 256*1024+1)
			for i := range big {
				big[i] = ' '
			}
			if err := os.WriteFile(cf, big, 0o600); err != nil {
				t.Fatal(err)
			}
		}},
		{"symlinked cache file", func() {
			target := filepath.Join(tmp, "target.json")
			if err := os.WriteFile(target, validRaw, 0o600); err != nil {
				t.Fatal(err)
			}
			rewriteJSONField(t, target, func(m map[string]any) {
				m["stdout"] = testAgyCatalog + "gemini-4-hydrogen-low\tL\n"
			})
			if err := os.Remove(cf); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(target, cf); err != nil {
				t.Fatal(err)
			}
		}},
	}
	for _, tc := range cases {
		tc.setup()
		r := guardutil.ProbeCLI(context.Background(), "agy", bin, env, nil)
		if !r.OK || r.Stdout != testAgyCatalog {
			t.Fatalf("%s: ProbeCLI = %+v", tc.name, r)
		}
		wantCount++
		if got := readCount(t, countFile); got != wantCount {
			t.Fatalf("%s: invocations = %d, want %d (must not trust invalid cache file)", tc.name, got, wantCount)
		}
	}
}
