// f0703 AC1 to AC5: Tributary graph tiers acceptance suite.
// Run: ZN_APP_DIR=<z-nile/app> node --test --test-name-pattern "^AC1:" tributary-tiers.test.mjs
// Reads z-nile/app/index.html and live.js through tests/tooling/app-page-harness.js; never edits the repository.
import test from "node:test";
import assert from "node:assert/strict";
import path from "node:path";
import { createRequire } from "node:module";

const require = createRequire(import.meta.url);
const APP_DIR = process.env.ZN_APP_DIR || path.resolve(process.cwd(), "app");
const H = require(path.join(path.dirname(APP_DIR), "tests", "tooling", "app-page-harness.js"));

const NOW_ISO = "2026-11-18T12:00:00Z";
const NOW_MS = Date.parse(NOW_ISO);
const NOW_S = NOW_MS / 1000;
const ts = iso => Date.parse(iso) / 1000;

const EXPECTED_TIERS = ["past", "current", "blocking", "blocked", "future"];
const FIXED_COL_W = 288; // COL_PAD*2 (32) + BOX_PAD*2 (16) + NODE_W (240)
const NODE_W = 240;
const NODE_H = 104;
const STACK_GAP = 8;
const BOX_HEAD_H = 22;
const BOX_PAD = 8;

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
  since: o.state === "done" ? ts("2026-11-17T09:00:00Z") : undefined,
  ...o,
});

function buildFixture() {
  const units = [
    // Past (done) — two in ui depth 0 (stack vertically), one in ui depth 1, one in engine depth 0
    u("c0010", { tributary: "ui", state: "done" }),
    u("c0011", { tributary: "ui", state: "done" }),
    u("c0012", { tributary: "ui", state: "done", depends_on: ["c0010"] }),
    u("c0013", { tributary: "engine", state: "done" }),

    // Current (active, unblocked, no unlanded dependents, not waiting)
    u("f0020", { tributary: "ui", state: "active", depends_on: ["c0010"] }),
    u("f0021", { tributary: "engine", state: "active", depends_on: ["c0013"] }),

    // Blocking (unlanded, unblocked, waited on by another unlanded unit, not waiting)
    // Two in ui depth 0 (f0030 active + f0031 backlog) -> both blocking, stacked vertically in one box!
    u("f0030", { tributary: "ui", state: "active", depends_on: ["c0010"] }),
    u("f0031", { tributary: "ui", state: "backlog", depends_on: ["c0011"] }),
    // Engine raft R0032 whose member c0033 depends on c0013 and is waited on by f0042 -> R0032 is blocking
    u("R0032", { kind: "raft", tributary: "engine", state: "active", members: ["c0033", "c0034"], depends_on: [] }),
    u("c0033", { tributary: "engine", state: "active", raft: "R0032", depends_on: ["c0013"] }),
    u("c0034", { tributary: "engine", state: "active", raft: "R0032", depends_on: ["c0033"] }),

    // Blocked (unmet effective dep OR waiting on approval)
    // Five nodes in ui/blocked at depth 0 to prove fixed column width never expands!
    u("f0040", { tributary: "ui", state: "backlog", depends_on: ["f0030"] }),
    u("f0041", { tributary: "ui", state: "backlog", depends_on: ["f0031"] }),
    u("f0042", { tributary: "ui", state: "backlog", depends_on: ["c0033"] }), // cross-trib engine(R0032) -> ui
    u("f0043", { tributary: "ui", state: "backlog", depends_on: [] }), // waiting on approval
    u("f0044", { tributary: "ui", state: "active", depends_on: ["f0030"] }), // active AND waiting AND unmet dep -> blocked
    // Engine blocked depth 0 (two nodes) + depth 1
    u("f0045", { tributary: "engine", state: "backlog", depends_on: ["f0031"] }), // cross-trib ui -> engine
    u("f0046", { tributary: "engine", state: "backlog", depends_on: [] }), // waiting on approval
    u("f0047", { tributary: "engine", state: "backlog", depends_on: ["f0045"] }), // depth 1 in engine/blocked
    // UI blocked depth 1
    u("f0048", { tributary: "ui", state: "backlog", depends_on: ["f0040"] }), // depth 1 in ui/blocked
    // Raft whose member awaits approval -> raft is blocked
    u("R0049", { kind: "raft", tributary: "ops", state: "active", members: ["c0050"], depends_on: [] }),
    u("c0050", { tributary: "ops", state: "active", raft: "R0049", depends_on: [] }),

    // Future (backlog, unblocked, not waiting, no unlanded dependents)
    u("f0060", { tributary: "ui", state: "backlog", depends_on: ["c0012"] }),
    u("f0061", { tributary: "engine", state: "backlog", depends_on: [] }),

    // Terminal units (must classify as null)
    u("c0070", { tributary: "ui", state: "closed" }),
    u("c0071", { tributary: "ui", state: "retired" }),
    u("c0072", { tributary: "ui", state: "withdrawn" }),
  ];

  const waiting = ["f0043", "f0044", "f0046", "c0050"];
  const ticket = id => ({
    id,
    title: "Waiting " + id,
    hash: "0123456789abcdef0123456789abcdef",
    why: "needs approval",
    place: "origin/main",
    idea: { problem: "P", solution: "S" },
    design: [],
    extra: [],
    guesses: [],
    reviews: [],
    links: {},
  });

  return {
    "/api/state": { seq: 1, now: NOW_S, workers: [], claims: [] },
    "/api/units": {
      state: "ok",
      facts: { version: 1, at: NOW_S - 10, commit: "abc", sig: "f0703-1", withdrawn_cut: 0, dropped: 0, units },
    },
    "/api/themes": {
      state: "ok",
      facts: {
        version: 1, at: NOW_S - 10, live: true, approvalsScope: "", commit: "abc", dropped: 0,
        themes: [
          { id: "ui", project: "z-nile", title: "UI", purpose: "UI", counts: {}, workers: [], units: [] },
          { id: "engine", project: "z-nile", title: "Engine", purpose: "Engine", counts: {}, workers: [], units: [] },
          { id: "ops", project: "z-nile", title: "Ops", purpose: "Ops", counts: {}, workers: [], units: [] },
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
            rafts: waiting.map(id => ({ id, title: id, single: true, themes: ["ui"], tickets: [ticket(id)] })),
          },
        ],
      },
    },
  };
}

