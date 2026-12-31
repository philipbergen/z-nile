package f0864_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func repoTop(t *testing.T) string {
	t.Helper()
	if top := os.Getenv("F0864_TOP"); top != "" {
		return top
	}
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "AGENTS.md")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatalf("could not locate repository root containing AGENTS.md from %s", dir)
		}
		dir = parent
	}
}

func readRepoFile(t *testing.T, top, rel string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(top, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return string(data)
}

func runNode(t *testing.T, cwd string, extraEnv []string, args ...string) (string, int) {
	t.Helper()
	cmd := exec.Command("node", args...)
	cmd.Dir = cwd
	cmd.Env = append(os.Environ(), extraEnv...)
	out, err := cmd.CombinedOutput()
	if err == nil {
		return string(out), 0
	}
	if ee, ok := err.(*exec.ExitError); ok {
		return string(out), ee.ExitCode()
	}
	t.Fatalf("run node %v: %v\n%s", args, err, string(out))
	return "", 1
}

// TestF0864AC1_HeadlessVisualHelperContractAndFailClosed verifies app-visual.node.js exists with
// zero external npm dependencies, enforces CLI usage and .cache/.tmp/ screenshot path confinement
// (exit 2 outside .cache/.tmp/), and fails closed (exit 1) when ZN_CHROME_BIN points to a missing binary.
func TestF0864AC1_HeadlessVisualHelperContractAndFailClosed(t *testing.T) {
	t.Parallel()
	top := repoTop(t)
	helperRel := "z-nile/tests/tooling/app-visual.node.js"
	helperPath := filepath.Join(top, filepath.FromSlash(helperRel))
	src := readRepoFile(t, top, helperRel)

	// Zero npm dependencies: only Node built-in or relative requires.
	for _, banned := range []string{`require("playwright`, `require('playwright`, `require("puppeteer`, `require('puppeteer`, `require("ws")`, `require('ws')`} {
		if strings.Contains(src, banned) {
			t.Errorf("%s must have zero npm dependencies, found %s", helperRel, banned)
		}
	}
	// Never invokes GUI browser openers.
	for _, opener := range []string{`"xdg-open"`, `'xdg-open'`, `spawn("open"`, `spawn('open'`} {
		if strings.Contains(src, opener) {
			t.Errorf("%s must never invoke GUI opener %s", helperRel, opener)
		}
	}

	// Missing args -> exit 2 usage.
	out, code := runNode(t, top, nil, helperPath)
	if code != 2 {
		t.Errorf("expected exit 2 on missing args, got %d:\n%s", code, out)
	}

	// Screenshot path outside .cache/.tmp/ -> exit 2 refusal before launching browser.
	badShot := filepath.Join(t.TempDir(), "escape.png")
	out, code = runNode(t, top, nil, helperPath, filepath.Join(top, "z-nile/app"), "--screenshot", badShot)
	if code != 2 {
		t.Errorf("expected exit 2 when --screenshot escapes .cache/.tmp/, got %d:\n%s", code, out)
	}
	if _, err := os.Stat(badShot); err == nil {
		t.Errorf("refused screenshot path %s must not be created", badShot)
	}

	// Missing ZN_CHROME_BIN -> fail closed with exit 1.
	missingBin := filepath.Join(t.TempDir(), "no-such-chrome")
	out, code = runNode(t, top, []string{"ZN_CHROME_BIN=" + missingBin}, helperPath, filepath.Join(top, "z-nile/app"))
	if code != 1 {
		t.Errorf("expected fail-closed exit 1 when ZN_CHROME_BIN is missing, got %d:\n%s", code, out)
	}
	if !strings.Contains(out, "FAIL ") {
		t.Errorf("expected FAIL diagnostic on missing browser, got:\n%s", out)
	}
}

// TestF0864AC2_VisualDefectDetectionRules verifies app-visual.node.js exports evaluateSnapshot
// and flags all five defect classes (console-error, viewport-occlusion, river-height,
// sidepane-overlap, overlay-dangling) while passing a clean snapshot.
func TestF0864AC2_VisualDefectDetectionRules(t *testing.T) {
	t.Parallel()
	top := repoTop(t)
	helperPath := filepath.Join(top, "z-nile/tests/tooling/app-visual.node.js")
	if _, err := os.Stat(helperPath); err != nil {
		t.Fatalf("missing %s: %v", helperPath, err)
	}

	probe := `
const assert = require("assert");
const V = require(process.argv[1]);
assert.strictEqual(typeof V.evaluateSnapshot, "function", "evaluateSnapshot must be exported");
assert.strictEqual(typeof V.parseOverlayEndpoints, "function", "parseOverlayEndpoints must be exported");

const clean = () => ({
  viewport: { width: 1440, height: 900 },
  doc: { scrollWidth: 1440, scrollHeight: 900 },
  consoleErrors: [],
  httpErrors: [],
  river: { left: 260, top: 80, right: 1100, bottom: 700, width: 840, height: 620 },
  grid: { left: 270, top: 90, right: 1090, bottom: 680, width: 820, height: 590 },
  sidepane: { open: true, rect: { left: 1110, top: 56, right: 1440, bottom: 900, width: 330, height: 844 } },
  overlayPaths: [{
    d: "M240,180 L382,162 L400,180",
    actId: "act-1",
    trib: "alpha",
    sourceRect: { left: 20, top: 150, right: 242, bottom: 210, width: 222, height: 60 },
    targetRect: { left: 400, top: 180, right: 640, bottom: 320, width: 240, height: 140 }
  }]
});

const okFails = V.evaluateSnapshot(clean());
assert.deepStrictEqual(okFails, [], "clean snapshot must pass: " + JSON.stringify(okFails));

const c1 = clean(); c1.consoleErrors = ["Uncaught TypeError: boom"];
assert.ok(V.evaluateSnapshot(c1).some(l => l.startsWith("FAIL console-error:")), "must fail on console error");

const c2 = clean(); c2.doc.scrollWidth = 1520;
assert.ok(V.evaluateSnapshot(c2).some(l => l.startsWith("FAIL viewport-occlusion:")), "must fail on horizontal occlusion");

const c3 = clean(); c3.river.height = 120; c3.river.bottom = 200;
assert.ok(V.evaluateSnapshot(c3).some(l => l.startsWith("FAIL river-height:")), "must fail on crushed .gv-river height");

const c4 = clean(); c4.sidepane.rect.left = 920;
assert.ok(V.evaluateSnapshot(c4).some(l => l.startsWith("FAIL sidepane-overlap:")), "must fail on .gv-sidepane overlapping .gp-grid");

const c5 = clean(); c5.overlayPaths[0].d = "M240,180 L382,74 L400,92";
assert.ok(V.evaluateSnapshot(c5).some(l => l.startsWith("FAIL overlay-dangling:")), "must fail on dangling #gp-overlay-svg endpoint");

console.log("AC2_RULES_OK");
`
	out, code := runNode(t, top, nil, "-e", probe, helperPath)
	if code != 0 || !strings.Contains(out, "AC2_RULES_OK") {
		t.Fatalf("evaluateSnapshot defect detection failed (exit %d):\n%s", code, out)
	}
}

// TestF0864AC3_GateAppVisualStageWiring verifies z-nile/check.sh defines app_visual_wanted and
// app_visual, prints the app visual (browser) stage in --plan, wires par_start "app visual (browser)",
// and keeps f0578's APP_NODE / app_page / app_page_wanted intact.
func TestF0864AC3_GateAppVisualStageWiring(t *testing.T) {
	t.Parallel()
	top := repoTop(t)
	gate := readRepoFile(t, top, "z-nile/check.sh")

	for _, anchor := range []string{
		"app_visual_wanted()",
		"app_visual()",
		"z-nile/tests/tooling/app-visual.node.js",
		`app visual (browser): %s`,
		`par_start "app visual (browser)" app_visual`,
	} {
		if !strings.Contains(gate, anchor) {
			t.Errorf("z-nile/check.sh missing visual stage anchor %q", anchor)
		}
	}
	// Preserve f0578's APP_NODE five-file contract untouched.
	for _, keep := range []string{
		"APP_NODE=(z-nile/tests/tooling/app-surfaces.node.js z-nile/tests/tooling/app-live.node.js z-nile/tests/tooling/app-links.node.js z-nile/tests/tooling/app-md.node.js z-nile/tests/acceptance/f0483/setup-ui.node.js)",
		"app_page_wanted() {",
		`par_start "app page (node)" app_page`,
	} {
		if !strings.Contains(gate, keep) {
			t.Errorf("z-nile/check.sh must keep f0578 anchor %q intact", keep)
		}
	}
}

// TestF0864AC4_SkillsAndAgyVisualInspectionDocs verifies z-design, zz-execute, zz-review, and
// zz-test require real-browser visual checks and screenshot inspection for z-nile/app UI tickets,
// document interactive and dispatched agy visual inspection paths, and clarify zz-test's No browsers guard.
func TestF0864AC4_SkillsAndAgyVisualInspectionDocs(t *testing.T) {
	t.Parallel()
	top := repoTop(t)

	checks := []struct {
		file    string
		needles []string
	}{
		{
			file:    "z-nile/skills/z-design/SKILL.md",
			needles: []string{"app-visual.node.js", "z-nile/app/"},
		},
		{
			file:    "z-nile/skills/zz-execute/SKILL.md",
			needles: []string{"app-visual.node.js", ".cache/.tmp/", "read_file", "omarchy-agent-look-page"},
		},
		{
			file:    "z-nile/skills/zz-review/SKILL.md",
			needles: []string{"app-visual.node.js", ".cache/.tmp/", "read_file", "#gp-overlay-svg"},
		},
		{
			file: "z-nile/skills/zz-test/SKILL.md",
			needles: []string{
				"app-visual.node.js",
				"app visual (browser)",
				"omarchy-agent-look-page",
				"DevToolsActivePort",
				"read_file",
				"GUI",
			},
		},
	}
	for _, tc := range checks {
		body := readRepoFile(t, top, tc.file)
		for _, needle := range tc.needles {
			if !strings.Contains(body, needle) {
				t.Errorf("%s missing required visual-verification anchor %q", tc.file, needle)
			}
		}
	}

	// Verify No browsers paragraph itself carries the GUI vs headless CDP clarification.
	zzTest := readRepoFile(t, top, "z-nile/skills/zz-test/SKILL.md")
	idx := strings.Index(zzTest, "- **No browsers.**")
	if idx < 0 {
		t.Fatalf("z-nile/skills/zz-test/SKILL.md missing '- **No browsers.**' bullet")
	}
	lineEnd := strings.Index(zzTest[idx:], "\n")
	if lineEnd < 0 {
		lineEnd = len(zzTest) - idx
	}
	noBrowsersLine := zzTest[idx : idx+lineEnd]
	if !strings.Contains(noBrowsersLine, "headless") || !strings.Contains(noBrowsersLine, "app-visual.node.js") {
		t.Errorf("zz-test 'No browsers' bullet must clarify headless CDP visual tests (app-visual.node.js): %s", noBrowsersLine)
	}
}
