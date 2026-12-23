package f0339_acceptance_test

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

func goModuleRootAC2(t *testing.T) string {
	t.Helper()
	if root := os.Getenv("ZN_ROOT"); root != "" {
		cand := filepath.Join(root, "z-nile", "go")
		if _, err := os.Stat(filepath.Join(cand, "go.mod")); err == nil {
			return cand
		}
	}
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for dir := wd; ; dir = filepath.Dir(dir) {
		for _, cand := range []string{dir, filepath.Join(dir, "go"), filepath.Join(dir, "z-nile", "go")} {
			if _, err := os.Stat(filepath.Join(cand, "go.mod")); err == nil {
				return cand
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
	}
	t.Fatalf("cannot locate z-nile/go/go.mod from %s", wd)
	return ""
}

func buildZnAC2(t *testing.T, goRoot, outDir string) string {
	t.Helper()
	bin := filepath.Join(outDir, "zn-bin")
	cmd := exec.Command("go", "build", "-buildvcs=false", "-o", bin, "./cmd/zn")
	cmd.Dir = goRoot
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("go build ./cmd/zn failed (%v):\nstdout:\n%s\nstderr:\n%s", err, stdout.String(), stderr.String())
	}
	return bin
}

func cleanPathAC2(stubs string) string {
	var kept []string
	for _, p := range filepath.SplitList(os.Getenv("PATH")) {
		clean := filepath.ToSlash(filepath.Clean(p))
		if strings.HasSuffix(clean, "/z-nile/bin") || clean == "z-nile/bin" {
			continue
		}
		kept = append(kept, p)
	}
	if stubs != "" {
		return stubs + string(os.PathListSeparator) + strings.Join(kept, string(os.PathListSeparator))
	}
	return strings.Join(kept, string(os.PathListSeparator))
}

// cleanHumanEnvAC2 constructs an allowlisted environment with zero agent markers, zero dispatch vars,
// and an isolated HOME under tmp so real user git config and real browser openers are never touched.
func cleanHumanEnvAC2(tmp, znBin, stubs string, extra map[string]string) []string {
	out := []string{
		"PATH=" + cleanPathAC2(stubs),
		"HOME=" + tmp,
		"TMPDIR=" + tmp,
		"LANG=C",
		"LC_ALL=C",
		"TERM=dumb",
		"GIT_TERMINAL_PROMPT=0",
		"ZN_GO_BIN=" + znBin,
		"ZN_PREBUILT_ZN=" + znBin,
		"ZN_LIVE=off",
		"PICKMAN_WATCH_NET=off",
	}
	for k, v := range extra {
		out = append(out, k+"="+v)
	}
	return out
}

func runCmdAC2(t *testing.T, dir string, env []string, name string, args ...string) (string, string, int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	resolved := name
	if !strings.Contains(name, "/") {
		for _, kv := range env {
			if pv, ok := strings.CutPrefix(kv, "PATH="); ok {
				for _, d := range filepath.SplitList(pv) {
					cand := filepath.Join(d, name)
					if info, err := os.Stat(cand); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
						resolved = cand
						break
					}
				}
				break
			}
		}
	}
	cmd := exec.CommandContext(ctx, resolved, args...)
	cmd.Dir = dir
	cmd.Env = env
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			t.Fatalf("exec %s %v error: %v", name, args, err)
		}
	}
	return stdout.String(), stderr.String(), code
}

func mustGitAC2(t *testing.T, dir string, env []string, args ...string) string {
	t.Helper()
	full := append([]string{"-c", "user.name=Test Human", "-c", "user.email=f0339-test@example.invalid"}, args...)
	out, errOut, code := runCmdAC2(t, dir, env, "git", full...)
	if code != 0 {
		t.Fatalf("git %v failed (%d):\nstdout:\n%s\nstderr:\n%s", args, code, out, errOut)
	}
	return strings.TrimSpace(out)
}