async function mount(facts = buildFixture()) {
  const p = H.loadPage({ dir: APP_DIR, protocol: "http:", hash: "#/plan", live: true, facts });
  p.box.Date = class extends Date {
    constructor(...a) { super(...(a.length ? a : [NOW_MS])); }
    static now() { return NOW_MS; }
  };
  await p.flush();
  p.run("renderView();");
  await p.flush();
  return p;
}

function nestedInteractive(html) {
  const bad = [];
  const isInt = tag => tag === "a" || tag === "button";
  function scan(n, ancestor) {
    if (n.tag && isInt(n.tag)) {
      if (ancestor) bad.push(n.tag + " inside " + ancestor);
      ancestor = n.tag;
    }
    for (const k of n.kids || []) scan(k, ancestor);
  }
  scan(H.parse(html), null);
  return bad;
}

test("AC1: R.plan.TIERS and R.plan.classifyTier enforce exact five-tier precedence past > blocked > blocking > current > future and return null for terminal states", async () => {
  const h = await mount();
  const res = h.json(`(() => {
    const R = LiveApp.make({ esc, mono, ic, WSTATE, fmtDur, ptTime, pl, now: () => ${NOW_MS} });
    const g = R.plan;
    if (!g || !Array.isArray(g.TIERS) || typeof g.classifyTier !== "function") {
      return { missing: true, hasTiers: !!(g && Array.isArray(g.TIERS)), hasClassify: !!(g && typeof g.classifyTier === "function") };
    }
    const idx = new Map();
    const mk = (id, o) => {
      const x = Object.assign({ id, kind: "ticket", state: "backlog", members: [], depends_on: [] }, o);
      idx.set(id, x);
      return x;
    };
    const pastDone = mk("c0001", { state: "done", depends_on: ["c0002"] });
    const activeWaitingBlocking = mk("c0002", { state: "active" });
    const backlogWaitingBlocking = mk("c0003", { state: "backlog" });
    const unblockedBlockingActive = mk("c0004", { state: "active", depends_on: ["c0001"] });
    const unblockedBlockingBacklog = mk("c0005", { state: "backlog", depends_on: ["c0001"] });
    const blockedByDep = mk("c0006", { state: "backlog", depends_on: ["c0004"] });
    const activeCurrent = mk("c0007", { state: "active", depends_on: ["c0001"] });
    const backlogFuture = mk("c0008", { state: "backlog", depends_on: ["c0001"] });
    const raftMemberWait = mk("c0009", { state: "active", raft: "R0010" });
    const raftWaiting = mk("R0010", { kind: "raft", state: "active", members: ["c0009"] });
    const closed = mk("c0011", { state: "closed" });
    const retired = mk("c0012", { state: "retired" });
    const withdrawn = mk("c0013", { state: "withdrawn" });
    const activeSet = new Set(["c0007"]);
    const waitingSet = new Set(["c0002", "c0003", "c0009"]);
    const depsOf = x => x.depends_on || [];
    const depCount = { c0002: 1, c0003: 1, c0004: 1, c0005: 2 };
    const ct = x => g.classifyTier(x, idx, activeSet, waitingSet, depsOf, id => depCount[id] || 0);
    return {
      tiers: g.TIERS,
      pastWinsOverAll: ct(pastDone),
      blockedWaitingBeatsBlockingAndActive: ct(activeWaitingBlocking),
      blockedWaitingBeatsBlockingBacklog: ct(backlogWaitingBlocking),
      blockingActiveBeatsCurrent: ct(unblockedBlockingActive),
      blockingBacklogBeatsFuture: ct(unblockedBlockingBacklog),
      blockedByUnmetDep: ct(blockedByDep),
      currentActive: ct(activeCurrent),
      futureBacklog: ct(backlogFuture),
      raftWithWaitingMemberIsBlocked: ct(raftWaiting),
      closedNull: ct(closed),
      retiredNull: ct(retired),
      withdrawnNull: ct(withdrawn),
    };
  })()`);
  assert.ok(!res.missing, "R.plan.TIERS and R.plan.classifyTier must be exported: " + JSON.stringify(res));
  assert.deepEqual(res.tiers, EXPECTED_TIERS, "R.plan.TIERS must list the five tiers in exact order");
  assert.equal(res.pastWinsOverAll, "past", "done unit is past even with unmet dep");
  assert.equal(res.blockedWaitingBeatsBlockingAndActive, "blocked", "active waiting blocking unit is blocked");
  assert.equal(res.blockedWaitingBeatsBlockingBacklog, "blocked", "backlog waiting blocking unit is blocked");
  assert.equal(res.blockingActiveBeatsCurrent, "blocking", "unblocked active unit waited on by unlanded unit is blocking");
  assert.equal(res.blockingBacklogBeatsFuture, "blocking", "unblocked backlog unit waited on by unlanded unit is blocking");
  assert.equal(res.blockedByUnmetDep, "blocked", "unit depending on unlanded unit is blocked");
  assert.equal(res.currentActive, "current", "unblocked, non-waiting, non-blocking active unit is current");
  assert.equal(res.futureBacklog, "future", "unblocked, non-waiting, non-blocking backlog unit is future");
  assert.equal(res.raftWithWaitingMemberIsBlocked, "blocked", "raft with member in waitingSet is blocked");
  assert.equal(res.closedNull, null, "closed unit classifies as null");
  assert.equal(res.retiredNull, null, "retired unit classifies as null");
  assert.equal(res.withdrawnNull, null, "withdrawn unit classifies as null");

  // End-to-end check on mounted river DOM
  const tierOf = id => h.elOf('.gv-river [data-node-id="' + id + '"]').getAttribute("data-tier");
  assert.equal(tierOf("c0010"), "past");
  assert.equal(tierOf("f0020"), "current");
  assert.equal(tierOf("f0030"), "blocking");
  assert.equal(tierOf("f0031"), "blocking");
  assert.equal(tierOf("R0032"), "blocking");
  assert.equal(tierOf("f0043"), "blocked");
  assert.equal(tierOf("f0044"), "blocked");
  assert.equal(tierOf("R0049"), "blocked");
  assert.equal(tierOf("f0060"), "future");
  assert.equal(h.all('.gv-river [data-node-id="c0070"]').length, 0, "closed unit excluded");
  assert.equal(h.all('.gv-river [data-node-id="c0071"]').length, 0, "retired unit excluded");
  assert.equal(h.all('.gv-river [data-node-id="c0072"]').length, 0, "withdrawn unit excluded");
});

