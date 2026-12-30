package c0780

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	if r := os.Getenv("C0780_REPO_ROOT"); r != "" {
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

func stripMockBlock(html, slotID string) string {
	re := regexp.MustCompile(`(?s)<script\s+data-mock="` + regexp.QuoteMeta(slotID) + `">.*?</script>\s*`)
	return re.ReplaceAllString(html, "")
}

func makeLiveSlotApp(t *testing.T, root, slotID, innerHTML string) string {
	t.Helper()
	dst := t.TempDir()
	copyDir(t, filepath.Join(root, "z-nile", "app"), dst)
	idxPath := filepath.Join(dst, "index.html")
	idx := readFile(t, idxPath)
	idx = stripMockBlock(idx, slotID)
	writeFile(t, idxPath, idx)

	livePath := filepath.Join(dst, "live.js")
	live := readFile(t, livePath)
	if slotID == "plan.stats" {
		needle := `el.innerHTML = mockApi.render("plan.stats", st.route);`
		repl := fmt.Sprintf(`el.innerHTML = (%q).replace("filtered:0", (model && model.statsScope && model.statsScope.key) || "filtered:0");`, innerHTML)
		if !strings.Contains(live, needle) {
			t.Fatalf("missing plan.stats render needle in %s", livePath)
		}
		live = strings.Replace(live, needle, repl, 1)
	} else {
		needle := fmt.Sprintf(`<div data-slot="%s"></div>`, slotID)
		repl := fmt.Sprintf(`<div data-slot="%s">%s</div>`, slotID, innerHTML)
		if !strings.Contains(live, needle) {
			t.Fatalf("missing slot needle %s in %s", needle, livePath)
		}
		live = strings.Replace(live, needle, repl, 1)
	}
	// Register slot as live so AC1's dynamic expectedMocks stays consistent if checked.
	live += fmt.Sprintf("\n;(function(){if(globalThis.LiveApp&&LiveApp.result&&typeof LiveApp.result.register==='function'){LiveApp.result.register(%q,{part:()=>%q,paint(){},fetch(){},refresh(){},err:()=>null});}})();\n", slotID, innerHTML)
	writeFile(t, livePath, live)
	return dst
}

func makeGrandPlanApp(t *testing.T, root string, gridCols int) string {
	t.Helper()
	base := t.TempDir()
	dst := filepath.Join(base, "app")
	copyDir(t, filepath.Join(root, "z-nile", "app"), dst)
	if err := os.Symlink(filepath.Join(root, "z-nile", "tests"), filepath.Join(base, "tests")); err != nil {
		t.Fatalf("symlink tests dir: %v", err)
	}
	livePath := filepath.Join(dst, "live.js")
	live := readFile(t, livePath)
	needle := `<div class="gv-canvas" data-layout-mode="' + layoutMode + '"`
	repl := fmt.Sprintf(`<div class="gv-canvas" data-layout-mode="grand-plan" data-grid-cols="%d"`, gridCols)
	if !strings.Contains(live, needle) {
		t.Fatalf("missing gv-canvas data-layout-mode needle in %s", livePath)
	}
	live = strings.Replace(live, needle, repl, 1)
	elkNeedle := `canvas.setAttribute("data-layout-mode", "elk");`
	elkRepl := `canvas.setAttribute("data-layout-mode", "grand-plan");`
	if strings.Contains(live, elkNeedle) {
		live = strings.Replace(live, elkNeedle, elkRepl, 1)
	}
	colWNeedle := `data-col-w="' + c.w + '"`
	colWRepl := `data-col-w="320"`
	if !strings.Contains(live, colWNeedle) {
		t.Fatalf("missing data-col-w needle in %s", livePath)
	}
	live = strings.Replace(live, colWNeedle, colWRepl, 1)
	writeFile(t, livePath, live)
	return dst
}

func TestAC1_LiveSlotsAndMutantRetarget(t *testing.T) {
	root := repoRoot(t)
	godview := filepath.Join(root, "z-nile", "tests", "acceptance", "f0630", "godview.test.mjs")

	cases := []struct {
		slot string
		ac   string
		live string
	}{
		{"plan.run-controls", "^AC5:", `<div data-live="plan.run-controls">live run controls</div>`},
		{"plan.outbox-staged", "^AC6:", `<div data-live="plan.outbox-staged">live staged</div>`},
		{"plan.sidepane-explainer", "^AC8:", `<div data-live="plan.sidepane-explainer">live explainer</div>`},
		{"plan.sidepane-run", "^AC8:", `<div data-live="plan.sidepane-run">live sidepane run</div>`},
		{"plan.stats", "^AC9:", `<div data-stats-scope="filtered:0">live stats</div>`},
	}
	for _, tc := range cases {
		liveApp := makeLiveSlotApp(t, root, tc.slot, tc.live)
		code, out := runNodeTest(root, liveApp, godview, tc.ac)
		if code != 0 {
			t.Fatalf("%s (%s) must pass with non-empty live slot (exit %d):\n%s", tc.slot, tc.ac, code, out)
		}
		emptyApp := makeLiveSlotApp(t, root, tc.slot, "")
		code, out = runNodeTest(root, emptyApp, godview, tc.ac)
		if code == 0 {
			t.Fatalf("%s (%s) must FAIL when live slot is empty:\n%s", tc.slot, tc.ac, out)
		}
	}

	// Retargeted AC12 m-iso mutant must pass even after plan.stats mock block is removed (along with its now-unused KIT helpers).
	noStatsApp := makeLiveSlotApp(t, root, "plan.stats", `<div data-stats-scope="filtered:0">live stats</div>`)
	nsIdxPath := filepath.Join(noStatsApp, "index.html")
	nsIdx := readFile(t, nsIdxPath)
	nsIdx = regexp.MustCompile(`(?m)^(?:const money =|function prng\().*\n`).ReplaceAllString(nsIdx, "")
	writeFile(t, nsIdxPath, nsIdx)
	code, out := runNodeTest(root, noStatsApp, godview, "^AC12:")
	if code != 0 {
		t.Fatalf("AC12 must pass when plan.stats mock block is removed (m-iso retargeted to plan.bundling):\n%s", out)
	}

	// Unreplaced mock slots must remain strict in godview.test.mjs.
	gvSrc := readFile(t, godview)
	if !strings.Contains(gvSrc, `plan.bundling`) || !strings.Contains(gvSrc, `MOCK\.block\(\s*["']plan\.bundling["']`) {
		t.Fatalf("godview.test.mjs AC12 must retarget m-iso to plan.bundling")
	}
	for _, keptOwner := range []string{"f0565", "f0564", "f0567", "f0438", "f0432"} {
		if !strings.Contains(gvSrc, keptOwner) {
			t.Fatalf("godview.test.mjs dropped kept mock owner %s", keptOwner)
		}
	}
}

func TestAC2_GrandPlanGridModeAndNegativeLayoutChecks(t *testing.T) {
	root := repoRoot(t)
	f0630 := filepath.Join(root, "z-nile", "tests", "acceptance", "f0630", "godview.test.mjs")
	f0703 := filepath.Join(root, "z-nile", "tests", "acceptance", "f0703", "tributary-tiers.test.mjs")
	f0712 := filepath.Join(root, "z-nile", "tests", "acceptance", "f0712", "godview-elk.test.mjs")

	gp3 := makeGrandPlanApp(t, root, 3)
	for _, tc := range []struct {
		spec string
		pat  string
		name string
	}{
		{f0630, "^AC4:", "f0630 AC4"},
		{f0703, "^AC[2-5]:", "f0703 AC2-AC5"},
		{f0712, "^AC[12]:", "f0712 AC1-AC2"},
	} {
		code, out := runNodeTest(root, gp3, tc.spec, tc.pat)
		if code != 0 {
			t.Fatalf("%s must PASS under Grand Plan 3-column grid (exit %d):\n%s", tc.name, code, out)
		}
	}

	gp4 := makeGrandPlanApp(t, root, 4)
	for _, tc := range []struct {
		spec string
		pat  string
		name string
	}{
		{f0703, "^AC2:", "f0703 AC2"},
		{f0712, "^AC1:", "f0712 AC1"},
	} {
		code, out := runNodeTest(root, gp4, tc.spec, tc.pat)
		if code == 0 {
			t.Fatalf("%s must FAIL under invalid Grand Plan 4-column grid:\n%s", tc.name, out)
		}
	}
}

func TestAC3_C0705PinAndDigestAndBlastRadius(t *testing.T) {
	root := repoRoot(t)
	narrowedPath := filepath.Join(root, "z-nile", "tests", "acceptance", "c0705", "narrowed.spec.luau")
	narrowed := readFile(t, narrowedPath)
	if !strings.Contains(narrowed, `"if (runMark) {"`) {
		t.Fatalf("c0705/narrowed.spec.luau must pin \"if (runMark) {\" on line 76")
	}
	for _, kept := range []string{
		`const n1 = h.elOf('.gv-river [data-node-id=\"f0020\"]');`,
		`const n2 = h.elOf('.gv-river [data-node-id=\"f0021\"]');`,
		`const pBadge = h.elOf("[data-parallel-count]");`,
		`for (const label of ["Start", "Stop", "Pause", "Resume"]) {`,
		`const bSlot = h.elOf('[data-slot=\"plan.bundling\"]');`,
	} {
		if !strings.Contains(narrowed, kept) {
			t.Fatalf("c0705/narrowed.spec.luau lost kept AC5 anchor: %s", kept)
		}
	}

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
	const wantC = "C=d6e3364a728289f58762e86b9e95400d9c25757f2b3e80b37b8e8b5cd2206a0d"
	if !strings.Contains(f0630Check, wantC) {
		t.Fatalf("done/f0630/check.sh C= digest must remain unchanged (%s)", wantC)
	}

	if os.Getenv("C0780_SEQUESTERED") == "1" {
		mbOut, err := exec.Command("git", "-C", root, "merge-base", "origin/main", "HEAD").Output()
		if err != nil {
			t.Fatalf("git merge-base: %v", err)
		}
		mb := strings.TrimSpace(string(mbOut))
		diffOut, err := exec.Command("git", "-C", root, "diff", "--no-renames", "--name-only", mb, "--",
			"z-nile/app",
			"z-nile/go",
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
