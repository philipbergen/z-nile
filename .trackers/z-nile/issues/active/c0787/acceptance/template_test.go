package c0787_acceptance_test

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	if root := os.Getenv("ZN_ROOT"); root != "" {
		if _, err := os.Stat(filepath.Join(root, "z-nile", "go", "go.mod")); err == nil {
			return root
		}
	}
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for dir := wd; ; dir = filepath.Dir(dir) {
		if _, err := os.Stat(filepath.Join(dir, "z-nile", "go", "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
	}
	t.Fatalf("cannot locate repo root from %s", wd)
	return ""
}

func readTemplate(t *testing.T) (string, string) {
	t.Helper()
	root := repoRoot(t)
	raw, err := os.ReadFile(filepath.Join(root, "z-nile", "templates", "explainer.html"))
	if err != nil {
		t.Fatalf("read z-nile/templates/explainer.html: %v", err)
	}
	return root, string(raw)
}

func extractStyle(t *testing.T, html string) string {
	t.Helper()
	re := regexp.MustCompile(`(?is)<style\b[^>]*>(.*?)</style\s*>`)
	m := re.FindStringSubmatch(html)
	if m == nil {
		t.Fatalf("template has no <style> block")
	}
	return m[1]
}

// rgbToHSL converts 0..255 RGB to hue in [0, 360), saturation in [0, 1], lightness in [0, 1].
func rgbToHSL(r, g, b float64) (h, s, l float64) {
	r /= 255
	g /= 255
	b /= 255
	maxV := max(r, g, b)
	minV := min(r, g, b)
	l = (maxV + minV) / 2
	if maxV == minV {
		return 0, 0, l
	}
	d := maxV - minV
	if l > 0.5 {
		s = d / (2 - maxV - minV)
	} else {
		s = d / (maxV + minV)
	}
	switch maxV {
	case r:
		h = (g - b) / d
		if g < b {
			h += 6
		}
	case g:
		h = (b-r)/d + 2
	case b:
		h = (r-g)/d + 4
	}
	h *= 60
	return h, s, l
}

func isPurpleHex(hex string) bool {
	if len(hex) == 3 {
		hex = string([]byte{hex[0], hex[0], hex[1], hex[1], hex[2], hex[2]})
	}
	if len(hex) != 6 {
		return false
	}
	r, err1 := strconv.ParseUint(hex[0:2], 16, 8)
	g, err2 := strconv.ParseUint(hex[2:4], 16, 8)
	b, err3 := strconv.ParseUint(hex[4:6], 16, 8)
	if err1 != nil || err2 != nil || err3 != nil {
		return false
	}
	h, s, l := rgbToHSL(float64(r), float64(g), float64(b))
	// Reject saturated purple/violet/indigo hues (255..315 deg).
	return s >= 0.15 && l > 0.05 && l < 0.95 && h >= 255 && h <= 315
}

// extractBlock returns the body inside the first balanced {...} block starting at startBrace.
func extractBlock(s string, startBrace int) string {
	depth := 0
	for i := startBrace; i < len(s); i++ {
		switch s[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return s[startBrace+1 : i]
			}
		}
	}
	return s[startBrace+1:]
}

