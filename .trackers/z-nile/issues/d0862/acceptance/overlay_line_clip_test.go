package d0862_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func d0862Env(t *testing.T) (repoRoot, appDir, harnessPath string) {
	t.Helper()
	repoRoot = os.Getenv("D0862_REPO_ROOT")
	if repoRoot == "" {
		out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
		if err != nil {
			t.Fatalf("git rev-parse --show-toplevel: %v", err)
		}
		repoRoot = strings.TrimSpace(string(out))
	}
	appDir = os.Getenv("D0862_APP_DIR")
	if appDir == "" {
		appDir = filepath.Join(repoRoot, "z-nile", "app")
	}
	harnessPath = os.Getenv("D0862_HARNESS_PATH")
	if harnessPath == "" {
		harnessPath = filepath.Join(repoRoot, "z-nile", "tests", "tooling", "app-page-harness.js")
	}
	if _, err := os.Stat(filepath.Join(appDir, "index.html")); err != nil {
		t.Fatalf("missing app index.html: %v", err)
	}
	if _, err := os.Stat(harnessPath); err != nil {
		t.Fatalf("missing app-page-harness.js: %v", err)
	}
	return repoRoot, appDir, harnessPath
}

func runNodeScript(t *testing.T, script string, env []string) {
	t.Helper()
	cmd := exec.Command("node", "-e", script)
	cmd.Env = append(os.Environ(), env...)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Run(); err != nil {
		t.Fatalf("node acceptance check failed: %v\n%s", err, out.String())
	}
}

