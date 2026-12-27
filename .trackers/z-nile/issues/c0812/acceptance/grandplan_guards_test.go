package c0812

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	if r := os.Getenv("C0812_REPO_ROOT"); r != "" {
		return r
	}
	if r := os.Getenv("ZN_ROOT"); r != "" {
		return r
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}
	return strings.TrimSpace(string(out))
}

func readFile(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read %s: %v", p, err)
	}
	return string(b)
}

func writeFile(t *testing.T, p, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(p), err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", p, err)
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
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", args...)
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
	if ctx.Err() == context.DeadlineExceeded {
		return 124, buf.String() + "\ntimed out"
	}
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

// makeGrandPlanNoEdgesApp creates a synthetic Grand Plan app copy with no svg.gv-edges
// and no .gv-portal elements. When includeJump is true, [data-col-trib="ui"] keeps its
// cross-tributary [data-gv-jump="f0041"] link; when false, all data-gv-jump attrs are stripped.
func makeGrandPlanNoEdgesApp(t *testing.T, root string, includeJump bool) string {
	t.Helper()
	base := t.TempDir()
	dst := filepath.Join(base, "app")
	copyDir(t, filepath.Join(root, "z-nile", "app"), dst)
	if err := os.Symlink(filepath.Join(root, "z-nile", "tests"), filepath.Join(base, "tests")); err != nil {
		t.Fatalf("symlink tests dir: %v", err)
	}
	livePath := filepath.Join(dst, "live.js")
	live := readFile(t, livePath)

	svgRe := regexp.MustCompile(`(?s)const svg = '<svg class="gv-edges".*?svgPaths \+ "</svg>";`)
	if !svgRe.MatchString(live) {
		t.Fatalf("missing svg.gv-edges builder in %s", livePath)
	}
	live = svgRe.ReplaceAllString(live, `const svg = "";`)

	modeNeedle := `<div class="gv-canvas" data-layout-mode="' + layoutMode + '"`
	if !strings.Contains(live, modeNeedle) {
		t.Fatalf("missing gv-canvas data-layout-mode needle in %s", livePath)
	}
	live = strings.Replace(live, modeNeedle, `<div class="gv-canvas" data-layout-mode="grand-plan" data-grid-cols="3"`, 1)

	elkNeedle := `canvas.setAttribute("data-layout-mode", "elk");`
	if strings.Contains(live, elkNeedle) {
		live = strings.Replace(live, elkNeedle, `canvas.setAttribute("data-layout-mode", "grand-plan");`, 1)
	}

	if includeJump {
		jumpNeedle := `const xDown = shownDown.map(x =>`
		if !strings.Contains(live, jumpNeedle) {
			t.Fatalf("missing xDown needle in %s", livePath)
		}
		live = strings.Replace(live, jumpNeedle, `const _c0812Jump = n.id === "f0030" ? '<a class="gv-xdep gv-xdep-down" href="#/ticket/f0041" data-gv-jump="f0041" data-gv-jump-trib="engine" data-gv-jump-proj="z-nile">→ engine</a>' : ""; const xDown = _c0812Jump + shownDown.map(x =>`, 1)
	} else {
		live = strings.ReplaceAll(live, "data-gv-jump=", "data-gv-jump-removed=")
	}
	writeFile(t, livePath, live)
	return dst
}

func TestAC1_GrandPlanWithoutSvgEdgesOrPortals(t *testing.T) {
	root := repoRoot(t)
	f0630 := filepath.Join(root, "z-nile", "tests", "acceptance", "f0630", "godview.test.mjs")
	f0703 := filepath.Join(root, "z-nile", "tests", "acceptance", "f0703", "tributary-tiers.test.mjs")
	f0712 := filepath.Join(root, "z-nile", "tests", "acceptance", "f0712", "godview-elk.test.mjs")

	gpNoEdges := makeGrandPlanNoEdgesApp(t, root, true)
	for _, tc := range []struct {
		spec string
		pat  string
		name string
	}{
		{f0630, "^AC4:", "f0630 AC4"},
		{f0703, "^AC3:", "f0703 AC3"},
		{f0703, "^AC5:", "f0703 AC5"},
		{f0712, "^AC2:", "f0712 AC2"},
	} {
		code, out := runNodeTest(root, gpNoEdges, tc.spec, tc.pat)
		if code != 0 {
			t.Fatalf("%s must PASS on Grand Plan without svg.gv-edges or .gv-portal (exit %d):\n%s", tc.name, code, out)
		}
	}

	gpNoJump := makeGrandPlanNoEdgesApp(t, root, false)
	code, out := runNodeTest(root, gpNoJump, f0712, "^AC2:")
	if code == 0 {
		t.Fatalf("f0712 AC2 must FAIL when neither .gv-portal nor column jump link exists:\n%s", out)
	}
	if !strings.Contains(out, "cross-tributary jump link to f0041 exists") {
		t.Fatalf("f0712 AC2 must fail closed on missing jump assertion (not truthy EMPTY stub), got:\n%s", out)
	}
}

func TestAC2_DigestAndBlastRadius(t *testing.T) {
	root := repoRoot(t)
	fdir := filepath.Join(root, ".trackers", "z-nile", "issues", "done", "f0630")
	f0630Check := readFile(t, filepath.Join(fdir, "check.sh"))
	gdir := filepath.Join(root, "z-nile", "tests", "acceptance", "f0630")
	wantG := maskedDigest(t,
		filepath.Join(gdir, "godview.test.mjs"),
		filepath.Join(gdir, "page-harness.mjs"),
		filepath.Join(gdir, "facts.mjs"),
	)
	gRe := regexp.MustCompile(`(?m)^G=([0-9a-f]{64})$`)
	m := gRe.FindStringSubmatch(f0630Check)
	if m == nil {
		t.Fatalf("done/f0630/check.sh missing G= digest")
	}
	if m[1] != wantG {
		t.Fatalf("done/f0630/check.sh G=%s, want %s", m[1], wantG)
	}
	const wantC = "C=9c8233ee11ce52546f336e1dc6fb0ba25a84fd5b3e5720d264b83bb8a6442150"
	if !strings.Contains(f0630Check, wantC) {
		t.Fatalf("done/f0630/check.sh C= digest must remain unchanged (%s)", wantC)
	}

	if os.Getenv("C0812_SEQUESTERED") == "1" {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		mbOut, err := exec.CommandContext(ctx, "git", "-C", root, "merge-base", "origin/main", "HEAD").Output()
		if err != nil {
			t.Fatalf("git merge-base: %v", err)
		}
		mb := strings.TrimSpace(string(mbOut))
		diffOut, err := exec.CommandContext(ctx, "git", "-C", root, "diff", "--no-renames", "--name-only", mb, "--",
			"z-nile/app",
			"z-nile/go",
			"z-nile/tests/acceptance/f0630/page-harness.mjs",
			"z-nile/tests/acceptance/f0630/facts.mjs",
			"z-nile/tests/acceptance/f0630/colours.test.mjs",
			"z-nile/tests/acceptance/c0705/narrowed.spec.luau",
		).Output()
		if err != nil {
			t.Fatalf("git diff: %v", err)
		}
		if s := strings.TrimSpace(string(diffOut)); s != "" {
			t.Fatalf("undeclared files modified:\n%s", s)
		}
	}
}
