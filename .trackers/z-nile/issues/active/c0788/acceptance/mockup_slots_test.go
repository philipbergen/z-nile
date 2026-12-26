package explainer_test

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"znile/internal/explainer"
)

func samplePage(hash, ideaExtra, beforeExtra, afterExtra string) string {
	return fmt.Sprintf(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="zn-contract" content="%s">
<title>c0788: Sample</title>
<style>body { font-family: sans-serif; }</style>
</head>
<body>
<section id="idea">
  <h2>The idea</h2>
  <p>Plain prose. Jump to <a href="#choices">choices</a>.</p>
  %s
</section>
<section id="before">
  <h2>Before</h2>
  <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 40"><rect width="40" height="20"/></svg>
  %s
</section>
<section id="changes">
  <h2>What changes where</h2>
  <ul><li><code>z-nile/go/internal/explainer/explainer.go</code></li></ul>
</section>
<section id="after">
  <h2>After</h2>
  <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 40"><rect width="80" height="20"/></svg>
  %s
</section>
<section id="choices">
  <h2>Choices</h2>
  <div class="choice">
    <h3>Option A</h3>
    <ul class="pros"><li>Simple</li></ul>
    <ul class="cons"><li>Local only</li></ul>
  </div>
</section>
</body>
</html>`, hash, ideaExtra, beforeExtra, afterExtra)
}

func TestC0788AC1(t *testing.T) {
	t.Parallel()
	hash := strings.Repeat("ab", 32)
	touched := []string{"z-nile/go/internal/explainer/explainer.go"}
	page := "p/explainer.html"

	const pngURI = "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII="
	const webpURI = "data:image/webp;base64,UklGRh4AAABXRUJQVlA4TBEAAAAvAAAAAAfQ//73v/+BiOh/AAA="

	allowedLinks := []string{
		`<a href="mockup/index.html">Open mockup</a>`,
		`<a href="mockup/sub/view.html">Nested view</a>`,
		`<a href="mockup/index.html#tab-2">Fragment link</a>`,
		`<a href="mockup/index.html?view=after&mode=light">Query link</a>`,
		`<a href="MOCKUP/INDEX.HTML">Uppercase link</a>`,
		`<a href="#choices">In-page anchor</a>`,
		`<a href="">Empty anchor</a>`,
	}
	for _, link := range allowedLinks {
		html := samplePage(hash, link, `<img src="`+pngURI+`" alt="before">`, `<img src="`+webpURI+`" alt="after">`)
		if probs := explainer.CheckSelfContained(html, page); len(probs) != 0 {
			t.Errorf("CheckSelfContained rejected allowed markup %s: %v", link, probs)
		}
		if probs := explainer.Check(html, page, hash, touched); len(probs) != 0 {
			t.Errorf("Check rejected allowed markup %s: %v", link, probs)
		}
	}

	upperHTML := strings.ToUpper(samplePage(hash, `<a href="mockup/index.html">Open</a>`, `<img src="`+pngURI+`" alt="b">`, `<img src="`+webpURI+`" alt="a">`))
	if probs := explainer.CheckSelfContained(upperHTML, page); len(probs) != 0 {
		t.Errorf("CheckSelfContained rejected upper-cased valid page: %v", probs)
	}
	if probs := explainer.Check(upperHTML, page, hash, touched); len(probs) != 0 {
		t.Errorf("Check rejected upper-cased valid page: %v", probs)
	}
	// Commented external URL/script must remain ignored by CheckSelfContained.
	commented := samplePage(hash, `<!-- <script>alert(1)</script> https://example.com -->`, "", "")
	if probs := explainer.CheckSelfContained(commented, page); len(probs) != 0 {
		t.Errorf("CheckSelfContained flagged commented markup: %v", probs)
	}
}

func TestC0788AC2(t *testing.T) {
	t.Parallel()
	hash := strings.Repeat("cd", 32)
	touched := []string{"z-nile/go/internal/explainer/explainer.go"}
	page := "p/explainer.html"

	cases := []struct {
		name   string
		markup string
	}{
		{"http scheme", `<a href="http://example.com/mockup/index.html">bad</a>`},
		{"https scheme", `<a href="https://example.com/mockup/index.html">bad</a>`},
		{"file scheme", `<a href="file:///etc/passwd">bad</a>`},
		{"javascript scheme", `<a href="javascript:alert(1)">bad</a>`},
		{"protocol relative", `<a href="//example.com/mockup/index.html">bad</a>`},
		{"root relative", `<a href="/mockup/index.html">bad</a>`},
		{"dot slash prefix", `<a href="./mockup/index.html">bad</a>`},
		{"bare mockup dir", `<a href="mockup/">bad</a>`},
		{"empty path before hash", `<a href="mockup/#tab">bad</a>`},
		{"empty path before query", `<a href="mockup/?v=1">bad</a>`},
		{"double slash inside", `<a href="mockup//evil.com">bad</a>`},
		{"parent traversal", `<a href="mockup/../secret.html">bad</a>`},
		{"nested traversal", `<a href="mockup/sub/../../secret.html">bad</a>`},
		{"double dot filename", `<a href="mockup/a..b.html">bad</a>`},
		{"backslash root", `<a href="mockup\index.html">bad</a>`},
		{"backslash nested", `<a href="mockup/a\b.html">bad</a>`},
		{"percent traversal", `<a href="mockup/%2e%2e/secret.html">bad</a>`},
		{"percent backslash", `<a href="mockup/%5csecret.html">bad</a>`},
		{"percent double slash", `<a href="mockup/%2f/evil.com">bad</a>`},
		{"percent colon", `<a href="mockup/%3a/evil">bad</a>`},
		{"double encoded traversal", `<a href="mockup/%252e%252e/secret.html">bad</a>`},
		{"entity traversal", `<a href="mockup/&#x2e;&#x2e;/secret.html">bad</a>`},
		{"entity slash", `<a href="mockup&#x2f;index.html">bad</a>`},
		{"whitespace in href", `<a href="mockup/my page.html">bad</a>`},
		{"control char in href", "<a href=\"mockup/a\tb.html\">bad</a>"},
		{"scheme in query", `<a href="mockup/index.html?next=https://evil.com">bad</a>`},
		{"invalid percent", `<a href="mockup/index.html?q=100%">bad</a>`},
		{"non mockup sibling", `<a href="other.html">bad</a>`},
		{"link tag href", `<link rel="stylesheet" href="mockup/style.css">`},
		{"area tag href", `<area href="mockup/index.html">`},
		{"base tag href", `<base href="mockup/index.html">`},
		{"anchor xlink href", `<svg><a xlink:href="mockup/index.html"><rect width="1" height="1"/></a></svg>`},
		{"img src mockup", `<img src="mockup/pic.png" alt="bad">`},
		{"script tag", `<script>alert(1)</script>`},
		{"iframe bare", `<iframe></iframe>`},
		{"iframe srcdoc", `<iframe srcdoc="<p>x</p>"></iframe>`},
		{"iframe src", `<iframe src="mockup/index.html"></iframe>`},
		{"css url mockup", `<div style="background: url(mockup/bg.png)">x</div>`},
		{"event handler on mockup link", `<a href="mockup/index.html" onclick="x()">bad</a>`},
		{"meta refresh", `<meta http-equiv="refresh" content="0;url=mockup/index.html">`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			html := samplePage(hash, tc.markup, "", "")
			probs := explainer.CheckSelfContained(html, page)
			if len(probs) == 0 {
				t.Fatalf("CheckSelfContained allowed disallowed %s: %s", tc.name, tc.markup)
			}
			for _, p := range probs {
				if !strings.HasPrefix(p, page+": ") {
					t.Errorf("problem missing %q prefix: %q", page+": ", p)
				}
			}
			if checkProbs := explainer.Check(html, page, hash, touched); len(checkProbs) == 0 {
				t.Fatalf("Check allowed disallowed %s: %s", tc.name, tc.markup)
			}
		})
	}
}

