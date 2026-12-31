// Sequestered acceptance tests for d0863: Godview sidepane overlaps river.
package d0863accept

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func d0863Paths(t *testing.T) (repoRoot, appDir, indexPath string) {
	t.Helper()
	repoRoot = os.Getenv("D0863_REPO_ROOT")
	appDir = os.Getenv("D0863_APP_DIR")
	if repoRoot == "" || appDir == "" {
		t.Fatalf("missing D0863_REPO_ROOT / D0863_APP_DIR")
	}
	indexPath = os.Getenv("D0863_INDEX_HTML")
	if indexPath == "" {
		indexPath = filepath.Join(appDir, "index.html")
	}
	return repoRoot, appDir, indexPath
}

func extractStyleCSS(t *testing.T, indexPath string) string {
	t.Helper()
	raw, err := os.ReadFile(indexPath)
	if err != nil {
		t.Fatalf("read %s: %v", indexPath, err)
	}
	html := string(raw)
	re := regexp.MustCompile(`(?is)<style[^>]*>([\s\S]*?)</style>`)
	m := re.FindStringSubmatch(html)
	if len(m) < 2 {
		t.Fatalf("%s must contain a <style> block", indexPath)
	}
	return m[1]
}

// extractMediaBlocks returns the inner CSS body of every @media block whose header matches headerRe.
func extractMediaBlocks(css string, headerRe *regexp.Regexp) []string {
	var blocks []string
	lower := strings.ToLower(css)
	i := 0
	for i < len(css) {
		idx := strings.Index(lower[i:], "@media")
		if idx < 0 {
			break
		}
		start := i + idx
		openBrace := strings.IndexByte(css[start:], '{')
		if openBrace < 0 {
			break
		}
		header := strings.TrimSpace(css[start : start+openBrace])
		bodyStart := start + openBrace + 1
		depth := 1
		j := bodyStart
		for j < len(css) && depth > 0 {
			switch css[j] {
			case '{':
				depth++
			case '}':
				depth--
			}
			j++
		}
		if depth == 0 && headerRe.MatchString(header) {
			blocks = append(blocks, css[bodyStart:j-1])
		}
		i = j
	}
	return blocks
}

type cssRule struct {
	selector string
	body     string
}

func parseRules(css string) []cssRule {
	// Strip comments first.
	noComments := regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(css, "")
	re := regexp.MustCompile(`([^{}]+)\{([^{}]*)\}`)
	matches := re.FindAllStringSubmatch(noComments, -1)
	out := make([]cssRule, 0, len(matches))
	for _, m := range matches {
		out = append(out, cssRule{
			selector: strings.TrimSpace(m[1]),
			body:     strings.TrimSpace(m[2]),
		})
	}
	return out
}

func TestAC1_DesktopOpenSidepaneInFlowMatchedTrack(t *testing.T) {
	_, _, indexPath := d0863Paths(t)
	css := extractStyleCSS(t, indexPath)

	desktopRe := regexp.MustCompile(`(?i)@media\s*\(\s*min-width\s*:\s*1025px\s*\)`)
	blocks := extractMediaBlocks(css, desktopRe)
	if len(blocks) == 0 {
		t.Fatalf("index.html must define a desktop @media (min-width:1025px) block for in-flow open sidepane layout")
	}

	combined := strings.Join(blocks, "\n")
	rules := parseRules(combined)

	var (
		hasClosedActionsTrack bool
		hasOpenActionsTrack   bool
		hasOutboxHidden       bool
		hasSidepaneInFlow     bool
	)

	wideTrackRe := regexp.MustCompile(`grid-template-columns\s*:\s*minmax\(0,\s*1fr\)\s+(?:min\(\s*520px\s*,\s*[^)]+\)|520px)`)
	wideActionsTrackRe := regexp.MustCompile(`grid-template-columns\s*:\s*268px\s+minmax\(0,\s*1fr\)\s+(?:min\(\s*520px\s*,\s*[^)]+\)|520px)`)
	openNotExpandedRe := regexp.MustCompile(`\.gv-sidepane\[data-open="true"\]:not\(\[data-expanded="true"\]\)`)

	for _, r := range rules {
		sel := r.selector
		body := r.body
		if strings.Contains(sel, ".gv-shell") && strings.Contains(sel, ":has(") && openNotExpandedRe.MatchString(sel) {
			if strings.Contains(body, "336px") {
				t.Fatalf("open-sidepane .gv-shell rule must not keep 336px right track: %s { %s }", sel, body)
			}
			if strings.Contains(sel, `data-actions-open="true"`) {
				if wideActionsTrackRe.MatchString(body) {
					hasOpenActionsTrack = true
				}
			} else if strings.Contains(sel, ".gv-outbox") {
				if regexp.MustCompile(`display\s*:\s*none\b`).MatchString(body) {
					hasOutboxHidden = true
				}
			} else {
				if wideTrackRe.MatchString(body) {
					hasClosedActionsTrack = true
				}
			}
		}
		if openNotExpandedRe.MatchString(sel) && !strings.Contains(sel, ":has(") {
			posStatic := regexp.MustCompile(`position\s*:\s*static\b`).MatchString(body)
			widthAuto := regexp.MustCompile(`width\s*:\s*auto\b`).MatchString(body)
			minW0 := regexp.MustCompile(`min-width\s*:\s*0\b`).MatchString(body)
			minH0 := regexp.MustCompile(`min-height\s*:\s*0\b`).MatchString(body)
			if posStatic && widthAuto && minW0 && minH0 {
				hasSidepaneInFlow = true
			}
		}
	}

	if !hasClosedActionsTrack {
		t.Errorf("desktop @media (min-width:1025px) must widen .gv-shell right track to min(520px,...) or 520px when sidepane is open (actions closed / default)")
	}
	if !hasOpenActionsTrack {
		t.Errorf("desktop @media (min-width:1025px) must widen .gv-shell[data-actions-open=\"true\"] right track to 268px minmax(0,1fr) min(520px,...) when sidepane is open")
	}
	if !hasOutboxHidden {
		t.Errorf("desktop @media (min-width:1025px) must hide .gv-outbox (display:none) when open non-expanded sidepane occupies the right track")
	}
	if !hasSidepaneInFlow {
		t.Errorf("desktop @media (min-width:1025px) must place .gv-sidepane[data-open=\"true\"]:not([data-expanded=\"true\"]) in flow (position:static; width:auto; min-width:0; min-height:0)")
	}
}

