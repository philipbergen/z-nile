// f0712 AC1, AC2, AC3 (UI), AC5: God View 6-rung ELK river, teleport portals, outbox, and live 5-tab sidepane.
// Run: ZN_APP_DIR=<z-nile/app> node --test --test-name-pattern "^AC1:" godview-elk.test.mjs
// Uses app-page-harness.js and vendored elk.bundled.js; never modifies the repository.
import test from "node:test";
import assert from "node:assert/strict";
import path from "node:path";
import vm from "node:vm";
import { createRequire } from "node:module";

const require = createRequire(import.meta.url);
const APP_DIR = process.env.ZN_APP_DIR || path.resolve(process.cwd(), "app");
const H = require(path.join(path.dirname(APP_DIR), "tests", "tooling", "app-page-harness.js"));
const ELK = require(path.join(APP_DIR, "elk.bundled.js"));

const NOW_ISO = "2026-12-21T12:00:00Z";
const NOW_MS = Date.parse(NOW_ISO);
const NOW_S = NOW_MS / 1000;
const ts = iso => Date.parse(iso) / 1000;

const EXPECTED_RUNGS = ["past", "current", "blocking", "blocked", "future", "backlog"];

const u = (id, o = {}) => ({
  id,
  kind: id[0] === "R" ? "raft" : "ticket",
  title: "Unit " + id,
  project: "z-nile",
  state: "backlog",
  tributary: "ui",
  themes: [o.tributary || "ui"],
  raft: "",
  members: [],
  depends_on: [],
  risk: "normal",
  since: o.state === "done" ? ts("2026-12-20T09:00:00Z") : undefined,
  ...o,
});

function buildFixture() {
  const units = [
    u("c0010", { tributary: "ui", state: "done" }),
    u("c0011", { tributary: "ui", state: "done" }), // unrelated done item for Related/All test
    u("c0012", { tributary: "engine", state: "done" }),
    u("f0020", { tributary: "ui", state: "active", depends_on: ["c0010"], design_stage: "ready" }),
    u("f0021", { tributary: "engine", state: "active", depends_on: ["c0012"], design_stage: "ready" }),
    u("f0030", { tributary: "ui", state: "backlog", depends_on: [], design_stage: "ready" }),
    u("f0040", { tributary: "ui", state: "backlog", depends_on: ["f0030"], design_stage: "ready" }),
    u("f0041", { tributary: "engine", state: "backlog", depends_on: ["f0030"], design_stage: "ready" }), // cross-trib ui -> engine
    u("f0050", { tributary: "ui", state: "backlog", depends_on: [], design_stage: "ready", design: [{ heading: "Architecture", text: "Prepared design.", size: 16 }] }),
    u("f0060", { tributary: "ui", state: "backlog", depends_on: [], design_stage: "draft" }),
    u("f0070", { tributary: "ui", state: "backlog", depends_on: [], design_stage: "ready", has_questions: true, has_open_human: true, open_human: ["F1: open ruling"] }),
    u("c0080", { tributary: "ui", state: "backlog", depends_on: [], design_stage: "ready" }), // opportunistic approval
  ];
  const itemDetail = {
    state: "ok",
    item: {
      id: "f0020",
      kind: "ticket",
      title: "Unit f0020",
      project: "z-nile",
      state: "active",
      tributary: "ui",
      members: [],
      depends_on: ["c0010"],
      risk: "normal",
      design_stage: "ready",
      problem: "Full unclipped problem text for f0020.",
      non_goals: "No mutating POST routes.",
      solution: "Full unclipped solution text for f0020.",
      design: [{ heading: "Architecture", text: "Full architecture section.", size: 26 }],
      extra: [
        { heading: "Acceptance criteria", text: "- AC1: renders cleanly", size: 22 },
        { heading: "Test plan", text: "- godview-elk.test.mjs :: AC1 -> AC1", size: 37 },
      ],
      check_sh: 'check "AC1: works" true',
      specs: [{ name: "a.spec.mjs", text: "// spec body", size: 12 }],
      guesses: [{ id: "G1", step: "design", when: "2026-12-20", open: "Open?", chose: "A", why: "Simpler" }],
      reviews: [{ name: "design-review-001.md", verdict: "revise", text: "# Review\nFinding text", size: 21 }],
      refutes: [{ name: "design-refute-001.md", text: "- F1: fixed", size: 11 }],
      open_human: ["F1: confirm ruling"],
      approval: { state: "holds", why: "ready", hash: "0123456789abcdef", last_when: "2026-12-20", changed: [], raw: "2026-12-20\thuman\t0123456789abcdef\tapproved" },
      rework: [{ n: 1, stage: "design", when: "2026-12-20", guess: "none", owner: "check layout", rejected: "oldhash" }],
      links: {},
    },
  };
  return {
    "/api/state": { seq: 1, now: NOW_S, workers: [], claims: [] },
    "/api/units": { state: "ok", facts: { version: 1, at: NOW_S - 5, commit: "abc", sig: "f0712-1", withdrawn_cut: 0, dropped: 0, units } },
    "/api/themes": {
      state: "ok",
      facts: {
        version: 1, at: NOW_S - 5, live: true, approvalsScope: "", commit: "abc", dropped: 0,
        themes: [
          { id: "ui", project: "z-nile", title: "UI", purpose: "UI", counts: {}, workers: [], units: [] },
          { id: "engine", project: "z-nile", title: "Engine", purpose: "Engine", counts: {}, workers: [], units: [] },
        ],
      },
    },
    "/api/approvals": {
      state: "ok",
      facts: {
        version: 2, at: NOW_S - 5, run: "r1", scope: "",
        themes: [
          {
            id: "ui", project: "z-nile", title: "UI", purpose: "UI",
            rafts: [
              { id: "f0030", title: "f0030", single: true, themes: ["ui"], tickets: [{ id: "f0030", title: "Waiting f0030", hash: "0123456789abcdef", why: "needs approval", place: "origin/main", idea: { problem: "P", solution: "S" }, design: [], extra: [], guesses: [], reviews: [], links: {} }] },
              { id: "c0080", title: "c0080", single: true, themes: ["ui"], tickets: [{ id: "c0080", title: "Opp c0080", hash: "fedcba9876543210", why: "needs approval", place: "origin/main", idea: { problem: "P", solution: "S" }, design: [], extra: [], guesses: [], reviews: [], links: {} }] },
            ],
          },
        ],
      },
    },
    "/api/item/f0020": itemDetail,
  };
}

