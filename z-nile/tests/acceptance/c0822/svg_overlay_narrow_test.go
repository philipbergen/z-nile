package c0822accept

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
	if r := strings.TrimSpace(os.Getenv("C0822_REPO_ROOT")); r != "" {
		return r
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatalf("git rev-parse --show-toplevel: %v", err)
	}
	return strings.TrimSpace(string(out))
}

func f0755SpecPath(t *testing.T, root string) string {
	t.Helper()
	if p := strings.TrimSpace(os.Getenv("C0822_F0755_SPEC")); p != "" {
		return p
	}
	p := filepath.Join(root, "z-nile", "tests", "acceptance", "f0755", "grand_plan_test.go")
	if _, err := os.Stat(p); err == nil {
		return p
	}
	t.Fatalf("missing C0822_F0755_SPEC and promoted %s", p)
	return ""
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

func maskedDigest(t *testing.T, paths ...string) string {
	t.Helper()
	var buf bytes.Buffer
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("read %s: %v", p, err)
		}
		buf.Write(b)
	}
	idRe := regexp.MustCompile(`[fdcR][0-9]{4}`)
	masked := idRe.ReplaceAll(buf.Bytes(), []byte("ID"))
	sum := sha256.Sum256(masked)
	return hex.EncodeToString(sum[:])
}

func makeMutatedApp(t *testing.T, root string, mutate func(live string) string) string {
	t.Helper()
	dst := t.TempDir()
	appDir := filepath.Join(dst, "app")
	srcApp := filepath.Join(root, "z-nile", "app")
	entries, err := os.ReadDir(srcApp)
	if err != nil {
		t.Fatalf("readdir %s: %v", srcApp, err)
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		data, err := os.ReadFile(filepath.Join(srcApp, e.Name()))
		if err != nil {
			t.Fatalf("read %s: %v", e.Name(), err)
		}
		content := string(data)
		if e.Name() == "live.js" {
			next := mutate(content)
			if next == content {
				t.Fatalf("mutator did not change live.js")
			}
			content = next
		}
		writeFile(t, filepath.Join(appDir, e.Name()), content)
	}
	if err := os.Symlink(filepath.Join(root, "z-nile", "tests"), filepath.Join(dst, "tests")); err != nil {
		t.Fatalf("symlink tests: %v", err)
	}
	return appDir
}

func injectAfterInstall(t *testing.T, live, snippet string) string {
	t.Helper()
	needle := "  function install(g) {\n"
	idx := strings.Index(live, needle)
	if idx < 0 {
		t.Fatalf("needle %q not found in live.js", needle)
	}
	pos := idx + len(needle)
	return live[:pos] + snippet + live[pos:]
}

func injectBeforeInstall(t *testing.T, live, snippet string) string {
	t.Helper()
	needle := "  function install(g) {\n"
	idx := strings.Index(live, needle)
	if idx < 0 {
		t.Fatalf("needle %q not found in live.js", needle)
	}
	return live[:idx] + snippet + live[idx:]
}