// runInPTYAC2 runs a zn subcommand inside a real PTY (`script`) with optional repeated answer (`yes <ans> |`)
// or EOF (`< /dev/null`) and parses the echoed zn-exit code.
func runInPTYAC2(t *testing.T, dir string, env []string, znBin string, answer string, hasAnswer bool, znArgs ...string) (string, int) {
	t.Helper()
	var parts []string
	parts = append(parts, fmt.Sprintf("%q", znBin))
	for _, a := range znArgs {
		parts = append(parts, fmt.Sprintf("%q", a))
	}
	inner := strings.Join(parts, " ") + `; echo "zn-exit=$?"`
	var shLine string
	if runtime.GOOS == "darwin" {
		if hasAnswer {
			shLine = fmt.Sprintf("yes %q | script -q /dev/null sh -c '%s'", answer, inner)
		} else {
			shLine = fmt.Sprintf("script -q /dev/null sh -c '%s' < /dev/null", inner)
		}
	} else {
		if hasAnswer {
			shLine = fmt.Sprintf("yes %q | script -q -c '%s' /dev/null", answer, inner)
		} else {
			shLine = fmt.Sprintf("script -q -c '%s' /dev/null < /dev/null", inner)
		}
	}
	stdout, stderr, _ := runCmdAC2(t, dir, env, "bash", "-c", shLine)
	combined := strings.ReplaceAll(stdout+"\n"+stderr, "\r\n", "\n")
	combined = strings.ReplaceAll(combined, "\r", "\n")
	re := regexp.MustCompile(`zn-exit=([0-9]+)`)
	m := re.FindStringSubmatch(combined)
	if m == nil {
		t.Fatalf("missing zn-exit= in PTY output:\n%s", combined)
	}
	code, err := strconv.Atoi(m[1])
	if err != nil {
		t.Fatalf("parse zn-exit %q: %v", m[1], err)
	}
	return combined, code
}