func TestC0787AC1_GoldEThemeDarkModeAndSafety(t *testing.T) {
	t.Parallel()
	_, html := readTemplate(t)
	css := extractStyle(t, html)

	// Gold-e palette tokens (light theme + dark theme override)
	requiredTokens := []string{
		"--bg:", "--surface:", "--surface-2:", "--line:", "--text:", "--text-2:",
		"--accent:", "--accent-bg:", "--accent-line:",
		"--ok-bg:", "--ok-fg:", "--teal-bg:", "--teal-fg:", "--warn-bg:", "--warn-fg:",
	}
	for _, tok := range requiredTokens {
		if !strings.Contains(css, tok) {
			t.Errorf("template CSS missing gold-e token %s", tok)
		}
	}

	// Dark mode media query overriding core surface/text/accent tokens
	darkHead := regexp.MustCompile(`(?is)@media\s*\(\s*prefers-color-scheme\s*:\s*dark\s*\)\s*\{`)
	loc := darkHead.FindStringIndex(css)
	if loc == nil {
		t.Fatalf("template CSS missing @media (prefers-color-scheme: dark) block")
	}
	darkBlock := extractBlock(css, loc[1]-1)
	for _, tok := range []string{"--bg:", "--surface:", "--text:", "--accent:"} {
		if !strings.Contains(darkBlock, tok) {
			t.Errorf("dark-mode block missing override for %s", tok)
		}
	}

	// philip-bergen.com fonts (local font names only, no external loading)
	for _, font := range []string{"Instrument Serif", "Geist", "Geist Mono"} {
		if !strings.Contains(css, font) {
			t.Errorf("template CSS missing font family %q", font)
		}
	}

	// Zero purple keywords or hex hues
	lowHTML := strings.ToLower(html)
	for _, kw := range []string{"purple", "violet", "indigo", "magenta", "fuchsia", "lavender", "plum", "rebeccapurple"} {
		re := regexp.MustCompile(`\b` + kw + `\b`)
		if re.MatchString(lowHTML) {
			t.Errorf("template contains forbidden purple keyword %q", kw)
		}
	}
	hexRe := regexp.MustCompile(`#([0-9a-fA-F]{6}|[0-9a-fA-F]{3})\b`)
	for _, m := range hexRe.FindAllStringSubmatch(css, -1) {
		if isPurpleHex(m[1]) {
			t.Errorf("template CSS contains purple-hue hex color #%s", m[1])
		}
	}

	// Zero scripts, event handlers, @import, or non-self-contained URLs outside SVG xmlns
	noComments := regexp.MustCompile(`(?s)<!--.*?-->`).ReplaceAllString(html, "")
	noStyle := regexp.MustCompile(`(?is)<style\b[^>]*>.*?</style\s*>`).ReplaceAllString(noComments, "")
	if regexp.MustCompile(`(?is)<script\b`).MatchString(noComments) {
		t.Errorf("template must not contain <script>")
	}
	tagRe := regexp.MustCompile(`(?is)<[a-z][a-z0-9:-]*\b[^>]*>`)
	onAttrRe := regexp.MustCompile(`(?i)\s+on[a-z]+\s*=`)
	for _, tag := range tagRe.FindAllString(noStyle, -1) {
		if onAttrRe.MatchString(tag) {
			t.Errorf("template tag contains inline event handler: %s", tag)
		}
	}
	if regexp.MustCompile(`(?is)@import\b`).MatchString(css) {
		t.Errorf("template CSS must not use @import")
	}
	noXMLNS := regexp.MustCompile(`(?i)\bxmlns(?::[a-z0-9_-]+)?\s*=\s*(?:"[^"]*"|'[^']*')`).ReplaceAllString(noComments, "")
	if m := regexp.MustCompile(`(?i)[a-z][a-z0-9+.-]*://[^\s"'<>]+`).FindString(noXMLNS); m != "" {
		t.Errorf("template contains forbidden external URL %q", m)
	}
}

func TestC0787AC2_HeroCalloutsChoicesAndGroupedChanges(t *testing.T) {
	t.Parallel()
	_, html := readTemplate(t)
	css := extractStyle(t, html)

	// Hero header with top accent, eyebrow pills, and section anchor links
	if !regexp.MustCompile(`(?is)<header\b[^>]*class="[^"]*\bhero\b[^"]*"`).MatchString(html) {
		t.Errorf("template missing <header class=\"hero\">")
	}
	if !regexp.MustCompile(`(?is)header\.hero\s*\{[^}]*border-top\s*:`).MatchString(css) {
		t.Errorf("template CSS missing top accent border on header.hero")
	}
	for _, needle := range []string{`class="eyebrow"`, `class="pill`, `class="toc"`} {
		if !strings.Contains(html, needle) {
			t.Errorf("template hero missing %s", needle)
		}
	}
	for _, anchor := range []string{`href="#idea"`, `href="#before"`, `href="#choices"`, `href="#changes"`} {
		if !strings.Contains(html, anchor) {
			t.Errorf("template .toc missing anchor link %s", anchor)
		}
	}

	// #idea summary with optional two-column callout cards
	for _, needle := range []string{`class="idea-grid"`, `class="callout`} {
		if !strings.Contains(html, needle) {
			t.Errorf("template #idea missing %s", needle)
		}
	}
	if !regexp.MustCompile(`(?is)\.idea-grid\s*\{[^}]*display\s*:\s*grid`).MatchString(css) {
		t.Errorf("template CSS missing grid layout on .idea-grid")
	}

	// Responsive #choices card grid with + / - markers
	for _, needle := range []string{`class="choices-grid"`, `class="choice"`, `class="pros"`, `class="cons"`} {
		if !strings.Contains(html, needle) {
			t.Errorf("template #choices missing %s", needle)
		}
	}
	if !regexp.MustCompile(`(?is)\.choices-grid\s*\{[^}]*display\s*:\s*grid`).MatchString(css) {
		t.Errorf("template CSS missing responsive grid layout on .choices-grid")
	}
	if !regexp.MustCompile(`(?is)\.pros\s+li::before\s*\{[^}]*content\s*:\s*["']\+["']`).MatchString(css) {
		t.Errorf("template CSS missing '+' marker on .pros li::before")
	}
	if !regexp.MustCompile(`(?is)\.cons\s+li::before\s*\{[^}]*content\s*:\s*["'][−-]["']`).MatchString(css) {
		t.Errorf("template CSS missing '−'/'-' marker on .cons li::before")
	}

	// Grouped #changes cards with path and description
	for _, needle := range []string{`class="mod-groups"`, `class="mod-group"`, `class="mod-group-head"`, `class="mod-list"`, `class="path"`, `class="desc"`} {
		if !strings.Contains(html, needle) {
			t.Errorf("template #changes missing %s", needle)
		}
	}
	if !regexp.MustCompile(`(?is)\.mod-groups\s*\{[^}]*display\s*:\s*grid`).MatchString(css) {
		t.Errorf("template CSS missing grid layout on .mod-groups")
	}
}