const layoutModeOf = p => p.elOf("[data-layout-mode]")?.getAttribute("data-layout-mode") || "";
const isGrandPlan = p => layoutModeOf(p) === "grand-plan";

test("AC2: every tributary column keeps fixed width 288px regardless of stack size, and filtering preserves upstream blocking tier", async () => {
  const h = await mount();
  const cols = h.all("[data-col-trib]");
  assert.deepEqual(cols.map(c => c.getAttribute("data-col-trib")).sort(), ["engine", "ops", "ui"]);
  if (!isGrandPlan(h)) {
    for (const c of cols) {
      const w = Number(c.getAttribute("data-col-w"));
      assert.equal(w, FIXED_COL_W, "column " + c.getAttribute("data-col-trib") + " has fixed width " + FIXED_COL_W + ", got " + w);
      const cx = Number(c.getAttribute("data-col-x"));
      for (const n of c.querySelectorAll("[data-node-id]")) {
        const nx = Number(n.getAttribute("data-x"));
        assert.ok(nx >= cx && nx + NODE_W <= cx + w, n.getAttribute("data-node-id") + " fits inside fixed column width");
      }
    }
    // ui/blocked/depth 0 has 5 stacked nodes and still stays 288px wide
    const uiBlk0 = h.elOf('[data-depth-box="ui:blocked:0"]');
    assert.ok(uiBlk0, "ui:blocked:0 depth box exists");
    assert.equal(Number(uiBlk0.getAttribute("data-box-count")), 5, "ui:blocked:0 holds all 5 nodes");
    assert.equal(Number(h.elOf('[data-col-trib="ui"]').getAttribute("data-col-w")), FIXED_COL_W, "5 stacked nodes do not widen ui column");
  } else {
    const rawCols = h.elOf("[data-layout-mode]")?.getAttribute("data-grid-cols");
    if (rawCols !== null && rawCols !== undefined) {
      const nCols = Number(rawCols);
      assert.ok(Number.isInteger(nCols) && nCols >= 1 && nCols <= 3, "grand-plan data-grid-cols must be integer 1..3, got " + rawCols);
    }
    const seen = new Set();
    for (const c of cols) {
      const trib = c.getAttribute("data-col-trib");
      for (const n of c.querySelectorAll("[data-node-id]")) {
        const nid = n.getAttribute("data-node-id");
        assert.ok(!seen.has(nid), "duplicate node " + nid + " across columns");
        seen.add(nid);
        assert.equal(n.getAttribute("data-node-trib"), trib, nid + " sits inside its own [data-col-trib] column");
      }
    }
  }

  // Filtering out blocked downstream units must NOT demote upstream blocking unit R0032 (engine) or f0031 (ui)
  h.click('[data-gv-filter="state"][data-value="blocked"]');
  await h.flush();
  assert.equal(h.elOf('.gv-river [data-node-id="R0032"]').getAttribute("data-tier"), "blocking", "R0032 stays blocking when blocked dependents are filtered out");
  assert.equal(h.elOf('.gv-river [data-node-id="f0031"]').getAttribute("data-tier"), "blocking", "f0031 stays blocking when blocked dependents are filtered out");
});

