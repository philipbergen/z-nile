package d0722_test

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func sbplQuote(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`)
	return r.Replace(s)
}

func makeLongTempDir(t *testing.T, targetLen int) (string, func()) {
	t.Helper()
	base, err := os.MkdirTemp("", "d0722.")
	if err != nil {
		t.Fatalf("mkdirtemp: %v", err)
	}
	base = filepath.Clean(base)
	cleanup := func() { _ = os.RemoveAll(base) }
	if len(base) >= targetLen {
		return base, cleanup
	}
	padLen := targetLen - len(base) - 1
	if padLen < 1 {
		padLen = 1
	}
	longDir := filepath.Join(base, strings.Repeat("P", padLen))
	if err := os.MkdirAll(longDir, 0o700); err != nil {
		cleanup()
		t.Fatalf("mkdir longDir: %v", err)
	}
	return filepath.Clean(longDir), cleanup
}

func buildSpecJailProfile(longDir, realLong, goCache string) string {
	var b strings.Builder
	b.WriteString("(version 1)")
	b.WriteString("(allow default)")
	b.WriteString("(deny network-outbound (remote ip))")
	b.WriteString(`(allow network-outbound (remote ip "localhost:*"))`)
	b.WriteString("(deny signal (target others))")
	b.WriteString("(allow signal (target same-sandbox))")
	b.WriteString(`(deny file-write* (subpath "/"))`)
	b.WriteString(`(allow file-write* (subpath "/dev"))`)
	seen := map[string]bool{}
	for _, dir := range []string{longDir, realLong, goCache} {
		dir = filepath.Clean(dir)
		if dir == "" || dir == "/" || seen[dir] {
			continue
		}
		seen[dir] = true
		b.WriteString(`(allow file-write* (subpath "`)
		b.WriteString(sbplQuote(dir))
		b.WriteString(`"))`)
	}
	if realCache, err := filepath.EvalSymlinks(goCache); err == nil {
		realCache = filepath.Clean(realCache)
		if realCache != "" && realCache != "/" && !seen[realCache] {
			b.WriteString(`(allow file-write* (subpath "`)
			b.WriteString(sbplQuote(realCache))
			b.WriteString(`"))`)
		}
	}
	return b.String()
}

func filteredEnv(longDir string, setSockDir bool) []string {
	drop := map[string]bool{
		"GOTELEMETRY":     true,
		"TMPDIR":          true,
		"GOTMPDIR":        true,
		"ZN_SCRATCH_DIR":  true,
		"ZN_LIVE_SOCKDIR": true,
		"ZN_LIVE":         true,
		"ZN_LIVE_DIR":     true,
		"ZN_LIVE_ROOT":    true,
	}
	env := make([]string, 0, len(os.Environ())+4)
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		if drop[k] {
			continue
		}
		env = append(env, kv)
	}
	env = append(env,
		"GOTELEMETRY=off",
		"TMPDIR="+longDir,
		"GOTMPDIR="+longDir,
	)
	if setSockDir {
		env = append(env, "ZN_LIVE_SOCKDIR="+longDir)
	}
	return env
}

func findSockets(t *testing.T, root string) []string {
	t.Helper()
	var socks []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return nil
			}
			return err
		}
		if d.Type()&os.ModeSocket != 0 {
			socks = append(socks, p)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", root, err)
	}
	return socks
}

func TestD0722AC1_JailedHotTestsPass(t *testing.T) {
	top := os.Getenv("D0722_TOP")
	if top == "" {
		t.Fatal("D0722_TOP must be set to the repository root")
	}
	goDir := filepath.Join(top, "z-nile", "go")

	longDir, cleanup := makeLongTempDir(t, 85)
	defer cleanup()
	if len(longDir) < 85 || filepath.Clean(longDir) != longDir {
		t.Fatalf("unexpected longDir (len=%d): %q", len(longDir), longDir)
	}
	realLong, err := filepath.EvalSymlinks(longDir)
	if err != nil {
		realLong = longDir
	}

	cacheCmd := exec.Command("go", "env", "GOCACHE")
	cacheCmd.Dir = goDir
	cacheOut, err := cacheCmd.Output()
	if err != nil {
		t.Fatalf("go env GOCACHE: %v", err)
	}
	goCache := filepath.Clean(strings.TrimSpace(string(cacheOut)))
	if goCache == "" || goCache == "/" {
		t.Fatalf("unsafe GOCACHE: %q", goCache)
	}

	useSandbox := runtime.GOOS == "darwin" && os.Getenv("PICKMAN_TEST_JAIL") != "sandbox-exec"
	var profile string
	if useSandbox {
		if _, err := os.Stat("/usr/bin/sandbox-exec"); err != nil {
			t.Fatalf("macOS /usr/bin/sandbox-exec missing: %v", err)
		}
		profile = buildSpecJailProfile(longDir, realLong, goCache)
	} else if runtime.GOOS == "darwin" {
		t.Log("already inside outer sandbox-exec jail; running without nested sandbox-exec")
	} else {
		t.Logf("non-macOS (%s); running without sandbox-exec", runtime.GOOS)
	}

	goBin, err := exec.LookPath("go")
	if err != nil {
		t.Fatalf("lookpath go: %v", err)
	}

	modes := []struct {
		label      string
		setSockDir bool
	}{
		{"ZN_LIVE_SOCKDIR=longDir", true},
		{"ZN_LIVE_SOCKDIR-unset", false},
	}
	tests := []struct {
		pkg  string
		name string
	}{
		{"./internal/cmd/query", "TestHotListFallsBackInCleanDivergedLinkedWorktree"},
		{"./internal/cmd/work", "TestCollectHotParityWithCollect"},
	}

	t.Logf("TMPDIR len=%d path=%s", len(longDir), longDir)
	for _, mode := range modes {
		env := filteredEnv(longDir, mode.setSockDir)
		for _, tc := range tests {
			args := []string{"test", "-count=1", "-v", "-timeout", "120s", "-run", "^" + tc.name + "$", tc.pkg}
			var cmd *exec.Cmd
			if useSandbox {
				cmd = exec.Command("/usr/bin/sandbox-exec", append([]string{"-p", profile, goBin}, args...)...)
			} else {
				cmd = exec.Command(goBin, args...)
			}
			cmd.Dir = goDir
			cmd.Env = env
			out, err := cmd.CombinedOutput()
			text := string(out)
			if err != nil {
				t.Errorf("[%s] %s %s failed: %v\n%s", mode.label, tc.pkg, tc.name, err, text)
				continue
			}
			if !strings.Contains(text, "--- PASS: "+tc.name) || strings.Contains(text, "--- SKIP: "+tc.name) || strings.Contains(text, "--- FAIL:") {
				t.Errorf("[%s] %s %s did not pass cleanly:\n%s", mode.label, tc.pkg, tc.name, text)
			}
		}
		if socks := findSockets(t, longDir); len(socks) > 0 {
			t.Errorf("[%s] leaked socket files left in %s: %v", mode.label, longDir, socks)
		}
	}
}
