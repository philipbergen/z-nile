package c0827accept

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

const (
	gpBlockStart = "      } else if (isGrandPlan) {"
	gpBlockEnd   = "      } else {"
)

var gvPlacementsDeclRe = regexp.MustCompile(`const GV_PLACEMENTS = Object\.freeze\(\[[^\]]*\]\);`)

func c0827Env(t *testing.T) (repoRoot, c0821Spec, f0755Spec string, sequestered bool) {
	t.Helper()
	repoRoot = strings.TrimSpace(os.Getenv("C0827_REPO_ROOT"))
	if repoRoot == "" {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		out, err := exec.CommandContext(ctx, "git", "rev-parse", "--show-toplevel").Output()
		if err != nil {
			t.Fatalf("resolve repo root: %v", err)
		}
		repoRoot = strings.TrimSpace(string(out))
	}
	c0821Spec = strings.TrimSpace(os.Getenv("C0827_C0821_SPEC"))
	if c0821Spec == "" {
		c0821Spec = filepath.Join(repoRoot, "z-nile", "tests", "acceptance", "c0821", "band_order_narrow_test.go")
	}
	f0755Spec = strings.TrimSpace(os.Getenv("C0827_F0755_SPEC"))
	if f0755Spec == "" {
		f0755Spec = filepath.Join(repoRoot, "z-nile", "tests", "acceptance", "f0755", "grand_plan_test.go")
	}
	sequestered = strings.TrimSpace(os.Getenv("C0827_SEQUESTERED")) == "1"
	return repoRoot, c0821Spec, f0755Spec, sequestered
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

func copyDirFiles(t *testing.T, srcDir, dstDir string) {
	t.Helper()
	entries, err := os.ReadDir(srcDir)
	if err != nil {
		t.Fatalf("readdir %s: %v", srcDir, err)
	}
	if err := os.MkdirAll(dstDir, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", dstDir, err)
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		data, err := os.ReadFile(filepath.Join(srcDir, e.Name()))
		if err != nil {
			t.Fatalf("read %s: %v", e.Name(), err)
		}
		if err := os.WriteFile(filepath.Join(dstDir, e.Name()), data, 0o600); err != nil {
			t.Fatalf("write %s: %v", e.Name(), err)
		}
	}
}

func replaceGrandPlanBlock(t *testing.T, liveJS, sectionsJS string) string {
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
	body := `        const byId = Object.fromEntries(model.columns.map(c => [c.tributary, c]));
        const pick = ids => ids.map(id => byId[id]).filter(Boolean);
        const parts = [];
` + sectionsJS + `
        colsHtml = '<div class="gv-canvas" data-layout-mode="grand-plan" data-grid-cols="3"><div class="gp-wrap">' + parts.join("") + "</div></div>";`
	return liveJS[:i] + gpBlockStart + "\n" + body + "\n" + rest[j+1:]
}

func replaceGVPlacementsDecl(t *testing.T, liveJS, replacement string) string {
	t.Helper()
	locs := gvPlacementsDeclRe.FindAllStringIndex(liveJS, 2)
	if len(locs) != 1 {
		t.Fatalf("expected 1 GV_PLACEMENTS declaration in fixture live.js, found %d", len(locs))
	}
	return liveJS[:locs[0][0]] + replacement + liveJS[locs[0][1]:]
}

const fiveBandSectionsJS = `
        parts.push(renderGrandPlanSection("blocked", "Blocked", pick(["blocked-both", "recent-target"]), model.selectedId, model.sixRungs));
        parts.push(renderGrandPlanSection("blocking", "Blocking Critical Path", pick(["blocking-only"]), model.selectedId, model.sixRungs));
        parts.push(renderGrandPlanSection("running", "Running Now", pick(["run-only"]), model.selectedId, model.sixRungs));
        parts.push(renderGrandPlanSection("recent", "Most Recent", pick(["recent-newer", "recent-older"]), model.selectedId, model.sixRungs));
        parts.push('<div class="gp-done-divider" id="done-divider" data-gp-divider="done"><span class="gp-done-label">Done</span></div>');
        parts.push(renderGrandPlanSection("done", "Done", pick(["done-newer", "done-older"]), model.selectedId, model.sixRungs));`

const sixBandSectionsJS = `
        parts.push(renderGrandPlanSection("running", "Running Now", pick(["blocked-both", "blocking-only", "run-only"]), model.selectedId, model.sixRungs));
        parts.push(renderGrandPlanSection("blocked", "Blocked", pick(["recent-target"]), model.selectedId, model.sixRungs));
        parts.push(renderGrandPlanSection("ready", "Ready", pick(["recent-newer", "recent-older"]), model.selectedId, model.sixRungs));
        parts.push(renderGrandPlanSection("recent", "Most Recent", pick(["done-newer"]), model.selectedId, model.sixRungs));
        parts.push('<div class="gp-done-divider" id="done-divider" data-gp-divider="done"><span class="gp-done-label">Done</span></div>');
        parts.push(renderGrandPlanSection("done", "Done", pick(["done-older"]), model.selectedId, model.sixRungs));`

func buildSyntheticRepo(t *testing.T, repoRoot string, livePatch func(string) string) string {
	t.Helper()
	fakeRepo := t.TempDir()
	copyDirFiles(t, filepath.Join(repoRoot, "z-nile", "app"), filepath.Join(fakeRepo, "z-nile", "app"))
	harnessSrc := readText(t, filepath.Join(repoRoot, "z-nile", "tests", "tooling", "app-page-harness.js"))
	writeText(t, filepath.Join(fakeRepo, "z-nile", "tests", "tooling", "app-page-harness.js"), harnessSrc)
	livePath := filepath.Join(fakeRepo, "z-nile", "app", "live.js")
	writeText(t, livePath, livePatch(readText(t, livePath)))
	return fakeRepo
}

func runGoTest(t *testing.T, modName, testFileName, testFileSrc, runExpr string, env []string) (error, string) {
	t.Helper()
	modDir := t.TempDir()
	writeText(t, filepath.Join(modDir, "go.mod"), "module "+modName+"\n\ngo 1.24\n")
	writeText(t, filepath.Join(modDir, testFileName), testFileSrc)

	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "go", "test", "-count=1", "-v", "-timeout", "120s", "-run", runExpr, ".")
	cmd.Dir = modDir
	cmd.Env = append(os.Environ(), append([]string{"GOTELEMETRY=off", "GOTOOLCHAIN=local"}, env...)...)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()
	if ctx.Err() == context.DeadlineExceeded {
		t.Fatalf("%s timed out:\n%s", modName, out.String())
	}
	return err, out.String()
}