func TestAC1_OverlayClippedToRiverAndBelowChrome(t *testing.T) {
	t.Parallel()
	_, appDir, harnessPath := d0862Env(t)
	script := `
"use strict";
const assert = require("node:assert/strict");
const H = require(process.env.D0862_HARNESS_PATH);
const dir = process.env.D0862_APP_DIR;

const { page } = H.readApp(dir);
const styleText = page.slice(page.indexOf("<style"), page.indexOf("</style>"));
const rules = Array.from(styleText.matchAll(/([^{}]+)\{([^{}]*)\}/g)).map(m => [
  m[1].trim().split(",").map(s => s.trim()),
  m[2],
]);

function zIndexOf(sel) {
  let val = null;
  for (const [sels, decl] of rules) {
    if (!sels.includes(sel)) continue;
    const m = /\bz-index\s*:\s*(-?\d+)/.exec(decl);
    if (m) val = Number(m[1]);
  }
  return val;
}

function declOf(sel) {
  return rules.filter(([sels]) => sels.includes(sel)).map(([, d]) => d).join(";");
}

const ovDecl = declOf(".gp-overlay-svg");
const ovZ = zIndexOf(".gp-overlay-svg");
assert.ok(ovZ !== null, ".gp-overlay-svg must declare a numeric z-index");
assert.ok(/\boverflow\s*:\s*hidden\b/.test(ovDecl), ".gp-overlay-svg must set overflow:hidden");
assert.ok(!/\boverflow\s*:\s*visible\b/.test(ovDecl), ".gp-overlay-svg must not use overflow:visible");

for (const chromeSel of [".gp-actions-drawer", ".gv-toolbar", ".gv-trib-strip", ".gv-outbox", ".top", ".gv-sidepane"]) {
  const cz = zIndexOf(chromeSel);
  assert.ok(cz !== null, chromeSel + " must declare a numeric z-index above .gp-overlay-svg");
  assert.ok(ovZ < cz, ".gp-overlay-svg z-index (" + ovZ + ") must be strictly below " + chromeSel + " (" + cz + ")");
}

const COLOUR_LIT = /(?:^|[^&\w/])#(?:[0-9a-fA-F]{8}|[0-9a-fA-F]{6}|[0-9a-fA-F]{3,4})\b|\b(?:rgba?|hsla?|hwb|lab|lch|oklab|oklch|color)\(/;
const PURPLE_NAME = /\b(?:purple|violet|indigo|magenta|fuchsia|lavender|orchid|plum)\b/i;
for (const sel of [".gp-overlay-svg", ".gv-toolbar", ".gv-trib-strip", ".gv-outbox", ".top"]) {
  const d = declOf(sel);
  assert.ok(!COLOUR_LIT.test(d), sel + " must not contain literal colors");
  assert.ok(!PURPLE_NAME.test(d), sel + " must not name purple");
  assert.ok(!/\bopacity\s*:|\bfilter\s*:/.test(d), sel + " must not use opacity/filter dimming");
}

const NOW_MS = Date.parse("2026-12-31T12:00:00Z");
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
      version: 1, at: NOW_S, commit: "abc", sig: "d0862-ac1", withdrawn_cut: 0, dropped: 0,
      units: [u("f0301", { tributary: "ui", project: "z-nile", state: "backlog", since: NOW_S - 100 })],
    },
  },
  "/api/themes": { state: "ok", facts: { version: 1, at: NOW_S, live: true, approvalsScope: "", commit: "abc", dropped: 0, themes: [] } },
  "/api/approvals": {
    state: "ok",
    facts: {
      version: 2, at: NOW_S, run: "", scope: "", projects: ["z-nile"], questions: [],
      themes: [{
        id: "ui", project: "z-nile", title: "UI", purpose: "UI",
        rafts: [{ id: "f0301", title: "UI approval", single: true, themes: ["ui"], tickets: [{ id: "f0301", title: "UI approval", hash: "h301", why: "waiting", place: "origin/main", idea: { problem: "P", solution: "S" }, design: [], extra: [], guesses: [], reviews: [], links: {} }] }],
      }],
    },
  },
};

(async () => {
  const h = H.loadPage({ dir, protocol: "http:", hash: "#/plan", live: true, now: NOW_MS, facts });
  await h.flush();
  const river = h.elOf(".gv-river");
  const drawer = h.elOf('[data-region="actions-drawer"]');
  const card = h.elOf('.gp-act-card[data-trib="ui"]');
  const trib = h.elOf('.gp-trib-card[data-col-trib="ui"]');
  river.getBoundingClientRect = () => ({ left: 280, top: 120, right: 1080, bottom: 760, width: 800, height: 640, x: 280, y: 120 });
  drawer.getBoundingClientRect = () => ({ left: 10, top: 80, right: 260, bottom: 760, width: 250, height: 680, x: 10, y: 80 });
  card.getBoundingClientRect = () => ({ left: 16, top: 140, right: 240, bottom: 200, width: 224, height: 60, x: 16, y: 140 });
  trib.getBoundingClientRect = () => ({ left: 340, top: 180, right: 620, bottom: 340, width: 280, height: 160, x: 340, y: 180 });

  h.fire("mouseenter", card);
  await h.flush();

  const svg = h.elOf("#gp-overlay-svg");
  assert.ok(svg, "#gp-overlay-svg mounts");
  const clipRect = svg.querySelector("clipPath#gp-river-clip rect");
  assert.ok(clipRect, "#gp-overlay-svg must define clipPath#gp-river-clip rect matching .gv-river");
  assert.equal(clipRect.getAttribute("x"), "280");
  assert.equal(clipRect.getAttribute("y"), "120");
  assert.equal(clipRect.getAttribute("width"), "800");
  assert.equal(clipRect.getAttribute("height"), "640");
  const clippedGroup = svg.querySelector('g[clip-path="url(#gp-river-clip)"]');
  assert.ok(clippedGroup, "#gp-overlay-svg paths must be wrapped in g[clip-path=\"url(#gp-river-clip)\"]");
  assert.equal(clippedGroup.querySelectorAll("path.gp-ov-line").length, 1, "clipped group contains the emitted connector path");
})();
`
	runNodeScript(t, script, []string{
		"D0862_APP_DIR=" + appDir,
		"D0862_HARNESS_PATH=" + harnessPath,
	})
}

