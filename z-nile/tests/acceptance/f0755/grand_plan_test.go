package f0755accept

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func f0755Env(t *testing.T) (appDir, harnessPath, repoRoot string) {
	t.Helper()
	repoRoot = strings.TrimSpace(os.Getenv("F0755_REPO_ROOT"))
	if repoRoot == "" {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		out, err := exec.CommandContext(ctx, "git", "rev-parse", "--show-toplevel").Output()
		if err != nil {
			t.Fatalf("resolve repo root: %v", err)
		}
		repoRoot = strings.TrimSpace(string(out))
	}
	appDir = strings.TrimSpace(os.Getenv("F0755_APP_DIR"))
	if appDir == "" {
		appDir = filepath.Join(repoRoot, "z-nile", "app")
	}
	harnessPath = strings.TrimSpace(os.Getenv("F0755_HARNESS_PATH"))
	if harnessPath == "" {
		harnessPath = filepath.Join(repoRoot, "z-nile", "tests", "tooling", "app-page-harness.js")
	}
	return appDir, harnessPath, repoRoot
}

func runNodeScript(t *testing.T, script string, env []string) string {
	t.Helper()
	tmp := t.TempDir()
	scriptPath := filepath.Join(tmp, "probe.cjs")
	if err := os.WriteFile(scriptPath, []byte(script), 0o600); err != nil {
		t.Fatalf("write probe script: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", scriptPath)
	cmd.Env = append(os.Environ(), env...)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()
	if ctx.Err() == context.DeadlineExceeded {
		t.Fatalf("node probe timed out:\n%s", out.String())
	}
	if err != nil {
		t.Fatalf("node probe failed (%v):\n%s", err, out.String())
	}
	return out.String()
}

func TestAC1_ExclusiveCrossTributaryPlacementAndOrdering(t *testing.T) {
	t.Parallel()
	appDir, harnessPath, _ := f0755Env(t)
	script := `
"use strict";
const assert = require("node:assert/strict");
const vm = require("node:vm");
const H = require(process.env.F0755_HARNESS_PATH);
const dir = process.env.F0755_APP_DIR;

const NOW_MS = Date.parse("2026-12-26T12:00:00Z");
const NOW_S = NOW_MS / 1000;
const DAY = 86400;
const u = (id, over) => Object.assign({
  id, kind: "ticket", title: "Title " + id, project: "z-nile",
  state: "backlog", tributary: "alpha", themes: [], raft: "",
  members: [], depends_on: [], risk: "normal",
}, over);

const facts = {
  "/api/state": { seq: 1, now: NOW_S, workers: [], claims: [] },
  "/api/units": {
    state: "ok",
    facts: {
      version: 1, at: NOW_S, commit: "abc", sig: "gp-ac1", withdrawn_cut: 0, dropped: 0,
      units: [
        // blocked-both: blocked by blocking-only AND blocks recent-target AND active -> MUST be ONLY in blocked
        u("f0010", { tributary: "blocked-both", state: "active", depends_on: ["f0020"], since: NOW_S - DAY }),
        // blocking-only: blocks blocked-both AND active -> MUST be ONLY in blocking
        u("f0020", { tributary: "blocking-only", state: "active", since: NOW_S - 2 * DAY }),
        // recent-target: depends on blocked-both (so it is also blocked)
        u("f0030", { tributary: "recent-target", state: "backlog", depends_on: ["f0010"], since: NOW_S - 3 * DAY }),
        // run-only: active, no cross-trib open edges -> MUST be ONLY in running
        u("f0040", { tributary: "run-only", state: "active", since: NOW_S - DAY }),
        // recent-older & recent-newer: open backlog, no cross-trib edges, not active -> recent ordered desc
        u("f0050", { tributary: "recent-older", state: "backlog", since: NOW_S - 10 * DAY }),
        u("f0051", { tributary: "recent-newer", state: "backlog", since: NOW_S - 2 * DAY }),
        // done-older & done-newer: all done -> below green Done divider, ordered desc
        u("c0060", { tributary: "done-older", state: "done", since: NOW_S - 8 * DAY }),
        u("c0061", { tributary: "done-newer", state: "done", since: NOW_S - 1 * DAY }),
        // terminal-only: closed/retired/withdrawn must be excluded and must not block
        u("c0070", { tributary: "terminal-only", state: "closed", since: NOW_S - DAY }),
        u("c0071", { tributary: "terminal-only", state: "retired", since: NOW_S - DAY }),
        u("c0072", { tributary: "terminal-only", state: "withdrawn", since: NOW_S - DAY }),
        u("f0080", { tributary: "recent-newer", state: "backlog", depends_on: ["c0070"], since: NOW_S - 2 * DAY }),
      ],
    },
  },
  "/api/themes": { state: "ok", facts: { version: 1, at: NOW_S, live: true, approvalsScope: "", commit: "abc", dropped: 0, themes: [] } },
  "/api/approvals": { state: "ok", facts: { version: 2, at: NOW_S, run: "", scope: "", questions: [], projects: ["z-nile"], themes: [] } },
};

(async () => {
  const h = H.loadPage({ dir, protocol: "http:", hash: "#/plan", live: true, now: NOW_MS, facts });
  await h.flush();

  const hasReadyBand = Boolean(h.doc.querySelector('[data-gp-section="ready"]'));
  const sectionTribs = name => {
    const sec = h.doc.querySelector('[data-gp-section="' + name + '"]');
    return sec ? sec.querySelectorAll("[data-col-trib]").map(el => el.getAttribute("data-col-trib")) : null;
  };
  const allCols = h.all("[data-col-trib]").map(el => el.getAttribute("data-col-trib"));
  assert.equal(new Set(allCols).size, allCols.length, "each tributary appears in exactly one section");
  assert.ok(!allCols.includes("terminal-only"), "terminal-only tributary is excluded");

  const html = h.elOf(".gv-river").innerHTML;
  const idxDiv = html.indexOf('data-gp-divider="done"');
  const idxDone = html.indexOf('data-gp-section="done"');

  if (!hasReadyBand) {
    const placementsRaw = vm.runInContext("(() => { const r = LiveApp.make({ esc: s => String(s), mono: s => s, ic: () => '', WSTATE: {}, fmtDur: () => '', ptTime: () => '', pl: () => '', now: () => " + NOW_MS + " }); return r.plan && r.plan.PLACEMENTS ? JSON.stringify(Array.from(r.plan.PLACEMENTS)) : null; })()", h.box);
    const placements = placementsRaw ? JSON.parse(placementsRaw) : null;
    assert.deepEqual(placements, ["blocked", "blocking", "running", "recent"], "R.plan.PLACEMENTS defines exact precedence");

    assert.deepEqual(sectionTribs("blocked"), ["blocked-both", "recent-target"], "blocked section holds only blocked tributaries");
    assert.deepEqual(sectionTribs("blocking"), ["blocking-only"], "blocking section holds only blocking-not-blocked tributaries");
    assert.deepEqual(sectionTribs("running"), ["run-only"], "running section holds only running-neither-blocked-nor-blocking tributaries");
    assert.deepEqual(sectionTribs("recent"), ["recent-newer", "recent-older"], "recent open tributaries ordered by last_run descending");
    assert.deepEqual(sectionTribs("done"), ["done-newer", "done-older"], "completed tributaries sit below Done divider ordered by last_run descending");

    const idxRecent = html.indexOf('data-gp-section="recent"');
    assert.ok(idxRecent >= 0 && idxDiv > idxRecent && idxDone > idxDiv, "green Done divider separates Most Recent open from Done tributaries");
  } else {
    const SIX_BANDS = ["running", "blocked", "blocking", "ready", "recent", "done"];
    const renderedSections = Array.from(html.matchAll(/data-gp-section="([^"]+)"/g)).map(m => m[1]);
    assert.ok(renderedSections.length > 0, "6-band mode renders at least one section");
    let prevRank = -1;
    for (const sec of renderedSections) {
      const rank = SIX_BANDS.indexOf(sec);
      assert.ok(rank >= 0, "unknown Grand Plan section in 6-band mode: " + sec);
      assert.ok(rank > prevRank, "6-band section order must strictly follow running -> blocked -> blocking -> ready -> recent -> done (got " + renderedSections.join(", ") + ")");
      prevRank = rank;
    }

    const expectedTribs = ["blocked-both", "blocking-only", "recent-target", "run-only", "recent-newer", "recent-older", "done-newer", "done-older"];
    for (const trib of expectedTribs) {
      assert.ok(allCols.includes(trib), "expected tributary missing in 6-band mode: " + trib);
    }

    assert.ok(idxDiv >= 0, "green Done divider is rendered in 6-band mode");
    for (const sec of renderedSections) {
      const secIdx = html.indexOf('data-gp-section="' + sec + '"');
      if (sec === "done") {
        assert.ok(secIdx > idxDiv, "done section must appear below green Done divider");
      } else {
        assert.ok(secIdx >= 0 && secIdx < idxDiv, "open section " + sec + " must appear above green Done divider");
      }
    }

    const donePair = (sectionTribs("recent") || []).concat(sectionTribs("done") || []).filter(t => t === "done-newer" || t === "done-older");
    assert.deepEqual(donePair, ["done-newer", "done-older"], "completed tributaries stay in recent/done ordered by last_run descending");

    const openRecentIdx = allCols.indexOf("recent-newer");
    const openOlderIdx = allCols.indexOf("recent-older");
    assert.ok(openRecentIdx >= 0 && openOlderIdx > openRecentIdx, "recent-newer precedes recent-older by last_run descending");
  }
})();
`
	runNodeScript(t, script, []string{
		"F0755_APP_DIR=" + appDir,
		"F0755_HARNESS_PATH=" + harnessPath,
	})
}

func TestAC2_ResponsiveGridAndCrossTribPills(t *testing.T) {
	t.Parallel()
	appDir, harnessPath, _ := f0755Env(t)
	script := `
"use strict";
const assert = require("node:assert/strict");
const H = require(process.env.F0755_HARNESS_PATH);
const dir = process.env.F0755_APP_DIR;

const NOW_MS = Date.parse("2026-12-26T12:00:00Z");
const NOW_S = NOW_MS / 1000;
const u = (id, over) => Object.assign({
  id, kind: "ticket", title: "Title " + id, project: "z-nile",
  state: "backlog", tributary: "ui", themes: [], raft: "",
  members: [], depends_on: [], risk: "normal",
}, over);

const facts = {
  "/api/state": { seq: 1, now: NOW_S, workers: [], claims: [] },
  "/api/units": {
    state: "ok",
    facts: {
      version: 1, at: NOW_S, commit: "abc", sig: "gp-ac2", withdrawn_cut: 0, dropped: 0,
      units: [
        u("f0030", { tributary: "ui", project: "z-nile", state: "backlog", since: NOW_S - 100 }),
        u("f0041", { tributary: "engine", project: "pickman", state: "backlog", depends_on: ["f0030"], since: NOW_S - 200 }),
        u("f0042", { tributary: "engine", project: "z-nile", state: "active", since: NOW_S - 50 }),
        u("f0050", { tributary: "ops", project: "z-nile", state: "backlog", since: NOW_S - 300 }),
      ],
    },
  },
  "/api/themes": { state: "ok", facts: { version: 1, at: NOW_S, live: true, approvalsScope: "", commit: "abc", dropped: 0, themes: [] } },
  "/api/approvals": { state: "ok", facts: { version: 2, at: NOW_S, run: "", scope: "", questions: [], projects: ["z-nile", "pickman"], themes: [] } },
};

(async () => {
  const { page, live } = H.readApp(dir);
  function stripSvgOverlayHelper(src) {
    const allHits = src.match(/\bfunction\s+measureSvgOverlayLines\s*\(/g) || [];
    if (allHits.length !== 1) return src;
    const lineHits = Array.from(src.matchAll(/^[ \t]*function\s+measureSvgOverlayLines\s*\(/gm));
    if (lineHits.length !== 1) return src;
    const start = lineHits[0].index;
    const installAt = src.search(/^[ \t]*function\s+install\s*\(/m);
    if (installAt >= 0 && start < installAt) return src;
    const brace = src.indexOf("{", start + lineHits[0][0].length);
    if (brace < 0) return src;
    let depth = 0, i = brace;
    while (i < src.length) {
      const ch = src[i], nx = src[i + 1];
      if (ch === "/" && nx === "/") { i += 2; while (i < src.length && src[i] !== "\n") i++; continue; }
      if (ch === "/" && nx === "*") { const end = src.indexOf("*/", i + 2); if (end < 0) return src; i = end + 2; continue; }
      if (ch === "\x27" || ch === "\x22" || ch === "\x60") { i++; while (i < src.length) { if (src[i] === "\\") { i += 2; continue; } if (src[i] === ch) { i++; break; } i++; } continue; }
      if (ch === "{") depth++;
      else if (ch === "}") { depth--; if (depth === 0) return src.slice(0, brace) + src.slice(i + 1); }
      i++;
    }
    return src;
  }
  for (const ban of ["offsetHeight", "offsetTop", "clientHeight", "ResizeObserver"]) {
    assert.ok(!live.includes(ban), "live.js must not call DOM measurement API " + ban);
  }
  assert.ok(!stripSvgOverlayHelper(live).includes("getBoundingClientRect"), "only measureSvgOverlayLines may call getBoundingClientRect");
  const styleText = page.slice(page.indexOf("<style"), page.indexOf("</style>"));
  assert.match(styleText, /\.gp-grid\b[^{]*\{[^}]*display\s*:\s*grid/, ".gp-grid uses CSS Grid");
  assert.match(styleText, /grid-template-columns\s*:\s*repeat\(3\s*,/, ".gp-grid defines 3-column desktop track");
  assert.match(styleText, /@media[^{]*max-width[^}]*\.gp-grid[^{]*\{[^}]*grid-template-columns\s*:\s*repeat\(2\s*,/, ".gp-grid defines 2-column responsive breakpoint");
  assert.match(styleText, /@media[^{]*max-width[^}]*\.gp-grid[^{]*\{[^}]*grid-template-columns\s*:\s*minmax\(0,\s*1fr\)/, ".gp-grid defines 1-column narrow breakpoint");
  assert.match(styleText, /overflow-x\s*:\s*hidden/, "Grand Plan canvas forbids horizontal scrolling");

  const h = H.loadPage({ dir, protocol: "http:", hash: "#/plan", live: true, now: NOW_MS, facts });
  await h.flush();

  const canvas = h.elOf("[data-layout-mode]");
  assert.ok(canvas, "canvas declares [data-layout-mode]");
  assert.equal(canvas.getAttribute("data-layout-mode"), "grand-plan", "default layout mode is grand-plan");
  const nCols = Number(canvas.getAttribute("data-grid-cols"));
  assert.ok(Number.isInteger(nCols) && nCols >= 1 && nCols <= 3, "data-grid-cols must be integer 1..3, got " + canvas.getAttribute("data-grid-cols"));

  const engineCols = h.all('[data-col-trib="engine"]');
  assert.equal(engineCols.length, 1, "same-named engine tributary merges across z-nile and pickman");
  const uiCard = h.elOf('[data-col-trib="ui"]');
  assert.ok(uiCard && uiCard.querySelector(".gp-xdep-out"), "ui card renders outgoing -> engine pill");
  assert.ok(engineCols[0].querySelector(".gp-xdep-in"), "engine card renders incoming <- ui pill");

  const allNodes = h.all(".gv-river [data-node-id]").map(el => el.getAttribute("data-node-id"));
  assert.equal(new Set(allNodes).size, allNodes.length, "zero duplicate node IDs across tributary cards");

  // Single-tributary filter preserves cross-tributary jump link and jump clears filter
  h.click('[data-gv-filter="tributary"][data-value="ui"]');
  await h.flush();
  const jump = h.elOf('[data-col-trib="ui"] [data-gv-jump="f0041"]');
  assert.ok(jump, "cross-tributary jump link to f0041 stays present under ui filter");
  h.click(jump);
  await h.flush();
  assert.equal(h.elOf(".gv-sidepane").getAttribute("data-selected"), "f0041", "jump focuses f0041 in sidepane");
  assert.equal(h.all('[data-gv-unfilter="tributary"][data-value="ui"]').length, 0, "jump clears conflicting tributary filter");
})();
`
	runNodeScript(t, script, []string{
		"F0755_APP_DIR=" + appDir,
		"F0755_HARNESS_PATH=" + harnessPath,
	})
}

func TestAC3_GoldEThemeTokensAndZeroPurple(t *testing.T) {
	t.Parallel()
	appDir, harnessPath, _ := f0755Env(t)
	script := `
"use strict";
const assert = require("node:assert/strict");
const vm = require("node:vm");
const H = require(process.env.F0755_HARNESS_PATH);
const dir = process.env.F0755_APP_DIR;

const lum = h => {
  const c = [1, 3, 5].map(i => parseInt(h.slice(i, i + 2), 16) / 255).map(v => (v <= 0.03928 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4)));
  return 0.2126 * c[0] + 0.7152 * c[1] + 0.0722 * c[2];
};
const ratio = (a, b) => { const x = lum(a), y = lum(b); return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05); };
const hueSat = h => {
  const [r, g, b] = [1, 3, 5].map(i => parseInt(h.slice(i, i + 2), 16) / 255);
  const mx = Math.max(r, g, b), mn = Math.min(r, g, b), d = mx - mn;
  if (!d) return [0, 0];
  let Hh = mx === r ? ((g - b) / d) % 6 : mx === g ? (b - r) / d + 2 : (r - g) / d + 4;
  Hh *= 60;
  if (Hh < 0) Hh += 360;
  return [Hh, (d / (1 - Math.abs(mx + mn - 1))) * 100];
};
const isPurple = h => { const [Hh, S] = hueSat(h); return Hh >= 235 && Hh <= 322 && S >= 15; };
const COLOUR_LIT = /(?:^|[^&\w/])#(?:[0-9a-fA-F]{8}|[0-9a-fA-F]{6}|[0-9a-fA-F]{3,4})\b|\b(?:rgba?|hsla?|hwb|lab|lch|oklab|oklch|color)\(/;
const PURPLE_NAME = /\b(?:purple|violet|indigo|magenta|fuchsia|lavender|orchid|plum)\b/i;

(async () => {
  const { page } = H.readApp(dir);
  for (const [label, re] of [["light", /:root\{([^}]*)\}/], ["dark", /\[data-theme="dark"\]\{([^}]*)\}/]]) {
    const m = re.exec(page);
    assert.ok(m, label + " theme block exists");
    const tokens = {};
    for (const tok of m[1].matchAll(/(--[a-z0-9-]+):\s*(#[0-9a-fA-F]+)\b/g)) {
      tokens[tok[1]] = tok[2].toLowerCase();
      assert.match(tokens[tok[1]], /^#[0-9a-f]{6}$/, label + " " + tok[1] + " is 6-digit hex");
      assert.ok(!isPurple(tokens[tok[1]]), label + " " + tok[1] + " (" + tokens[tok[1]] + ") is not purple");
    }
    assert.ok(ratio(tokens["--text"], tokens["--bg"]) >= 4.5, label + " --text/--bg >= 4.5");
    assert.ok(ratio(tokens["--text"], tokens["--surface"]) >= 4.5, label + " --text/--surface >= 4.5");
    assert.ok(ratio(tokens["--line-ui"], tokens["--surface"]) >= 3.0, label + " --line-ui/--surface >= 3.0");
  }

  const styleText = page.slice(page.indexOf("<style"), page.indexOf("</style>"));
  const rules = Array.from(styleText.matchAll(/([^{}]+)\{([^{}]*)\}/g))
    .map(m => [m[1].trim(), m[2]])
    .filter(([sel]) => /\.(gv|gp)-/.test(sel));
  for (const [sel, body] of rules) {
    assert.ok(!COLOUR_LIT.test(body), sel + " must use theme tokens, not literal colors");
    assert.ok(!PURPLE_NAME.test(body), sel + " must not name purple");
    assert.ok(!/\bopacity\s*:|\bfilter\s*:/.test(body), sel + " must not dim with opacity or filter");
  }

  const NOW_MS = Date.parse("2026-12-26T12:00:00Z");
  const facts = {
    "/api/state": { seq: 1, now: NOW_MS / 1000, workers: [], claims: [] },
    "/api/units": { state: "ok", facts: { version: 1, at: NOW_MS / 1000, commit: "abc", sig: "gp-ac3", withdrawn_cut: 0, dropped: 0, units: [] } },
    "/api/themes": { state: "ok", facts: { version: 1, at: NOW_MS / 1000, live: true, approvalsScope: "", commit: "abc", dropped: 0, themes: [] } },
    "/api/approvals": { state: "ok", facts: { version: 2, at: NOW_MS / 1000, run: "", scope: "", questions: [], projects: ["z-nile"], themes: [] } },
  };
  for (const proto of ["file:", "http:"]) {
    const h = H.loadPage({ dir, protocol: proto, hash: "#/plan", live: proto === "http:", now: NOW_MS, facts });
    await h.flush();
    assert.equal(h.doc.documentElement.getAttribute("data-theme"), "light", proto + " starts light");
    h.click('[data-act="theme"]');
    await h.flush();
    assert.equal(h.doc.documentElement.getAttribute("data-theme"), "dark", proto + " switches dark");
    assert.equal(h.registry.errors.length, 0, proto + " renders light/dark with zero errors");
    if (proto === "http:") {
      const gvCss = String(vm.runInContext("LiveApp.GV_CSS", h.box) || "");
      assert.ok(!COLOUR_LIT.test(gvCss) && !PURPLE_NAME.test(gvCss), "LiveApp.GV_CSS has zero literal colors and zero purple");
    }
  }
})();
`
	runNodeScript(t, script, []string{
		"F0755_APP_DIR=" + appDir,
		"F0755_HARNESS_PATH=" + harnessPath,
	})
}

func TestAC4_LiveDataAndOwnerWiring(t *testing.T) {
	t.Parallel()
	appDir, harnessPath, _ := f0755Env(t)
	script := `
"use strict";
const assert = require("node:assert/strict");
const H = require(process.env.F0755_HARNESS_PATH);
const dir = process.env.F0755_APP_DIR;

const NOW_MS = Date.parse("2026-12-26T12:00:00Z");
const NOW_S = NOW_MS / 1000;
const HASH1 = "a".repeat(64);
const SECRET = "b2".repeat(32);

const facts = {
  "/api/state": { seq: 1, now: NOW_S, workers: [], claims: [] },
  "/api/units": {
    state: "ok",
    facts: {
      version: 1, at: NOW_S, commit: "abc", sig: "gp-ac4", withdrawn_cut: 0, dropped: 0,
      units: [{ id: "c0001", kind: "ticket", title: "Alpha", project: "z-nile", state: "backlog", tributary: "ui", themes: ["ui"], raft: "", members: [], depends_on: [], risk: "normal", design_stage: "ready" }],
    },
  },
  "/api/themes": { state: "ok", facts: { version: 1, at: NOW_S, live: true, approvalsScope: "", commit: "abc", dropped: 0, themes: [] } },
  "/api/approvals": {
    state: "ok",
    facts: {
      version: 2, at: NOW_S, run: "run1", scope: "", projects: ["z-nile"], questions: [],
      themes: [{
        id: "ui", project: "z-nile", title: "UI", purpose: "UI",
        rafts: [{ id: "c0001", title: "Alpha", single: true, themes: ["ui"], tickets: [{ id: "c0001", title: "Alpha", hash: HASH1, why: "needs approval", place: "origin/main", idea: { problem: "P", solution: "S" }, design: [], extra: [], guesses: [], reviews: [], links: {} }] }],
      }],
    },
  },
};

(async () => {
  const { page, live } = H.readApp(dir);
  assert.ok(!/\b(localStorage|sessionStorage|cookie)\b/.test(live), "live.js stores no token in browser storage");
  assert.ok(!/<script\b[^>]*\bdata-mock\s*=\s*["']plan\.outbox-approve["']/i.test(page), "plan.outbox-approve mock block stays removed");

  const allowedGets = new Set(["/api/state", "/api/units", "/api/themes", "/api/approvals", "/api/events"]);
  const h = H.loadPage({ dir, protocol: "http:", hash: "#/plan", live: true, now: NOW_MS, facts });
  await h.flush();
  for (const f of h.registry.fetches) {
    assert.ok(allowedGets.has(f.url), "initial load must only fetch existing endpoints, got " + f.url);
  }
  const planSlots = [
    "plan.run-controls", "plan.bundling", "plan.outbox-approve", "plan.outbox-rulings",
    "plan.outbox-staged", "plan.outbox-passkey", "plan.sidepane-tabs", "plan.sidepane-openers",
    "plan.sidepane-explainer", "plan.sidepane-triage", "plan.sidepane-run", "plan.sidepane-talk", "plan.stats",
  ];
  for (const slot of planSlots) {
    assert.ok(h.elOf('[data-slot="' + slot + '"]'), "slot remains mounted: " + slot);
  }
  assert.equal(h.all("[data-owner-act]").length, 0, "read-only mode renders zero owner action buttons");
  const surfaces = h.json("Array.from(LiveApp.result.surfaces)");
  assert.ok(surfaces.includes("plan.outbox-approve"), "plan.outbox-approve registered live");

  const ow = H.loadPage({ dir, protocol: "http:", hash: "#/plan#t=" + SECRET, live: true, now: NOW_MS, facts });
  await ow.flush();
  assert.ok(!ow.box.location.hash.includes(SECRET), "owner token stripped from location.hash");
  assert.ok(ow.all('[data-owner-act="approve"]').length >= 1, "owner mode renders 1-click approve button");
})();
`
	runNodeScript(t, script, []string{
		"F0755_APP_DIR=" + appDir,
		"F0755_HARNESS_PATH=" + harnessPath,
	})
}