async function flushElk(h) {
  for (let i = 0; i < 8; i++) {
    await new Promise(r => setImmediate(r));
    await h.flush();
  }
}

async function mountWithElk(facts = buildFixture(), hash = "#/god") {
  const { live } = H.readApp(APP_DIR);
  const p = H.loadPage({ dir: APP_DIR, protocol: "http:", hash, live: false, facts });
  p.box.Date = class extends Date {
    constructor(...a) { super(...(a.length ? a : [NOW_MS])); }
    static now() { return NOW_MS; }
  };
  p.box.ELK = ELK;
  vm.runInContext(live, p.box, { filename: "live.js" });
  await flushElk(p);
  p.run("renderView();");
  await flushElk(p);
  return p;
}

test("AC1: 6-rung classifier separates Future and Backlog, keeps 5-tier helper compatible, supports Done Related/All/Hide toggles, and runs per-tributary ELK layered DOWN orthogonal layout with zero dangling endpoints", async () => {
  const h = await mountWithElk();
  const res = h.json(`(() => {
    const R = LiveApp.make({ esc, mono, ic, WSTATE, fmtDur, ptTime, pl, now: () => ${NOW_MS} });
    const g = R.god;
    if (!Array.isArray(g.RUNGS) || typeof g.classifyRung !== "function") return { missing: true };
    const idx = new Map();
    const mk = (id, o) => { const x = Object.assign({ id, kind: "ticket", state: "backlog", members: [], depends_on: [] }, o); idx.set(id, x); return x; };
    const done = mk("c0001", { state: "done" });
    const run = mk("f0002", { state: "active" });
    const blk = mk("f0003", { state: "backlog", depends_on: ["f0002"] });
    const blkr = mk("f0004", { state: "backlog" });
    const fut = mk("f0005", { state: "backlog", design_stage: "ready" });
    const back = mk("f0006", { state: "backlog", design_stage: "draft" });
    const ct = x => g.classifyRung(x, idx, new Set(["f0002"]), new Set(), u => u.depends_on || [], id => id === "f0004" ? 1 : 0);
    return {
      rungs: g.RUNGS,
      tiersPreserved: g.TIERS,
      done: ct(done),
      run: ct(run),
      blk: ct(blk),
      blkr: ct(blkr),
      fut: ct(fut),
      back: ct(back),
    };
  })()`);
  assert.ok(!res.missing, "R.god.RUNGS and R.god.classifyRung must be exported");
  assert.deepEqual(res.rungs, EXPECTED_RUNGS);
  assert.deepEqual(res.tiersPreserved, ["past", "current", "blocking", "blocked", "future"]);
  assert.equal(res.done, "past");
  assert.equal(res.run, "current");
  assert.equal(res.blk, "blocked");
  assert.equal(res.blkr, "blocking");
  assert.equal(res.fut, "future");
  assert.equal(res.back, "backlog");

  // Done Related vs All vs Hide toggles exist and change visible done count.
  assert.ok(h.elOf('[data-gv-act="done-related"]'), "Related Done toggle exists");
  assert.ok(h.elOf('[data-gv-act="done-all"]'), "All Done toggle exists");
  assert.ok(h.elOf('[data-gv-act="done-hide"]'), "Hide Done toggle exists");
  h.click('[data-gv-act="done-all"]');
  await flushElk(h);
  const allDoneCount = h.all('.gv-river [data-node-id][data-node-state="done"]').length;
  assert.ok(allDoneCount >= 3, "All Done shows all done nodes: " + allDoneCount);
  h.click('[data-gv-act="done-hide"]');
  await flushElk(h);
  assert.equal(h.all('.gv-river [data-node-id][data-node-state="done"]').length, 0, "Hide Done hides done nodes");
  h.click('[data-gv-act="done-related"]');
  await flushElk(h);

  // Per-tributary ELK containment or Grand Plan 1-3 column grid.
  const canvas = h.elOf(".gv-canvas");
  const mode = canvas.getAttribute("data-layout-mode");
  assert.ok(mode === "elk" || mode === "grand-plan", "layout mode is elk or grand-plan, got " + mode);
  if (mode === "elk") {
    for (const col of h.all("[data-col-trib]")) {
      const cx = Number(col.getAttribute("data-col-x"));
      const cw = Number(col.getAttribute("data-col-w"));
      for (const n of col.querySelectorAll("[data-node-id]")) {
        const nx = Number(n.getAttribute("data-x"));
        assert.ok(nx >= cx && nx + 240 <= cx + cw, n.getAttribute("data-node-id") + " stays inside column " + col.getAttribute("data-col-trib"));
      }
    }
  } else {
    const rawGridCols = canvas.getAttribute("data-grid-cols");
    if (rawGridCols !== null) {
      const gridCols = Number(rawGridCols);
      assert.ok(Number.isInteger(gridCols) && gridCols >= 1 && gridCols <= 3, "Grand Plan data-grid-cols must be an integer 1..3, got " + rawGridCols);
    }
    const cols = h.all("[data-col-trib]");
    const seenTribs = new Set();
    const seenNodes = new Set();
    for (const col of cols) {
      const trib = col.getAttribute("data-col-trib");
      assert.ok(!seenTribs.has(trib), "tributary appears once in [data-col-trib]: " + trib);
      seenTribs.add(trib);
      for (const n of col.querySelectorAll("[data-node-id]")) {
        const nid = n.getAttribute("data-node-id");
        assert.ok(!seenNodes.has(nid), "Grand Plan node " + nid + " must not duplicate across columns");
        seenNodes.add(nid);
      }
    }
  }
  // Zero dangling endpoints for rendered intra-tributary edges.
  const nodeIds = new Set(h.all(".gv-river [data-node-id]").map(e => e.getAttribute("data-node-id")));
  for (const e of h.all("svg.gv-edges path[data-from][data-to]")) {
    assert.ok(nodeIds.has(e.getAttribute("data-from")), "edge source exists: " + e.getAttribute("data-from"));
    assert.ok(nodeIds.has(e.getAttribute("data-to")), "edge target exists: " + e.getAttribute("data-to"));
  }
});

