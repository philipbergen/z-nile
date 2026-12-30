package f0757_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func f0757Env(t *testing.T) (appDir, harnessPath string) {
	t.Helper()
	top := os.Getenv("F0757_REPO_ROOT")
	if top == "" {
		topOut, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
		if err != nil {
			t.Fatalf("git rev-parse --show-toplevel: %v", err)
		}
		top = strings.TrimSpace(string(topOut))
	}
	appDir = os.Getenv("F0757_APP_DIR")
	if appDir == "" {
		appDir = filepath.Join(top, "z-nile", "app")
	}
	harnessPath = os.Getenv("F0757_HARNESS_PATH")
	if harnessPath == "" {
		harnessPath = filepath.Join(top, "z-nile", "tests", "tooling", "app-page-harness.js")
	}
	if _, err := os.Stat(filepath.Join(appDir, "index.html")); err != nil {
		t.Fatalf("missing app index.html: %v", err)
	}
	if _, err := os.Stat(harnessPath); err != nil {
		t.Fatalf("missing app-page-harness.js: %v", err)
	}
	return appDir, harnessPath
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

func TestAC1_ActionsDrawerFiltersBadgesAndMeasureBoundary(t *testing.T) {
	t.Parallel()
	appDir, harnessPath := f0757Env(t)
	script := `
"use strict";
const assert = require("node:assert/strict");
const H = require(process.env.F0757_HARNESS_PATH);
const dir = process.env.F0757_APP_DIR;

const NOW_MS = Date.parse("2026-12-27T12:00:00Z");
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
      version: 1, at: NOW_S, commit: "abc", sig: "ad-ac1", withdrawn_cut: 0, dropped: 0,
      units: [
        u("f0101", { tributary: "ui", project: "z-nile", state: "backlog", since: NOW_S - 100 }),
        u("f0102", { tributary: "gate", project: "z-nile", state: "active", raft: "R0901", since: NOW_S - 60 }),
        u("R0901", { kind: "raft", tributary: "gate", project: "z-nile", state: "active", members: ["f0102"], since: NOW_S - 60 }),
        u("f0103", { tributary: "engine", project: "pickman", state: "backlog", since: NOW_S - 200 }),
        u("f0104", { tributary: "ops", project: "z-nile", state: "backlog", since: NOW_S - 300 }),
      ],
    },
  },
  "/api/themes": { state: "ok", facts: { version: 1, at: NOW_S, live: true, approvalsScope: "", commit: "abc", dropped: 0, themes: [] } },
  "/api/approvals": {
    state: "ok",
    facts: {
      version: 2, at: NOW_S, run: "", scope: "",
      projects: ["z-nile", "pickman"],
      questions: [
        { id: "f0103", title: "Engine question", project: "pickman", tributary: "engine", source: "questions.md", sha256: "qsha1", answered: false, sections: [] },
      ],
      themes: [
        {
          id: "ui", project: "z-nile", title: "UI", purpose: "UI",
          rafts: [
            {
              id: "f0101", title: "UI approval item", single: true, themes: ["ui"],
              tickets: [{ id: "f0101", title: "UI approval item", hash: "h101", why: "needs approval", place: "origin/main", idea: { problem: "P", solution: "S" }, design: [], extra: [], guesses: [], reviews: [], links: {} }],
            },
          ],
        },
        {
          id: "gate", project: "z-nile", title: "Gate", purpose: "Gate",
          rafts: [
            {
              id: "R0901", title: "Staged gate raft", single: true, themes: ["gate"],
              staged: { state: "staged", ready: true, gate: "affected", main: "aaa111", tree: "bbb222", when: "2026-12-27T11:50:00Z", why: "merge rehearsal passed" },
              tickets: [{ id: "f0102", title: "Gate staged ticket", hash: "h102", why: "final approval", place: "R0901", idea: { problem: "P", solution: "S" }, design: [], extra: [], guesses: [], reviews: [], links: {} }],
            },
            {
              id: "R0902", title: "Unstaged raft", single: true, themes: ["gate"],
              staged: { state: "unstaged", ready: false, why: "not staged yet" },
              tickets: [],
            },
          ],
        },
      ],
    },
  },
};

function stripSingleFunction(src, fnName) {
  const sig = "function " + fnName + "(";
  const start = src.indexOf(sig);
  assert.ok(start >= 0, "live.js must define isolated SVG overlay helper " + fnName + "()");
  const brace = src.indexOf("{", start);
  assert.ok(brace >= 0, fnName + " must have function body");
  let depth = 0;
  let end = -1;
  for (let i = brace; i < src.length; i++) {
    if (src[i] === "{") depth++;
    else if (src[i] === "}") {
      depth--;
      if (depth === 0) { end = i + 1; break; }
    }
  }
  assert.ok(end > brace, fnName + " body must be balanced");
  return { inside: src.slice(brace, end), outside: src.slice(0, start) + src.slice(end) };
}

(async () => {
  const { live } = H.readApp(dir);
  const { inside, outside } = stripSingleFunction(live, "updateActionsOverlay");
  for (const ban of ["getBoundingClientRect", "offsetHeight", "offsetTop", "clientHeight", "ResizeObserver"]) {
    assert.ok(!outside.includes(ban), "live.js must not use " + ban + " outside updateActionsOverlay()");
  }
  for (const ban of ["offsetHeight", "offsetTop", "clientHeight", "ResizeObserver"]) {
    assert.ok(!inside.includes(ban), "updateActionsOverlay() must not use " + ban);
  }

  const h = H.loadPage({ dir, protocol: "http:", hash: "#/plan", live: true, now: NOW_MS, facts });
  await h.flush();

  const drawer = h.elOf('[data-region="actions-drawer"]');
  assert.ok(drawer, "left actions drawer [data-region=\"actions-drawer\"] mounts");
  const initialOpen = drawer.getAttribute("data-open");
  assert.ok(initialOpen === "true" || initialOpen === "false", "drawer exposes data-open boolean");
  if (initialOpen !== "true") {
    h.click('[data-gv-act="toggle-actions"]');
    await h.flush();
    assert.equal(h.elOf('[data-region="actions-drawer"]').getAttribute("data-open"), "true", "toggle-actions opens drawer");
  }

  // Right docked Approval Outbox remains mounted
  assert.ok(h.elOf('[data-region="outbox"]'), "docked right .gv-outbox remains mounted");
  assert.ok(h.elOf('[data-outbox-group="questions"]'), "outbox questions group remains mounted");
  assert.ok(h.elOf('[data-outbox-group="blocking"]'), "outbox blocking group remains mounted");

  // Cards: 2 approvals (f0101, f0102) + 1 question (f0103) + 1 real staged landing (R0901); unstaged R0902 omitted
  const allCards = h.all('[data-region="actions-drawer"] .gp-act-card');
  const kinds = allCards.map(c => c.getAttribute("data-kind"));
  assert.ok(kinds.includes("approval"), "drawer lists approval rows");
  assert.ok(kinds.includes("question"), "drawer lists question rows");
  assert.ok(kinds.includes("landing"), "drawer lists real staged.md landing rows");
  assert.ok(!allCards.some(c => (c.getAttribute("data-act-item") || "") === "R0902"), "unstaged raft R0902 must not emit a landing row");

  const badge = h.elOf("[data-act-total]");
  assert.ok(badge && Number(badge.textContent.trim()) === allCards.length, "action total badge matches drawer card count");

  // Filter pills
  for (const kind of ["approval", "question", "landing", "all"]) {
    h.click('[data-gv-act="act-filter"][data-act-filter="' + kind + '"]');
    await h.flush();
    const visible = h.all('[data-region="actions-drawer"] .gp-act-card');
    assert.ok(visible.length >= 1, "filter " + kind + " renders matching rows");
    if (kind !== "all") {
      assert.ok(visible.every(c => c.getAttribute("data-kind") === kind), "filter " + kind + " shows only " + kind + " rows");
    }
  }

  // Per-tributary "N act" badges
  const uiBadge = h.all('[data-col-trib="ui"] .gp-trib-act-badge')[0];
  assert.ok(uiBadge && uiBadge.textContent.includes("1 act"), "ui card shows 1 act badge");
  const gateBadge = h.all('[data-col-trib="gate"] .gp-trib-act-badge')[0];
  assert.ok(gateBadge && gateBadge.textContent.includes("2 act"), "gate card shows 2 act badge (approval + landing)");
  assert.equal(h.all('[data-col-trib="ops"] .gp-trib-act-badge').length, 0, "ops card with zero actions omits act badge");

  // Collapse and re-open drawer
  h.click('[data-gv-act="close-actions"]');
  await h.flush();
  assert.equal(h.elOf('[data-region="actions-drawer"]').getAttribute("data-open"), "false", "close-actions collapses drawer");
  const toggleBtn = h.elOf('[data-gv-act="toggle-actions"]');
  assert.ok(toggleBtn && toggleBtn.getAttribute("aria-expanded") === "false", "toggle-actions syncs aria-expanded=false");
})();
`
	runNodeScript(t, script, []string{
		"F0757_APP_DIR=" + appDir,
		"F0757_HARNESS_PATH=" + harnessPath,
	})
}

func TestAC2_OwnerActionsAndReadOnlyIsolation(t *testing.T) {
	t.Parallel()
	appDir, harnessPath := f0757Env(t)
	script := `
"use strict";
const assert = require("node:assert/strict");
const H = require(process.env.F0757_HARNESS_PATH);
const dir = process.env.F0757_APP_DIR;

const NOW_MS = Date.parse("2026-12-27T12:00:00Z");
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
      version: 1, at: NOW_S, commit: "abc", sig: "ad-ac2", withdrawn_cut: 0, dropped: 0,
      units: [
        u("f0201", { tributary: "ui", project: "z-nile", state: "backlog", since: NOW_S - 100 }),
        u("f0202", { tributary: "gate", project: "z-nile", state: "active", raft: "R0910", since: NOW_S - 50 }),
        u("R0910", { kind: "raft", tributary: "gate", project: "z-nile", state: "active", members: ["f0202"], since: NOW_S - 50 }),
      ],
    },
  },
  "/api/themes": { state: "ok", facts: { version: 1, at: NOW_S, live: true, approvalsScope: "", commit: "abc", dropped: 0, themes: [] } },
  "/api/approvals": {
    state: "ok",
    facts: {
      version: 2, at: NOW_S, run: "", scope: "",
      projects: ["z-nile"],
      questions: [
        { id: "f0203", title: "Open question", project: "z-nile", tributary: "ui", source: "questions.md", sha256: "qsha2", answered: false, sections: [] },
      ],
      themes: [
        {
          id: "ui", project: "z-nile", title: "UI", purpose: "UI",
          rafts: [
            {
              id: "f0201", title: "Approve UI", single: true, themes: ["ui"],
              tickets: [{ id: "f0201", title: "Approve UI", hash: "hash201", why: "waiting", place: "origin/main", idea: { problem: "P", solution: "S" }, design: [], extra: [], guesses: [], reviews: [], links: {} }],
            },
          ],
        },
        {
          id: "gate", project: "z-nile", title: "Gate", purpose: "Gate",
          rafts: [
            {
              id: "R0910", title: "Staged gate", single: true, themes: ["gate"],
              staged: { state: "staged", ready: true, gate: "affected", main: "aaa", tree: "bbb", when: "2026-12-27T11:55:00Z", why: "ready to land" },
              tickets: [{ id: "f0202", title: "Final gate ticket", hash: "hash202", why: "final approval", place: "R0910", idea: { problem: "P", solution: "S" }, design: [], extra: [], guesses: [], reviews: [], links: {} }],
            },
          ],
        },
      ],
    },
  },
};

(async () => {
  const { live } = H.readApp(dir);
  for (const ban of ["localStorage", "sessionStorage", "cookie"]) {
    assert.ok(!new RegExp("\\b" + ban + "\\b").test(live), "live.js must not reference " + ban);
  }

  // Read-only mode: zero [data-owner-act] buttons inside actions drawer
  const ro = H.loadPage({ dir, protocol: "http:", hash: "#/plan", live: true, now: NOW_MS, facts });
  await ro.flush();
  assert.equal(ro.all('[data-region="actions-drawer"] [data-owner-act]').length, 0, "read-only drawer renders zero owner action buttons");

  // Owner mode: wrap history.replaceState and fetch before running live.js (matches f0482/app-owner-ui.node.js)
  const vm = require("node:vm");
  const tok = "deadbeef0123456789abcdef01234567";
  const replaced = [];
  const posts = [];
  const ow = H.loadPage({ dir, protocol: "http:", hash: "#/plan#t=" + tok, live: false, now: NOW_MS, facts });
  const origReplace = ow.box.history.replaceState;
  ow.box.history.replaceState = function (s, t, url) {
    replaced.push(String(url));
    return origReplace.call(this, s, t, url);
  };
  ow.box.fetch = function (url, init) {
    const method = ((init && init.method) || "GET").toUpperCase();
    ow.registry.fetches.push({ url, init: init || {} });
    if (method === "POST") {
      let body = null;
      try { body = JSON.parse(init && init.body ? init.body : "null"); } catch { body = init && init.body; }
      posts.push({ url, headers: (init && init.headers) || {}, body });
      const rep = JSON.stringify({ ok: true, id: body && body.id, hash: body && body.hash, applied: true });
      return Promise.resolve({ ok: true, status: 200, headers: { get: () => "application/json" }, text: () => Promise.resolve(rep), json: () => Promise.resolve(JSON.parse(rep)) });
    }
    if (!Object.prototype.hasOwnProperty.call(facts, url)) return new Promise(() => {});
    const body = JSON.stringify(facts[url]);
    return Promise.resolve({ ok: true, status: 200, headers: { get: () => "application/json" }, text: () => Promise.resolve(body), json: () => Promise.resolve(facts[url]) });
  };
  vm.runInContext(live, ow.box, { filename: "live.js" });
  await ow.flush();
  assert.ok(!String(ow.box.location.hash || "").includes(tok) && replaced.length > 0, "owner token stripped synchronously via history.replaceState");
  const getWithTok = ow.registry.fetches.some(f => (!f.init.method || f.init.method === "GET") && f.init.headers && f.init.headers["X-Zn-Token"] && f.url !== "/api/setup");
  assert.ok(!getWithTok, "GET requests must never send X-Zn-Token");

  const approveBtn = ow.all('[data-region="actions-drawer"] .gp-act-card[data-kind="approval"] [data-owner-act="approve"][data-owner-id="f0201"]')[0];
  assert.ok(approveBtn, "owner mode drawer approval card renders 1-click approve button");
  const landBtn = ow.all('[data-region="actions-drawer"] .gp-act-card[data-kind="landing"] [data-owner-act="approve"][data-owner-id="f0202"]')[0];
  assert.ok(landBtn, "owner mode drawer staged-ready landing card renders Approve & land button");
  const qBtn = ow.all('[data-region="actions-drawer"] .gp-act-card[data-kind="question"] [data-owner-act="question-open"][data-owner-id="f0203"]')[0];
  assert.ok(qBtn, "owner mode drawer question card renders Answer button");

  // Trigger 1-click approve from drawer card
  ow.click(approveBtn);
  await ow.flush();
  const post = posts.find(p => p.url === "/api/approve");
  assert.ok(post, "drawer approve button fires POST /api/approve");
  assert.equal(post.headers["X-Zn-Token"], tok, "POST /api/approve sends X-Zn-Token");
  assert.deepEqual(post.body, { id: "f0201", hash: "hash201" }, "POST /api/approve sends exact { id, hash }");
})();
`
	runNodeScript(t, script, []string{
		"F0757_APP_DIR=" + appDir,
		"F0757_HARNESS_PATH=" + harnessPath,
	})
}

func TestAC3_HoverBusToggleAnd18pxCorner45Overlay(t *testing.T) {
	t.Parallel()
	appDir, harnessPath := f0757Env(t)
	script := `
"use strict";
const assert = require("node:assert/strict");
const H = require(process.env.F0757_HARNESS_PATH);
const dir = process.env.F0757_APP_DIR;

const NOW_MS = Date.parse("2026-12-27T12:00:00Z");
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
      version: 1, at: NOW_S, commit: "abc", sig: "ad-ac3", withdrawn_cut: 0, dropped: 0,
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
      version: 2, at: NOW_S, run: "", scope: "",
      projects: ["z-nile"],
      questions: [
        { id: "f0302", title: "Gate question", project: "z-nile", tributary: "gate", source: "questions.md", sha256: "qsha3", answered: false, sections: [] },
      ],
      themes: [
        {
          id: "ui", project: "z-nile", title: "UI", purpose: "UI",
          rafts: [{ id: "f0301", title: "UI approval", single: true, themes: ["ui"], tickets: [{ id: "f0301", title: "UI approval", hash: "h301", why: "waiting", place: "origin/main", idea: { problem: "P", solution: "S" }, design: [], extra: [], guesses: [], reviews: [], links: {} }] }],
        },
      ],
    },
  },
};

function stubRects(h) {
  const river = h.elOf(".gv-river");
  if (river) river.getBoundingClientRect = () => ({ left: 260, top: 60, right: 1100, bottom: 800, width: 840, height: 740, x: 260, y: 60 });
  const c1 = h.elOf('.gp-act-card[data-trib="ui"]');
  if (c1) c1.getBoundingClientRect = () => ({ left: 10, top: 140, right: 240, bottom: 200, width: 230, height: 60, x: 10, y: 140 });
  const c2 = h.elOf('.gp-act-card[data-trib="gate"]');
  if (c2) c2.getBoundingClientRect = () => ({ left: 10, top: 220, right: 240, bottom: 280, width: 230, height: 60, x: 10, y: 220 });
  const t1 = h.elOf('.gp-trib-card[data-col-trib="ui"]');
  if (t1) t1.getBoundingClientRect = () => ({ left: 340, top: 160, right: 620, bottom: 320, width: 280, height: 160, x: 340, y: 160 });
  const t2 = h.elOf('.gp-trib-card[data-col-trib="gate"]');
  if (t2) t2.getBoundingClientRect = () => ({ left: 650, top: 260, right: 930, bottom: 420, width: 280, height: 160, x: 650, y: 260 });
  return { c1, c2, t1, t2 };
}

(async () => {
  const h = H.loadPage({ dir, protocol: "http:", hash: "#/plan", live: true, now: NOW_MS, facts });
  await h.flush();
  const drawer = h.all('[data-region="actions-drawer"]')[0];
  assert.ok(drawer, "actions drawer [data-region=\"actions-drawer\"] mounts");
  if (drawer.getAttribute("data-open") !== "true") {
    h.click('[data-gv-act="toggle-actions"]');
    await h.flush();
  }
  const { c1 } = stubRects(h);

  const svg = h.all("svg.gp-overlay-svg")[0];
  assert.ok(svg, "viewport overlay SVG mounts");
  const linesBtn = h.all('[data-gv-act="gp-lines-toggle"]')[0];
  assert.ok(linesBtn, "Lines: Hover/Bus toggle mounts");
  assert.equal(linesBtn.textContent.trim(), "Lines: Hover", "default toggle label is Lines: Hover");
  assert.equal(svg.getAttribute("data-lines-mode"), "hover", "default overlay mode is hover");
  assert.equal(h.all("svg.gp-overlay-svg path.gp-ov-line").length, 0, "hover mode renders zero lines when idle");

  // Hover one left drawer card -> single path with 18px 45-degree stub into target top-left corner
  h.fire("mouseenter", c1);
  await h.flush();
  const hoverPaths = h.all("svg.gp-overlay-svg path.gp-ov-line");
  assert.equal(hoverPaths.length, 1, "hovering one card draws exactly one connector path");
  assert.equal(hoverPaths[0].getAttribute("data-trib"), "ui", "connector targets hovered card tributary");
  assert.equal(hoverPaths[0].getAttribute("d"), "M240,170 L322,142 L340,160", "connector uses exact 18px 45-degree stub entering top-left corner");

  h.fire("mouseleave", c1);
  await h.flush();
  assert.equal(h.all("svg.gp-overlay-svg path.gp-ov-line").length, 0, "mouseleave clears hover connector");

  // Toggle to Lines: Bus -> connects all visible left drawer cards; zero right-sidebar dep lines
  h.click(linesBtn);
  await h.flush();
  stubRects(h);
  h.resize({});
  await h.flush();
  const linesBtnAfter = h.all('[data-gv-act="gp-lines-toggle"]')[0];
  assert.ok(linesBtnAfter && linesBtnAfter.textContent.trim() === "Lines: Bus", "toggle switches label to Lines: Bus");
  assert.equal(h.all("svg.gp-overlay-svg")[0].getAttribute("data-lines-mode"), "bus", "overlay mode switches to bus");
  const busPaths = h.all("svg.gp-overlay-svg path.gp-ov-line");
  assert.equal(busPaths.length, 2, "bus mode draws one connector per visible left drawer card");
  assert.ok(busPaths.every(p => p.getAttribute("data-kind") === "approval" || p.getAttribute("data-kind") === "question" || p.getAttribute("data-kind") === "landing"), "no right-sidebar connector lines emitted");

  // Collapsing drawer removes all overlay paths even in bus mode
  h.click('[data-gv-act="close-actions"]');
  await h.flush();
  assert.equal(h.all("svg.gp-overlay-svg path.gp-ov-line").length, 0, "collapsed drawer draws zero connector lines");
})();
`
	runNodeScript(t, script, []string{
		"F0757_APP_DIR=" + appDir,
		"F0757_HARNESS_PATH=" + harnessPath,
	})
}

func TestAC4_GoldETokensContrastZeroPurpleAndCleanRenders(t *testing.T) {
	t.Parallel()
	appDir, harnessPath := f0757Env(t)
	script := `
"use strict";
const assert = require("node:assert/strict");
const vm = require("node:vm");
const H = require(process.env.F0757_HARNESS_PATH);
const dir = process.env.F0757_APP_DIR;

const lum = h => {
  const c = [1, 3, 5].map(i => parseInt(h.slice(i, i + 2), 16) / 255).map(v => (v <= 0.03928 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4)));
  return 0.2126 * c[0] + 0.7152 * c[1] + 0.0722 * c[2];
};
const ratio = (a, b) => { const x = lum(a), y = lum(b); return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05); };
const tokensOf = page => {
  const out = {};
  for (const [k, re] of [["light", /:root\{([^}]*)\}/], ["dark", /\[data-theme="dark"\]\{([^}]*)\}/]]) {
    const m = re.exec(page);
    out[k] = {};
    if (m) for (const tok of m[1].matchAll(/(--[a-z0-9-]+):\s*(#[0-9a-fA-F]*)\b/g)) out[k][tok[1]] = tok[2].trim().toLowerCase();
  }
  return out;
};
const rulesOf = css => Array.from(css.matchAll(/([^{}]+)\{([^{}]*)\}/g)).map(m => [m[1].trim().split(",").map(s => s.trim()), m[2]]);
const COLOUR_LIT = /(?:^|[^&\w/])#(?:[0-9a-fA-F]{8}|[0-9a-fA-F]{6}|[0-9a-fA-F]{3,4})\b|\b(?:rgba?|hsla?|hwb|lab|lch|oklab|oklch|color)\(/;
const PURPLE_NAME = /\b(?:purple|violet|indigo|magenta|fuchsia|lavender|orchid|plum)\b/i;

function nestedInteractive(html) {
  const hits = [];
  const stack = [];
  for (const m of html.matchAll(/<\/?([a-zA-Z0-9-]+)\b[^>]*>/g)) {
    const tag = m[1].toLowerCase();
    const isClose = m[0].startsWith("</");
    const isSelf = m[0].endsWith("/>");
    if (tag !== "a" && tag !== "button") continue;
    if (isClose) {
      if (stack.length && stack[stack.length - 1] === tag) stack.pop();
      continue;
    }
    if (stack.length > 0) hits.push(stack[stack.length - 1] + ">" + tag);
    if (!isSelf) stack.push(tag);
  }
  return hits;
}

(async () => {
  const { page } = H.readApp(dir);
  const T = tokensOf(page);
  const styleText = page.slice(page.indexOf("<style"), page.indexOf("</style>"));
  const gpRules = rulesOf(styleText).filter(([s]) => s.some(x => /\.gp-(?:actions|act|overlay|ov-line|trib-act-badge)/.test(x)));
  assert.ok(gpRules.length >= 6, "index.html defines .gp-actions/.gp-act/.gp-overlay/.gp-ov-line/.gp-trib-act-badge CSS rules");
  for (const [s, d] of gpRules) {
    assert.ok(!COLOUR_LIT.test(d), s.join(",") + " must not contain literal colors");
    assert.ok(!PURPLE_NAME.test(d), s.join(",") + " must not name purple");
    assert.ok(!/\bopacity\s*:|\bfilter\s*:/.test(d), s.join(",") + " must not use opacity/filter dimming");
  }

  // Check exported GV_RULES include WCAG-verified pairs in both themes
  const NOW_MS = Date.parse("2026-12-27T12:00:00Z");
  const NOW_S = NOW_MS / 1000;
  const emptyFacts = {
    "/api/state": { seq: 1, now: NOW_S, workers: [], claims: [] },
    "/api/units": { state: "ok", facts: { version: 1, at: NOW_S, commit: "abc", sig: "ad-ac4", withdrawn_cut: 0, dropped: 0, units: [] } },
    "/api/themes": { state: "ok", facts: { version: 1, at: NOW_S, live: true, approvalsScope: "", commit: "abc", dropped: 0, themes: [] } },
    "/api/approvals": { state: "ok", facts: { version: 2, at: NOW_S, run: "", scope: "", questions: [], projects: [], themes: [] } },
  };
  const h = H.loadPage({ dir, protocol: "http:", hash: "#/plan", live: true, now: NOW_MS, facts: emptyFacts });
  await h.flush();
  assert.equal(h.registry.errors.length, 0, "http: loads without errors");
  const gvRules = vm.runInContext("LiveApp.GV_RULES", h.box);
  assert.ok(Array.isArray(gvRules) && gvRules.length >= 10, "LiveApp.GV_RULES present");
  for (const r of gvRules) {
    const min = r.min || 4.5;
    for (const theme of ["light", "dark"]) {
      const fg = T[theme][r.color], bg = T[theme][r.bg];
      assert.ok(fg && bg, theme + " defines " + r.color + " and " + r.bg);
      const c = ratio(fg, bg);
      assert.ok(c >= min, theme + " " + r.sel + " contrast " + c.toFixed(2) + " < " + min);
    }
  }

  // Drawer markup has zero nested interactive elements
  const drawer = h.all('[data-region="actions-drawer"]')[0];
  if (drawer) {
    assert.deepEqual(nestedInteractive(drawer.innerHTML), [], "actions drawer has zero nested interactive elements");
  }

  // Clean file:// load
  const f = H.loadPage({ dir, protocol: "file:", hash: "#/plan", now: NOW_MS });
  await f.flush();
  assert.equal(f.registry.errors.length, 0, "file:// loads without errors");
})();
`
	runNodeScript(t, script, []string{
		"F0757_APP_DIR=" + appDir,
		"F0757_HARNESS_PATH=" + harnessPath,
	})
}
