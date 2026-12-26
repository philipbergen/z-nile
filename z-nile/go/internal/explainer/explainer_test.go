package explainer

import (
	"fmt"
	"strings"
	"testing"
)

func sampleValid(hash string) string {
	return fmt.Sprintf(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="zn-contract" content="%s">
<title>c0001: Sample</title>
<style>body { font-family: sans-serif; }</style>
</head>
<body>
<!-- class="zn-fill" inside a comment must be ignored -->
<section class="card" id="idea">
  <h2>The idea</h2>
  <p>Plain prose mentioning zn-fill. Jump to <a href="#choices">choices</a>.</p>
</section>
<section id="before">
  <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 40"><rect width="40" height="20"/></svg>
</section>
<section id="changes">
  <ul><li><code>z-nile/go/internal/explainer/explainer.go</code></li></ul>
</section>
<section id="after">
  <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 40"><rect width="80" height="20"/></svg>
</section>
<section id="choices">
  <div class="choice">
    <h3>Option A</h3>
    <ul class="pros"><li>Simple</li></ul>
    <ul class="cons"><li>Static</li></ul>
  </div>
</section>
</body>
</html>`, hash)
}

func TestCheckValidAndUppercase(t *testing.T) {
	t.Parallel()
	hash := strings.Repeat("ab", 32)
	touched := []string{"z-nile/go/internal/explainer/explainer.go"}
	page := ".trackers/z-nile/issues/c0001/explainer.html"
	html := sampleValid(hash)
	if probs := Check(html, page, hash, touched); len(probs) != 0 {
		t.Fatalf("expected valid page, got: %v", probs)
	}
	if probs := Check(strings.ToUpper(html), page, hash, touched); len(probs) != 0 {
		t.Fatalf("expected upper-cased page to be accepted: %v", probs)
	}
}

func TestAcceptsAnswer(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		ans  string
		ok   bool
		want bool
	}{
		{"y", true, true},
		{"Y", true, true},
		{"yes", true, true},
		{" YES ", true, true},
		{"n", true, false},
		{"ye", true, false},
		{"yes please", true, false},
		{"", true, false},
		{"y", false, false},
	} {
		if got := Accepts(tc.ans, tc.ok); got != tc.want {
			t.Errorf("Accepts(%q, %v) = %v, want %v", tc.ans, tc.ok, got, tc.want)
		}
	}
}

func TestCheckSelfContainedAllowancesAndBackstop(t *testing.T) {
	t.Parallel()
	hash := strings.Repeat("cd", 32)
	touched := []string{"z-nile/go/internal/explainer/explainer.go"}
	page := "p/explainer.html"
	good := sampleValid(hash)
	allowed := strings.Replace(good, "font-family: sans-serif;", "marker-end: url(#arrow); background: image-set(\"data:image/png;base64,AA\" 1x);", 1)
	allowed = strings.Replace(allowed, "</body>", `<use xlink:href="#icon"/><img src="data:image/png;base64,AA" alt=""></body>`, 1)
	if probs := Check(allowed, page, hash, touched); len(probs) != 0 {
		t.Fatalf("expected self-contained refs to pass, got: %v", probs)
	}
	for _, tc := range []struct {
		name string
		html string
		want string
	}{
		{"ftp url", strings.Replace(good, "Plain prose", "ftp://example.com/a", 1), "names a web address"},
		{"file url", strings.Replace(good, "Plain prose", "file:///etc/passwd", 1), "names a web address"},
		{"prose xmlns url", strings.Replace(good, "Plain prose", "http://www.w3.org/2000/svg", 1), "names a web address"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			probs := Check(tc.html, page, hash, touched)
			if !strings.Contains(strings.Join(probs, "\n"), tc.want) {
				t.Fatalf("want %q in %v", tc.want, probs)
			}
		})
	}
}

func TestCheckRejectsBadPages(t *testing.T) {
	t.Parallel()
	hash := strings.Repeat("12", 32)
	touched := []string{"z-nile/go/internal/explainer/explainer.go"}
	page := "p/explainer.html"
	good := sampleValid(hash)

	cases := []struct {
		name string
		html string
		want string
	}{
		{"missing meta", strings.Replace(good, `<meta name="zn-contract" content="`+hash+`">`, "", 1), "has no <meta name=\"zn-contract\""},
		{"bad hash", strings.Replace(good, hash, "xyz", 1), "is not a sha256"},
		{"stale hash", strings.Replace(good, hash, strings.Repeat("0", 64), 1), "explains contract 000000000000"},
		{"placeholder", strings.Replace(good, "<p>Plain", `<p class="zn-fill">Plain`, 1), `class="zn-fill"`},
		{"script", strings.Replace(good, "</body>", "<script>1</script></body>", 1), "runs a <script>"},
		{"handler", strings.Replace(good, "<h2>", `<h2 onclick="f()">`, 1), "runs an event handler"},
		{"refresh", strings.Replace(good, `<meta charset="utf-8">`, `<meta http-equiv="refresh" content="0;url=x">`, 1), "refreshes to another page"},
		{"href", strings.Replace(good, `href="#choices"`, `href="other.html"`, 1), "fetches href="},
		{"css url", strings.Replace(good, "font-family: sans-serif;", "background: url(a.png);", 1), "fetches url("},
		{"css import", strings.Replace(good, "font-family: sans-serif;", `@import "a.css";`, 1), "fetches @import"},
		{"web url", strings.Replace(good, "Plain prose", "https://example.com", 1), "names a web address"},
		{"same svg", strings.Replace(good, `width="80"`, `width="40"`, 1), "same picture"},
		{"missing module", strings.Replace(good, "explainer.go", "other.go", 1), "does not name"},
		{"missing choice", strings.Replace(good, `class="choice"`, `class="choices"`, 1), `has no class="choice"`},
		{"missing pros", strings.Replace(good, `class="pros"`, `class="prose"`, 1), `has no class="pros"`},
		{"missing cons", strings.Replace(good, `class="cons"`, `class="other"`, 1), `has no class="cons"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			probs := Check(tc.html, page, hash, touched)
			joined := strings.Join(probs, "\n")
			if !strings.Contains(joined, tc.want) {
				t.Fatalf("want %q in %q", tc.want, joined)
			}
		})
	}
}