// runF0588MeasureCheck runs f0588/list.test.mjs's own DOM-measurement assertions directly
// so HAS_APPROVALS_ROUTE === false on post-f0630 main cannot cause a vacuous pass.
func runF0588MeasureCheck(specPath, appDir string) (int, string) {
	driver := `
"use strict";
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");
const spec = fs.readFileSync(process.argv[1], "utf8");
const live = fs.readFileSync(path.join(process.argv[2], "live.js"), "utf8");
const startMarker = 'const live = fs.readFileSync(path.join(appDir(), "live.js"), "utf8");';
const endMarker = "const R = pure(p);";
const sIdx = spec.indexOf(startMarker);
const eIdx = sIdx >= 0 ? spec.indexOf(endMarker, sIdx) : -1;
if (sIdx < 0 || eIdx < 0) {
  console.error("could not locate f0588 AC4 DOM-measurement block in " + process.argv[1]);
  process.exit(2);
}
const block = spec.slice(sIdx + startMarker.length, eIdx);
let helper = "";
const hStart = spec.indexOf("function stripSvgOverlayHelper(");
if (hStart >= 0) {
  const brace = spec.indexOf("{", hStart);
  let depth = 0, i = brace;
  while (i < spec.length) {
    const ch = spec[i], nx = spec[i + 1];
    if (ch === "/" && nx === "/") { i += 2; while (i < spec.length && spec[i] !== "\n") i++; continue; }
    if (ch === "/" && nx === "*") { const end = spec.indexOf("*/", i + 2); if (end < 0) break; i = end + 2; continue; }
    if (ch === "'" || ch === '"' || ch === "\x60") { i++; while (i < spec.length) { if (spec[i] === "\\") { i += 2; continue; } if (spec[i] === ch) { i++; break; } i++; } continue; }
    if (ch === "{") depth++;
    else if (ch === "}") { depth--; if (depth === 0) { helper = spec.slice(hStart, i + 1); break; } }
    i++;
  }
}
try {
  vm.runInNewContext(helper + "\n" + block, { assert, live });
} catch (err) {
  console.error(err && err.stack ? err.stack : String(err));
  process.exit(1);
}
`
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", "-e", driver, specPath, appDir)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			return ee.ExitCode(), out.String()
		}
		return -1, out.String() + "\n" + err.Error()
	}
	return 0, out.String()
}

func runNodeTest(root, appDir, spec, pat string) (int, string) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", "--test", "--test-name-pattern", pat, spec)
	cmd.Env = append(os.Environ(), "ZN_APP_DIR="+appDir, "ZN_ROOT="+root)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			return ee.ExitCode(), out.String()
		}
		return -1, out.String() + "\n" + err.Error()
	}
	return 0, out.String()
}

func runAppLiveNode(root, appDir string) (int, string) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	script := filepath.Join(root, "z-nile", "tests", "tooling", "app-live.node.js")
	cmd := exec.CommandContext(ctx, "node", script, appDir)
	cmd.Env = append(os.Environ(), "ZN_ROOT="+root)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			return ee.ExitCode(), out.String()
		}
		return -1, out.String() + "\n" + err.Error()
	}
	return 0, out.String()
}

func prepareF0755Dir(t *testing.T, specPath string) string {
	t.Helper()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "go.mod"), "module f0755probe\n\ngo 1.24\n")
	writeFile(t, filepath.Join(dir, "grand_plan_test.go"), readFile(t, specPath))
	return dir
}

func runF0755MeasureCheck(t *testing.T, f0755Dir, root, appDir string) (int, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "go", "test", "-count=1", "-timeout", "60s", "-run", "^TestAC2_ResponsiveGridAndCrossTribPills$", ".")
	cmd.Dir = f0755Dir
	cmd.Env = append(os.Environ(),
		"F0755_REPO_ROOT="+root,
		"F0755_APP_DIR="+appDir,
		"F0755_HARNESS_PATH="+filepath.Join(root, "z-nile", "tests", "tooling", "app-page-harness.js"),
		"GOTELEMETRY=off",
		"GOTOOLCHAIN=local",
	)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			return ee.ExitCode(), out.String()
		}
		return -1, out.String() + "\n" + err.Error()
	}
	return 0, out.String()
}

type targetCheck struct {
	name string
	run  func(appDir string) (int, string)
}

func allFiveChecks(t *testing.T, root string) []targetCheck {
	t.Helper()
	f0588 := filepath.Join(root, "z-nile", "tests", "acceptance", "f0588", "list.test.mjs")
	f0630 := filepath.Join(root, "z-nile", "tests", "acceptance", "f0630", "godview.test.mjs")
	f0703 := filepath.Join(root, "z-nile", "tests", "acceptance", "f0703", "tributary-tiers.test.mjs")
	f0755Dir := prepareF0755Dir(t, f0755SpecPath(t, root))
	return []targetCheck{
		{"f0588 AC4", func(appDir string) (int, string) { return runF0588MeasureCheck(f0588, appDir) }},
		{"f0630 AC4", func(appDir string) (int, string) { return runNodeTest(root, appDir, f0630, "^AC4:") }},
		{"f0703 AC4", func(appDir string) (int, string) { return runNodeTest(root, appDir, f0703, "^AC4:") }},
		{"app-live.node.js", func(appDir string) (int, string) { return runAppLiveNode(root, appDir) }},
		{"f0755 AC2", func(appDir string) (int, string) { return runF0755MeasureCheck(t, f0755Dir, root, appDir) }},
	}
}