func TestC0787AC3_DiagramGridStackedAndDOMOrder(t *testing.T) {
	t.Parallel()
	_, html := readTemplate(t)
	css := extractStyle(t, html)

	// Canonical section DOM order required by z-nile/go/internal/explainer
	wantOrder := []string{"idea", "before", "changes", "after", "choices"}
	secRe := regexp.MustCompile(`(?is)<section\b[^>]*\bid="([^"]+)"`)
	matches := secRe.FindAllStringSubmatch(html, -1)
	var gotOrder []string
	for _, m := range matches {
		id := strings.ToLower(m[1])
		for _, w := range wantOrder {
			if id == w {
				gotOrder = append(gotOrder, id)
				break
			}
		}
	}
	if strings.Join(gotOrder, ",") != strings.Join(wantOrder, ",") {
		t.Fatalf("section DOM order = %v, want %v (explainer.Sections order)", gotOrder, wantOrder)
	}

	// Side-by-side .compare layout + .compare.stacked full-width mode + overflow-x: auto SVG wrapper
	if !strings.Contains(html, `class="compare"`) {
		t.Errorf("template missing .compare wrapper around diagram sections")
	}
	if !strings.Contains(css, `.compare.stacked`) {
		t.Errorf("template CSS missing .compare.stacked full-width stacking selector")
	}
	if !regexp.MustCompile(`(?is)\.page\s*\{[^}]*display\s*:\s*grid`).MatchString(css) {
		t.Errorf("template CSS missing display: grid on .page")
	}
	if !regexp.MustCompile(`(?is)\.compare\s*\{\s*display\s*:\s*contents\s*;?\s*\}`).MatchString(css) {
		t.Errorf("template CSS missing display: contents on .compare so canonical DOM order renders side-by-side")
	}
	// Visual grid-template-areas must show before & after side-by-side above choices & changes
	areaRe := regexp.MustCompile(`(?is)\.page\s*\{[^}]*grid-template-areas\s*:\s*([^;]+);`)
	areaMatch := areaRe.FindStringSubmatch(css)
	if areaMatch == nil {
		t.Fatalf("template CSS missing grid-template-areas on .page")
	}
	areas := areaMatch[1]
	idxBA := strings.Index(areas, "before after")
	idxChoices := strings.Index(areas, "choices choices")
	idxChanges := strings.Index(areas, "changes changes")
	if idxBA < 0 || idxChoices < 0 || idxChanges < 0 || !(idxBA < idxChoices && idxChoices < idxChanges) {
		t.Errorf("grid-template-areas = %q, want 'before after' before 'choices choices' before 'changes changes'", areas)
	}
	// Stacked mode must place before and after on separate full-width rows
	stackedRe := regexp.MustCompile(`(?is)\.compare\.stacked[^{]*\{([^}]+)\}`)
	if stackedMatch := stackedRe.FindStringSubmatch(css); stackedMatch == nil {
		t.Errorf("template CSS missing .compare.stacked rule body")
	} else if !strings.Contains(stackedMatch[1], "before before") || !strings.Contains(stackedMatch[1], "after after") {
		t.Errorf(".compare.stacked rule must stack 'before before' and 'after after' full-width, got: %s", stackedMatch[1])
	}

	// Each inline <svg> inside #before and #after is wrapped in .diagram-wrap with overflow-x: auto
	if !regexp.MustCompile(`(?is)\.diagram-wrap\s*\{[^}]*overflow-x\s*:\s*auto`).MatchString(css) {
		t.Errorf("template CSS missing overflow-x: auto on .diagram-wrap")
	}
	wrapCount := strings.Count(html, `class="diagram-wrap"`)
	svgCount := len(regexp.MustCompile(`(?is)<svg\b`).FindAllString(html, -1))
	if wrapCount < 2 || svgCount < 2 {
		t.Errorf("expected at least 2 .diagram-wrap wrappers and 2 inline <svg> diagrams, got wraps=%d svgs=%d", wrapCount, svgCount)
	}
	if !regexp.MustCompile(`(?is)<div\s+class="diagram-wrap">\s*<svg\b`).MatchString(html) {
		t.Errorf("expected inline <svg> to be wrapped directly inside <div class=\"diagram-wrap\">")
	}
}

