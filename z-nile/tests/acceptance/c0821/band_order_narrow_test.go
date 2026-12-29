package c0821accept

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

func c0821Env(t *testing.T) (repoRoot, f0755Spec string, sequestered bool) {
	t.Helper()
	repoRoot = strings.TrimSpace(os.Getenv("C0821_REPO_ROOT"))
	if repoRoot == "" {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		out, err := exec.CommandContext(ctx, "git", "rev-parse", "--show-toplevel").Output()
		if err != nil {
			t.Fatalf("resolve repo root: %v", err)
		}
		repoRoot = strings.TrimSpace(string(out))
	}
	f0755Spec = strings.TrimSpace(os.Getenv("C0821_F0755_SPEC"))
	if f0755Spec == "" {
		f0755Spec = filepath.Join(repoRoot, "z-nile", "tests", "acceptance", "f0755", "grand_plan_test.go")
	}
	sequestered = strings.TrimSpace(os.Getenv("C0821_SEQUESTERED")) == "1"
	return repoRoot, f0755Spec, sequestered
}

func readText(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read %s: %v", p, err)
	}
	return string(b)
}

func writeText(t *testing.T, p, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", p, err)
	}
	if err := os.WriteFile(p, []byte(s), 0o600); err != nil {
		t.Fatalf("write %s: %v", p, err)
	}
}

func copyAppDir(t *testing.T, srcApp, dstApp string) {
	t.Helper()
	entries, err := os.ReadDir(srcApp)
	if err != nil {
		t.Fatalf("readdir %s: %v", srcApp, err)
	}
	if err := os.MkdirAll(dstApp, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", dstApp, err)
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		data, err := os.ReadFile(filepath.Join(srcApp, e.Name()))
		if err != nil {
			t.Fatalf("read app file %s: %v", e.Name(), err)
		}
		if err := os.WriteFile(filepath.Join(dstApp, e.Name()), data, 0o600); err != nil {
			t.Fatalf("write app file %s: %v", e.Name(), err)
		}
	}
}

var gvPlacementsDeclRe = regexp.MustCompile(`const GV_PLACEMENTS = Object\.freeze\(\[[^\]]*\]\);`)

func replaceGVPlacements(t *testing.T, liveJS, replacement string) string {
	t.Helper()
	locs := gvPlacementsDeclRe.FindAllStringIndex(liveJS, 2)
	if len(locs) != 1 {
		t.Fatalf("expected exactly 1 GV_PLACEMENTS declaration in live.js, found %d", len(locs))
	}
	return liveJS[:locs[0][0]] + replacement + liveJS[locs[0][1]:]
}

const gpBlockStart = "      } else if (isGrandPlan) {"
const gpBlockEnd = "      } else {"

func replaceGrandPlanBlock(t *testing.T, liveJS, replacement string) string {
	t.Helper()
	i := strings.Index(liveJS, gpBlockStart)
	if i < 0 {
		t.Fatalf("live.js missing expected Grand Plan block start %q", gpBlockStart)
	}
	rest := liveJS[i+len(gpBlockStart):]
	j := strings.Index(rest, "\n"+gpBlockEnd)
	if j < 0 {
		t.Fatalf("live.js missing expected Grand Plan block end %q", gpBlockEnd)
	}
	return liveJS[:i] + gpBlockStart + "\n" + replacement + "\n" + rest[j+1:]
}

func buildStubApp(t *testing.T, repoRoot string, livePatch func(string) string) string {
	t.Helper()
	srcApp := filepath.Join(repoRoot, "z-nile", "app")
	dstApp := filepath.Join(t.TempDir(), "app")
	copyAppDir(t, srcApp, dstApp)
	live := readText(t, filepath.Join(dstApp, "live.js"))
	writeText(t, filepath.Join(dstApp, "live.js"), livePatch(live))
	return dstApp
}