func TestAC1_AllowedInOverlayHelperOnly(t *testing.T) {
	root := repoRoot(t)
	helper := "    function measureSvgOverlayLines(a, b) {\n" +
		"      const note = \"}\"; // }\n" +
		"      /* } */\n" +
		"      const r = a && a.getBoundingClientRect ? a.getBoundingClientRect() : { top: 0, bottom: 0 };\n" +
		"      const r2 = b && b.getBoundingClientRect ? b.getBoundingClientRect() : r;\n" +
		"      return { y1: r.top, y2: r2.bottom, note };\n" +
		"    }\n"
	appDir := makeMutatedApp(t, root, func(live string) string {
		return injectAfterInstall(t, live, helper)
	})
	for _, tc := range allFiveChecks(t, root) {
		code, out := tc.run(appDir)
		// f0755 AC2 also asserts Grand Plan DOM features which may not exist on pre-f0755 main;
		// fail specifically if the DOM measurement check rejected measureSvgOverlayLines.
		if tc.name == "f0755 AC2" && code != 0 {
			if strings.Contains(out, "getBoundingClientRect") || strings.Contains(out, "DOM measurement") || strings.Contains(out, "measureSvgOverlayLines") {
				t.Errorf("%s rejected getBoundingClientRect inside measureSvgOverlayLines (exit %d):\n%s", tc.name, code, out)
			}
			continue
		}
		if code != 0 {
			t.Errorf("%s must PASS when getBoundingClientRect is only inside measureSvgOverlayLines (exit %d):\n%s", tc.name, code, out)
		}
	}
}

func TestAC2_RejectsMeasurementsOutsideHelper(t *testing.T) {
	root := repoRoot(t)
	cases := []struct {
		name   string
		mutate func(live string) string
		want   string
	}{
		{
			name: "getBoundingClientRect in another install helper",
			mutate: func(live string) string {
				return injectAfterInstall(t, live, "    function otherMeasure(el) { return el.getBoundingClientRect(); }\n")
			},
			want: "getBoundingClientRect",
		},
		{
			name: "getBoundingClientRect inside LiveApp.make",
			mutate: func(live string) string {
				return injectBeforeInstall(t, live, "    function pureLeak(el) { return el.getBoundingClientRect(); }\n")
			},
			want: "getBoundingClientRect",
		},
		{
			name: "measureSvgOverlayLines placed before install",
			mutate: func(live string) string {
				return injectBeforeInstall(t, live, "    function measureSvgOverlayLines(el) { return el.getBoundingClientRect(); }\n")
			},
			want: "getBoundingClientRect",
		},
		{
			name: "duplicate measureSvgOverlayLines",
			mutate: func(live string) string {
				dup := "    function measureSvgOverlayLines(el) { return el.getBoundingClientRect(); }\n" +
					"    function measureSvgOverlayLines(el) { return el; }\n"
				return injectAfterInstall(t, live, dup)
			},
			want: "getBoundingClientRect",
		},
		{
			name: "getBoundingClientRect in parameter default",
			mutate: func(live string) string {
				return injectAfterInstall(t, live, "    function measureSvgOverlayLines(r = el.getBoundingClientRect()) { return r; }\n")
			},
			want: "getBoundingClientRect",
		},
		{
			name: "commented-out helper opener",
			mutate: func(live string) string {
				return injectAfterInstall(t, live, "    /* function measureSvgOverlayLines() { */ const _x = el.getBoundingClientRect(); /* } */\n")
			},
			want: "getBoundingClientRect",
		},
		{
			name: "offsetHeight inside measureSvgOverlayLines",
			mutate: func(live string) string {
				return injectAfterInstall(t, live, "    function measureSvgOverlayLines(el) { return el.offsetHeight; }\n")
			},
			want: "offsetHeight",
		},
		{
			name: "ResizeObserver inside measureSvgOverlayLines",
			mutate: func(live string) string {
				return injectAfterInstall(t, live, "    function measureSvgOverlayLines() { return typeof ResizeObserver; }\n")
			},
			want: "ResizeObserver",
		},
	}

	checks := allFiveChecks(t, root)
	for _, mc := range cases {
		t.Run(mc.name, func(t *testing.T) {
			appDir := makeMutatedApp(t, root, mc.mutate)
			for _, tc := range checks {
				code, out := tc.run(appDir)
				if code == 0 {
					t.Errorf("%s must FAIL on mutant %q", tc.name, mc.name)
					continue
				}
				if !strings.Contains(out, mc.want) && tc.name != "app-live.node.js" && !(tc.name == "f0588 AC4" && strings.Contains(out, "nothing is measured")) {
					t.Errorf("%s failed on %q without mentioning %q:\n%s", tc.name, mc.name, mc.want, out)
				}
			}
		})
	}
}