func TestC0787AC5_FilledTemplatePassesExplain(t *testing.T) {
	t.Parallel()
	root, tmpl := readTemplate(t)
	goRoot := filepath.Join(root, "z-nile", "go")

	tmp := t.TempDir()
	znBin := filepath.Join(tmp, "zn")
	buildCmd := exec.Command("go", "build", "-buildvcs=false", "-o", znBin, "./cmd/zn")
	buildCmd.Dir = goRoot
	buildCmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("go build ./cmd/zn failed (%v):\n%s", err, string(out))
	}

	fxDir := filepath.Join(tmp, "repo")
	issueDir := filepath.Join(fxDir, ".trackers", "z-nile", "issues", "c0001")
	if err := os.MkdirAll(issueDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(fxDir, "z-nile"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(fxDir, "z-nile", "projects.toml"), []byte("[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	docText := "---\nid: c0001\ntype: chore\ntitle: Template check\nslug: template-check\nraft:\ndepends_on: []\ndesign: ready\ncreated: 2026-12-26\nstatus: prepared-amber-brisk-otter\n---\n\n# c0001: Template check\n\n## Problem\n- Test.\n\n## Solution\n- Test.\n\n## Design\n- Test.\n\n### Touched modules\n- `z-nile/templates/explainer.html`\n\n## Test plan\nMutants: mutants.md\n\n## Acceptance criteria\n\n### Checked\n- AC1: ok\n"
	if err := os.WriteFile(filepath.Join(issueDir, "c0001.md"), []byte(docText), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(issueDir, "check.sh"), []byte("#!/usr/bin/env bash\ncheck \"AC1: ok\" true\nfinish\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	// Copy template with class="zn-fill" removed first to learn the contract hash from `zn explain`
	gitEnv := []string{"PATH=" + os.Getenv("PATH"), "HOME=" + tmp, "GIT_TERMINAL_PROMPT=0"}
	if realGit := os.Getenv("ZN_REAL_GIT"); realGit != "" {
		gitEnv = append(gitEnv, "ZN_REAL_GIT="+realGit)
	}
	gitInit := exec.Command("git", "init", "-q", "-b", "main")
	gitInit.Dir = fxDir
	gitInit.Env = gitEnv
	if out, err := gitInit.CombinedOutput(); err != nil {
		t.Fatalf("git init failed (%v): %s", err, string(out))
	}

	runExplain := func(page string) (string, string, error) {
		if err := os.WriteFile(filepath.Join(issueDir, "explainer.html"), []byte(page), 0o644); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, znBin, "explain", "c0001")
		cmd.Dir = fxDir
		cmd.Env = []string{
			"PATH=" + os.Getenv("PATH"),
			"HOME=" + tmp,
			"GIT_TERMINAL_PROMPT=0",
			"ZN_LIVE=off",
		}
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		err := cmd.Run()
		return stdout.String(), stderr.String(), err
	}

	out1, _, _ := runExplain(tmpl)
	hash := ""
	for _, line := range strings.Split(out1, "\n") {
		if strings.HasPrefix(line, "contract ") {
			hash = strings.TrimSpace(strings.TrimPrefix(line, "contract "))
			break
		}
	}
	if len(hash) != 64 {
		t.Fatalf("could not extract 64-hex contract hash from zn explain output:\n%s", out1)
	}

	filled := strings.Replace(tmpl, strings.Repeat("0", 64), hash, 1)
	filled = strings.ReplaceAll(filled, " zn-fill", "")
	filled = strings.ReplaceAll(filled, "zn-fill ", "")
	filled = strings.ReplaceAll(filled, `class="zn-fill"`, "")
	pathTagRe := regexp.MustCompile(`(?is)<code\s+class="path">[^<]*</code>`)
	if pathTagRe.MatchString(filled) {
		filled = pathTagRe.ReplaceAllStringFunc(filled, func(_ string) string {
			return `<code class="path">z-nile/templates/explainer.html</code>`
		})
	}

	out2, err2, runErr := runExplain(filled)
	if runErr != nil || !strings.Contains(out2, "\nok\n") {
		t.Fatalf("filled template failed ./zn explain c0001 (err=%v):\nstdout:\n%s\nstderr:\n%s", runErr, out2, err2)
	}
}
