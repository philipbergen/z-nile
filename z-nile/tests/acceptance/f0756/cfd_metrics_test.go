package f0756accept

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

func f0756Env(t *testing.T) (appDir, harnessPath, repoRoot string) {
	t.Helper()
	repoRoot = strings.TrimSpace(os.Getenv("F0756_REPO_ROOT"))
	if repoRoot == "" {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		out, err := exec.CommandContext(ctx, "git", "rev-parse", "--show-toplevel").Output()
		if err != nil {
			t.Fatalf("resolve repo root: %v", err)
		}
		repoRoot = strings.TrimSpace(string(out))
	}
	appDir = strings.TrimSpace(os.Getenv("F0756_APP_DIR"))
	if appDir == "" {
		appDir = filepath.Join(repoRoot, "z-nile", "app")
	}
	harnessPath = strings.TrimSpace(os.Getenv("F0756_HARNESS_PATH"))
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

func TestAC1_PureCfdAndPhaseHelpers(t *testing.T) {
	t.Parallel()
	appDir, harnessPath, _ := f0756Env(t)
	script := `
"use strict";
const assert = require("node:assert/strict");
const vm = require("node:vm");
const H = require(process.env.F0756_HARNESS_PATH);
const dir = process.env.F0756_APP_DIR;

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
      version: 1, at: NOW_S, commit: "abc", sig: "cfd-ac1", withdrawn_cut: 0, dropped: 0,
      units: [
        // 4 done units (doneScope="related" normally trims card display to 2, CFD counts must keep all 4)
        u("c0001", { state: "done", since: NOW_S - 20 * DAY }),
        u("c0002", { state: "done", since: NOW_S - 15 * DAY }),
        u("c0003", { state: "done", since: NOW_S - 10 * DAY }),
        u("c0004", { state: "done", since: NOW_S - 5 * DAY }),
        // 1 running
        u("f0010", { state: "active", since: NOW_S - 2 * DAY }),
        // 1 blocking (f0020 blocks f0030)
        u("f0020", { state: "backlog", design_stage: "ready", since: NOW_S - 4 * DAY }),
        // 1 blocked
        u("f0030", { state: "backlog", depends_on: ["f0020"], since: NOW_S - 3 * DAY }),
        // 1 ready (prepared, unblocked, not blocking)
        u("f0040", { state: "backlog", design_stage: "ready", since: NOW_S - 6 * DAY }),
        // 2 draft (unprepared)
        u("f0050", { state: "backlog", design_stage: "draft", since: NOW_S - 7 * DAY }),
        u("f0051", { state: "backlog", design_stage: "draft", since: NOW_S - 8 * DAY }),
        // terminal units must be ignored
        u("c0090", { state: "closed", since: NOW_S - DAY }),
        u("c0091", { state: "retired", since: NOW_S - DAY }),
        u("c0092", { state: "withdrawn", since: NOW_S - DAY }),
      ],
    },
  },
  "/api/themes": { state: "ok", facts: { version: 1, at: NOW_S, live: true, approvalsScope: "", commit: "abc", dropped: 0, themes: [] } },
  "/api/approvals": { state: "ok", facts: { version: 2, at: NOW_S, run: "", scope: "", questions: [], projects: ["z-nile"], themes: [] } },
};

(async () => {
  const h = H.loadPage({ dir, protocol: "http:", hash: "#/plan", live: true, now: NOW_MS, facts });
  await h.flush();

  const probe = "(() => {" +
    "const r = LiveApp.make({ esc: s => String(s), mono: s => s, ic: () => '', WSTATE: {}, fmtDur: () => '', ptTime: () => '', pl: () => '', now: () => " + NOW_MS + " });" +
    "const g = r.plan;" +
    "if (!g || !g.CFD_LAYERS || typeof g.buildCfdSeries !== 'function' || typeof g.estimatePhaseHours !== 'function') {" +
    "  return JSON.stringify({ missing: true });" +
    "}" +
    "const counts = { done: 4, running: 1, blocking: 1, blocked: 1, ready: 1, draft: 2 };" +
    "const s1 = g.buildCfdSeries(counts, " + (NOW_S - 20 * DAY) + ", " + NOW_S + ", 8);" +
    "const s2 = g.buildCfdSeries(counts, " + (NOW_S - 20 * DAY) + ", " + NOW_S + ", 8);" +
    "const sEmpty = g.buildCfdSeries({ done: 0, running: 0, blocking: 0, blocked: 0, ready: 0, draft: 0 }, 0, 0, 8);" +
    "const ph1 = g.estimatePhaseHours(counts);" +
    "const ph2 = g.estimatePhaseHours(counts);" +
    "const phEmpty = g.estimatePhaseHours({ done: 0, running: 0, blocking: 0, blocked: 0, ready: 0, draft: 0 });" +
    "return JSON.stringify({" +
    "  missing: false," +
    "  layers: Array.from(g.CFD_LAYERS).map(x => ({ key: x.key, rung: x.rung, label: x.label, token: x.token }))," +
    "  s1, s2, sEmpty, ph1, ph2, phEmpty" +
    "});" +
    "})()";
  const outRaw = vm.runInContext(probe, h.box);
  const out = JSON.parse(outRaw);
  assert.equal(out.missing, false, "R.plan exports CFD_LAYERS, buildCfdSeries, and estimatePhaseHours");
  assert.deepEqual(out.layers.map(x => [x.key, x.label, x.token]), [
    ["done", "Done", "--cfd-done"],
    ["running", "Run", "--cfd-run"],
    ["blocking", "Blk'ing", "--cfd-blocking"],
    ["blocked", "Blkd", "--cfd-blocked"],
    ["ready", "Ready", "--cfd-ready"],
    ["draft", "Draft", "--cfd-draft"],
  ], "CFD_LAYERS defines exact 6-layer order, labels, and CSS tokens");

  // Determinism & ticket conservation
  assert.deepEqual(out.s1, out.s2, "buildCfdSeries is deterministic");
  assert.equal(out.s1.length, 8, "default series has 8 points");
  const keys = ["done", "running", "blocking", "blocked", "ready", "draft"];
  for (const pt of out.s1) {
    let sum = 0;
    for (const k of keys) {
      assert.ok(Number.isInteger(pt[k]) && pt[k] >= 0, "bucket " + k + " is non-negative integer");
      sum += pt[k];
    }
    assert.equal(sum, 10, "each CFD bucket conserves total ticket count (10)");
  }
  assert.deepEqual(
    Object.fromEntries(keys.map(k => [k, out.s1[out.s1.length - 1][k]])),
    { done: 4, running: 1, blocking: 1, blocked: 1, ready: 1, draft: 2 },
    "final CFD bucket equals exact live counts"
  );
  assert.equal(out.sEmpty.length, 8, "empty series preserves 8 buckets");
  for (const pt of out.sEmpty) {
    assert.equal(keys.reduce((a, k) => a + pt[k], 0), 0, "empty series stays zero");
  }

  // Phase hours determinism and non-negativity
  assert.deepEqual(out.ph1, out.ph2, "estimatePhaseHours is deterministic");
  assert.equal(out.ph1.estimated, true, "estimatePhaseHours marks output estimated: true");
  for (const pk of ["waiting", "designing", "implementing", "reviewing"]) {
    assert.ok(typeof out.ph1[pk] === "number" && Number.isFinite(out.ph1[pk]) && out.ph1[pk] >= 0, pk + " hours non-negative finite");
    assert.equal(out.phEmpty[pk], 0, "empty tributary has 0 " + pk + " hours");
  }

  // Live DOM counts on alpha card must keep all 4 done units (not clipped to 2 by doneScope="related")
  const alpha = h.elOf('[data-col-trib="alpha"]');
  assert.ok(alpha, "alpha tributary card is rendered");
  const legCount = k => {
    const el = alpha.querySelector('[data-gp-cfd-layer="' + k + '"] strong');
    return el ? Number(el.textContent.trim()) : null;
  };
  assert.deepEqual(
    Object.fromEntries(keys.map(k => [k, legCount(k)])),
    { done: 4, running: 1, blocking: 1, blocked: 1, ready: 1, draft: 2 },
    "card live-count legend reflects all 10 non-terminal units including all 4 done"
  );
})();
`
	runNodeScript(t, script, []string{
		"F0756_APP_DIR=" + appDir,
		"F0756_HARNESS_PATH=" + harnessPath,
	})
}

func TestAC2_CardCfdLegendAndEstimatedPhaseHours(t *testing.T) {
	t.Parallel()
	appDir, harnessPath, _ := f0756Env(t)
	script := `
"use strict";
const assert = require("node:assert/strict");
const H = require(process.env.F0756_HARNESS_PATH);
const dir = process.env.F0756_APP_DIR;

const NOW_MS = Date.parse("2026-12-26T12:00:00Z");
const NOW_S = NOW_MS / 1000;
const DAY = 86400;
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
      version: 1, at: NOW_S, commit: "abc", sig: "cfd-ac2", withdrawn_cut: 0, dropped: 0,
      units: [
        u("c0001", { state: "done", since: NOW_S - 12 * DAY }),
        u("f0010", { state: "active", since: NOW_S - DAY }),
        u("f0020", { state: "backlog", design_stage: "ready", since: NOW_S - 3 * DAY }),
        u("f0030", { state: "backlog", depends_on: ["f0020"], since: NOW_S - 2 * DAY }),
        u("f0040", { state: "backlog", design_stage: "ready", since: NOW_S - 4 * DAY }),
        u("f0050", { state: "backlog", design_stage: "draft", since: NOW_S - 5 * DAY }),
      ],
    },
  },
  "/api/themes": { state: "ok", facts: { version: 1, at: NOW_S, live: true, approvalsScope: "", commit: "abc", dropped: 0, themes: [] } },
  "/api/approvals": { state: "ok", facts: { version: 2, at: NOW_S, run: "", scope: "", questions: [], projects: ["z-nile"], themes: [] } },
};

(async () => {
  const h = H.loadPage({ dir, protocol: "http:", hash: "#/plan", live: true, now: NOW_MS, facts });
  await h.flush();

  const card = h.elOf('[data-col-trib="ui"]');
  assert.ok(card, "Grand Plan tributary card rendered for ui");

  // 6-layer stacked-area CFD SVG
  const svg = card.querySelector("svg.gp-cfd-svg");
  assert.ok(svg, "card contains svg.gp-cfd-svg");
  const paths = svg.querySelectorAll("path[data-cfd-layer]");
  assert.equal(paths.length, 6, "CFD SVG renders exactly 6 stacked layer paths");
  const wantLayers = [
    ["done", "var(--cfd-done)"],
    ["running", "var(--cfd-run)"],
    ["blocking", "var(--cfd-blocking)"],
    ["blocked", "var(--cfd-blocked)"],
    ["ready", "var(--cfd-ready)"],
    ["draft", "var(--cfd-draft)"],
  ];
  for (let i = 0; i < wantLayers.length; i++) {
    const [k, tok] = wantLayers[i];
    const p = paths[i];
    assert.equal(p.getAttribute("data-cfd-layer"), k, "path " + i + " layer key");
    assert.equal(p.getAttribute("fill"), tok, "path " + k + " uses token " + tok);
    assert.equal(p.getAttribute("fill-opacity"), null, "path " + k + " omits fill-opacity");
    const d = p.getAttribute("d") || "";
    assert.ok(d.startsWith("M") && d.includes("Z") && !d.includes("NaN"), "path " + k + " has valid closed path geometry");
  }

  // Visible synthesized/estimated label on CFD
  const cfdWrap = card.querySelector(".gp-cfd-wrap");
  assert.ok(cfdWrap && cfdWrap.getAttribute("data-gp-cfd-estimated") === "true", "CFD wrapper marks synthesized history");
  const cfdEst = card.querySelector('[data-gp-est-label="cfd"]');
  assert.ok(cfdEst && /est|synth/i.test(cfdEst.textContent || ""), "CFD displays visible estimated/synthesized label");

  // Wrapping legend with all 6 live-count labels
  const leg = card.querySelector(".gp-cfd-leg");
  assert.ok(leg, "card renders .gp-cfd-leg legend");
  const legText = leg.textContent || "";
  for (const label of ["Done", "Run", "Blk'ing", "Blkd", "Ready", "Draft"]) {
    assert.ok(legText.includes(label), "legend includes label " + label);
  }

  // 4-cell phase hours grid with visible estimated label
  const phWrap = card.querySelector(".gp-phase-wrap");
  assert.ok(phWrap && phWrap.getAttribute("data-gp-phase-estimated") === "true", "phase hours wrapper marks estimated values");
  const phEst = card.querySelector('[data-gp-est-label="phase"]');
  assert.ok(phEst && /est|synth/i.test(phEst.textContent || ""), "phase hours displays visible estimated/synthesized label");
  const wantPhases = [
    ["waiting", "Wait"],
    ["designing", "Design"],
    ["implementing", "Impl"],
    ["reviewing", "Review"],
  ];
  for (const [k, label] of wantPhases) {
    const cell = card.querySelector('[data-gp-phase="' + k + '"]');
    assert.ok(cell, "phase cell exists for " + k);
    assert.ok((cell.textContent || "").includes(label), "phase cell includes label " + label);
    const val = cell.querySelector("strong");
    assert.ok(val && /^\d+\.\dh$/.test(val.textContent.trim()), "phase " + k + " formats as tenths of an hour");
  }
})();
`
	runNodeScript(t, script, []string{
		"F0756_APP_DIR=" + appDir,
		"F0756_HARNESS_PATH=" + harnessPath,
	})
}

func TestAC3_CfdTokensAndThemeCompliance(t *testing.T) {
	t.Parallel()
	appDir, harnessPath, _ := f0756Env(t)
	script := `
"use strict";
const assert = require("node:assert/strict");
const H = require(process.env.F0756_HARNESS_PATH);
const dir = process.env.F0756_APP_DIR;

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

const { page } = H.readApp(dir);
const wantLight = {
  "--cfd-done": "#22c55e",
  "--cfd-run": "#38bdf8",
  "--cfd-blocking": "#fbbf24",
  "--cfd-blocked": "#fb7185",
  "--cfd-ready": "#2dd4bf",
  "--cfd-draft": "#e7e5e4",
};
const tokens = {};
for (const [label, re] of [["light", /:root\{([^}]*)\}/], ["dark", /\[data-theme="dark"\]\{([^}]*)\}/]]) {
  const m = re.exec(page);
  assert.ok(m, label + " theme block exists");
  tokens[label] = {};
  for (const tok of m[1].matchAll(/(--[a-z0-9-]+):\s*(#[0-9a-fA-F]+)\b/g)) {
    tokens[label][tok[1]] = tok[2].toLowerCase();
  }
  for (const k of Object.keys(wantLight)) {
    const val = tokens[label][k];
    assert.ok(val, label + " defines " + k);
    assert.match(val, /^#[0-9a-f]{6}$/, label + " " + k + " is 6-digit hex");
    assert.ok(!isPurple(val), label + " " + k + " (" + val + ") must not be purple");
  }
}
for (const [k, hex] of Object.entries(wantLight)) {
  assert.equal(tokens.light[k], hex, "light " + k + " matches captured hex " + hex);
}

const styleText = page.slice(page.indexOf("<style"), page.indexOf("</style>"));
const ownRules = Array.from(styleText.matchAll(/([^{}]+)\{([^{}]*)\}/g))
  .map(m => [m[1].trim(), m[2]])
  .filter(([sel]) => /\.gp-(cfd|phase|est)/.test(sel));
assert.ok(ownRules.length >= 8, "defines CSS rules for .gp-cfd-*, .gp-phase-*, and .gp-est-*");
for (const [sel, body] of ownRules) {
  assert.ok(!COLOUR_LIT.test(body), sel + " must use theme tokens, not literal colors");
  assert.ok(!PURPLE_NAME.test(body), sel + " must not name purple");
  assert.ok(!/\bopacity\s*:|\bfilter\s*:/.test(body), sel + " must not dim with opacity or filter");
}
const legRule = ownRules.find(([sel]) => sel === ".gp-cfd-leg");
assert.ok(legRule && /flex-wrap\s*:\s*wrap/.test(legRule[1]), ".gp-cfd-leg wraps");
`
	runNodeScript(t, script, []string{
		"F0756_APP_DIR=" + appDir,
		"F0756_HARNESS_PATH=" + harnessPath,
	})
}

func TestAC4_NoNewEndpointsStorageOrDomMeasure(t *testing.T) {
	t.Parallel()
	appDir, harnessPath, _ := f0756Env(t)
	script := `
"use strict";
const assert = require("node:assert/strict");
const H = require(process.env.F0756_HARNESS_PATH);
const dir = process.env.F0756_APP_DIR;

const NOW_MS = Date.parse("2026-12-26T12:00:00Z");
const NOW_S = NOW_MS / 1000;
const facts = {
  "/api/state": { seq: 1, now: NOW_S, workers: [], claims: [] },
  "/api/units": {
    state: "ok",
    facts: {
      version: 1, at: NOW_S, commit: "abc", sig: "cfd-ac4", withdrawn_cut: 0, dropped: 0,
      units: [{ id: "f0010", kind: "ticket", title: "One", project: "z-nile", state: "active", tributary: "ui", themes: [], raft: "", members: [], depends_on: [], risk: "normal", since: NOW_S - 100 }],
    },
  },
  "/api/themes": { state: "ok", facts: { version: 1, at: NOW_S, live: true, approvalsScope: "", commit: "abc", dropped: 0, themes: [] } },
  "/api/approvals": { state: "ok", facts: { version: 2, at: NOW_S, run: "", scope: "", questions: [], projects: ["z-nile"], themes: [] } },
};

(async () => {
  const { live } = H.readApp(dir);
  assert.ok(!/\b(localStorage|sessionStorage|cookie)\b/.test(live), "live.js stores nothing in browser storage");
  for (const ban of ["getBoundingClientRect", "offsetHeight", "offsetTop", "clientHeight", "ResizeObserver"]) {
    assert.ok(!live.includes(ban), "live.js must not call DOM measurement API " + ban);
  }
  const allowedGets = new Set(["/api/state", "/api/units", "/api/themes", "/api/approvals", "/api/events"]);
  const h = H.loadPage({ dir, protocol: "http:", hash: "#/plan", live: true, now: NOW_MS, facts });
  await h.flush();
  for (const f of h.registry.fetches) {
    assert.ok(allowedGets.has(f.url), "unexpected HTTP endpoint fetched: " + f.url);
  }
  assert.equal(h.doc.documentElement.getAttribute("data-theme"), "light", "starts in light theme");
  assert.equal(h.registry.errors.length, 0, "light theme has zero errors");
  h.click('[data-act="theme"]');
  await h.flush();
  assert.equal(h.doc.documentElement.getAttribute("data-theme"), "dark", "switches to dark theme");
  assert.equal(h.registry.errors.length, 0, "dark theme has zero errors");
})();
`
	runNodeScript(t, script, []string{
		"F0756_APP_DIR=" + appDir,
		"F0756_HARNESS_PATH=" + harnessPath,
	})
}