test("AC3: shared tier bands align top-to-bottom (past < current < blocking < blocked < future), same (tier, depth) rows share y across tributaries, and acyclic edges flow downward", async () => {
  const h = await mount();
  if (!isGrandPlan(h)) {
    const bands = h.all(".gv-band[data-band]");
    assert.deepEqual(bands.map(b => b.getAttribute("data-band")), EXPECTED_TIERS, "all 5 shared tier bands render in exact order");
    const parseTop = el => {
      const m = /top:([\d.]+)px/.exec(el.getAttribute("style") || "");
      return m ? Number(m[1]) : NaN;
    };
    for (let i = 1; i < bands.length; i++) {
      assert.ok(parseTop(bands[i]) > parseTop(bands[i - 1]), bands[i].getAttribute("data-band") + " sits below " + bands[i - 1].getAttribute("data-band"));
    }
    assert.ok(bands.every(b => b.getAttribute("data-tier") === b.getAttribute("data-band")), "each .gv-band carries matching data-tier");

    // Cross-tributary alignment: ui and engine boxes at same (tier, depth) start at identical y
    for (const key of ["past:0", "current:0", "blocking:0", "blocked:0", "blocked:1", "future:0"]) {
      const bUi = h.elOf('[data-depth-box="ui:' + key + '"]');
      const bEng = h.elOf('[data-depth-box="engine:' + key + '"]');
      assert.ok(bUi && bEng, "both ui and engine have depth box for " + key);
      const yUi = /top:([\d.]+)px/.exec(bUi.getAttribute("style") || "")?.[1];
      const yEng = /top:([\d.]+)px/.exec(bEng.getAttribute("style") || "")?.[1];
      assert.equal(yUi, yEng, "ui and engine boxes for " + key + " align at identical top y (" + yUi + " vs " + yEng + ")");
    }

    // Every acyclic edge carries data-from-tier / data-to-tier and flows strictly downward (y2 > y1)
    const paths = h.all("svg.gv-edges path[data-from][data-to]");
    assert.ok(paths.length >= 8, "fixture renders >= 8 directed SVG edges");
    for (const p of paths) {
      assert.ok(EXPECTED_TIERS.includes(p.getAttribute("data-from-tier")), "edge has valid data-from-tier");
      assert.ok(EXPECTED_TIERS.includes(p.getAttribute("data-to-tier")), "edge has valid data-to-tier");
      const m = /^M\s+([\d.]+)\s+([\d.]+)\s+C[\s\S]*,\s*([\d.]+)\s+([\d.]+)$/.exec(p.getAttribute("d") || "");
      assert.ok(m, "edge path is cubic bezier");
      if (p.getAttribute("data-cycle-back") !== "true") {
        assert.ok(Number(m[4]) > Number(m[2]), "acyclic edge " + p.getAttribute("data-from") + "->" + p.getAttribute("data-to") + " flows strictly downward");
      }
    }
  } else {
    const represented = new Set([
      ...h.all(".gv-band[data-band]").map(b => b.getAttribute("data-band")),
      ...h.all(".gv-river [data-tier]").map(n => n.getAttribute("data-tier")),
    ]);
    for (const tier of EXPECTED_TIERS) {
      assert.ok(represented.has(tier), "grand-plan represents tier " + tier);
    }
    const nodeIds = new Set(h.all(".gv-river [data-node-id]").map(e => e.getAttribute("data-node-id")));
    for (const p of h.all("svg.gv-edges path[data-from][data-to]")) {
      assert.ok(nodeIds.has(p.getAttribute("data-from")), "edge source exists: " + p.getAttribute("data-from"));
      assert.ok(nodeIds.has(p.getAttribute("data-to")), "edge target exists: " + p.getAttribute("data-to"));
    }
  }

  // Cycle safety
  const cyc = buildFixture();
  cyc["/api/units"].facts.units.push(
    u("c0091", { tributary: "ui", depends_on: ["c0092"] }),
    u("c0092", { tributary: "ui", depends_on: ["c0091"] })
  );
  const hc = await mount(cyc);
  assert.equal(hc.registry.errors.length, 0, "cycle produces zero errors");
  if (!isGrandPlan(hc) || hc.all("svg.gv-edges").length > 0) {
    assert.ok(hc.all('svg.gv-edges path[data-cycle-back="true"]').length >= 1, "cycle back-edge flagged");
  }
});