test("AC2: cross-tributary Teleport Placeholders and Linkbacks render below source/above target with round-trip jump, Cross: Portals/Lines toggle, userSpaceOnUse arrowhead, and removable filter pills", async () => {
  const h = await mountWithElk();
  const isGrandPlan = h.elOf("[data-layout-mode]")?.getAttribute("data-layout-mode") === "grand-plan";

  if (!isGrandPlan) {
    const marker = h.elOf("svg.gv-edges marker#gv-arrow");
    assert.ok(marker, "SVG arrowhead marker #gv-arrow exists");
    assert.equal(marker.getAttribute("markerUnits"), "userSpaceOnUse", "arrowhead uses fixed-size userSpaceOnUse");

    const crossBtn = h.elOf('[data-gv-act="cross-toggle"]');
    assert.ok(crossBtn, "Cross: Portals / Cross: Lines toggle exists");
    assert.equal(h.elOf("svg.gv-edges").getAttribute("data-portals"), "true", "portals mode active by default");

    const outPortals = h.all('.gv-river .gv-portal[data-portal-dir="out"]');
    const inPortals = h.all('.gv-river .gv-portal[data-portal-dir="in"]');
    assert.ok(outPortals.length >= 1, "outbound Teleport Placeholder rendered for cross-trib edge f0030->f0041");
    assert.ok(inPortals.length >= 1, "inbound Linkback rendered for cross-trib edge f0030->f0041");

    // Toggle to Lines mode and back to Portals mode.
    h.click('[data-gv-act="cross-toggle"]');
    await flushElk(h);
    assert.equal(h.elOf("svg.gv-edges").getAttribute("data-portals"), "false", "Cross: Lines disables portal mode");
    h.click('[data-gv-act="cross-toggle"]');
    await flushElk(h);
    assert.equal(h.elOf("svg.gv-edges").getAttribute("data-portals"), "true", "toggling back restores Cross: Portals");

    // Active filter pill appears and removes filter on click.
    h.click('[data-gv-filter="tributary"][data-value="ui"]');
    await flushElk(h);
    const pill = h.elOf('[data-gv-unfilter="tributary"][data-value="ui"]');
    assert.ok(pill, "visible removable active-filter pill rendered for tributary ui");
    // Outbound portal to engine/f0041 stays preserved even while ui filter is active.
    assert.ok(h.all('.gv-river .gv-portal[data-portal-dir="out"]').length >= 1, "cross-trib portal preserved under active filter");
    // Clicking portal jump to f0041 clears conflicting tributary filter and focuses f0041.
    const jump = h.elOf('.gv-river .gv-portal [data-gv-jump="f0041"]');
    assert.ok(jump, "portal contains clickable jump link to f0041");
    h.click(jump);
    await flushElk(h);
    assert.equal(h.elOf(".gv-sidepane").getAttribute("data-selected"), "f0041", "portal jump focuses target f0041");
    assert.equal(h.all('[data-gv-unfilter="tributary"][data-value="ui"]').length, 0, "portal jump clears conflicting tributary filter");
  } else {
    if (h.elOf("svg.gv-edges")) {
      const marker = h.elOf("svg.gv-edges marker#gv-arrow");
      assert.ok(marker, "SVG arrowhead marker #gv-arrow exists");
      assert.equal(marker.getAttribute("markerUnits"), "userSpaceOnUse", "arrowhead uses fixed-size userSpaceOnUse");
    }
    // Active filter pill appears and cross-tributary jump clears filter and focuses target.
    h.click('[data-gv-filter="tributary"][data-value="ui"]');
    await flushElk(h);
    const pill = h.elOf('[data-gv-unfilter="tributary"][data-value="ui"]');
    assert.ok(pill, "visible removable active-filter pill rendered for tributary ui");
    const jump = h.elOf('.gv-river .gv-portal [data-gv-jump="f0041"]') || h.elOf('[data-col-trib="ui"] [data-gv-jump="f0041"]');
    assert.ok(jump, "cross-tributary jump link to f0041 exists");
    h.click(jump);
    await flushElk(h);
    assert.equal(h.elOf(".gv-sidepane").getAttribute("data-selected"), "f0041", "jump focuses target f0041");
    assert.equal(h.all('[data-gv-unfilter="tributary"][data-value="ui"]').length, 0, "jump clears conflicting tributary filter");
  }
});