func runC0821(t *testing.T, c0821Spec, targetRepo, f0755Spec, runExpr string) (error, string) {
	t.Helper()
	return runGoTest(t, "c0821check", "band_order_narrow_test.go", readText(t, c0821Spec), runExpr, []string{
		"C0821_REPO_ROOT=" + targetRepo,
		"C0821_F0755_SPEC=" + f0755Spec,
		"C0821_SEQUESTERED=0",
	})
}

func TestAC1_PassesOnFiveAndSixBandAppsAndFailsClosed(t *testing.T) {
	t.Parallel()
	repoRoot, c0821Spec, f0755Spec, _ := c0827Env(t)

	t.Run("5-band", func(t *testing.T) {
		t.Parallel()
		fiveBandRepo := buildSyntheticRepo(t, repoRoot, func(live string) string {
			live = replaceGVPlacementsDecl(t, live, `const GV_PLACEMENTS = Object.freeze(["blocked", "blocking", "running", "recent"]);`)
			return replaceGrandPlanBlock(t, live, fiveBandSectionsJS)
		})
		if err, out := runC0821(t, c0821Spec, fiveBandRepo, f0755Spec, "^TestAC1_AcceptsFiveAndSixBandModes$"); err != nil {
			t.Fatalf("c0821 TestAC1 must pass on 5-band app:\n%v\n%s", err, out)
		}
	})

	t.Run("6-band", func(t *testing.T) {
		t.Parallel()
		sixBandRepo := buildSyntheticRepo(t, repoRoot, func(live string) string {
			live = replaceGVPlacementsDecl(t, live, `const GV_PLACEMENTS = Object.freeze(["running", "blocked", "blocking", "ready", "recent"]);`)
			return replaceGrandPlanBlock(t, live, sixBandSectionsJS)
		})
		if err, out := runC0821(t, c0821Spec, sixBandRepo, f0755Spec, "^TestAC1_AcceptsFiveAndSixBandModes$"); err != nil {
			t.Fatalf("c0821 TestAC1 must pass on 6-band f0745-style app:\n%v\n%s", err, out)
		}
	})

	t.Run("missing-object-freeze", func(t *testing.T) {
		t.Parallel()
		nonFrozenRepo := buildSyntheticRepo(t, repoRoot, func(live string) string {
			live = replaceGVPlacementsDecl(t, live, `const GV_PLACEMENTS = ["blocked", "blocking", "running", "recent"];`)
			return replaceGrandPlanBlock(t, live, fiveBandSectionsJS)
		})
		err, out := runC0821(t, c0821Spec, nonFrozenRepo, f0755Spec, "^TestAC1_AcceptsFiveAndSixBandModes$")
		if err == nil || strings.Contains(out, "node probe failed") {
			t.Fatalf("c0821 TestAC1 must fail closed before running node when GV_PLACEMENTS Object.freeze declaration is missing:\n%v\n%s", err, out)
		}
	})

	t.Run("duplicate-declaration", func(t *testing.T) {
		t.Parallel()
		dupDeclRepo := buildSyntheticRepo(t, repoRoot, func(live string) string {
			live = replaceGVPlacementsDecl(t, live, `const GV_PLACEMENTS = Object.freeze(["blocked", "blocking", "running", "recent"]);
    const GV_PLACEMENTS = Object.freeze(["blocked", "blocking", "running", "recent"]);`)
			return replaceGrandPlanBlock(t, live, fiveBandSectionsJS)
		})
		err, out := runC0821(t, c0821Spec, dupDeclRepo, f0755Spec, "^TestAC2_RejectsInvalidBandOrderAndInvariants/5-band_wrong_R\\.plan\\.PLACEMENTS$")
		if err == nil || strings.Contains(out, "node probe failed") || strings.Contains(out, "ReferenceError") {
			t.Fatalf("c0821 must fail closed before running node on duplicate GV_PLACEMENTS declaration:\n%v\n%s", err, out)
		}
	})
}