func runF0755AC1(t *testing.T, repoRoot, f0755Spec, appDir string) (error, string) {
	t.Helper()
	modDir := t.TempDir()
	writeText(t, filepath.Join(modDir, "go.mod"), "module f0755ac1check\n\ngo 1.24\n")
	writeText(t, filepath.Join(modDir, "grand_plan_test.go"), readText(t, f0755Spec))
	harnessPath := filepath.Join(repoRoot, "z-nile", "tests", "tooling", "app-page-harness.js")

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "go", "test", "-count=1", "-v", "-timeout", "60s", "-run", "^TestAC1_ExclusiveCrossTributaryPlacementAndOrdering$", ".")
	cmd.Dir = modDir
	cmd.Env = append(os.Environ(),
		"F0755_REPO_ROOT="+repoRoot,
		"F0755_APP_DIR="+appDir,
		"F0755_HARNESS_PATH="+harnessPath,
		"GOTELEMETRY=off",
		"GOTOOLCHAIN=local",
	)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()
	if ctx.Err() == context.DeadlineExceeded {
		t.Fatalf("f0755 AC1 timed out:\n%s", out.String())
	}
	return err, out.String()
}

func stubSixBandBody(sectionsJS string) string {
	return `        const byId = Object.fromEntries(model.columns.map(c => [c.tributary, c]));
        const pick = ids => ids.map(id => byId[id]).filter(Boolean);
        const parts = [];
` + sectionsJS + `
        colsHtml = '<div class="gv-canvas" data-layout-mode="grand-plan" data-grid-cols="3"><div class="gp-wrap">' + parts.join("") + "</div></div>";`
}

func TestAC1_AcceptsFiveAndSixBandModes(t *testing.T) {
	t.Parallel()
	repoRoot, f0755Spec, _ := c0821Env(t)

	// 1. Existing 5-band z-nile/app must pass unchanged.
	realApp := filepath.Join(repoRoot, "z-nile", "app")
	if err, out := runF0755AC1(t, repoRoot, f0755Spec, realApp); err != nil {
		t.Fatalf("5-band real z-nile/app must pass:\n%v\n%s", err, out)
	}

	// 2. f0745-style 6-band layout (running, blocked, ready, recent, done) with different
	// R.plan.PLACEMENTS must pass (Q2 Option B: do not lock f0745 internals).
	f0745App := buildStubApp(t, repoRoot, func(live string) string {
		live = replaceGVPlacements(t, live, `const GV_PLACEMENTS = Object.freeze(["custom-six-band-internal"]);`)
		return replaceGrandPlanBlock(t, live, stubSixBandBody(`
        parts.push(renderGrandPlanSection("running", "Running Now", pick(["blocked-both", "blocking-only", "run-only"]), model.selectedId, model.sixRungs));
        parts.push(renderGrandPlanSection("blocked", "Blocked", pick(["recent-target"]), model.selectedId, model.sixRungs));
        parts.push(renderGrandPlanSection("ready", "Ready", pick(["recent-newer", "recent-older"]), model.selectedId, model.sixRungs));
        parts.push(renderGrandPlanSection("recent", "Most Recent", pick(["done-newer"]), model.selectedId, model.sixRungs));
        parts.push('<div class="gp-done-divider" id="done-divider" data-gp-divider="done"><span class="gp-done-label">Done</span></div>');
        parts.push(renderGrandPlanSection("done", "Done", pick(["done-older"]), model.selectedId, model.sixRungs));`))
	})
	if err, out := runF0755AC1(t, repoRoot, f0755Spec, f0745App); err != nil {
		t.Fatalf("6-band f0745-style stub (with non-default R.plan.PLACEMENTS) must pass:\n%v\n%s", err, out)
	}

	// 3. All 6 bands populated (including blocking) must pass.
	allSixApp := buildStubApp(t, repoRoot, func(live string) string {
		return replaceGrandPlanBlock(t, live, stubSixBandBody(`
        parts.push(renderGrandPlanSection("running", "Running Now", pick(["run-only", "blocked-both"]), model.selectedId, model.sixRungs));
        parts.push(renderGrandPlanSection("blocked", "Blocked", pick(["recent-target"]), model.selectedId, model.sixRungs));
        parts.push(renderGrandPlanSection("blocking", "Blocking Critical Path", pick(["blocking-only"]), model.selectedId, model.sixRungs));
        parts.push(renderGrandPlanSection("ready", "Ready", pick(["recent-newer", "recent-older"]), model.selectedId, model.sixRungs));
        parts.push(renderGrandPlanSection("recent", "Most Recent", pick(["done-newer"]), model.selectedId, model.sixRungs));
        parts.push('<div class="gp-done-divider" id="done-divider" data-gp-divider="done"><span class="gp-done-label">Done</span></div>');
        parts.push(renderGrandPlanSection("done", "Done", pick(["done-older"]), model.selectedId, model.sixRungs));`))
	})
	if err, out := runF0755AC1(t, repoRoot, f0755Spec, allSixApp); err != nil {
		t.Fatalf("6-band all-sections stub must pass:\n%v\n%s", err, out)
	}
}

