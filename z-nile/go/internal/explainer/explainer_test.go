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
