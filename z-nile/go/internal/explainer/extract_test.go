package explainer_test

import (
	"strings"
	"testing"

	"znile/internal/explainer"
)

func validHTML(hash string, beforeSVG, afterSVG string) string {
	return `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="zn-contract" content="` + hash + `">
<title>Explainer</title>
</head>
<body>
<section id="idea">
  <h2>The idea</h2>
  <p>Plain &amp; simple idea &rarr; works.</p>
</section>
<section id="before">
  <h2>Before</h2>
  ` + beforeSVG + `
</section>
<section id="changes">
  <h2>Changes</h2>
  <ul>
    <li><code>z-nile/go/internal/explainer/extract.go</code>: extracts sections.</li>
    <li><code>z-nile/app/live.js</code>: renders inline.</li>
  </ul>
</section>
<section id="after">
  <h2>After</h2>
  ` + afterSVG + `
</section>
<section id="choices">
  <h2>Choices</h2>
  <div class="choice">
    <h3>Strict allowlist</h3>
    <ul class="pros"><li>Script-free by construction.</li></ul>
    <ul class="cons"><li>Needs explicit tag list.</li></ul>
  </div>
</section>
</body>
</html>`
}

func TestSanitizeSVGAllowsSafeAndRejectsHostile(t *testing.T) {
	t.Parallel()
	safe := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 120 40"><defs><linearGradient id="g1"><stop offset="0%" stop-color="#fff"/></linearGradient></defs><rect x="2" y="2" width="40" height="20" fill="url(#g1)"/><text x="6" y="16">ok &rarr; yes</text><use href="#g1"/></svg>`
	got, err := explainer.SanitizeSVG(safe)
	if err != nil {
		t.Fatalf("SanitizeSVG safe failed: %v", err)
	}
	if !strings.Contains(got, `viewBox="0 0 120 40"`) || !strings.Contains(got, `xmlns="http://www.w3.org/2000/svg"`) || !strings.Contains(got, "ok → yes") {
		t.Fatalf("SanitizeSVG output missing expected canonical markup: %s", got)
	}

	hostile := []struct {
		name string
		svg  string
	}{
		{"empty", ""},
		{"oversized", `<svg xmlns="http://www.w3.org/2000/svg"><text>` + strings.Repeat("a", explainer.MaxSVGBytes) + `</text></svg>`},
		{"script tag", `<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`},
		{"foreignObject", `<svg xmlns="http://www.w3.org/2000/svg"><foreignObject><div>xss</div></foreignObject></svg>`},
		{"anchor", `<svg xmlns="http://www.w3.org/2000/svg"><a href="https://evil.example"><text>go</text></a></svg>`},
		{"style tag", `<svg xmlns="http://www.w3.org/2000/svg"><style>@import "x.css";</style></svg>`},
		{"image tag", `<svg xmlns="http://www.w3.org/2000/svg"><image href="https://evil.example/x.png"/></svg>`},
		{"animate tag", `<svg xmlns="http://www.w3.org/2000/svg"><animate attributeName="x" from="0" to="1"/></svg>`},
		{"onload attr", `<svg xmlns="http://www.w3.org/2000/svg" onload="alert(1)"><rect/></svg>`},
		{"onclick attr", `<svg xmlns="http://www.w3.org/2000/svg"><rect onclick="alert(1)"/></svg>`},
		{"style attr", `<svg xmlns="http://www.w3.org/2000/svg"><rect style="fill:red"/></svg>`},
		{"external href", `<svg xmlns="http://www.w3.org/2000/svg"><use href="https://evil.example/x.svg#a"/></svg>`},
		{"external xlink href", `<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink"><use xlink:href="https://evil.example/x.svg#a"/></svg>`},
		{"external url func", `<svg xmlns="http://www.w3.org/2000/svg"><rect fill="url(https://evil.example/g)"/></svg>`},
		{"javascript scheme", `<svg xmlns="http://www.w3.org/2000/svg"><use href="javascript:alert(1)"/></svg>`},
		{"data scheme", `<svg xmlns="http://www.w3.org/2000/svg"><rect fill="data:image/png;base64,abc"/></svg>`},
		{"doctype", `<!DOCTYPE svg><svg xmlns="http://www.w3.org/2000/svg"><rect/></svg>`},
		{"procinst", `<?xml version="1.0"?><svg xmlns="http://www.w3.org/2000/svg"><rect/></svg>`},
		{"malformed xml", `<svg xmlns="http://www.w3.org/2000/svg"><rect></svg>`},
		{"non-svg root", `<g><rect/></g>`},
		{"wrong xmlns", `<svg xmlns="http://evil.example/svg"><rect/></svg>`},
	}
	for _, tc := range hostile {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if out, err := explainer.SanitizeSVG(tc.svg); err == nil {
				t.Fatalf("expected error for %s, got %q", tc.name, out)
			}
		})
	}
}

func TestExtractValidAndFailsClosed(t *testing.T) {
	t.Parallel()
	hash := strings.Repeat("a", 64)
	before := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 40"><rect x="1" y="1" width="30" height="20"/></svg>`
	after := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 40"><rect x="1" y="1" width="80" height="20"/></svg>`
	touched := []string{"z-nile/go/internal/explainer/extract.go", "z-nile/app/live.js"}

	v := explainer.Extract("explainer.html", validHTML(hash, before, after), hash, touched)
	if !v.Valid {
		t.Fatalf("expected valid view, got problems: %v", v.Problems)
	}
	if v.Contract != hash {
		t.Fatalf("Contract = %q, want %q", v.Contract, hash)
	}
	if !strings.Contains(v.Idea, "Plain & simple idea → works.") {
		t.Fatalf("unexpected Idea: %q", v.Idea)
	}
	if !strings.Contains(v.BeforeSVG, `viewBox="0 0 100 40"`) || !strings.Contains(v.AfterSVG, `width="80"`) {
		t.Fatalf("unexpected SVGs: before=%q after=%q", v.BeforeSVG, v.AfterSVG)
	}
	if len(v.Changes) != 2 {
		t.Fatalf("len(Changes) = %d, want 2 (%v)", len(v.Changes), v.Changes)
	}
	if len(v.Choices) != 1 || v.Choices[0].Title != "Strict allowlist" || len(v.Choices[0].Pros) != 1 || len(v.Choices[0].Cons) != 1 {
		t.Fatalf("unexpected Choices: %+v", v.Choices)
	}

	// Fails closed on Check failure (stale hash)
	stale := explainer.Extract("explainer.html", validHTML(strings.Repeat("b", 64), before, after), hash, touched)
	if stale.Valid || stale.Idea != "" || stale.BeforeSVG != "" || stale.AfterSVG != "" || len(stale.Changes) != 0 || len(stale.Choices) != 0 {
		t.Fatalf("stale page must fail closed with empty fields, got %+v", stale)
	}

	// Fails closed when SVG passes Check regex but fails strict SanitizeSVG
	badSVG := `<svg xmlns="http://www.w3.org/2000/svg"><foreignObject><div>bad</div></foreignObject></svg>`
	badView := explainer.Extract("explainer.html", validHTML(hash, badSVG, after), hash, touched)
	if badView.Valid || badView.BeforeSVG != "" || len(badView.Problems) == 0 {
		t.Fatalf("disallowed SVG tag must fail closed, got %+v", badView)
	}
}