test("AC4: same-tributary, same-tier, same-depth tickets stack vertically inside exactly one compact .gv-depth-box with zero nested interactive elements and zero DOM measurement", async () => {
  const { live } = H.readApp(APP_DIR);
  for (const ban of ["offsetHeight", "offsetTop", "clientHeight", "ResizeObserver"]) {
    assert.ok(!live.includes(ban), "live.js performs no DOM measurement (" + ban + ")");
  }
  assert.ok(!stripSvgOverlayHelper(live).includes("getBoundingClientRect"), "only measureSvgOverlayLines may call getBoundingClientRect");
  const h = await mount();
  assert.deepEqual(nestedInteractive(h.elOf(".gv-river").innerHTML), [], "river has zero nested interactive elements");

  if (!isGrandPlan(h)) {
    const checkBox = (trib, tier, depth, ids) => {
      const boxes = h.all('[data-depth-box="' + trib + ":" + tier + ":" + depth + '"]');
      assert.equal(boxes.length, 1, "exactly one .gv-depth-box for " + trib + ":" + tier + ":" + depth);
      const box = boxes[0];
      assert.equal(box.getAttribute("data-box-trib"), trib);
      assert.equal(box.getAttribute("data-box-tier"), tier);
      assert.equal(box.getAttribute("data-box-depth"), String(depth));
      assert.equal(Number(box.getAttribute("data-box-count")), ids.length);
      const hm = /height:([\d.]+)px/.exec(box.getAttribute("style") || "");
      const wantH = BOX_HEAD_H + BOX_PAD + ids.length * NODE_H + (ids.length - 1) * STACK_GAP + BOX_PAD;
      assert.equal(Number(hm?.[1]), wantH, trib + ":" + tier + ":" + depth + " box height is compact (" + wantH + "px)");

      const nodes = ids.map(id => h.elOf('.gv-river [data-node-id="' + id + '"]'));
      for (let i = 0; i < nodes.length; i++) {
        assert.equal(nodes[i].getAttribute("data-tier"), tier);
        assert.equal(Number(nodes[i].getAttribute("data-depth")), depth);
        if (i > 0) {
          assert.equal(nodes[i].getAttribute("data-x"), nodes[0].getAttribute("data-x"), ids[i] + " shares x with " + ids[0]);
          assert.equal(
            Number(nodes[i].getAttribute("data-y")) - Number(nodes[i - 1].getAttribute("data-y")),
            NODE_H + STACK_GAP,
            ids[i] + " stacks vertically " + (NODE_H + STACK_GAP) + "px below " + ids[i - 1]
          );
        }
      }
    };

    checkBox("ui", "past", 0, ["c0010", "c0011"]);
    checkBox("ui", "past", 1, ["c0012"]);
    checkBox("ui", "blocking", 0, ["f0030", "f0031"]);
    checkBox("ui", "blocked", 0, ["f0040", "f0041", "f0042", "f0043", "f0044"]);
    checkBox("engine", "blocked", 0, ["f0045", "f0046"]);
  } else {
    const groups = [
      ["ui", "past", ["c0010", "c0011", "c0012"]],
      ["ui", "blocking", ["f0030", "f0031"]],
      ["ui", "blocked", ["f0040", "f0041", "f0042", "f0043", "f0044"]],
      ["engine", "blocked", ["f0045", "f0046"]],
    ];
    for (const [trib, tier, ids] of groups) {
      const col = h.elOf('[data-col-trib="' + trib + '"]');
      assert.ok(col, "column exists for " + trib);
      for (const id of ids) {
        const matches = col.querySelectorAll('[data-node-id="' + id + '"]');
        assert.equal(matches.length, 1, id + " appears once inside [data-col-trib=\"" + trib + "\"]");
        assert.equal(matches[0].getAttribute("data-tier"), tier, id + " has tier " + tier);
      }
    }
  }
});