func TestAC2_OffscreenVerticalTargetsOmittedNoClamp(t *testing.T) {
	t.Parallel()
	_, appDir, harnessPath := d0862Env(t)
	script := `
"use strict";
const assert = require("node:assert/strict");
const H = require(process.env.D0862_HARNESS_PATH);
const dir = process.env.D0862_APP_DIR;

const NOW_MS = Date.parse("2026-12-31T12:00:00Z");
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
      version: 1, at: NOW_S, commit: "abc", sig: "d0862-ac2", withdrawn_cut: 0, dropped: 0,
      units: [
        u("f0301", { tributary: "ui", project: "z-nile", state: "backlog", since: NOW_S - 100 }),
        u("f0302", { tributary: "gate", project: "z-nile", state: "active", since: NOW_S - 50 }),
      ],
    },
  },
  "/api/themes": { state: "ok", facts: { version: 1, at: NOW_S, live: true, approvalsScope: "", commit: "abc", dropped: 0, themes: [] } },
  "/api/approvals": {
    state: "ok",
    facts: {
      version: 2, at: NOW_S, run: "", scope: "", projects: ["z-nile"],
      questions: [
        { id: "f0302", title: "Gate question", project: "z-nile", tributary: "gate", source: "questions.md", sha256: "qsha2", answered: false, sections: [] },
      ],
      themes: [{
        id: "ui", project: "z-nile", title: "UI", purpose: "UI",
        rafts: [{ id: "f0301", title: "UI approval", single: true, themes: ["ui"], tickets: [{ id: "f0301", title: "UI approval", hash: "h301", why: "waiting", place: "origin/main", idea: { problem: "P", solution: "S" }, design: [], extra: [], guesses: [], reviews: [], links: {} }] }],
      }],
    },
  },
};

(async () => {
  const h = H.loadPage({ dir, protocol: "http:", hash: "#/plan", live: true, now: NOW_MS, facts });
  await h.flush();
  const river = h.elOf(".gv-river");
  const drawer = h.elOf('[data-region="actions-drawer"]');
  const c1 = h.elOf('.gp-act-card[data-trib="ui"]');
  const c2 = h.elOf('.gp-act-card[data-trib="gate"]');
  const t1 = h.elOf('.gp-trib-card[data-col-trib="ui"]');
  const t2 = h.elOf('.gp-trib-card[data-col-trib="gate"]');

  let t1Top = -80; // scrolled above .gv-river (vr.top = 100)
  let t2Top = 260; // visible inside .gv-river (vr: 100..700)
  river.getBoundingClientRect = () => ({ left: 260, top: 100, right: 1100, bottom: 700, width: 840, height: 600, x: 260, y: 100 });
  drawer.getBoundingClientRect = () => ({ left: 10, top: 80, right: 240, bottom: 700, width: 230, height: 620, x: 10, y: 80 });
  c1.getBoundingClientRect = () => ({ left: 10, top: 140, right: 240, bottom: 200, width: 230, height: 60, x: 10, y: 140 });
  c2.getBoundingClientRect = () => ({ left: 10, top: 220, right: 240, bottom: 280, width: 230, height: 60, x: 10, y: 220 });
  t1.getBoundingClientRect = () => ({ left: 340, top: t1Top, right: 620, bottom: t1Top + 160, width: 280, height: 160, x: 340, y: t1Top });
  t2.getBoundingClientRect = () => ({ left: 650, top: t2Top, right: 930, bottom: t2Top + 160, width: 280, height: 160, x: 650, y: t2Top });

  // Scrolled above .gv-river -> omitted, not clamped to vr.top + 12
  h.fire("mouseenter", c1);
  await h.flush();
  assert.equal(h.all("svg.gp-overlay-svg path.gp-ov-line").length, 0, "target scrolled above .gv-river must be omitted");

  // Scrolled below .gv-river -> omitted, not clamped to vr.bottom - 12
  t1Top = 760;
  h.fire("scroll", river);
  await h.flush();
  assert.equal(h.all("svg.gp-overlay-svg path.gp-ov-line").length, 0, "target scrolled below .gv-river must be omitted");

  // Near top edge inside bounds (vr.top + 6 = 106) -> emitted unclamped at ty=106 (not clamped to vr.top + 12 = 112)
  t1Top = 106;
  h.fire("scroll", river);
  await h.flush();
  const nearTop = h.all("svg.gp-overlay-svg path.gp-ov-line");
  assert.equal(nearTop.length, 1, "in-bounds target near top edge must emit connector");
  assert.equal(nearTop[0].getAttribute("d"), "M240,170 L322,88 L340,106", "in-bounds ty must not be clamped to vr.top + 12");

  // Bus mode omits off-screen t1 while drawing visible t2
  t1Top = -120;
  h.click('[data-gv-act="gp-lines-toggle"]');
  await h.flush();
  const river2 = h.elOf(".gv-river");
  const drawer2 = h.elOf('[data-region="actions-drawer"]');
  const c1b = h.elOf('.gp-act-card[data-trib="ui"]');
  const c2b = h.elOf('.gp-act-card[data-trib="gate"]');
  const t1b = h.elOf('.gp-trib-card[data-col-trib="ui"]');
  const t2b = h.elOf('.gp-trib-card[data-col-trib="gate"]');
  river2.getBoundingClientRect = () => ({ left: 260, top: 100, right: 1100, bottom: 700, width: 840, height: 600, x: 260, y: 100 });
  drawer2.getBoundingClientRect = () => ({ left: 10, top: 80, right: 240, bottom: 700, width: 230, height: 620, x: 10, y: 80 });
  c1b.getBoundingClientRect = () => ({ left: 10, top: 140, right: 240, bottom: 200, width: 230, height: 60, x: 10, y: 140 });
  c2b.getBoundingClientRect = () => ({ left: 10, top: 220, right: 240, bottom: 280, width: 230, height: 60, x: 10, y: 220 });
  t1b.getBoundingClientRect = () => ({ left: 340, top: -120, right: 620, bottom: 40, width: 280, height: 160, x: 340, y: -120 });
  t2b.getBoundingClientRect = () => ({ left: 650, top: 260, right: 930, bottom: 420, width: 280, height: 160, x: 650, y: 260 });
  h.fire("scroll", river2);
  await h.flush();
  const busPaths = h.all("svg.gp-overlay-svg path.gp-ov-line");
  assert.equal(busPaths.length, 1, "bus mode must emit only vertically visible targets");
  assert.equal(busPaths[0].getAttribute("data-trib"), "gate", "bus mode keeps visible gate target");
})();
`
	runNodeScript(t, script, []string{
		"D0862_APP_DIR=" + appDir,
		"D0862_HARNESS_PATH=" + harnessPath,
	})
}

