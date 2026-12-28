package c0842accept

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	if r := os.Getenv("C0842_REPO_ROOT"); r != "" {
		return r
	}
	if r := os.Getenv("ZN_ROOT"); r != "" {
		return r
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}
	return strings.TrimSpace(string(out))
}

func appDir(t *testing.T) string {
	t.Helper()
	if d := os.Getenv("ZN_APP_DIR"); d != "" {
		return d
	}
	return filepath.Join(repoRoot(t), "z-nile", "app")
}

func readFile(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read %s: %v", p, err)
	}
	return string(b)
}

func runNode(t *testing.T, dir string, args ...string) (int, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			return exitErr.ExitCode(), string(out)
		}
		t.Fatalf("run node %v: %v\n%s", args, err, string(out))
	}
	return 0, string(out)
}

var godTokenRe = regexp.MustCompile(`(?i)god`)

func findGodLines(src string) []struct {
	line int
	text string
} {
	var hits []struct {
		line int
		text string
	}
	for i, line := range strings.Split(src, "\n") {
		if godTokenRe.MatchString(line) {
			hits = append(hits, struct {
				line int
				text string
			}{line: i + 1, text: strings.TrimSpace(line)})
		}
	}
	return hits
}

func failWithHits(t *testing.T, label string, hits []struct {
	line int
	text string
}) {
	t.Helper()
	var b strings.Builder
	b.WriteString(label)
	b.WriteByte('\n')
	for _, h := range hits {
		b.WriteString("  line ")
		b.WriteString(itoa(h.line))
		b.WriteString(": ")
		b.WriteString(h.text)
		b.WriteByte('\n')
	}
	t.Fatalf("%s", b.String())
}

func TestAC1_NoGodWordingExceptSingleRouterAlias(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	dir := appDir(t)
	indexPath := filepath.Join(dir, "index.html")
	livePath := filepath.Join(dir, "live.js")

	if liveHits := findGodLines(readFile(t, livePath)); len(liveHits) > 0 {
		failWithHits(t, "live.js still contains god wording:", liveHits)
	}

	if os.Getenv("ZN_APP_DIR") == "" {
		tribsPath := filepath.Join(root, ".trackers", "z-nile", "tributaries.toml")
		if tribHits := findGodLines(readFile(t, tribsPath)); len(tribHits) > 0 {
			failWithHits(t, "tributaries.toml still contains god wording:", tribHits)
		}
	}

	indexSrc := readFile(t, indexPath)
	allMatches := godTokenRe.FindAllString(indexSrc, -1)
	indexHits := findGodLines(indexSrc)
	if len(allMatches) != 1 || len(indexHits) != 1 {
		failWithHits(
			t,
			"index.html must contain exactly 1 occurrence of god (the #/god -> plan router alias), found "+itoa(len(allMatches))+":",
			indexHits,
		)
	}

	aliasLine := indexHits[0].text
	if !strings.Contains(aliasLine, `"god"`) || !strings.Contains(aliasLine, `"plan"`) {
		t.Fatalf("the single god occurrence in index.html must be the router alias mapping \"god\" to \"plan\", got: %s", aliasLine)
	}
}

