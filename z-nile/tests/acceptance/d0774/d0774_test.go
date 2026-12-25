// Black-box acceptance test for d0774: z-nile/go/internal/cmd/query must compile
// and pass c0546's injected TestC0546BasicQueryCommands without helper name collisions.
package d0774_test

import (
	"bytes"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var queryBasicBlockRe = regexp.MustCompile(`(?s)local QUERY_BASIC_ACCEPTANCE_GO = \[==\[\n(.*?)\n\]==\]`)

func repoTop(t *testing.T) string {
	t.Helper()
	if top := strings.TrimSpace(os.Getenv("D0774_TOP")); top != "" {
		return top
	}
	out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatalf("resolve repo top: %v", err)
	}
	return strings.TrimSpace(string(out))
}

func cleanPath(raw string) string {
	kept := make([]string, 0)
	for _, p := range filepath.SplitList(raw) {
		if strings.HasSuffix(filepath.ToSlash(p), "z-nile/bin") {
			continue
		}
		kept = append(kept, p)
	}
	if len(kept) == 0 {
		if realGit := strings.TrimSpace(os.Getenv("ZN_REAL_GIT")); realGit != "" {
			return filepath.Dir(realGit) + string(os.PathListSeparator) + "/usr/bin:/bin"
		}
		return "/usr/bin:/bin"
	}
	return strings.Join(kept, string(os.PathListSeparator))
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
		if k, _, ok := strings.Cut(kv, "="); ok {
			if _, drop := keys[k]; drop {
				continue
			}
		}
		out = append(out, kv)
	}
	return append(out, overrides...)
}

func copyTree(t *testing.T, src, dst string) {
	t.Helper()
	err := filepath.WalkDir(src, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		info, err := d.Info()
		if err != nil {
			return err
		}
		mode := info.Mode()
		switch {
		case mode&os.ModeSymlink != 0:
			link, err := os.Readlink(path)
			if err != nil {
				return err
			}
			return os.Symlink(link, target)
		case d.IsDir():
			return os.MkdirAll(target, mode.Perm()|0o700)
		case mode.IsRegular():
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			in, err := os.Open(path)
			if err != nil {
				return err
			}
			defer in.Close()
			out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode.Perm())
			if err != nil {
				return err
			}
			if _, err := io.Copy(out, in); err != nil {
				_ = out.Close()
				return err
			}
			return out.Close()
		default:
			return nil
		}
	})
	if err != nil {
		t.Fatalf("copy %s -> %s: %v", src, dst, err)
	}
}

func TestD0774AC1_QueryCompilesWithC0546BasicAcceptance(t *testing.T) {
	t.Parallel()
	top := repoTop(t)
	srcGo := filepath.Join(top, "z-nile", "go")
	specPath := filepath.Join(top, "z-nile", "tests", "acceptance", "c0546", "cli-and-basic-cmds.spec.luau")
	specBytes, err := os.ReadFile(specPath)
	if err != nil {
		t.Fatalf("read c0546 spec %s: %v", specPath, err)
	}
	m := queryBasicBlockRe.FindSubmatch(specBytes)
	if len(m) != 2 {
		t.Fatalf("could not locate QUERY_BASIC_ACCEPTANCE_GO block in %s", specPath)
	}

	tmpGo := filepath.Join(t.TempDir(), "go")
	copyTree(t, srcGo, tmpGo)
	injected := filepath.Join(tmpGo, "internal", "cmd", "query", "c0546_basic_acceptance_test.go")
	if err := os.WriteFile(injected, append(m[1], '\n'), 0o644); err != nil {
		t.Fatalf("write injected test %s: %v", injected, err)
	}

	cmd := exec.Command("go", "test", "-count=1", "-v", "-timeout", "180s", "-run", "^TestC0546BasicQueryCommands$", "./internal/cmd/query")
	cmd.Dir = tmpGo
	cmd.Env = withEnv(os.Environ(), "PATH="+cleanPath(os.Getenv("PATH")), "GOTELEMETRY=off", "GOTOOLCHAIN=local")
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err = cmd.Run()
	text := out.String()
	if err != nil {
		t.Fatalf("go test ./internal/cmd/query with c0546 injected failed: %v\n%s", err, text)
	}
	if strings.Contains(text, "redeclared in this block") {
		t.Fatalf("unexpected helper redeclaration in go test output:\n%s", text)
	}
	if !strings.Contains(text, "--- PASS: TestC0546BasicQueryCommands (") {
		t.Fatalf("expected PASS line for TestC0546BasicQueryCommands:\n%s", text)
	}
	if strings.Contains(text, "--- FAIL:") || strings.Contains(text, "--- SKIP:") {
		t.Fatalf("unexpected FAIL or SKIP in go test output:\n%s", text)
	}
}