func readExplainerTemplate(t *testing.T) string {
	t.Helper()
	if root := os.Getenv("ZN_ROOT"); root != "" {
		cand := filepath.Join(root, "z-nile", "templates", "explainer.html")
		if raw, err := os.ReadFile(cand); err == nil {
			return string(raw)
		}
	}
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for dir := wd; ; dir = filepath.Dir(dir) {
		for _, cand := range []string{
			filepath.Join(dir, "z-nile", "templates", "explainer.html"),
			filepath.Join(dir, "templates", "explainer.html"),
		} {
			if raw, err := os.ReadFile(cand); err == nil {
				return string(raw)
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
	}
	t.Fatalf("cannot locate z-nile/templates/explainer.html from %s", wd)
	return ""
}

func sectionSlice(t *testing.T, html, id string) string {
	t.Helper()
	re := regexp.MustCompile(`(?is)<section\b[^>]*\bid="` + regexp.QuoteMeta(id) + `"[^>]*>(.*?)</section>`)
	m := re.FindStringSubmatch(html)
	if m == nil {
		t.Fatalf("missing <section id=%q> in template", id)
	}
	return m[1]
}

func hasPurpleHex(css string) (string, bool) {
	hexRe := regexp.MustCompile(`#([0-9a-fA-F]{6}|[0-9a-fA-F]{3})\b`)
	for _, m := range hexRe.FindAllStringSubmatch(css, -1) {
		h := m[1]
		if len(h) == 3 {
			h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
		}
		r, _ := strconv.ParseInt(h[0:2], 16, 64)
		g, _ := strconv.ParseInt(h[2:4], 16, 64)
		b, _ := strconv.ParseInt(h[4:6], 16, 64)
		if r > g+30 && b > g+30 {
			return "#" + h, true
		}
	}
	return "", false
}

func TestC0788AC3(t *testing.T) {
	t.Parallel()
	tmpl := readExplainerTemplate(t)

	// 1. Styles define .wireframe and .mock-frame without purple hex colors.
	styleRe := regexp.MustCompile(`(?is)<style\b[^>]*>(.*?)</style\s*>`)
	sm := styleRe.FindStringSubmatch(tmpl)
	if sm == nil {
		t.Fatalf("template missing <style> block")
	}
	css := sm[1]
	for _, sel := range []string{".wireframe", ".mock-frame"} {
		if !strings.Contains(css, sel) {
			t.Errorf("template <style> missing selector %s", sel)
		}
	}
	if hex, purple := hasPurpleHex(css); purple {
		t.Errorf("template <style> contains purple hex color %s", hex)
	}

	// 2. Unmodified template still produces exactly 2 problems (zn-contract + zn-fill).
	hash := strings.Repeat("ef", 32)
	probs := explainer.Check(tmpl, "t/explainer.html", hash, nil)
	if len(probs) != 2 {
		t.Fatalf("unmodified template must produce exactly 2 problems, got %d: %v", len(probs), probs)
	}
	joined := strings.Join(probs, "\n")
	if !strings.Contains(joined, "explains contract 000000000000") || !strings.Contains(joined, `class="zn-fill"`) {
		t.Fatalf("unexpected template problems: %v", probs)
	}

	// 3. Before/after sections include optional wireframe and mock-frame slot markup.
	beforeAfter := sectionSlice(t, tmpl, "before") + "\n" + sectionSlice(t, tmpl, "after")
	for _, needle := range []string{
		`class="wireframe"`,
		`href="mockup/index.html"`,
		`class="mock-frame"`,
		`data:image/png;base64,`,
		`data:image/webp;base64,`,
	} {
		if !strings.Contains(beforeAfter, needle) {
			t.Errorf("template #before/#after missing optional slot anchor %q", needle)
		}
	}

	// 4. Uncommenting optional wireframe/mock-frame slots with a valid contract hash and no zn-fill passes Check cleanly.
	commentRe := regexp.MustCompile(`(?s)<!--(.*?)-->`)
	uncommented := commentRe.ReplaceAllStringFunc(tmpl, func(m string) string {
		inner := m[4 : len(m)-3]
		if !strings.Contains(inner, `class="wireframe"`) && !strings.Contains(inner, `class="mock-frame"`) {
			return m
		}
		if nl := strings.IndexByte(inner, '\n'); nl >= 0 && !strings.Contains(inner[:nl], "<") {
			inner = inner[nl+1:]
		}
		return inner
	})
	uncommented = strings.Replace(uncommented, strings.Repeat("0", 64), hash, 1)
	uncommented = strings.ReplaceAll(uncommented, ` class="zn-fill"`, "")
	if got := explainer.Check(uncommented, "t/explainer.html", hash, nil); len(got) != 0 {
		t.Fatalf("uncommented template failed explainer.Check: %v", got)
	}
}
