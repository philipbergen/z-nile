package gocache_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	cmdgocache "znile/internal/cmd/gocache"
	"znile/internal/gocache"
)

func hexFile(prefix string, fill byte, suffix string) string {
	var b strings.Builder
	b.WriteString(prefix)
	for b.Len() < 64 {
		b.WriteByte(fill)
	}
	b.WriteString(suffix)
	return b.String()
}

func runCLI(args []string, env []string) (int, string, string) {
	var out, errBuf bytes.Buffer
	code := cmdgocache.Run(context.Background(), args, cmdgocache.Options{
		Env:    env,
		Stdout: &out,
		Stderr: &errBuf,
	})
	return code, out.String(), errBuf.String()
}

func TestRunHelp(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{"--help"}, {"-h"}, {"help"}, {"prune", "--help"}} {
		code, out, errStr := runCLI(args, nil)
		if code != 0 || !strings.HasPrefix(out, "usage: zn gocache prune") {
			t.Errorf("Run(%v) = (%d, %q, %q), want exit 0 with usage on stdout", args, code, out, errStr)
		}
	}
}

func TestRunInvalidUsage(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{}, "usage:"},
		{[]string{"bogus"}, "bogus"},
		{[]string{"prune", "--bad-flag"}, "--bad-flag"},
		{[]string{"prune", "--dir"}, "--dir"},
		{[]string{"prune", "--dir", ""}, "--dir"},
		{[]string{"prune", "--dir", "   "}, "--dir"},
		{[]string{"prune", "--dir="}, "--dir"},
		{[]string{"prune", "--dir=   "}, "--dir"},
		{[]string{"prune", "--min-bytes"}, "--min-bytes"},
		{[]string{"prune", "--min-bytes", "abc"}, "--min-bytes"},
		{[]string{"prune", "--min-bytes", "-1"}, "--min-bytes"},
		{[]string{"prune", "extra"}, "extra"},
	} {
		code, _, errStr := runCLI(tc.args, nil)
		if code != 2 || !strings.Contains(errStr, tc.want) || !strings.Contains(errStr, "usage:") {
			t.Errorf("Run(%v) = (%d, %q), want exit 2 naming %q and usage", tc.args, code, errStr, tc.want)
		}
	}
}

func TestRunPruneOutputAndEnv(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	home := filepath.Join(base, "home")
	cacheDir := filepath.Join(home, ".cache", "zn", "go-build")
	logPath := filepath.Join(cacheDir, "ab", hexFile("ab", '1', "-d"))
	if err := os.MkdirAll(filepath.Dir(logPath), 0o755); err != nil {
		t.Fatal(err)
	}
	content := gocache.TestLogMagic + strings.Repeat("x", 100)
	if err := os.WriteFile(logPath, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	env := []string{"HOME=" + home}

	// Empty or whitespace-only --dir must fail closed and never fall back to HOME.
	for _, args := range [][]string{
		{"prune", "--dir", ""},
		{"prune", "--dir="},
		{"prune", "--dir", "   "},
	} {
		code, _, errStr := runCLI(args, env)
		if code != 2 || !strings.Contains(errStr, "--dir") || !strings.Contains(errStr, "usage:") {
			t.Fatalf("Run(%v) = (%d, %q), want exit 2 naming --dir and usage", args, code, errStr)
		}
		if _, err := os.Stat(logPath); err != nil {
			t.Fatalf("expected %s untouched after %v, err=%v", logPath, args, err)
		}
	}

	// Dry-run JSON using HOME default cache dir.
	code, out, errStr := runCLI([]string{"prune", "--dry-run", "--json"}, env)
	if code != 0 {
		t.Fatalf("dry-run json failed (%d): %s %s", code, out, errStr)
	}
	var dry gocache.PruneResult
	if err := json.Unmarshal([]byte(out), &dry); err != nil {
		t.Fatalf("unmarshal dry-run %q: %v", out, err)
	}
	if !dry.DryRun || dry.MatchedFiles != 1 || dry.RemovedFiles != 0 {
		t.Fatalf("unexpected dry-run result: %+v", dry)
	}

	// Dry-run human summary line.
	code, out, errStr = runCLI([]string{"prune", "--dir", cacheDir, "--dry-run"}, env)
	if code != 0 || !strings.Contains(out, "gocache prune (dry-run): matched 1 ") {
		t.Fatalf("dry-run text = (%d, %q, %q)", code, out, errStr)
	}

	// Apply human summary line.
	code, out, errStr = runCLI([]string{"prune", "--dir", cacheDir}, env)
	if code != 0 || !strings.Contains(out, "gocache prune: removed 1 ") {
		t.Fatalf("apply text = (%d, %q, %q)", code, out, errStr)
	}
	if _, err := os.Stat(logPath); !os.IsNotExist(err) {
		t.Fatalf("expected %s removed, err=%v", logPath, err)
	}
}

func TestRunPruneBadDir(t *testing.T) {
	t.Parallel()
	code, _, errStr := runCLI([]string{"prune", "--dir", "relative/dir"}, nil)
	if code != 1 || !strings.Contains(errStr, "gocache:") {
		t.Fatalf("expected exit 1 with gocache: prefix, got (%d, %q)", code, errStr)
	}
}