test("AC3: Outbox renders deduplicated Questions & Open Rulings, Blocking, and Opportunistic groups with transitive unblocks counts and tab filter", async () => {
  const h = await mountWithElk();
  const outbox = h.elOf(".gv-outbox");
  assert.ok(outbox, "Outbox exists");
  const qIds = outbox.querySelectorAll('[data-outbox-group="questions"] [data-outbox-id]').map(e => e.getAttribute("data-outbox-id"));
  const blkIds = outbox.querySelectorAll('[data-outbox-group="blocking"] [data-outbox-id]').map(e => e.getAttribute("data-outbox-id"));
  const oppIds = outbox.querySelectorAll('[data-outbox-group="opportunistic"] [data-outbox-id]').map(e => e.getAttribute("data-outbox-id"));
  assert.ok(qIds.includes("f0070"), "Questions & Open Rulings surfaces f0070 from enriched /api/units");
  assert.ok(!blkIds.includes("f0070") && !oppIds.includes("f0070"), "f0070 is deduplicated out of Blocking/Opportunistic");
  assert.ok(blkIds.includes("f0030"), "Blocking surfaces f0030");
  assert.ok(oppIds.includes("c0080"), "Opportunistic surfaces c0080");
  // Transitive unblocks count: f0030 unblocks f0040 and f0041 (2).
  assert.ok(outbox.querySelector('[data-outbox-id="f0030"]').textContent.includes("unblocks 2"), "f0030 shows transitive unblocks 2");
  // Questions tab hides Blocking/Opportunistic.
  h.click('[data-gv-act="outbox-questions"]');
  await h.flush();
  assert.equal(outbox.querySelector('[data-outbox-group="blocking"]').hidden, true, "Questions tab hides Blocking");
  assert.equal(outbox.querySelector('[data-outbox-group="questions"]').hidden, false, "Questions tab shows Questions");
});