func TestAC3_DigestsAndNoProdChanges(t *testing.T) {
	root := repoRoot(t)

	// f0588 L= digest
	f0588Check := readFile(t, filepath.Join(root, ".trackers", "z-nile", "issues", "done", "f0588", "check.sh"))
	lDir := filepath.Join(root, "z-nile", "tests", "acceptance", "f0588")
	wantL := maskedDigest(t,
		filepath.Join(lDir, "list.test.mjs"),
		filepath.Join(lDir, "page-harness.mjs"),
		filepath.Join(lDir, "facts.mjs"),
	)
	lRe := regexp.MustCompile(`(?m)^L=([0-9a-f]{64})$`)
	lm := lRe.FindStringSubmatch(f0588Check)
	if lm == nil {
		t.Fatalf("done/f0588/check.sh missing L= digest")
	}
	if lm[1] != wantL {
		t.Fatalf("done/f0588/check.sh L=%s, want %s", lm[1], wantL)
	}

	// f0630 G= digest and unchanged C=
	f0630Check := readFile(t, filepath.Join(root, ".trackers", "z-nile", "issues", "done", "f0630", "check.sh"))
	gDir := filepath.Join(root, "z-nile", "tests", "acceptance", "f0630")
	wantG := maskedDigest(t,
		filepath.Join(gDir, "godview.test.mjs"),
		filepath.Join(gDir, "page-harness.mjs"),
		filepath.Join(gDir, "facts.mjs"),
	)
	gRe := regexp.MustCompile(`(?m)^G=([0-9a-f]{64})$`)
	gm := gRe.FindStringSubmatch(f0630Check)
	if gm == nil {
		t.Fatalf("done/f0630/check.sh missing G= digest")
	}
	if gm[1] != wantG {
		t.Fatalf("done/f0630/check.sh G=%s, want %s", gm[1], wantG)
	}
	const wantC = "C=d6e3364a728289f58762e86b9e95400d9c25757f2b3e80b37b8e8b5cd2206a0d"
	if !strings.Contains(f0630Check, wantC) {
		t.Fatalf("done/f0630/check.sh C= digest must remain unchanged (%s)", wantC)
	}

	if os.Getenv("C0822_SEQUESTERED") == "1" {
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
			"z-nile/tests/acceptance/f0588/page-harness.mjs",
			"z-nile/tests/acceptance/f0588/facts.mjs",
			"z-nile/tests/acceptance/f0630/page-harness.mjs",
			"z-nile/tests/acceptance/f0630/facts.mjs",
			"z-nile/tests/acceptance/f0630/colours.test.mjs",
		).Output()
		if err != nil {
			t.Fatalf("git diff: %v", err)
		}
		if s := strings.TrimSpace(string(diffOut)); s != "" {
			t.Fatalf("undeclared files modified:\n%s", s)
		}
	}
}
