// Black-box acceptance test for d0771: TestSpendSpanReadsSessionsAndSharesTokensOnce
// must pass when TMPDIR contains dotted path segments such as .cache/tmp.
package d0771_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func repoTop(t *testing.T) string {
	t.Helper()
	if top := strings.TrimSpace(os.Getenv("D0771_TOP")); top != "" {
		return top
	}
	out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatalf("resolve repo top: %v", err)
	}
	return strings.TrimSpace(string(out))
}

func withEnv(base []string, overrides ...string) []string {
	keys := make(map[string]struct{}, len(overrides))
	for _, kv := range overrides {
		if k, _, ok := strings.Cut(kv, "="); ok {
			keys[k] = struct{}{}
		}
	}
	out := make([]string, 0, len(base)+len(overrides))
	for _, kv := range base {
		k, _, ok := strings.Cut(kv, "=")
		if ok {
			if _, drop := keys[k]; drop {
				continue
			}
		}
		out = append(out, kv)
	}
	return append(out, overrides...)
}

func TestD0771AC1_SpendTestPassesWithDottedTmpDir(t *testing.T) {
	t.Parallel()
	top := repoTop(t)
	goDir := filepath.Join(top, "z-nile", "go")
	dottedTmp := filepath.Join(t.TempDir(), ".cache", "tmp")
	if err := os.MkdirAll(dottedTmp, 0o755); err != nil {
		t.Fatalf("create dotted TMPDIR: %v", err)
	}
	cmd := exec.Command("go", "test", "-count=1", "-v", "-timeout", "180s", "-run", "^TestSpendSpanReadsSessionsAndSharesTokensOnce$", "./internal/cmd/spend")
	cmd.Dir = goDir
	cmd.Env = withEnv(os.Environ(), "TMPDIR="+dottedTmp, "GOTELEMETRY=off", "GOTOOLCHAIN=local")
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()
	text := out.String()
	if err != nil {
		t.Fatalf("TestSpendSpanReadsSessionsAndSharesTokensOnce failed with TMPDIR=%q: %v\n%s", dottedTmp, err, text)
	}
	if !strings.Contains(text, "--- PASS: TestSpendSpanReadsSessionsAndSharesTokensOnce (") {
		t.Fatalf("expected PASS line for TestSpendSpanReadsSessionsAndSharesTokensOnce:\n%s", text)
	}
	if strings.Contains(text, "--- FAIL:") || strings.Contains(text, "--- SKIP:") {
		t.Fatalf("unexpected FAIL or SKIP in go test output:\n%s", text)
	}
	if strings.Contains(text, "claude unmeasured") {
		t.Fatalf("unexpected claude unmeasured in go test output:\n%s", text)
	}
}