func TestAC2_PlanRouteAndGodRedirect(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	dir := appDir(t)
	harness := filepath.Join(root, "z-nile", "tests", "tooling", "app-page-harness.js")

	script := `
const assert = require("node:assert/strict");
const H = require(process.argv[1]);
const dir = process.argv[2];
const SECRET = "abcdef0123456789";

(async () => {
  // 1. file:// mode: SURFACES, #/plan, #/god startup redirect, post-load hashchange
  const f = H.loadPage({ dir, protocol: "file:", hash: "#/plan" });
  const reg = f.json("SURFACES");
  assert.ok(Array.isArray(reg) && reg.length > 0, "SURFACES must be non-empty");
  const mainRow = reg.find(r => r && r.id === "plan");
  assert.ok(mainRow, "SURFACES must register id=plan");
  assert.equal(mainRow.route, "#/plan", "plan surface route must be #/plan");
  assert.match(mainRow.title, /Grand Plan/, "plan surface title must name Grand Plan");
  for (const r of reg) {
    assert.ok(!/^god(\.|$)/i.test(String(r.id || "")), "SURFACES must not contain god id: " + r.id);
    if (r.id.startsWith("plan.")) {
      assert.equal(r.route, "#/plan", r.id + " must use route #/plan");
    }
  }
  assert.equal(f.run('surfaceOf(parseRoute())'), "plan", "file:// #/plan resolves to plan");

  const fg = H.loadPage({ dir, protocol: "file:", hash: "#/god" });
  assert.equal(fg.run('parseRoute().view'), "plan", "file:// #/god parses to view=plan");
  assert.equal(fg.box.location.hash, "#/plan", "file:// #/god normalizes hash to #/plan on initial load");

  f.go("#/god");
  await f.flush();
  assert.equal(f.run('parseRoute().view'), "plan", "file:// post-load #/god parses to view=plan");
  assert.equal(f.box.location.hash, "#/plan", "file:// post-load #/god normalizes hash to #/plan");

  // 2. http: mode: R.plan exported, R.god absent, #/god startup & post-load redirect, token-preserving variants
  const hPlan = H.loadPage({ dir, protocol: "http:", hash: "#/plan", live: true, facts: {} });
  await hPlan.flush();
  const exportsInfo = hPlan.json('(() => { const R = LiveApp.make({ esc: s => String(s), mono: s => s, ic: () => "", WSTATE: {}, fmtDur: () => "", ptTime: () => "", pl: () => "", now: () => 1700000000000 }); return { hasPlan: !!(R && R.plan), hasGod: !!(R && R.god) }; })()');
  assert.equal(exportsInfo.hasPlan, true, "R.plan must be exported");
  assert.equal(exportsInfo.hasGod, false, "R.god must not be exported");

  const hGod = H.loadPage({ dir, protocol: "http:", hash: "#/god", live: true, facts: {} });
  await hGod.flush();
  assert.equal(hGod.run('parseRoute().view'), "plan", "http: #/god parses to view=plan");
  assert.equal(hGod.box.location.hash, "#/plan", "http: #/god normalizes hash to #/plan");

  hPlan.go("#/god");
  await hPlan.flush();
  assert.equal(hPlan.run('parseRoute().view'), "plan", "http: post-load #/god parses to view=plan");
  assert.equal(hPlan.box.location.hash, "#/plan", "http: post-load #/god normalizes hash to #/plan");

  for (const rawHash of ["#/god#t=" + SECRET, "#/god&t=" + SECRET, "#/god/#t=" + SECRET]) {
    const seenHeaders = [];
    const hTok = H.loadPage({
      dir,
      protocol: "http:",
      hash: rawHash,
      live: true,
      fetch: (url, opts) => {
        if (opts && opts.headers) seenHeaders.push(opts.headers);
        const body = url === "/api/state" ? { workers: [], claims: [] } : {};
        return Promise.resolve({
          ok: true,
          status: 200,
          headers: { get: () => null },
          text: async () => JSON.stringify(body),
          json: async () => body,
        });
      },
    });
    await hTok.flush();
    assert.ok(!String(hTok.box.location.hash || "").includes(SECRET), rawHash + " must strip owner token from hash");
    assert.equal(hTok.box.location.hash, "#/plan", rawHash + " must normalize hash to #/plan");
    if (hTok.all('[data-gv-act="open-setup"]').length > 0) {
      hTok.click('[data-gv-act="open-setup"]');
      await hTok.flush();
    }
    assert.ok(seenHeaders.some(hd => hd && (hd["X-Zn-Token"] === SECRET || hd["x-zn-token"] === SECRET)), rawHash + " must preserve owner token in memory");
  }

  const hBare = H.loadPage({ dir, protocol: "http:", hash: "#t=" + SECRET, live: true, facts: {} });
  await hBare.flush();
  assert.ok(!String(hBare.box.location.hash || "").includes(SECRET), "bare #t=<secret> must strip owner token");
  assert.equal(hBare.box.location.hash, "#/plan", "bare #t=<secret> must normalize hash to #/plan (not #/setup)");
})().catch(err => { console.error(err && err.stack || err); process.exit(1); });
`
	code, out := runNode(t, root, "-e", script, harness, dir)
	if code != 0 {
		t.Fatalf("plan route / god redirect probe failed (exit %d):\n%s", code, out)
	}
}

func TestAC3_AppNodeChecksPass(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	dir := appDir(t)

	checks := [][]string{
		{filepath.Join(root, "z-nile", "tests", "tooling", "app-surfaces.node.js"), dir, root},
		{filepath.Join(root, "z-nile", "tests", "tooling", "app-live.node.js"), dir},
		{filepath.Join(root, "z-nile", "tests", "tooling", "app-links.node.js"), dir},
		{filepath.Join(root, "z-nile", "tests", "tooling", "app-md.node.js"), dir},
		{filepath.Join(root, "z-nile", "tests", "acceptance", "f0483", "setup-ui.node.js"), dir},
	}
	for _, args := range checks {
		code, out := runNode(t, root, args...)
		if code != 0 {
			t.Fatalf("node check %s failed (exit %d):\n%s", filepath.Base(args[0]), code, out)
		}
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