func writeOpenerStubAC2(t *testing.T, stubsDir, body string) {
	t.Helper()
	if err := os.MkdirAll(stubsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"open", "xdg-open"} {
		p := filepath.Join(stubsDir, name)
		if err := os.WriteFile(p, []byte("#!/usr/bin/env bash\n"+body+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

func validPageAC2(hash string, touched []string) string {
	var items strings.Builder
	for _, p := range touched {
		fmt.Fprintf(&items, "  <li><code>%s</code>: updated in this ticket.</li>\n", p)
	}
	if items.Len() == 0 {
		items.WriteString("  <li><code>z-nile/go/internal/explainer/explainer.go</code>: validator.</li>\n")
	}
	return fmt.Sprintf(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="zn-contract" content="%s">
<title>c0001: Sample ticket</title>
<style>body { font-family: sans-serif; }</style>
</head>
<body>
<!-- comment naming class="zn-fill" must be ignored -->
<section class="card" id="idea">
  <h2>The idea</h2>
  <p>Plain words explaining the ticket and mentioning zn-fill in prose. See <a href="#choices">choices</a>.</p>
</section>
<section id="before">
  <h2>Before</h2>
  <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 40"><rect width="40" height="20"/><text>before</text></svg>
</section>
<section id="changes">
  <h2>What changes where</h2>
  <ul>
%s  </ul>
</section>
<section id="after">
  <h2>After</h2>
  <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 40"><rect width="80" height="20"/><text>after</text></svg>
</section>
<section id="choices">
  <h2>Choices</h2>
  <div class="choice">
    <h3>Choice one</h3>
    <ul class="pros"><li>Fast and clear.</li></ul>
    <ul class="cons"><li>Needs a page per ticket.</li></ul>
  </div>
</section>
</body>
</html>
`, hash, items.String())
}

func sampleDocAC2(id, slug, status, extraBody string) string {
	return fmt.Sprintf(`---
id: %s
type: chore
title: Sample %s
slug: %s
raft: 
depends_on: []
emergent: false
design: ready
risk: normal
created: 2026-12-09
idea: challenged
status: %s
---

# %s: Sample %s

## Problem
- Sample problem.%s

## Non-goals
- None.

## Solution
- Sample solution.

## Design
- Concrete behavior.

### Scalability
- O(1).

### Maintainability
- One reader.

### Usability
- Clear refusals.

### Touched modules
- `+"`z-nile/go/internal/explainer/explainer.go`"+`
- `+"`z-nile/go/cmd/zn/main.go`"+`

### Affected specs
- None.

## Unknowns & experiments
- None.

## Regression guard
Overrides: none

## Test plan
Mutants: mutants.md

## Acceptance criteria

### Checked
- AC1: sample holds

## Implementation steps
1. Deliver it.
`, id, id, slug, status, id, id, extraBody)
}

func extractContractHashAC2(t *testing.T, explainOut string) string {
	t.Helper()
	re := regexp.MustCompile(`(?m)^contract ([0-9a-f]{64})$`)
	m := re.FindStringSubmatch(explainOut)
	if m == nil {
		t.Fatalf("explain output missing 'contract <64 hex>':\n%s", explainOut)
	}
	return m[1]
}

type fixtureRepoAC2 struct {
	tmp    string
	origin string
	main   string
	stubs  string
	znBin  string
}

func newFixtureRepoAC2(t *testing.T, znBin string) *fixtureRepoAC2 {
	t.Helper()
	tmp := t.TempDir()
	origin := filepath.Join(tmp, "origin.git")
	mainDir := filepath.Join(tmp, "main")
	stubs := filepath.Join(tmp, "stubs")
	writeOpenerStubAC2(t, stubs, `echo "F0339-OPENED:$1"`)
	env := cleanHumanEnvAC2(tmp, znBin, stubs, nil)

	mustGitAC2(t, tmp, env, "init", "--bare", "-q", "-b", "main", origin)
	mustGitAC2(t, tmp, env, "clone", "-q", origin, mainDir)
	mustGitAC2(t, mainDir, env, "checkout", "-q", "-b", "main")
	mustGitAC2(t, mainDir, env, "config", "user.name", "Test Human")
	mustGitAC2(t, mainDir, env, "config", "user.email", "f0339-test@example.invalid")

	mustWrite := func(rel, content string, perm os.FileMode) {
		p := filepath.Join(mainDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), perm); err != nil {
			t.Fatal(err)
		}
	}
	mustWrite("z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n", 0o644)
	mustWrite("z-nile/lib/fence.sh", "pickman_guarded() { echo unguarded; }\n", 0o755)
	mustWrite(".trackers/next", "issue 10 amber-brisk-otter\nraft 10 amber-brisk-otter\n", 0o644)
	mustWrite(".trackers/z-nile/issues/c0001/c0001.md", sampleDocAC2("c0001", "sample-one", "prepared-amber-brisk-otter", ""), 0o644)
	mustWrite(".trackers/z-nile/issues/c0001/check.sh", "#!/usr/bin/env bash\ncheck \"AC1: sample holds\" true\nfinish\n", 0o755)
	mustWrite(".trackers/z-nile/rafts/R0001/R0001.md", "---\nid: R0001\ntype: chore\ntitle: Sample raft\nslug: sample-raft\nissues: [c0001]\ndesign: ready\ncreated: 2026-12-09\nstatus: prepared-amber-brisk-otter\n---\n\n# R0001: Sample raft\n", 0o644)
	mustWrite("README.md", "# fixture\n", 0o644)

	mustGitAC2(t, mainDir, env, "add", "-A")
	mustGitAC2(t, mainDir, env, "commit", "-q", "-m", "init fixture")
	mustGitAC2(t, mainDir, env, "push", "-q", "-u", "origin", "main")
	return &fixtureRepoAC2{tmp: tmp, origin: origin, main: mainDir, stubs: stubs, znBin: znBin}
}

func TestAC2_ExplainValidationAndApproveFlow(t *testing.T) {
	goRoot := goModuleRootAC2(t)
	binDir := t.TempDir()
	znBin := buildZnAC2(t, goRoot, binDir)
	fx := newFixtureRepoAC2(t, znBin)
	env := cleanHumanEnvAC2(fx.tmp, znBin, fx.stubs, nil)
	touched := []string{"z-nile/go/internal/explainer/explainer.go", "z-nile/go/cmd/zn/main.go"}
	pageRel := ".trackers/z-nile/issues/c0001/explainer.html"
	pageAbs := filepath.Join(fx.main, filepath.FromSlash(pageRel))

	// --- Part A: ./zn explain CLI & every explainer.Check rule ---
	// 1. Missing id, unknown option, raft id
	_, stderr, code := runCmdAC2(t, fx.main, env, znBin, "explain")
	if code == 0 || !strings.Contains(stderr, "usage: explain <issue-id>") {
		t.Fatalf("explain with no args: code=%d stderr=%q", code, stderr)
	}
	_, stderr, code = runCmdAC2(t, fx.main, env, znBin, "explain", "c0001", "--bogus")
	if code == 0 || !strings.Contains(stderr, "unknown option --bogus") {
		t.Fatalf("explain with unknown flag: code=%d stderr=%q", code, stderr)
	}
	_, stderr, code = runCmdAC2(t, fx.main, env, znBin, "explain", "R0001")
	if code == 0 || !strings.Contains(stderr, "explain takes an issue (R0001 is a raft)") {
		t.Fatalf("explain on raft: code=%d stderr=%q", code, stderr)
	}

	// 2. Missing page reports path, contract hash, and template guidance
	out, _, code := runCmdAC2(t, fx.main, env, znBin, "explain", "c0001")
	if code != 1 || !strings.Contains(out, pageRel) || !strings.Contains(out, "has no explainer page") || !strings.Contains(out, "z-nile/templates/explainer.html") {
		t.Fatalf("explain missing page: code=%d stdout=%q", code, out)
	}
	hash := extractContractHashAC2(t, out)

	// 3. Valid page (including id not first in tag, SVG xmlns, prose zn-fill, comment zn-fill) and upper-cased copy both pass
	goodHTML := validPageAC2(hash, touched)
	if err := os.WriteFile(pageAbs, []byte(goodHTML), 0o644); err != nil {
		t.Fatal(err)
	}
	out, _, code = runCmdAC2(t, fx.main, env, znBin, "explain", "c0001")
	if code != 0 || !strings.Contains(out, "\nok\n") {
		t.Fatalf("explain valid page failed: code=%d stdout=%q", code, out)
	}
	if err := os.WriteFile(pageAbs, []byte(strings.ToUpper(goodHTML)), 0o644); err != nil {
		t.Fatal(err)
	}
	out, _, code = runCmdAC2(t, fx.main, env, znBin, "explain", "c0001")
	if code != 0 || !strings.Contains(out, "\nok\n") {
		t.Fatalf("explain upper-cased page failed: code=%d stdout=%q", code, out)
	}

	// 4. Exhaustive negative cases for explainer.Check
	badCases := []struct {
		name   string
		html   string
		needle string
	}{
		{"missing zn-contract", strings.Replace(goodHTML, `<meta name="zn-contract" content="`+hash+`">`, "", 1), `has no <meta name="zn-contract"`},
		{"duplicate zn-contract", strings.Replace(goodHTML, `<meta name="zn-contract" content="`+hash+`">`, `<meta name="zn-contract" content="`+hash+`"><meta name="zn-contract" content="`+hash+`">`, 1), `has 2 zn-contract meta tags`},
		{"non-hex zn-contract", strings.Replace(goodHTML, hash, "not-a-sha256", 1), `is not a sha256`},
		{"stale zn-contract", strings.Replace(goodHTML, hash, strings.Repeat("a", 64), 1), `explains contract aaaaaaaaaaaa`},
		{"missing section", strings.Replace(goodHTML, `id="after"`, `id="other"`, 1), `has no <section id="after">`},
		{"data-id does not match id", strings.Replace(goodHTML, `id="idea"`, `data-id="idea"`, 1), `has no <section id="idea">`},
		{"duplicate section", goodHTML + `<section id="idea"><p>dup</p></section>`, `has 2 <section id="idea">`},
		{"missing svg in before", strings.Replace(goodHTML, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 40"><rect width="40" height="20"/><text>before</text></svg>`, `<p>no svg</p>`, 1), `<section id="before"> has no inline <svg> diagram`},
		{"identical before and after svg", strings.Replace(goodHTML, `<rect width="80" height="20"/><text>after</text>`, `<rect width="40" height="20"/><text>before</text>`, 1), `the before and after diagrams are the same picture`},
		{"whitespace-only svg diff", strings.Replace(goodHTML, `<rect width="80" height="20"/><text>after</text>`, "  <rect width=\"40\" height=\"20\"/>\n  <text>before</text>  ", 1), `the before and after diagrams are the same picture`},
		{"missing touched module in changes", strings.Replace(goodHTML, "z-nile/go/cmd/zn/main.go", "z-nile/go/other.go", 1), `<section id="changes"> does not name z-nile/go/cmd/zn/main.go`},
		{"choices class does not match choice", strings.Replace(goodHTML, `class="choice"`, `class="choices"`, 1), `has no class="choice" block`},
		{"prose class does not match pros", strings.Replace(goodHTML, `class="pros"`, `class="prose"`, 1), `choice 1 in <section id="choices"> has no class="pros" list`},
		{"second choice missing cons", strings.Replace(goodHTML, "</section>\n</body>", `<div class="choice"><h3>Two</h3><ul class="pros"><li>ok</li></ul></div></section></body>`, 1), `choice 2 in <section id="choices"> has no class="cons" list`},
		{"zn-fill placeholder", strings.Replace(goodHTML, `<p>Plain words`, `<p class="zn-fill">Plain words`, 1), `class="zn-fill"`},
		{"script tag", strings.Replace(goodHTML, "</body>", `<script>alert(1)</script></body>`, 1), `runs a <script>`},
		{"event handler", strings.Replace(goodHTML, `<h2>The idea</h2>`, `<h2 onclick="x()">The idea</h2>`, 1), `runs an event handler`},
		{"meta refresh relative", strings.Replace(goodHTML, `<meta charset="utf-8">`, `<meta charset="utf-8"><meta http-equiv="refresh" content="0;url=other.html">`, 1), `refreshes to another page`},
		{"fetch src", strings.Replace(goodHTML, "</body>", `<img src="pic.png"></body>`, 1), `fetches src=`},
		{"fetch href external", strings.Replace(goodHTML, `href="#choices"`, `href="other.html"`, 1), `fetches href=`},
		{"fetch srcset", strings.Replace(goodHTML, "</body>", `<img srcset="pic.png 2x"></body>`, 1), `fetches srcset=`},
		{"fetch poster", strings.Replace(goodHTML, "</body>", `<video poster="p.png"></video></body>`, 1), `fetches poster=`},
		{"fetch action", strings.Replace(goodHTML, "</body>", `<form action="submit"></form></body>`, 1), `fetches action=`},
		{"fetch formaction", strings.Replace(goodHTML, "</body>", `<button formaction="submit"></button></body>`, 1), `fetches formaction=`},
		{"fetch data", strings.Replace(goodHTML, "</body>", `<object data="x.svg"></object></body>`, 1), `fetches data=`},
		{"fetch background", strings.Replace(goodHTML, "</body>", `<table background="bg.png"></table></body>`, 1), `fetches background=`},
		{"fetch xlink:href", strings.Replace(goodHTML, `<text>after</text>`, `<use xlink:href="ext.svg"/><text>after</text>`, 1), `fetches xlink:href=`},
		{"CSS url fetch", strings.Replace(goodHTML, "font-family: sans-serif;", "background: url(bg.png);", 1), `fetches url(`},
		{"CSS image-set fetch", strings.Replace(goodHTML, "font-family: sans-serif;", `background: image-set("a.png" 1x);`, 1), `fetches image-set(`},
		{"CSS @import", strings.Replace(goodHTML, "font-family: sans-serif;", `@import "x.css";`, 1), `fetches @import`},
		{"prose URL backstop", strings.Replace(goodHTML, "Plain words", "See https://example.com for more", 1), `names a web address`},
	}
	// Explicit swap for out-of-order check
	swappedOrder := strings.Replace(goodHTML, `id="before"`, `id="__SWAP__"`, 1)
	swappedOrder = strings.Replace(swappedOrder, `id="after"`, `id="before"`, 1)
	swappedOrder = strings.Replace(swappedOrder, `id="__SWAP__"`, `id="after"`, 1)
	badCases = append(badCases, struct {
		name, html, needle string
	}{"sections out of order", swappedOrder, "its sections are out of order"})

	for _, tc := range badCases {
		if err := os.WriteFile(pageAbs, []byte(tc.html), 0o644); err != nil {
			t.Fatal(err)
		}
		o, _, c := runCmdAC2(t, fx.main, env, znBin, "explain", "c0001")
		if c != 1 || !strings.Contains(o, pageRel+": ") || !strings.Contains(o, tc.needle) {
			t.Errorf("bad case %q: want exit 1 containing %q, got code=%d stdout=%q", tc.name, tc.needle, c, o)
		}
	}
	_ = os.Remove(pageAbs)

	// --- Part B: ./zn approve flow in linked prep worktree ---
	prepDir := filepath.Join(fx.tmp, "wt-prep")
	mustGitAC2(t, fx.main, env, "worktree", "add", "-q", "-b", "prep-sample-one", prepDir, "origin/main")
	mustGitAC2(t, prepDir, env, "config", "user.name", "Test Human")
	mustGitAC2(t, prepDir, env, "config", "user.email", "f0339-test@example.invalid")
	prepDoc := filepath.Join(prepDir, ".trackers", "z-nile", "issues", "c0001", "c0001.md")
	prepPage := filepath.Join(prepDir, filepath.FromSlash(pageRel))
	if err := os.WriteFile(prepDoc, []byte(sampleDocAC2("c0001", "sample-one", "prepared-amber-brisk-otter", "\n- Prep revision.")), 0o644); err != nil {
		t.Fatal(err)
	}
	mustGitAC2(t, prepDir, env, "add", ".trackers/z-nile/issues/c0001/c0001.md")
	mustGitAC2(t, prepDir, env, "commit", "-q", "-m", "prep edit")
	outPrep, _, _ := runCmdAC2(t, prepDir, env, znBin, "explain", "c0001")
	prepHash := extractContractHashAC2(t, outPrep)

	// 1. Missing page refuses before opener or prompt
	ptyOut, ptyCode := runInPTYAC2(t, prepDir, env, znBin, "y", true, "approve", "c0001")
	if ptyCode == 0 || strings.Contains(ptyOut, "F0339-OPENED:") || strings.Contains(ptyOut, "[y/N]") || !strings.Contains(ptyOut, "the explainer page does not hold") {
		t.Fatalf("missing page should refuse before opening/asking: code=%d out=%q", ptyCode, ptyOut)
	}

	// 2. Uncommitted/untracked page refuses before opener or prompt
	if err := os.WriteFile(prepPage, []byte(validPageAC2(prepHash, touched)), 0o644); err != nil {
		t.Fatal(err)
	}
	ptyOut, ptyCode = runInPTYAC2(t, prepDir, env, znBin, "y", true, "approve", "c0001")
	if ptyCode == 0 || strings.Contains(ptyOut, "F0339-OPENED:") || !strings.Contains(ptyOut, "commit") {
		t.Fatalf("uncommitted page should refuse before opening: code=%d out=%q", ptyCode, ptyOut)
	}

	// Commit the good page and push prep branch to origin
	mustGitAC2(t, prepDir, env, "add", pageRel)
	mustGitAC2(t, prepDir, env, "commit", "-q", "-m", "add explainer page")
	mustGitAC2(t, prepDir, env, "push", "-q", "-u", "origin", "prep-sample-one")

	// 3. Good page + 'n' opens BEFORE [y/N] and records nothing
	ptyOut, ptyCode = runInPTYAC2(t, prepDir, env, znBin, "n", true, "approve", "c0001")
	if ptyCode == 0 || !strings.Contains(ptyOut, "not approved (n); nothing recorded") {
		t.Fatalf("answer n should refuse: code=%d out=%q", ptyCode, ptyOut)
	}
	openIdx := strings.Index(ptyOut, "F0339-OPENED:")
	promptNeedle := fmt.Sprintf("Approve c0001, contract %s? [y/N]", prepHash[:12])
	promptIdx := strings.Index(ptyOut, promptNeedle)
	if openIdx < 0 || promptIdx < 0 || openIdx >= promptIdx {
		t.Fatalf("expected opener before prompt %q: openIdx=%d promptIdx=%d out=%q", promptNeedle, openIdx, promptIdx, ptyOut)
	}
	if _, err := os.Stat(filepath.Join(prepDir, ".trackers/z-nile/issues/c0001/approval.md")); err == nil {
		t.Fatalf("answer n must not write approval.md")
	}

	// 4. EOF (no answer) and partial 'ye' refuse and record nothing
	ptyOut, ptyCode = runInPTYAC2(t, prepDir, env, znBin, "", false, "approve", "c0001")
	if ptyCode == 0 || !strings.Contains(ptyOut, "not approved (no answer); nothing recorded") {
		t.Fatalf("EOF should report no answer: code=%d out=%q", ptyCode, ptyOut)
	}
	ptyOut, ptyCode = runInPTYAC2(t, prepDir, env, znBin, "ye", true, "approve", "c0001")
	if ptyCode == 0 || !strings.Contains(ptyOut, "not approved (ye); nothing recorded") {
		t.Fatalf("answer ye should refuse: code=%d out=%q", ptyCode, ptyOut)
	}

	// 5. TOCTOU: contract modified while page is open refuses on 'y' and records nothing
	mutStubs := filepath.Join(fx.tmp, "stubs-mutate")
	writeOpenerStubAC2(t, mutStubs, fmt.Sprintf(`echo "F0339-OPENED:$1"; printf "\n<!-- edited -->\n" >> %q`, prepDoc))
	mutEnv := cleanHumanEnvAC2(fx.tmp, znBin, mutStubs, nil)
	ptyOut, ptyCode = runInPTYAC2(t, prepDir, mutEnv, znBin, "y", true, "approve", "c0001")
	if ptyCode == 0 || !strings.Contains(ptyOut, "the contract changed while the page was open") {
		t.Fatalf("TOCTOU edit should refuse: code=%d out=%q", ptyCode, ptyOut)
	}
	mustGitAC2(t, prepDir, env, "checkout", "--", ".trackers/z-nile/issues/c0001/c0001.md")

	// 6. Failed opener warns BEFORE [y/N], still asks and records on 'y' (and prep branch push is silent about page!)
	// Also proves agent markers in the test process itself do not leak into the stripped human env.
	t.Setenv("ZN_DISPATCH", "1")
	t.Setenv("CLAUDECODE", "1")
	failStubs := filepath.Join(fx.tmp, "stubs-fail")
	writeOpenerStubAC2(t, failStubs, `exit 1`)
	failEnv := cleanHumanEnvAC2(fx.tmp, znBin, failStubs, nil)
	ptyOut, ptyCode = runInPTYAC2(t, prepDir, failEnv, znBin, "y", true, "approve", "c0001")
	if ptyCode != 0 {
		t.Fatalf("approve with failed opener + y should succeed: code=%d out=%q", ptyCode, ptyOut)
	}
	warnIdx := strings.Index(ptyOut, "warning: could not open ")
	pIdx := strings.Index(ptyOut, promptNeedle)
	if warnIdx < 0 || pIdx < 0 || warnIdx >= pIdx {
		t.Fatalf("expected failed-opener warning before prompt: warnIdx=%d pIdx=%d out=%q", warnIdx, pIdx, ptyOut)
	}
	if strings.Contains(ptyOut, "is not on origin/main as it is here") {
		t.Fatalf("pushing prep branch must be silent about explainer page: %q", ptyOut)
	}

	// --- Part C: Warning matrix on unpushed branch vs publish to origin/main ---
	// 1. Unpushed non-prep local branch warns ("or main keeps no page")
	localDir := filepath.Join(fx.tmp, "wt-local")
	mustGitAC2(t, fx.main, env, "worktree", "add", "-q", "-b", "scratch-local", localDir, "origin/main")
	mustGitAC2(t, localDir, env, "config", "user.name", "Test Human")
	mustGitAC2(t, localDir, env, "config", "user.email", "f0339-test@example.invalid")
	localDoc := filepath.Join(localDir, ".trackers/z-nile/issues/c0001/c0001.md")
	localPage := filepath.Join(localDir, filepath.FromSlash(pageRel))
	if err := os.WriteFile(localDoc, []byte(sampleDocAC2("c0001", "sample-one", "prepared-amber-brisk-otter", "\n- Local-only edit.")), 0o644); err != nil {
		t.Fatal(err)
	}
	mustGitAC2(t, localDir, env, "add", ".trackers/z-nile/issues/c0001/c0001.md")
	mustGitAC2(t, localDir, env, "commit", "-q", "-m", "local edit")
	outLocal, _, _ := runCmdAC2(t, localDir, env, znBin, "explain", "c0001")
	localHash := extractContractHashAC2(t, outLocal)
	if err := os.WriteFile(localPage, []byte(validPageAC2(localHash, touched)), 0o644); err != nil {
		t.Fatal(err)
	}
	mustGitAC2(t, localDir, env, "add", pageRel)
	mustGitAC2(t, localDir, env, "commit", "-q", "-m", "local page")

	ptyOut, ptyCode = runInPTYAC2(t, localDir, env, znBin, "y", true, "approve", "c0001")
	if ptyCode != 0 || !strings.Contains(ptyOut, "is not on origin/main as it is here") || !strings.Contains(ptyOut, "no page") {
		t.Fatalf("unpushed local branch should warn (no page): code=%d out=%q", ptyCode, ptyOut)
	}

	// 2. Publish to origin/main: warns when page differs ("the old page"), silent when identical
	mustGitAC2(t, fx.main, env, "worktree", "remove", "--force", prepDir)
	mustGitAC2(t, fx.main, env, "checkout", "-q", "main")
	if err := os.WriteFile(pageAbs, []byte(validPageAC2(hash, touched)), 0o644); err != nil {
		t.Fatal(err)
	}
	mustGitAC2(t, fx.main, env, "add", pageRel)
	mustGitAC2(t, fx.main, env, "commit", "-q", "-m", "add main page")
	mustGitAC2(t, fx.main, env, "push", "-q", "origin", "main")

	pubDir := filepath.Join(fx.tmp, "wt-pub")
	mustGitAC2(t, fx.main, env, "worktree", "add", "-q", "-b", "pub-diff", pubDir, "origin/main")
	mustGitAC2(t, pubDir, env, "config", "user.name", "Test Human")
	mustGitAC2(t, pubDir, env, "config", "user.email", "f0339-test@example.invalid")
	pubPage := filepath.Join(pubDir, filepath.FromSlash(pageRel))
	// Modify page wording (same contract hash!) so pubDir's page differs from origin/main's
	diffHTML := strings.Replace(validPageAC2(hash, touched), "Plain words explaining", "Clearer words explaining", 1)
	if err := os.WriteFile(pubPage, []byte(diffHTML), 0o644); err != nil {
		t.Fatal(err)
	}
	mustGitAC2(t, pubDir, env, "add", pageRel)
	mustGitAC2(t, pubDir, env, "commit", "-q", "-m", "tweak page wording")
	ptyOut, ptyCode = runInPTYAC2(t, pubDir, env, znBin, "y", true, "approve", "c0001")
	if ptyCode != 0 || !strings.Contains(ptyOut, "is not on origin/main as it is here") || !strings.Contains(ptyOut, "the old page") {
		t.Fatalf("publishing with modified page should warn (the old page): code=%d out=%q", ptyCode, ptyOut)
	}

	// When origin/main holds the identical page, publishing is silent about the page
	mustGitAC2(t, fx.main, env, "pull", "-q", "--ff-only")
	// Add a second issue c0002 whose page is identical on origin/main
	c2Dir := filepath.Join(fx.main, ".trackers/z-nile/issues/c0002")
	if err := os.MkdirAll(c2Dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(c2Dir, "c0002.md"), []byte(sampleDocAC2("c0002", "sample-two", "prepared-amber-brisk-otter", "")), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(c2Dir, "check.sh"), []byte("#!/usr/bin/env bash\ncheck \"AC1: sample holds\" true\nfinish\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	outC2, _, _ := runCmdAC2(t, fx.main, env, znBin, "explain", "c0002")
	c2Hash := extractContractHashAC2(t, outC2)
	if err := os.WriteFile(filepath.Join(c2Dir, "explainer.html"), []byte(validPageAC2(c2Hash, touched)), 0o644); err != nil {
		t.Fatal(err)
	}
	mustGitAC2(t, fx.main, env, "add", ".trackers/z-nile/issues/c0002")
	mustGitAC2(t, fx.main, env, "commit", "-q", "-m", "add c0002 with page")
	mustGitAC2(t, fx.main, env, "push", "-q", "origin", "main")

	ptyOut, ptyCode = runInPTYAC2(t, fx.main, env, znBin, "y", true, "approve", "c0002")
	if ptyCode != 0 {
		t.Fatalf("approve c0002 on main failed: code=%d out=%q", ptyCode, ptyOut)
	}
	if strings.Contains(ptyOut, "is not on origin/main as it is here") {
		t.Fatalf("publishing when origin/main holds identical page must be silent: %q", ptyOut)
	}
}