test("AC5: preserves 4-state filters, data-node-state/data-from-state/data-to-state, parallelCount badge, empty filter state, theme-only CSS tokens, and z-index stacking order", async () => {
  const { page } = H.readApp(APP_DIR);
  const h = await mount();
  const grandPlan = isGrandPlan(h);

  // State filter buttons remain the 4 existing states
  assert.deepEqual(
    h.all('[data-gv-filter="state"]').map(e => e.getAttribute("data-value")),
    ["done", "active", "blocked", "future"]
  );
  // data-node-state and edge data-from-state/data-to-state remain preserved
  assert.equal(h.elOf('.gv-river [data-node-id="f0031"]').getAttribute("data-node-state"), "future");
  assert.equal(h.elOf('.gv-river [data-node-id="f0030"]').getAttribute("data-node-state"), "active");
  if (!grandPlan) {
    const eCross = h.elOf('svg.gv-edges path[data-from="f0031"][data-to="f0041"]');
    assert.equal(eCross.getAttribute("data-from-state"), "future");
    assert.equal(eCross.getAttribute("data-to-state"), "blocked");
    assert.equal(eCross.getAttribute("data-from-tier"), "blocking");
    assert.equal(eCross.getAttribute("data-to-tier"), "blocked");
  }

  // parallelCount badge counts active nodes with no acyclic active dependency:
  // f0020 (dep done), f0021 (dep done), f0030 (dep done), R0032 (dep done), R0049 (dep none) = 5
  // f0044 depends on active f0030 -> excluded from parallelCount!
  assert.equal(Number(h.elOf("[data-parallel-count]").getAttribute("data-parallel-count")), 5, "active node f0044 with active dep f0030 is excluded from parallelCount");

  // Turning off all 4 states renders .gv-empty with zero columns, bands, or depth boxes
  for (const s of ["done", "active", "blocked", "future"]) h.click('[data-gv-filter="state"][data-value="' + s + '"]');
  await h.flush();
  assert.equal(h.all(".gv-empty").length, 1);
  assert.equal(h.all("[data-col-trib]").length, 0);
  assert.equal(h.all(".gv-band").length, 0);
  assert.equal(h.all(".gv-depth-box").length, 0);

  // CSS rules for .gv-depth-box and .gv-depth-h use theme tokens only (no literals, no purple, no opacity/filter)
  const styleText = page.slice(page.indexOf("<style"), page.indexOf("</style>"));
  const COLOUR_LIT = /(?:^|[^&\w/])#(?:[0-9a-fA-F]{8}|[0-9a-fA-F]{6}|[0-9a-fA-F]{3,4})\b|\b(?:rgba?|hsla?|hwb|lab|lch|oklab|oklch|color)\(/;
  const PURPLE_NAME = /\b(?:purple|violet|indigo|magenta|fuchsia|lavender|orchid|plum)\b/i;
  for (const sel of [".gv-depth-box", ".gv-depth-h"]) {
    const m = new RegExp(sel.replace(/\./g, "\\.") + "\\{([^}]*)\\}").exec(styleText);
    if (!grandPlan) {
      assert.ok(m, "index.html defines CSS rule for " + sel);
    } else if (!m) {
      continue;
    }
    assert.ok(!COLOUR_LIT.test(m[1]), sel + " contains no literal color");
    assert.ok(!PURPLE_NAME.test(m[1]), sel + " contains no purple name");
    assert.ok(!/\bopacity\s*:|\bfilter\s*:/.test(m[1]), sel + " uses no opacity/filter dimming");
  }
  const zOf = sel => {
    const m = new RegExp("(?:^|[\\n}])\\s*" + sel.replace(/\./g, "\\.") + "\\{([^}]*)\\}").exec(styleText);
    if (!m) return null;
    const zm = /z-index:(\d+)/.exec(m[1]);
    return zm ? Number(zm[1]) : 0;
  };
  if (!grandPlan) {
    assert.equal(zOf(".gv-cols"), 0, ".gv-cols has no trapping z-index");
    assert.equal(zOf(".gv-col"), 0, ".gv-col has no trapping z-index");
    assert.ok(zOf(".gv-band") <= zOf(".gv-depth-box"), ".gv-band <= .gv-depth-box");
    assert.ok(zOf(".gv-depth-box") < zOf(".gv-edges"), ".gv-depth-box < .gv-edges");
    assert.ok(zOf(".gv-edges") < zOf(".gv-node"), ".gv-edges < .gv-node");
    assert.ok(zOf(".gv-node") < zOf(".gv-col-h"), ".gv-node < .gv-col-h");
  } else {
    const pairs = [
      [".gv-band", ".gv-depth-box", "<="],
      [".gv-depth-box", ".gv-edges", "<"],
      [".gv-edges", ".gv-node", "<"],
      [".gv-node", ".gv-col-h", "<"],
    ];
    for (const [a, b, op] of pairs) {
      const za = zOf(a), zb = zOf(b);
      if (za !== null && zb !== null) {
        if (op === "<=") assert.ok(za <= zb, a + " <= " + b);
        else assert.ok(za < zb, a + " < " + b);
      }
    }
  }
});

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