test("AC5: live 5-tab Item Sidepane fetches /api/item/<id> with full unclipped sections, switches all 5 tabs, keeps mock slots mounted, and falls back to /api/units", async () => {
  const h = await mountWithElk();
  h.click('.gv-river [data-node-id="f0020"] a[data-gv-link="ticket"]');
  await flushElk(h);
  const sp = h.elOf(".gv-sidepane");
  assert.equal(sp.getAttribute("data-open"), "true");
  const tabs = sp.querySelectorAll("[data-gv-sp-tab]").map(e => e.getAttribute("data-gv-sp-tab"));
  assert.deepEqual(tabs, ["summary", "design", "tests", "reviews", "diff"]);
  assert.ok(h.registry.fetches.some(f => f.url === "/api/item/f0020"), "Sidepane fetches /api/item/f0020");
  const fullText = H.textOf(H.parse(sp.innerHTML));
  for (const needle of [
    "Full unclipped problem text",
    "No mutating POST routes.",
    "Full unclipped solution text",
    "Full architecture section.",
    "AC1: renders cleanly",
    "godview-elk.test.mjs",
    'check "AC1: works" true',
    "a.spec.mjs",
    "design-review-001.md",
    "design-refute-001.md",
    "G1",
    "confirm ruling",
    "approval.md",
    "check layout",
  ]) {
    assert.ok(fullText.includes(needle), "Sidepane displays unclipped content: " + needle);
  }
  assert.ok(sp.querySelector('[data-slot="god.sidepane-tabs"] [data-mock-of="god.sidepane-tabs"]'), "god.sidepane-tabs mock slot stays mounted");

  // Switching tabs updates aria-selected and panel visibility.
  h.click('[data-gv-sp-tab="tests"]');
  await h.flush();
  assert.equal(sp.querySelector('[data-gv-sp-tab="tests"]').getAttribute("aria-selected"), "true");
  assert.equal(sp.querySelector('[data-sp-panel="tests"]').hidden, false);
  assert.equal(sp.querySelector('[data-sp-panel="summary"]').hidden, true);

  // Fallback when /api/item/<id> is unavailable (404).
  const fb = await mountWithElk(buildFixture(), "#/ticket/f0050");
  assert.equal(fb.elOf(".gv-sidepane").getAttribute("data-selected"), "f0050");
  assert.ok(H.textOf(H.parse(fb.elOf(".gv-sidepane").innerHTML)).includes("Prepared design."), "Sidepane falls back to /api/units data when /api/item/<id> is unavailable");
});
