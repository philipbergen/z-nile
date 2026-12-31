import test from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import vm from "node:vm";

const appDir = process.env.ZN_APP_DIR
  ? path.resolve(process.env.ZN_APP_DIR)
  : path.resolve(process.cwd(), "app");

const htmlPath = path.join(appDir, "index.html");
const jsPath = path.join(appDir, "live.js");
const page = fs.readFileSync(htmlPath, "utf8");
const code = fs.readFileSync(jsPath, "utf8");

const escLine = /const esc = (s => String\(s == null[^\n]*);\n/.exec(page);
assert.ok(escLine, "index.html must define esc");
const esc = eval(escLine[1]);

const NOW_SEC = 1765000000;

function sampleUnifiedStatsResp() {
  return {
    state: "ok",
    facts: {
      version: 1,
      at: NOW_SEC,
      commit: "abc1234",
      steps: [
        {
          when: "2026-12-05 10:00",
          epoch: NOW_SEC - 3 * 86400,
          ticket_id: "f0010",
          ticket_type: "feature",
          risk: "normal",
          tributary: "ui",
          project: "z-nile",
          stage: "build",
          model: "claude-opus-4-6",
          alias: "heavy",
          cli: "claude",
          worker: "w1",
          rework_kind: "first-pass",
          skills_sha: "aabbccddeeff",
          work_profile: "none",
          landed: true,
          list_usd: 4.5,
          tokens_in: 4000,
          tokens_out: 1500,
          tokens_cached: 6000,
          tokens_total: 11500,
          ai_seconds: 120,
          wall_seconds: 180,
          gate_seconds: 30,
          lines_added: 90,
          lines_removed: 10,
          lines_changed: 100,
          review_rounds: 1,
          findings: 2,
          first_round_findings: 2,
          guesses: 4,
          unchanged_guesses: 3,
          send_backs: 0,
          gate_runs: 1,
          landings: 1,
        },
        {
          when: "2026-12-06 11:00",
          epoch: NOW_SEC - 2 * 86400,
          ticket_id: "f0011",
          ticket_type: "feature",
          risk: "normal",
          tributary: "ui",
          project: "z-nile",
          stage: "review",
          model: "gemini-4-neon-high",
          alias: "medium",
          cli: "agy",
          worker: "w2",
          rework_kind: "review-finding",
          skills_sha: "aabbccddeeff",
          work_profile: "fast",
          landed: true,
          list_usd: 3.0,
          tokens_in: 2000,
          tokens_out: 800,
          tokens_cached: 2000,
          tokens_total: 4800,
          ai_seconds: 60,
          wall_seconds: 90,
          gate_seconds: 400,
          lines_added: 20,
          lines_removed: 5,
          lines_changed: 25,
          review_rounds: 3,
          findings: 6,
          first_round_findings: 4,
          guesses: 2,
          unchanged_guesses: 2,
          send_backs: 2,
          gate_runs: 1,
          landings: 1,
        },
        {
          when: "2026-11-01 09:00",
          epoch: NOW_SEC - 30 * 86400,
          ticket_id: "c0009",
          ticket_type: "chore",
          risk: "easy",
          tributary: "core",
          project: "z-nile",
          stage: "build",
          model: "claude-opus-4-6",
          alias: "heavy",
          cli: "claude",
          worker: "w1",
          rework_kind: "first-pass",
          skills_sha: "aabbccddeeff",
          work_profile: "none",
          landed: true,
          list_usd: 1.0,
          tokens_in: 500,
          tokens_out: 200,
          tokens_cached: 500,
          tokens_total: 1200,
          ai_seconds: 20,
          wall_seconds: 30,
          gate_seconds: 15,
          lines_added: 10,
          lines_removed: 2,
          lines_changed: 12,
          review_rounds: 1,
          findings: 0,
          first_round_findings: 0,
          guesses: 1,
          unchanged_guesses: 1,
          send_backs: 0,
          gate_runs: 1,
          landings: 1,
        },
      ],
      tickets: [
        {
          ticket_id: "f0010",
          ticket_type: "feature",
          risk: "normal",
          tributary: "ui",
          project: "z-nile",
          landed: true,
          idea_to_landed_seconds: 3600,
          stage_seconds: { idea: 300, design: 900, build: 1800, review: 600 },
          owner_wait_seconds: 600,
          worker_wait_seconds: 300,
          review_rounds: 1,
          findings_total: 2,
          findings_round1: 2,
          guesses_total: 4,
          guesses_unchanged: 3,
          send_backs: 0,
        },
        {
          ticket_id: "f0011",
          ticket_type: "feature",
          risk: "normal",
          tributary: "ui",
          project: "z-nile",
          landed: true,
          idea_to_landed_seconds: 10800,
          stage_seconds: { idea: 600, design: 1800, build: 5400, review: 3000 },
          owner_wait_seconds: 3600,
          worker_wait_seconds: 1200,
          review_rounds: 3,
          findings_total: 6,
          findings_round1: 4,
          guesses_total: 2,
          guesses_unchanged: 2,
          send_backs: 2,
        },
      ],
      escapes: {
        after_merge: 1,
        target: 0,
        cells: [
          { made: "design", found: "implementation", count: 2 },
          { made: "implementation", found: "merged", count: 1 },
        ],
      },
      trust_streaks: {
        ready_at: 10,
        approvals: 24,
        changes: 2,
        streaks: [
          { category: "easy", current: 12, longest: 12, ready: true },
          { category: "normal", current: 6, longest: 9, ready: false },
        ],
      },
      leadtime: {
        tickets: 2,
        lead_seconds: 14400,
        median_seconds: 7200,
        active_seconds: 6000,
        human_wait_seconds: 4200,
        worker_wait_seconds: 3000,
        quota_wait_seconds: 1200,
        unavailable: 0,
        bottleneck: "HumanWait",
      },
      bottlenecks: [
        {
          category: "top_wait_stage",
          title: "Top wait / stage bottleneck",
          summary: "HumanWait accounts for 4200s",
          tickets: [
            { ticket_id: "f0011", route: "#/inbox", detail: "HumanWait 3600s" },
            { ticket_id: "f0010", route: "#/ticket/f0010", detail: "HumanWait 600s" },
          ],
        },
        {
          category: "high_rework_slices",
          title: "High-rework slices (> 20%)",
          summary: "tributary:ui at 29.4%",
          tickets: [
            { ticket_id: "f0011", route: "#/ticket/f0011", detail: "review-finding step" },
          ],
        },
        {
          category: "review_loop_friction",
          title: "Review-loop friction",
          summary: "1 ticket with >= 3 rounds",
          tickets: [
            { ticket_id: "f0011", route: "#/ticket/f0011", detail: "3 rounds · 2 send-backs · 6 findings" },
          ],
        },
        {
          category: "gate_slowness",
          title: "Gate slowness",
          summary: "1 ticket above 300s mean gate time",
          tickets: [
            { ticket_id: "f0011", route: "#/ticket/f0011", detail: "400s mean gate time" },
          ],
        },
        {
          category: "model_outliers",
          title: "Model cost / quality outliers",
          summary: "claude-opus-4-6 above 2x median (list price)",
          tickets: [
            { ticket_id: "f0010", route: "#/ticket/f0010", detail: "$4.50 (list price)", list_price: true },
            { ticket_id: "xss01", route: "javascript:alert(1)", detail: "malicious route must fail closed" },
          ],
        },
      ],
    },
    views: [
      {
        name: "cost-by-stage",
        measure: "list_usd",
        divide_by: "landed_line",
        slice: "stage",
        time_bucket: "day",
        range: "all",
      },
    ],
  };
}

function makeFakeEl(tag = "") {
  let html = "";
  const attrs = {};
  return {
    id: "",
    tagName: tag,
    value: "",
    dataset: {},
    className: "",
    textContent: "",
    get innerHTML() { return html; },
    set innerHTML(v) { html = String(v); },
    setAttribute(k, v) { attrs[k] = String(v); },
    getAttribute(k) { return Object.prototype.hasOwnProperty.call(attrs, k) ? attrs[k] : null; },
    closest() { return null; },
    querySelector() { return null; },
    querySelectorAll() { return []; },
  };
}

function makeSandbox(opts = {}) {
  const els = {};
  const fetches = [];
  const docListeners = {};
  let esInstance = null;
  let statsPayload = opts.statsPayload || sampleUnifiedStatsResp();
  let statsEtag = '"etag-v1"';

  const statsSlot = makeFakeEl("div");
  statsSlot.setAttribute("data-view-slot", "stats");
  const planStatsSlot = makeFakeEl("div");
  planStatsSlot.setAttribute("data-slot", "plan.stats");
  planStatsSlot.innerHTML = '<div data-marker="grand-plan-pane">untouched</div>';

  const elOf = (sel) => {
    if (sel === '[data-view-slot="stats"]') return statsSlot;
    if (sel === '[data-slot="plan.stats"]') return planStatsSlot;
    const id = sel.replace(/^#/, "");
    if (!els[id]) {
      els[id] = makeFakeEl("div");
      els[id].id = id;
    }
    return els[id];
  };

  const doc = {
    title: "z-nile app",
    head: { appendChild(e) { if (e.id) els[e.id] = e; } },
    body: { appendChild(e) { if (e.id) els[e.id] = e; } },
    getElementById: (id) => els[id] || null,
    querySelector: (sel) => {
      if (sel === '[data-view-slot="stats"]') return statsSlot;
      if (sel === '[data-slot="plan.stats"]') return planStatsSlot;
      return els[sel] || null;
    },
    querySelectorAll: () => [],
    createElement: (tag) => makeFakeEl(tag),
    addEventListener(type, fn) { (docListeners[type] = docListeners[type] || []).push(fn); },
  };

  const box = {
    location: { protocol: opts.protocol || "http:", hash: opts.hash || "#/stats", href: "http://127.0.0.1:45555/#/stats" },
    history: { replaceState() {} },
    parseRoute() {
      const first = String((box.location.hash || "").replace(/^#\/?/, "").split("/")[0] || "plan");
      return { view: first, kind: first === "stats" ? "stats" : null, id: null };
    },
    applyRoute() {},
    console: { error() {} },
    st: { view: opts.view || "stats", route: { view: opts.view || "stats", kind: opts.view === "stats" ? "stats" : null, id: null } },
    sim: { sel: null },
    NAV: [["plan", "chart", "Grand Plan"], ["stats", "chart", "Stats"]],
    WSTATE: { working: ["c-ok", "spark", "Working"], idle: ["c-trib", "moon", "Idle"], lost: ["c-risky", "alert", "Lost"] },
    esc,
    mono: (s) => '<span class="mono">' + esc(s) + "</span>",
    ic: (n) => '<svg class="' + n + '"/>',
    fmtDur: (ms) => Math.floor(ms / 1000) + " s",
    ptTime: () => "00:00:00",
    pl: (n, w) => n + " " + w + (n === 1 ? "" : "s"),
    $: elOf,
    $$: () => [],
    withFocus: (f) => f(),
    ensurePage() {},
    renderDetail() {},
    updateLive() {},
    renderRail() {},
    queue: () => ({}),
    queueHtml: () => "<aside/>",
    renderWorkers() {},
    renderView() {},
    liveText: () => ["Live", "L"],
    SURFACES: [
      { id: "plan", title: "Grand Plan", route: "#/plan", owner: "f0630" },
      { id: "plan.stats", title: "On-Screen Stats Pane", route: "#/plan", owner: "f0446" },
    ],
    MOCK: { has: () => false, render: () => "", label: () => "", mark: (_, b) => b },
    document: doc,
    setInterval() { return 1; },
    setTimeout(fn) { return 1; },
    clearTimeout() {},
    addEventListener() {},
    fetch(url, init = {}) {
      fetches.push({ url, method: init.method || "GET", headers: init.headers || {}, body: init.body || null });
      if (url === "/api/stats") {
        if (init.headers && init.headers["If-None-Match"] === statsEtag) {
          return Promise.resolve({ status: 304, ok: false, headers: { get: () => statsEtag }, text: () => Promise.resolve("") });
        }
        return Promise.resolve({ status: 200, ok: true, headers: { get: () => statsEtag }, text: () => Promise.resolve(JSON.stringify(statsPayload)) });
      }
      if (url === "/api/stats/views" && init.method === "POST") {
        const body = JSON.parse(init.body || "{}");
        if (body.action === "save" && body.view) {
          statsPayload.views = statsPayload.views.filter(v => v.name !== body.view.name).concat([body.view]);
        } else if (body.action === "delete") {
          statsPayload.views = statsPayload.views.filter(v => v.name !== body.name);
        }
        return Promise.resolve({ status: 200, ok: true, headers: { get: () => "" }, text: () => Promise.resolve(JSON.stringify({ views: statsPayload.views })) });
      }
      return Promise.resolve({ status: 200, ok: true, headers: { get: () => "" }, text: () => Promise.resolve("{}") });
    },
    EventSource: class {
      constructor(url) { this.url = url; this.readyState = 1; esInstance = this; }
      close() { this.readyState = 2; }
    },
  };
  box.globalThis = box;
  vm.createContext(box);
  vm.runInContext(code, box, { filename: "live.js" });

  return {
    box,
    statsSlot,
    planStatsSlot,
    fetches,
    docListeners,
    getES: () => esInstance,
    setStatsResp(next, etag) { statsPayload = next; if (etag) statsEtag = etag; },
    async flush() { for (let i = 0; i < 6; i++) await new Promise(r => setImmediate(r)); },
  };
}

test("AC1: #/stats mounts in data-view-slot=\"stats\" with executive metric summary strip leaving .gv-stats-pane untouched", async () => {
  const sb = makeSandbox({ hash: "#/stats", view: "stats" });
  const R = sb.box.LiveApp.make({
    esc, mono: sb.box.mono, ic: sb.box.ic, WSTATE: sb.box.WSTATE,
    fmtDur: sb.box.fmtDur, ptTime: sb.box.ptTime, pl: sb.box.pl,
  });
  assert.equal(typeof R.stats.fullView, "function", "R.stats.fullView must be exported");

  const html = R.stats.fullView({ resp: sampleUnifiedStatsResp() });
  assert.match(html, /14-day throughput/i, "executive strip must render 14-day throughput");
  assert.match(html, /\b2\b/, "14-day throughput must count only the 2 tickets landed within 14 days");
  assert.match(html, /20%/, "executive strip must display rework rate against the 20% target");
  assert.match(html, /lead-time/i, "executive strip must display median lead-time split");
  assert.match(html, /Human wait/i, "lead-time split must show Human wait");
  assert.match(html, /first-pass/i, "executive strip must display first-pass quality");
  assert.match(html, /list price/i, "AI spend must be labeled as list price");
  assert.match(html, /escapes/i, "executive strip must display escapes");
  assert.match(html, /trust streaks/i, "executive strip must display trust streaks");

  await sb.flush();
  assert.ok(sb.statsSlot.innerHTML.length > 0, "data-view-slot=\"stats\" must be mounted when on #/stats");
  assert.match(sb.statsSlot.innerHTML, /list price/i, "mounted slot must render executive summary");
  assert.equal(sb.planStatsSlot.innerHTML, '<div data-marker="grand-plan-pane">untouched</div>', "Grand Plan .gv-stats-pane must remain untouched");
});

test("AC2: five-category bottleneck drill-down cards link offending tickets directly to f0875 routes", () => {
  const sb = makeSandbox({ hash: "#/stats", view: "stats" });
  const R = sb.box.LiveApp.make({
    esc, mono: sb.box.mono, ic: sb.box.ic, WSTATE: sb.box.WSTATE,
    fmtDur: sb.box.fmtDur, ptTime: sb.box.ptTime, pl: sb.box.pl,
  });
  const categories = [
    "top_wait_stage",
    "high_rework_slices",
    "review_loop_friction",
    "gate_slowness",
    "model_outliers",
  ];
  const html = R.stats.fullView({
    resp: sampleUnifiedStatsResp(),
    openCategories: categories,
  });
  for (const cat of categories) {
    assert.ok(html.includes('data-stv-card="' + cat + '"'), "must render bottleneck card for " + cat);
  }
  assert.ok(html.includes('href="#/inbox"'), "must link HumanWait offending ticket directly to #/inbox from f0875");
  assert.ok(html.includes('href="#/ticket/f0010"'), "must link non-HumanWait offending ticket directly to item detail route from f0875");
  assert.ok(!html.includes('href="javascript:'), "non-hash routes must fail closed and never render as anchor href");
  assert.match(html, /list price/i, "model outlier dollar figures must preserve list price label");

  const emptyResp = sampleUnifiedStatsResp();
  emptyResp.facts.bottlenecks = [];
  const emptyHtml = R.stats.fullView({ resp: emptyResp });
  for (const cat of categories) {
    assert.ok(emptyHtml.includes('data-stv-card="' + cat + '"'), "all 5 category cards must still render cleanly when empty: " + cat);
  }
});

test("AC3: embedded 29x13 explorer reuses stats-views.json, preserves RaftRefusal, uses distinct #stv-* IDs, and refreshes on SSE", async () => {
  const sb = makeSandbox({ hash: "#/stats", view: "stats" });
  const R = sb.box.LiveApp.make({
    esc, mono: sb.box.mono, ic: sb.box.ic, WSTATE: sb.box.WSTATE,
    fmtDur: sb.box.fmtDur, ptTime: sb.box.ptTime, pl: sb.box.pl,
  });
  assert.equal(R.stats.MEASURES.length, 29, "explorer must expose all 29 measures");
  assert.equal(R.stats.SLICES.length, 13, "explorer must expose all 13 slices");

  const html = R.stats.fullView({ resp: sampleUnifiedStatsResp() });
  assert.ok(html.includes('id="stv-measure"'), "full-screen explorer must use distinct #stv-measure ID");
  assert.ok(html.includes('id="stv-slice"'), "full-screen explorer must use distinct #stv-slice ID");
  assert.ok(!html.includes('id="st-measure"'), "full-screen explorer must not collide with .gv-stats-pane #st-measure ID");
  assert.ok(html.includes('data-stv-load="cost-by-stage"'), "explorer must render saved views from stats-views.json");
  assert.ok(html.includes("<svg "), "explorer must render inline SVG chart");

  const raftHtml = R.stats.fullView({
    resp: sampleUnifiedStatsResp(),
    query: { measure: "tokens_total", slice: "raft", divide_by: "none", time_bucket: "day", range: "all" },
  });
  assert.ok(raftHtml.includes("rafts are neither a measure nor a slice (2026-11-21 ruling)"), "must preserve canonical RaftRefusal");

  await sb.flush();
  const initialHtml = sb.statsSlot.innerHTML;
  const es = sb.getES();
  assert.ok(es, "live stats view must subscribe to SSE /api/events");
  es.onmessage({});
  await sb.flush();
  assert.equal(sb.statsSlot.innerHTML, initialHtml, "304 ETag response must not alter or break rendered slot");

  const updated = sampleUnifiedStatsResp();
  updated.facts.escapes.after_merge = 0;
  updated.views.push({ name: "rework-by-trib", measure: "rework_pct", divide_by: "none", slice: "tributary", time_bucket: "day", range: "all" });
  sb.setStatsResp(updated, '"etag-v2"');
  es.onmessage({});
  await sb.flush();
  assert.ok(sb.statsSlot.innerHTML.includes('data-stv-load="rework-by-trib"'), "200 SSE update must redraw full-screen stats view in place");
});
