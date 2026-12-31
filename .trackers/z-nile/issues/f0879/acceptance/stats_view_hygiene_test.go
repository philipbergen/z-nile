package f0879_acceptance_test

import (
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func repoAppDir(t *testing.T) string {
	t.Helper()
	if d := os.Getenv("ZN_APP_DIR"); d != "" {
		return d
	}
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	return filepath.Join(wd, "..", "app")
}

func parseThemeVars(t *testing.T, html, pattern string) map[string]string {
	t.Helper()
	re := regexp.MustCompile(pattern)
	m := re.FindStringSubmatch(html)
	if len(m) < 2 {
		t.Fatalf("missing theme block matching %s in index.html", pattern)
	}
	vars := make(map[string]string)
	pairRe := regexp.MustCompile(`(--[a-z0-9-]+)\s*:\s*([^;]+);`)
	for _, kv := range pairRe.FindAllStringSubmatch(m[1], -1) {
		vars[kv[1]] = strings.TrimSpace(kv[2])
	}
	return vars
}

func hexToRGB(hex string) ([3]float64, bool) {
	h := strings.TrimPrefix(strings.TrimSpace(hex), "#")
	if len(h) == 3 {
		h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
	}
	if len(h) != 6 {
		return [3]float64{}, false
	}
	r, err1 := strconv.ParseUint(h[0:2], 16, 8)
	g, err2 := strconv.ParseUint(h[2:4], 16, 8)
	b, err3 := strconv.ParseUint(h[4:6], 16, 8)
	if err1 != nil || err2 != nil || err3 != nil {
		return [3]float64{}, false
	}
	return [3]float64{float64(r), float64(g), float64(b)}, true
}

func luminance(rgb [3]float64) float64 {
	ch := func(c float64) float64 {
		v := c / 255.0
		if v <= 0.03928 {
			return v / 12.92
		}
		return math.Pow((v+0.055)/1.055, 2.4)
	}
	return 0.2126*ch(rgb[0]) + 0.7152*ch(rgb[1]) + 0.0722*ch(rgb[2])
}

func contrastRatio(fgHex, bgHex string) (float64, bool) {
	a, okA := hexToRGB(fgHex)
	b, okB := hexToRGB(bgHex)
	if !okA || !okB {
		return 0, false
	}
	la, lb := luminance(a), luminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05), true
}

func TestAC4_StatsViewHygieneAndGuards(t *testing.T) {
	t.Parallel()
	appDir := repoAppDir(t)
	htmlBytes, err := os.ReadFile(filepath.Join(appDir, "index.html"))
	if err != nil {
		t.Fatalf("read index.html: %v", err)
	}
	jsBytes, err := os.ReadFile(filepath.Join(appDir, "live.js"))
	if err != nil {
		t.Fatalf("read live.js: %v", err)
	}
	html := string(htmlBytes)
	js := string(jsBytes)

	// Zero web storage or cookie usage in live.js.
	if regexp.MustCompile(`\b(localStorage|sessionStorage|cookie)\b`).MatchString(js) {
		t.Fatalf("live.js must not reference localStorage, sessionStorage, or cookie")
	}

	// Zero forbidden DOM measurement APIs in live.js.
	if regexp.MustCompile(`\b(offsetHeight|offsetTop|clientHeight|ResizeObserver)\b`).MatchString(js) {
		t.Fatalf("live.js must not use offsetHeight, offsetTop, clientHeight, or ResizeObserver")
	}

	// STATS_VIEW_RULES and STATS_VIEW_CSS must be defined and exported on LiveApp.
	if !strings.Contains(js, "STATS_VIEW_RULES") || !strings.Contains(js, "STATS_VIEW_CSS") {
		t.Fatalf("live.js must define and export STATS_VIEW_RULES and STATS_VIEW_CSS")
	}

	// Extract STATS_VIEW_CSS block and verify zero color literals, zero purple, zero opacity/filter dimming.
	cssRe := regexp.MustCompile(`(?s)const\s+STATS_VIEW_CSS\s*=\s*(.*?);`)
	cssMatch := cssRe.FindStringSubmatch(js)
	if len(cssMatch) < 2 {
		t.Fatalf("could not locate const STATS_VIEW_CSS = ...; in live.js")
	}
	cssBlock := cssMatch[1]
	if regexp.MustCompile(`(?i)#[0-9a-f]{3,8}\b|\brgba?\(|\bhsla?\(`).MatchString(cssBlock) {
		t.Fatalf("STATS_VIEW_CSS must use only gold-e CSS custom properties, found color literal")
	}
	if regexp.MustCompile(`(?i)\b(purple|violet|indigo|magenta|rebeccapurple|plum|orchid|lavender|fuchsia)\b`).MatchString(cssBlock) {
		t.Fatalf("STATS_VIEW_CSS must contain zero purple colors")
	}
	if regexp.MustCompile(`(?i)\b(opacity|filter)\s*:`).MatchString(cssBlock) {
		t.Fatalf("STATS_VIEW_CSS must not use opacity: or filter: dimming")
	}

	// Parse STATS_VIEW_RULES token pairs and verify WCAG 2.1 AA in both light and dark themes.
	rulesRe := regexp.MustCompile(`(?s)const\s+STATS_VIEW_RULES\s*=\s*\[(.*?)\];`)
	rulesMatch := rulesRe.FindStringSubmatch(js)
	if len(rulesMatch) < 2 {
		t.Fatalf("could not locate const STATS_VIEW_RULES = [...]; in live.js")
	}
	lightVars := parseThemeVars(t, html, `:root\{([^}]+)\}`)
	darkVars := parseThemeVars(t, html, `\[data-theme="dark"\]\{([^}]+)\}`)
	ruleEntryRe := regexp.MustCompile(`kind\s*:\s*"(text|border)"[^}]*fg\s*:\s*"(--[a-z0-9-]+)"[^}]*bg\s*:\s*"(--[a-z0-9-]+)"`)
	entries := ruleEntryRe.FindAllStringSubmatch(rulesMatch[1], -1)
	if len(entries) < 4 {
		t.Fatalf("STATS_VIEW_RULES must declare at least 4 WCAG color pairs, found %d", len(entries))
	}
	for _, e := range entries {
		kind, fg, bg := e[1], e[2], e[3]
		minRatio := 4.5
		if kind == "border" {
			minRatio = 3.0
		}
		for _, theme := range []struct {
			name string
			vars map[string]string
		}{
			{"light", lightVars},
			{"dark", darkVars},
		} {
			fgHex, ok1 := theme.vars[fg]
			bgHex, ok2 := theme.vars[bg]
			if !ok1 || !ok2 {
				t.Fatalf("theme %s missing token %s or %s", theme.name, fg, bg)
			}
			ratio, ok := contrastRatio(fgHex, bgHex)
			if !ok {
				t.Fatalf("theme %s non-hex color pair %s (%s) on %s (%s)", theme.name, fg, fgHex, bg, bgHex)
			}
			if ratio < minRatio {
				t.Fatalf("theme %s %s contrast %.2f < %.1f for %s (%s) on %s (%s)", theme.name, kind, ratio, minRatio, fg, fgHex, bg, bgHex)
			}
		}
	}

	// Grand Plan slide-in Stats Pane wiring must remain intact in live.js.
	if !strings.Contains(js, `[data-slot="plan.stats"]`) || !strings.Contains(js, "function syncStatsSlot(") {
		t.Fatalf("Grand Plan slide-in Stats Pane ([data-slot=\"plan.stats\"] / syncStatsSlot) must remain untouched")
	}
}