func TestAC2_ClosedExpandedNarrowAndTokensPreserved(t *testing.T) {
	_, _, indexPath := d0863Paths(t)
	css := extractStyleCSS(t, indexPath)

	// Base .gv-shell keeps 336px right track when sidepane is closed.
	if !regexp.MustCompile(`\.gv-shell\s*\{[^}]*grid-template-columns\s*:\s*minmax\(0,\s*1fr\)\s+336px`).MatchString(css) {
		t.Errorf("base .gv-shell must keep 336px right track when sidepane is closed")
	}
	// Expanded sidepane keeps width:60vw.
	if !regexp.MustCompile(`\.gv-sidepane\[data-expanded="true"\]\s*\{[^}]*width\s*:\s*60vw`).MatchString(css) {
		t.Errorf(".gv-sidepane[data-expanded=\"true\"] must preserve width:60vw")
	}
	// Sidepane scrollability and unclipped code blocks preserved.
	if !regexp.MustCompile(`\.gv-sidepane\b[^{]*\{[^}]*overflow-x\s*:\s*hidden`).MatchString(css) {
		t.Errorf(".gv-sidepane must preserve overflow-x:hidden")
	}
	if !regexp.MustCompile(`\.gv-sidepane\b[^{]*\{[^}]*overflow-y\s*:\s*auto`).MatchString(css) {
		t.Errorf(".gv-sidepane must preserve overflow-y:auto")
	}
	if !regexp.MustCompile(`\.gv-sidepane\s+\.gv-code\s*\{[^}]*max-height\s*:\s*none`).MatchString(css) {
		t.Errorf(".gv-sidepane .gv-code must preserve max-height:none")
	}
	// Narrow viewport keeps single-column .gv-shell.
	narrowBlocks := extractMediaBlocks(css, regexp.MustCompile(`(?i)@media\s*\(\s*max-width\s*:\s*1024px\s*\)`))
	if len(narrowBlocks) == 0 || !regexp.MustCompile(`\.gv-shell[^{]*\{[^}]*grid-template-columns\s*:\s*minmax\(0,\s*1fr\)`).MatchString(strings.Join(narrowBlocks, "\n")) {
		t.Errorf("@media (max-width:1024px) must preserve single-column .gv-shell")
	}

	// Desktop sidepane rules must use gold-e tokens only (no literal colors, no purple, no opacity/filter).
	desktopBlocks := extractMediaBlocks(css, regexp.MustCompile(`(?i)@media\s*\(\s*min-width\s*:\s*1025px\s*\)`))
	if len(desktopBlocks) == 0 {
		t.Fatalf("missing desktop @media (min-width:1025px) block")
	}
	desktopCSS := strings.Join(desktopBlocks, "\n")
	if regexp.MustCompile(`#[0-9a-fA-F]{3,8}\b|\brgba?\(|\bhsla?\(`).MatchString(desktopCSS) {
		t.Errorf("desktop sidepane CSS must use gold-e custom properties, zero literal colors: %s", desktopCSS)
	}
	if regexp.MustCompile(`(?i)\b(purple|violet|magenta|indigo|lavender|plum|orchid|fuchsia)\b`).MatchString(desktopCSS) {
		t.Errorf("desktop sidepane CSS must contain zero purple names: %s", desktopCSS)
	}
	if regexp.MustCompile(`(?i)\b(opacity|filter)\s*:`).MatchString(desktopCSS) {
		t.Errorf("desktop sidepane CSS must not use opacity or filter dimming: %s", desktopCSS)
	}
}

func TestAC3_RegressionsGreen(t *testing.T) {
	repoRoot, appDir, _ := d0863Paths(t)
	run := func(name string, args ...string) {
		t.Helper()
		cmd := exec.Command(name, args...)
		cmd.Env = append(os.Environ(), "ZN_APP_DIR="+appDir)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s %v failed: %v\n%s", name, args, err, string(out))
		}
	}
	run("node", filepath.Join(repoRoot, "z-nile", "tests", "tooling", "app-surfaces.node.js"), appDir, repoRoot, "page")
	run("node", filepath.Join(repoRoot, "z-nile", "tests", "tooling", "app-live.node.js"), appDir)
	run("node", "--test", filepath.Join(repoRoot, "z-nile", "tests", "acceptance", "f0630", "colours.test.mjs"))
}