func TestAC3_HoverSuppressedWhenDifferentSidepaneItemSelected(t *testing.T) {
	t.Parallel()
	_, appDir, harnessPath := d0862Env(t)
	script := `
"use strict";
const assert = require("node:assert/strict");
const H = require(process.env.D0862_HARNESS_PATH);
const dir = process.env.D0862_APP_DIR;

const NOW_MS = Date.parse("2026-12-31T12:00:00Z");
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
      version: 1, at: NOW_S, commit: "abc", sig: "d0862-ac3", withdrawn_cut: 0, dropped: 0,
      units: [
        u("f0301", { tributary: "ui", project: "z-nile", state: "backlog", since: NOW_S - 100 }),
        u("f0302", { tributary: "gate", project: "z-nile", state: "active", since: NOW_S - 50 }),
      ],
    },
  },
  "/api/themes": { state: "ok", facts: { version: 1, at: NOW_S, live: true, approvalsScope: "", commit: "abc", dropped: 0, themes: [] } },
  "/api/approvals": {
    state: "ok",
    facts: {
      version: 2, at: NOW_S, run: "", scope: "", projects: ["z-nile"],
      questions: [
        { id: "f0302", title: "Gate question", project: "z-nile", tributary: "gate", source: "questions.md", sha256: "qsha3", answered: false, sections: [] },
      ],
      themes: [{
        id: "ui", project: "z-nile", title: "UI", purpose: "UI",
        rafts: [{ id: "f0301", title: "UI approval", single: true, themes: ["ui"], tickets: [{ id: "f0301", title: "UI approval", hash: "h301", why: "waiting", place: "origin/main", idea: { problem: "P", solution: "S" }, design: [], extra: [], guesses: [], reviews: [], links: {} }] }],
      }],
    },
  },
};

function stubVisibleRects(h) {
  const river = h.elOf(".gv-river");
  if (river) river.getBoundingClientRect = () => ({ left: 260, top: 60, right: 1100, bottom: 800, width: 840, height: 740, x: 260, y: 60 });
  const drawer = h.elOf('[data-region="actions-drawer"]');
  if (drawer) drawer.getBoundingClientRect = () => ({ left: 10, top: 60, right: 240, bottom: 800, width: 230, height: 740, x: 10, y: 60 });
  const c1 = h.elOf('.gp-act-card[data-act-item="f0301"]');
  if (c1) c1.getBoundingClientRect = () => ({ left: 10, top: 140, right: 240, bottom: 200, width: 230, height: 60, x: 10, y: 140 });
  const c2 = h.elOf('.gp-act-card[data-act-item="f0302"]');
  if (c2) c2.getBoundingClientRect = () => ({ left: 10, top: 220, right: 240, bottom: 280, width: 230, height: 60, x: 10, y: 220 });
  const t1 = h.elOf('.gp-trib-card[data-col-trib="ui"]');
  if (t1) t1.getBoundingClientRect = () => ({ left: 340, top: 160, right: 620, bottom: 320, width: 280, height: 160, x: 340, y: 160 });
  const t2 = h.elOf('.gp-trib-card[data-col-trib="gate"]');
  if (t2) t2.getBoundingClientRect = () => ({ left: 650, top: 260, right: 930, bottom: 420, width: 280, height: 160, x: 650, y: 260 });
  return { c1, c2 };
}

(async () => {
  // Load with f0302 selected in the sidepane
  const h = H.loadPage({ dir, protocol: "http:", hash: "#/ticket/f0302", live: true, now: NOW_MS, facts });
  await h.flush();
  assert.equal(h.elOf(".gv-sidepane").getAttribute("data-open"), "true", "sidepane opens for f0302");
  assert.equal(h.elOf(".gv-sidepane").getAttribute("data-selected"), "f0302", "sidepane selects f0302");

  const { c1, c2 } = stubVisibleRects(h);

  // Hovering f0301 while f0302 is selected in sidepane -> suppressed (0 paths)
  h.fire("mouseenter", c1);
  await h.flush();
  assert.equal(h.all("svg.gp-overlay-svg path.gp-ov-line").length, 0, "hover connector must be suppressed when a different item (f0302) is selected in sidepane");
  h.fire("mouseleave", c1);
  await h.flush();

  // Hovering f0302 while f0302 is selected in sidepane -> drawn (1 path)
  h.fire("mouseenter", c2);
  await h.flush();
  const samePaths = h.all("svg.gp-overlay-svg path.gp-ov-line");
  assert.equal(samePaths.length, 1, "hover connector draws when hovered action card matches selected sidepane item");
  assert.equal(samePaths[0].getAttribute("data-trib"), "gate");
  h.fire("mouseleave", c2);
  await h.flush();

  // Closing sidepane restores hover connector for f0301
  h.click('[data-gv-act="close-sidepane"]');
  await h.flush();
  assert.equal(h.elOf(".gv-sidepane").getAttribute("data-open"), "false", "sidepane closes");
  const { c1: c1After } = stubVisibleRects(h);
  h.fire("mouseenter", c1After);
  await h.flush();
  assert.equal(h.all("svg.gp-overlay-svg path.gp-ov-line").length, 1, "hover connector draws normally when sidepane is closed");
})();
`
	runNodeScript(t, script, []string{
		"D0862_APP_DIR=" + appDir,
		"D0862_HARNESS_PATH=" + harnessPath,
	})
}