func TestAC2_RejectsInvalidInvariantsOnFiveAndSixBandApps(t *testing.T) {
	t.Parallel()
	repoRoot, c0821Spec, f0755Spec, _ := c0827Env(t)

	wantSubtests := []string{
		"TestAC2_RejectsInvalidBandOrderAndInvariants/6-band_blocked_before_running",
		"TestAC2_RejectsInvalidBandOrderAndInvariants/6-band_recent_before_ready",
		"TestAC2_RejectsInvalidBandOrderAndInvariants/6-band_unknown_section_name",
		"TestAC2_RejectsInvalidBandOrderAndInvariants/6-band_done_divider_before_ready",
		"TestAC2_RejectsInvalidBandOrderAndInvariants/6-band_duplicate_tributary",
		"TestAC2_RejectsInvalidBandOrderAndInvariants/6-band_terminal-only_leak",
		"TestAC2_RejectsInvalidBandOrderAndInvariants/6-band_inverted_done_order",
		"TestAC2_RejectsInvalidBandOrderAndInvariants/5-band_wrong_R.plan.PLACEMENTS",
	}

	for _, tc := range []struct {
		name  string
		patch func(string) string
	}{
		{
			name: "5-band",
			patch: func(live string) string {
				live = replaceGVPlacementsDecl(t, live, `const GV_PLACEMENTS = Object.freeze(["blocked", "blocking", "running", "recent"]);`)
				return replaceGrandPlanBlock(t, live, fiveBandSectionsJS)
			},
		},
		{
			name: "6-band",
			patch: func(live string) string {
				live = replaceGVPlacementsDecl(t, live, `const GV_PLACEMENTS = Object.freeze(["running", "blocked", "blocking", "ready", "recent"]);`)
				return replaceGrandPlanBlock(t, live, sixBandSectionsJS)
			},
		},
	} {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			targetRepo := buildSyntheticRepo(t, repoRoot, tc.patch)
			err, out := runC0821(t, c0821Spec, targetRepo, f0755Spec, "^TestAC2_RejectsInvalidBandOrderAndInvariants$")
			if err != nil {
				t.Fatalf("c0821 TestAC2 must pass on %s app:\n%v\n%s", tc.name, err, out)
			}
			for _, sub := range wantSubtests {
				if !strings.Contains(out, "--- PASS: "+sub+" ") {
					t.Fatalf("missing passing subtest %s on %s app:\n%s", sub, tc.name, out)
				}
			}
		})
	}
}

func TestAC3_KeptTestsAndF0755GreenAndScopedDiff(t *testing.T) {
	t.Parallel()
	repoRoot, c0821Spec, f0755Spec, sequestered := c0827Env(t)

	if err, out := runC0821(t, c0821Spec, repoRoot, f0755Spec, "^TestAC3_NoProdChangesAndKeptTests$"); err != nil {
		t.Fatalf("c0821 TestAC3 must pass on real repo:\n%v\n%s", err, out)
	}

	err, out := runGoTest(t, "f0755check", "grand_plan_test.go", readText(t, f0755Spec), ".", []string{
		"F0755_REPO_ROOT=" + repoRoot,
		"F0755_APP_DIR=" + filepath.Join(repoRoot, "z-nile", "app"),
		"F0755_HARNESS_PATH=" + filepath.Join(repoRoot, "z-nile", "tests", "tooling", "app-page-harness.js"),
	})
	if err != nil {
		t.Fatalf("f0755 grand_plan_test.go must stay green:\n%v\n%s", err, out)
	}
	for _, fn := range []string{
		"TestAC1_ExclusiveCrossTributaryPlacementAndOrdering",
		"TestAC2_ResponsiveGridAndCrossTribPills",
		"TestAC3_GoldEThemeTokensAndZeroPurple",
		"TestAC4_LiveDataAndOwnerWiring",
	} {
		if !strings.Contains(out, "--- PASS: "+fn+" ") {
			t.Fatalf("missing passing f0755 test %s:\n%s", fn, out)
		}
	}

	if !sequestered {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "diff", "--name-only", "origin/main...HEAD")
	cmd.Dir = repoRoot
	diffOut, err := cmd.Output()
	if err != nil {
		t.Fatalf("git diff origin/main...HEAD: %v", err)
	}
	for _, line := range strings.Split(strings.TrimSpace(string(diffOut)), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, ".trackers/") {
			continue
		}
		if line != "z-nile/tests/acceptance/c0821/band_order_narrow_test.go" {
			t.Fatalf("c0827 must only edit z-nile/tests/acceptance/c0821/band_order_narrow_test.go, found: %s", line)
		}
	}
}