func TestAC2_RejectsInvalidBandOrderAndInvariants(t *testing.T) {
	t.Parallel()
	repoRoot, f0755Spec, _ := c0821Env(t)

	cases := []struct {
		name  string
		patch func(string) string
	}{
		{
			name: "6-band blocked before running",
			patch: func(live string) string {
				return replaceGrandPlanBlock(t, live, stubSixBandBody(`
        parts.push(renderGrandPlanSection("blocked", "Blocked", pick(["recent-target"]), model.selectedId, model.sixRungs));
        parts.push(renderGrandPlanSection("running", "Running Now", pick(["blocked-both", "blocking-only", "run-only"]), model.selectedId, model.sixRungs));
        parts.push(renderGrandPlanSection("ready", "Ready", pick(["recent-newer", "recent-older"]), model.selectedId, model.sixRungs));
        parts.push(renderGrandPlanSection("recent", "Most Recent", pick(["done-newer"]), model.selectedId, model.sixRungs));
        parts.push('<div class="gp-done-divider" id="done-divider" data-gp-divider="done"><span class="gp-done-label">Done</span></div>');
        parts.push(renderGrandPlanSection("done", "Done", pick(["done-older"]), model.selectedId, model.sixRungs));`))
			},
		},
		{
			name: "6-band recent before ready",
			patch: func(live string) string {
				return replaceGrandPlanBlock(t, live, stubSixBandBody(`
        parts.push(renderGrandPlanSection("running", "Running Now", pick(["blocked-both", "blocking-only", "run-only"]), model.selectedId, model.sixRungs));
        parts.push(renderGrandPlanSection("blocked", "Blocked", pick(["recent-target"]), model.selectedId, model.sixRungs));
        parts.push(renderGrandPlanSection("recent", "Most Recent", pick(["done-newer"]), model.selectedId, model.sixRungs));
        parts.push(renderGrandPlanSection("ready", "Ready", pick(["recent-newer", "recent-older"]), model.selectedId, model.sixRungs));
        parts.push('<div class="gp-done-divider" id="done-divider" data-gp-divider="done"><span class="gp-done-label">Done</span></div>');
        parts.push(renderGrandPlanSection("done", "Done", pick(["done-older"]), model.selectedId, model.sixRungs));`))
			},
		},
		{
			name: "6-band unknown section name",
			patch: func(live string) string {
				return replaceGrandPlanBlock(t, live, stubSixBandBody(`
        parts.push(renderGrandPlanSection("running", "Running Now", pick(["blocked-both", "blocking-only", "run-only"]), model.selectedId, model.sixRungs));
        parts.push(renderGrandPlanSection("blocked", "Blocked", pick(["recent-target"]), model.selectedId, model.sixRungs));
        parts.push(renderGrandPlanSection("ready", "Ready", pick(["recent-newer", "recent-older"]), model.selectedId, model.sixRungs));
        parts.push(renderGrandPlanSection("bogus", "Bogus", pick(["done-newer"]), model.selectedId, model.sixRungs));
        parts.push('<div class="gp-done-divider" id="done-divider" data-gp-divider="done"><span class="gp-done-label">Done</span></div>');
        parts.push(renderGrandPlanSection("done", "Done", pick(["done-older"]), model.selectedId, model.sixRungs));`))
			},
		},
		{
			name: "6-band done divider before ready",
			patch: func(live string) string {
				return replaceGrandPlanBlock(t, live, stubSixBandBody(`
        parts.push(renderGrandPlanSection("running", "Running Now", pick(["blocked-both", "blocking-only", "run-only"]), model.selectedId, model.sixRungs));
        parts.push(renderGrandPlanSection("blocked", "Blocked", pick(["recent-target"]), model.selectedId, model.sixRungs));
        parts.push('<div class="gp-done-divider" id="done-divider" data-gp-divider="done"><span class="gp-done-label">Done</span></div>');
        parts.push(renderGrandPlanSection("ready", "Ready", pick(["recent-newer", "recent-older"]), model.selectedId, model.sixRungs));
        parts.push(renderGrandPlanSection("recent", "Most Recent", pick(["done-newer"]), model.selectedId, model.sixRungs));
        parts.push(renderGrandPlanSection("done", "Done", pick(["done-older"]), model.selectedId, model.sixRungs));`))
			},
		},
		{
			name: "6-band duplicate tributary",
			patch: func(live string) string {
				return replaceGrandPlanBlock(t, live, stubSixBandBody(`
        parts.push(renderGrandPlanSection("running", "Running Now", pick(["blocked-both", "blocking-only", "run-only"]), model.selectedId, model.sixRungs));
        parts.push(renderGrandPlanSection("blocked", "Blocked", pick(["recent-target", "run-only"]), model.selectedId, model.sixRungs));
        parts.push(renderGrandPlanSection("ready", "Ready", pick(["recent-newer", "recent-older"]), model.selectedId, model.sixRungs));
        parts.push(renderGrandPlanSection("recent", "Most Recent", pick(["done-newer"]), model.selectedId, model.sixRungs));
        parts.push('<div class="gp-done-divider" id="done-divider" data-gp-divider="done"><span class="gp-done-label">Done</span></div>');
        parts.push(renderGrandPlanSection("done", "Done", pick(["done-older"]), model.selectedId, model.sixRungs));`))
			},
		},
		{
			name: "6-band terminal-only leak",
			patch: func(live string) string {
				return replaceGrandPlanBlock(t, live, stubSixBandBody(`
        parts.push(renderGrandPlanSection("running", "Running Now", pick(["blocked-both", "blocking-only", "run-only"]), model.selectedId, model.sixRungs));
        parts.push(renderGrandPlanSection("blocked", "Blocked", pick(["recent-target"]), model.selectedId, model.sixRungs));
        parts.push(renderGrandPlanSection("ready", "Ready", pick(["recent-newer", "recent-older"]), model.selectedId, model.sixRungs));
        parts.push(renderGrandPlanSection("recent", "Most Recent", pick(["done-newer"]), model.selectedId, model.sixRungs));
        parts.push('<div class="gp-done-divider" id="done-divider" data-gp-divider="done"><span class="gp-done-label">Done</span></div>');
        parts.push(renderGrandPlanSection("done", "Done", pick(["done-older"]).concat([{ tributary: "terminal-only", nodes: [], stats: {}, crossIn: [], crossOut: [] }]), model.selectedId, model.sixRungs));`))
			},
		},
		{
			name: "6-band inverted done order",
			patch: func(live string) string {
				return replaceGrandPlanBlock(t, live, stubSixBandBody(`
        parts.push(renderGrandPlanSection("running", "Running Now", pick(["blocked-both", "blocking-only", "run-only"]), model.selectedId, model.sixRungs));
        parts.push(renderGrandPlanSection("blocked", "Blocked", pick(["recent-target"]), model.selectedId, model.sixRungs));
        parts.push(renderGrandPlanSection("ready", "Ready", pick(["recent-newer", "recent-older"]), model.selectedId, model.sixRungs));
        parts.push(renderGrandPlanSection("recent", "Most Recent", pick(["done-older"]), model.selectedId, model.sixRungs));
        parts.push('<div class="gp-done-divider" id="done-divider" data-gp-divider="done"><span class="gp-done-label">Done</span></div>');
        parts.push(renderGrandPlanSection("done", "Done", pick(["done-newer"]), model.selectedId, model.sixRungs));`))
			},
		},
		{
			name: "5-band wrong R.plan.PLACEMENTS",
			patch: func(live string) string {
				live = replaceGVPlacements(t, live, `const GV_PLACEMENTS = Object.freeze(["blocking", "blocked", "running", "recent"]);`)
				return replaceGrandPlanBlock(t, live, stubSixBandBody(`
        parts.push(renderGrandPlanSection("blocked", "Blocked", pick(["blocked-both", "recent-target"]), model.selectedId, model.sixRungs));
        parts.push(renderGrandPlanSection("blocking", "Blocking Critical Path", pick(["blocking-only"]), model.selectedId, model.sixRungs));
        parts.push(renderGrandPlanSection("running", "Running Now", pick(["run-only"]), model.selectedId, model.sixRungs));
        parts.push(renderGrandPlanSection("recent", "Most Recent", pick(["recent-newer", "recent-older"]), model.selectedId, model.sixRungs));
        parts.push('<div class="gp-done-divider" id="done-divider" data-gp-divider="done"><span class="gp-done-label">Done</span></div>');
        parts.push(renderGrandPlanSection("done", "Done", pick(["done-newer", "done-older"]), model.selectedId, model.sixRungs));`))
			},
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			appDir := buildStubApp(t, repoRoot, tc.patch)
			err, out := runF0755AC1(t, repoRoot, f0755Spec, appDir)
			if err == nil {
				t.Fatalf("expected grand_plan_test.go AC1 to fail for %s, but it passed:\n%s", tc.name, out)
			}
			if !strings.Contains(out, "--- FAIL: TestAC1_ExclusiveCrossTributaryPlacementAndOrdering") {
				t.Fatalf("expected assertion failure in TestAC1 for %s, got:\n%s", tc.name, out)
			}
		})
	}
}

func TestAC3_NoProdChangesAndKeptTests(t *testing.T) {
	t.Parallel()
	repoRoot, f0755Spec, sequestered := c0821Env(t)

	text := readText(t, f0755Spec)
	for _, fn := range []string{
		"func TestAC1_ExclusiveCrossTributaryPlacementAndOrdering(",
		"func TestAC2_ResponsiveGridAndCrossTribPills(",
		"func TestAC3_GoldEThemeTokensAndZeroPurple(",
		"func TestAC4_LiveDataAndOwnerWiring(",
	} {
		if !strings.Contains(text, fn) {
			t.Fatalf("grand_plan_test.go missing kept test %s", fn)
		}
	}

	if !sequestered {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "diff", "--name-only", "origin/main...HEAD")
	cmd.Dir = repoRoot
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git diff origin/main...HEAD: %v", err)
	}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, ".trackers/") {
			continue
		}
		if line != "z-nile/tests/acceptance/f0755/grand_plan_test.go" {
			t.Fatalf("c0821 must only edit z-nile/tests/acceptance/f0755/grand_plan_test.go, found: %s", line)
		}
	}
}