func TestCheckSelfContainedMockupLinks(t *testing.T) {
	t.Parallel()
	hash := strings.Repeat("56", 32)
	touched := []string{"z-nile/go/internal/explainer/explainer.go"}
	page := "p/explainer.html"
	good := sampleValid(hash)

	const pngURI = "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII="
	const webpURI = "data:image/webp;base64,UklGRh4AAABXRUJQVlA4TBEAAAAvAAAAAAfQ//73v/+BiOh/AAA="

	allowed := []struct {
		name   string
		markup string
	}{
		{"index", `<a href="mockup/index.html">Open</a>`},
		{"nested", `<a href="mockup/sub/view.html">View</a>`},
		{"fragment", `<a href="mockup/index.html#tab-2">Tab</a>`},
		{"query", `<a href="mockup/index.html?view=after&mode=light">Query</a>`},
		{"uppercase", `<a href="MOCKUP/INDEX.HTML">Upper</a>`},
		{"padded", `<a href=" mockup/index.html ">Padded</a>`},
		{"png data uri", `<figure class="mock-frame"><img src="` + pngURI + `" alt="before"></figure>`},
		{"webp data uri", `<figure class="mock-frame"><img src="` + webpURI + `" alt="after"></figure>`},
		{"commented script", `<!-- <script>alert(1)</script> https://example.com -->`},
	}
	for _, tc := range allowed {
		t.Run("allow/"+tc.name, func(t *testing.T) {
			t.Parallel()
			html := strings.Replace(good, "</body>", tc.markup+"</body>", 1)
			if probs := CheckSelfContained(html, page); len(probs) != 0 {
				t.Fatalf("CheckSelfContained(%s) unexpected problems: %v", tc.name, probs)
			}
			if probs := Check(html, page, hash, touched); len(probs) != 0 {
				t.Fatalf("Check(%s) unexpected problems: %v", tc.name, probs)
			}
		})
	}

	rejected := []struct {
		name   string
		markup string
		want   string
	}{
		{"http scheme", `<a href="http://example.com/mockup/index.html">x</a>`, "fetches href="},
		{"https scheme", `<a href="https://example.com/mockup/index.html">x</a>`, "fetches href="},
		{"file scheme", `<a href="file:///etc/passwd">x</a>`, "fetches href="},
		{"javascript scheme", `<a href="javascript:alert(1)">x</a>`, "fetches href="},
		{"protocol relative", `<a href="//example.com/mockup/index.html">x</a>`, "fetches href="},
		{"root relative", `<a href="/mockup/index.html">x</a>`, "fetches href="},
		{"bare mockup", `<a href="mockup/">x</a>`, "fetches href="},
		{"empty before hash", `<a href="mockup/#tab">x</a>`, "fetches href="},
		{"empty before query", `<a href="mockup/?v=1">x</a>`, "fetches href="},
		{"double slash", `<a href="mockup//evil.com">x</a>`, "fetches href="},
		{"traversal", `<a href="mockup/../secret.html">x</a>`, "fetches href="},
		{"double dot name", `<a href="mockup/a..b.html">x</a>`, "fetches href="},
		{"backslash", `<a href="mockup\index.html">x</a>`, "fetches href="},
		{"nested backslash", `<a href="mockup/a\b.html">x</a>`, "fetches href="},
		{"percent traversal", `<a href="mockup/%2e%2e/secret.html">x</a>`, "fetches href="},
		{"percent backslash", `<a href="mockup/%5csecret.html">x</a>`, "fetches href="},
		{"percent colon", `<a href="mockup/%3a/evil">x</a>`, "fetches href="},
		{"double encoded", `<a href="mockup/%252e%252e/secret.html">x</a>`, "fetches href="},
		{"entity traversal", `<a href="mockup/&#x2e;&#x2e;/secret.html">x</a>`, "fetches href="},
		{"entity slash", `<a href="mockup&#x2f;index.html">x</a>`, "fetches href="},
		{"space in href", `<a href="mockup/my page.html">x</a>`, "fetches href="},
		{"tab in href", "<a href=\"mockup/a\tb.html\">x</a>", "fetches href="},
		{"del in href", "<a href=\"mockup/a\x7fb.html\">x</a>", "fetches href="},
		{"invalid percent", `<a href="mockup/index.html?q=100%">x</a>`, "fetches href="},
		{"sibling html", `<a href="other.html">x</a>`, "fetches href="},
		{"link href", `<link rel="stylesheet" href="mockup/style.css">`, "fetches href="},
		{"area href", `<area href="mockup/index.html">`, "fetches href="},
		{"base href", `<base href="mockup/index.html">`, "fetches href="},
		{"anchor xlink", `<svg><a xlink:href="mockup/index.html"><rect width="1" height="1"/></a></svg>`, "fetches xlink:href="},
		{"img src", `<img src="mockup/pic.png" alt="bad">`, "fetches src="},
		{"css url", `<div style="background: url(mockup/bg.png)">x</div>`, "fetches url("},
		{"script", `<script>1</script>`, "runs a <script>"},
		{"iframe bare", `<iframe></iframe>`, "embeds an <iframe>"},
		{"iframe srcdoc", `<iframe srcdoc="<p>x</p>"></iframe>`, "embeds an <iframe>"},
		{"iframe src", `<iframe src="mockup/index.html"></iframe>`, "embeds an <iframe>"},
		{"event handler", `<a href="mockup/index.html" onclick="f()">x</a>`, "runs an event handler"},
		{"meta refresh", `<meta http-equiv="refresh" content="0;url=mockup/index.html">`, "refreshes to another page"},
	}
	for _, tc := range rejected {
		t.Run("reject/"+tc.name, func(t *testing.T) {
			t.Parallel()
			html := strings.Replace(good, "</body>", tc.markup+"</body>", 1)
			probs := CheckSelfContained(html, page)
			if !strings.Contains(strings.Join(probs, "\n"), tc.want) {
				t.Fatalf("CheckSelfContained(%s) want %q in %v", tc.name, tc.want, probs)
			}
			checkProbs := Check(html, page, hash, touched)
			if !strings.Contains(strings.Join(checkProbs, "\n"), tc.want) {
				t.Fatalf("Check(%s) want %q in %v", tc.name, tc.want, checkProbs)
			}
		})
	}
}