func TestAC4_ExistingOverlayAndGoldERegressionsPreserved(t *testing.T) {
	t.Parallel()
	repoRoot, appDir, harnessPath := d0862Env(t)

	// 1. Verify single-function DOM-measurement boundary and viewport stub geometry.
	script := `
"use strict";
const assert = require("node:assert/strict");
const H = require(process.env.D0862_HARNESS_PATH);
const dir = process.env.D0862_APP_DIR;
const { live } = H.readApp(dir);

const allHits = live.match(/\bfunction\s+measureSvgOverlayLines\s*\(/g) || [];
assert.equal(allHits.length, 1, "live.js must define exactly one measureSvgOverlayLines");
const start = live.indexOf("function measureSvgOverlayLines(");
const brace = live.indexOf("{", start);
let depth = 0, end = -1;
for (let i = brace; i < live.length; i++) {
  if (live[i] === "{") depth++;
  else if (live[i] === "}") { depth--; if (depth === 0) { end = i + 1; break; } }
}
assert.ok(end > brace, "measureSvgOverlayLines braces balanced");
const outside = live.slice(0, start) + live.slice(end);
for (const ban of ["getBoundingClientRect", "offsetHeight", "offsetTop", "clientHeight", "ResizeObserver"]) {
  assert.ok(!outside.includes(ban), "live.js must not use " + ban + " outside measureSvgOverlayLines");
}
for (const ban of ["offsetHeight", "offsetTop", "clientHeight", "ResizeObserver"]) {
  assert.ok(!live.slice(brace, end).includes(ban), "measureSvgOverlayLines must not use " + ban);
}
`
	runNodeScript(t, script, []string{
		"D0862_APP_DIR=" + appDir,
		"D0862_HARNESS_PATH=" + harnessPath,
	})

	// 2. Run app-surfaces.node.js (page) and app-live.node.js against appDir.
	if os.Getenv("D0862_SKIP_TOOLING_SCRIPTS") == "1" {
		return
	}
	for _, args := range [][]string{
		{filepath.Join(repoRoot, "z-nile", "tests", "tooling", "app-surfaces.node.js"), appDir, repoRoot, "page"},
		{filepath.Join(repoRoot, "z-nile", "tests", "tooling", "app-live.node.js"), appDir},
	} {
		cmd := exec.Command("node", args...)
		cmd.Dir = repoRoot
		var out bytes.Buffer
		cmd.Stdout = &out
		cmd.Stderr = &out
		if err := cmd.Run(); err != nil {
			t.Fatalf("regression script %v failed: %v\n%s", args, err, out.String())
		}
	}
}
