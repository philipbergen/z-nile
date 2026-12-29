package c0831

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	if r := os.Getenv("C0831_REPO_ROOT"); r != "" {
		return r
	}
	if r := os.Getenv("ZN_ROOT"); r != "" {
		return r
	}
	out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}
	return strings.TrimSpace(string(out))
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(b)
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func copyDir(t *testing.T, src, dst string) {
	t.Helper()
	err := filepath.WalkDir(src, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
	if err != nil {
		t.Fatalf("copyDir %s -> %s: %v", src, dst, err)
	}
}

func runNodeTest(root, appDir, specPath, namePattern string) (int, string) {
	args := []string{"--test"}
	if namePattern != "" {
		args = append(args, "--test-name-pattern", namePattern)
	}
	args = append(args, specPath)
	cmd := exec.Command("node", args...)
	cmd.Dir = filepath.Join(root, "z-nile")
	env := make([]string, 0, len(os.Environ())+2)
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "NODE_TEST_CONTEXT=") || strings.HasPrefix(kv, "ZN_APP_DIR=") || strings.HasPrefix(kv, "ZN_ROOT=") {
			continue
		}
		env = append(env, kv)
	}
	cmd.Env = append(env, "ZN_APP_DIR="+appDir, "ZN_ROOT="+root)
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	err := cmd.Run()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			return ee.ExitCode(), buf.String()
		}
		return 1, buf.String() + "\n" + err.Error()
	}
	return 0, buf.String()
}

func maskedDigest(t *testing.T, paths ...string) string {
	t.Helper()
	idRe := regexp.MustCompile(`[fdcR][0-9]{4}`)
	h := sha256.New()
	for _, p := range paths {
		s := readFile(t, p)
		s = idRe.ReplaceAllString(s, "ID")
		h.Write([]byte(s))
	}
	return hex.EncodeToString(h.Sum(nil))
}

func TestAC1_SkipsDeletedKitHelpersAndKeepsStateGuard(t *testing.T) {
	root := repoRoot(t)
	specPath := filepath.Join(root, "z-nile", "tests", "acceptance", "f0578", "surfaces.test.mjs")

	// Positive: removing plan.stats along with now-unused money and prng helpers must pass AC2.
	noStatsDir := t.TempDir()
	copyDir(t, filepath.Join(root, "z-nile", "app"), noStatsDir)
	idxPath := filepath.Join(noStatsDir, "index.html")
	idx := readFile(t, idxPath)
	idx = regexp.MustCompile(`(?s)<script\s+data-mock="plan\.stats">.*?</script>\s*`).ReplaceAllString(idx, "")
	idx = regexp.MustCompile(`(?m)^(?:const money =|function prng\().*\n`).ReplaceAllString(idx, "")
	writeFile(t, idxPath, idx)
	livePath := filepath.Join(noStatsDir, "live.js")
	live := readFile(t, livePath)
	live += "\n;(function(){if(globalThis.LiveApp&&LiveApp.result&&typeof LiveApp.result.register==='function'){LiveApp.result.register('plan.stats',{part:()=>'<div data-live-stats=1>live</div>',paint(){},fetch(){},refresh(){},err:()=>null});}})();\n"
	writeFile(t, livePath, live)

	code, out := runNodeTest(root, noStatsDir, specPath, "^AC2:")
	if code != 0 {
		t.Fatalf("f0578/surfaces.test.mjs AC2 must pass when plan.stats, money, and prng are removed (exit %d):\n%s", code, out)
	}

	// Negative: unfrozen KIT state must still fail AC2.
	unfrozenDir := t.TempDir()
	copyDir(t, filepath.Join(root, "z-nile", "app"), unfrozenDir)
	uIdxPath := filepath.Join(unfrozenDir, "index.html")
	uIdx := readFile(t, uIdxPath)
	const freezeNeedle = "const KIT = Object.freeze({"
	if !strings.Contains(uIdx, freezeNeedle) {
		t.Fatalf("missing %q in %s", freezeNeedle, uIdxPath)
	}
	uIdx = strings.Replace(uIdx, freezeNeedle, "const KIT = ({", 1)
	writeFile(t, uIdxPath, uIdx)

	code, out = runNodeTest(root, unfrozenDir, specPath, "^AC2:")
	if code == 0 {
		t.Fatalf("f0578/surfaces.test.mjs AC2 must still FAIL when KIT is unfrozen:\n%s", out)
	}
}

func TestAC2_DoneF0578DigestAndScope(t *testing.T) {
	root := repoRoot(t)
	fdir := filepath.Join(root, ".trackers", "z-nile", "issues", "done", "f0578")
	chk := readFile(t, filepath.Join(fdir, "check.sh"))
	sdir := filepath.Join(root, "z-nile", "tests", "acceptance", "f0578")

	wantS := maskedDigest(t,
		filepath.Join(sdir, "surfaces.test.mjs"),
		filepath.Join(sdir, "page-harness.mjs"),
		filepath.Join(sdir, "facts.mjs"),
	)
	m := regexp.MustCompile(`(?m)^S=([0-9a-f]{64})$`).FindStringSubmatch(chk)
	if m == nil {
		t.Fatalf("done/f0578/check.sh missing S= digest")
	}
	if m[1] != wantS {
		t.Fatalf("done/f0578/check.sh S=%s, want %s", m[1], wantS)
	}

	const wantL = "L=ce3e3b52724b9a7b31efc10ae236db1d83034425253893ee2f07080f1d0d5288"
	const wantG = "G=011d1601b561572d1fde130e649ac5a7f4052bb21c59a1747c030ae65b88b045"
	if !strings.Contains(chk, wantL) {
		t.Fatalf("done/f0578/check.sh L= digest must remain unchanged (%s)", wantL)
	}
	if !strings.Contains(chk, wantG) {
		t.Fatalf("done/f0578/check.sh G= digest must remain unchanged (%s)", wantG)
	}

	if os.Getenv("C0831_SEQUESTERED") == "1" {
		mbOut, err := exec.Command("git", "-C", root, "merge-base", "origin/main", "HEAD").Output()
		if err != nil {
			t.Fatalf("git merge-base: %v", err)
		}
		mb := strings.TrimSpace(string(mbOut))
		diffOut, err := exec.Command("git", "-C", root, "diff", "--no-renames", "--name-only", mb, "--",
			"z-nile/app",
			"z-nile/go",
			"z-nile/tests/acceptance/f0578/page-harness.mjs",
			"z-nile/tests/acceptance/f0578/facts.mjs",
			"z-nile/tests/tooling/app-surfaces.node.js",
		).Output()
		if err != nil {
			t.Fatalf("git diff: %v", err)
		}
		if s := strings.TrimSpace(string(diffOut)); s != "" {
			t.Fatalf("undeclared files modified:\n%s", s)
		}
	}
}
