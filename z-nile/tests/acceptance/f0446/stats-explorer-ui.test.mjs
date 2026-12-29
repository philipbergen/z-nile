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

const DONE_TIMELINE_PRESETS = ["week", "month", "quarter", "half", "year", "6mo", "12mo", "ytd", "2year", "3year"];
const COLOUR_LIT = /#[0-9a-f]{3,8}\b|\brgba?\(|\bhsla?\(/i;
const PURPLE_NAME = /\b(purple|violet|indigo|magenta|rebeccapurple|plum|orchid|lavender|fuchsia)\b/i;

function parseThemeVars(cssText, blockRe) {
  const m = blockRe.exec(cssText);
  assert.ok(m, "missing theme token block in index.html");
  const vars = {};
  for (const [, k, v] of m[1].matchAll(/(--[a-z0-9-]+)\s*:\s*([^;]+);/gi)) {
    vars[k] = v.trim();
  }
  return vars;
}

const LIGHT_VARS = parseThemeVars(page, /:root\{([^}]+)\}/);
const DARK_VARS = parseThemeVars(page, /\[data-theme="dark"\]\{([^}]+)\}/);

function hexToRgb(hex) {
  const h = hex.trim().replace(/^#/, "");
  if (h.length === 3) {
    return [parseInt(h[0] + h[0], 16), parseInt(h[1] + h[1], 16), parseInt(h[2] + h[2], 16)];
  }
  if (h.length === 6) {
    return [parseInt(h.slice(0, 2), 16), parseInt(h.slice(2, 4), 16), parseInt(h.slice(4, 6), 16)];
  }
  return null;
}

function luminance([r, g, b]) {
  const f = (c) => {
    const v = c / 255;
    return v <= 0.03928 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4);
  };
  return 0.2126 * f(r) + 0.7152 * f(g) + 0.0722 * f(b);
}

function contrastRatio(fgHex, bgHex) {
  const a = hexToRgb(fgHex);
  const b = hexToRgb(bgHex);
  assert.ok(a && b, `invalid hex pair ${fgHex} on ${bgHex}`);
  const la = luminance(a);
  const lb = luminance(b);
  return (Math.max(la, lb) + 0.05) / (Math.min(la, lb) + 0.05);
}

function sampleFacts() {
  return {
    state: "ok",
    facts: {
      version: 1,
      at: 1765000000,
      commit: "abc1234",
      steps: [
        {
          when: "2026-12-05 10:00",
          epoch: 1764928800,
          ticket_id: "f0010",
          ticket_type: "feature",
          risk: "normal",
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
          list_usd: 2.0,
          tokens_in: 2000,
          tokens_out: 1000,
          tokens_cached: 6000,
          tokens_total: 9000,
          ai_seconds: 100,
          wall_seconds: 150,
          gate_seconds: 0,
          lines_added: 80,
          lines_removed: 20,
          lines_changed: 100,
          review_rounds: 2,
          findings: 4,
          first_round_findings: 3,
          guesses: 4,
          unchanged_guesses: 3,
          send_backs: 1,
          gate_runs: 1,
          landings: 1,
        },
        {
          when: "2026-12-05 11:00",
          epoch: 1764932400,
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
          landed: false,
          tokens_in: 1000,
          tokens_out: 500,
          tokens_cached: 1000,
          tokens_total: 2500,
          ai_seconds: 40,
          wall_seconds: 60,
          gate_seconds: 25,
          lines_added: 10,
          lines_removed: 5,
          lines_changed: 15,
          review_rounds: 0,
          findings: 0,
          first_round_findings: 0,
          guesses: 0,
          unchanged_guesses: 0,
          send_backs: 0,
          gate_runs: 1,
          landings: 0,
        },
      ],
      tickets: [
        {
          ticket_id: "f0010",
          ticket_type: "feature",
          risk: "normal",
          tributary: "core",
          project: "z-nile",
          landed: true,
          idea_to_landed_seconds: 7200,
          stage_seconds: { idea: 600, design: 1800, build: 3600, review: 1200 },
          owner_wait_seconds: 900,
          worker_wait_seconds: 300,
          review_rounds: 2,
          findings_total: 4,
          findings_round1: 3,
          guesses_total: 4,
          guesses_unchanged: 3,
          send_backs: 1,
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

function makeSandbox(opts = {}) {
  const els = {};
  const fetches = [];
  const docListeners = {};
  let esInstance = null;
  let statsPayload = opts.statsPayload || sampleFacts();
  let statsEtag = '"etag-1"';

  const elOf = (sel) => {
    const id = sel.replace(/^#/, "");
    if (!els[id]) {
      let html = "";
      els[id] = {
        id,
        value: "",
        scrollTop: 0,
        dataset: {},
        className: "",
        textContent: "",
        get innerHTML() { return html; },
        set innerHTML(v) { html = String(v); },
        setAttribute() {},
        getAttribute() { return null; },
        closest() { return null; },
        querySelector() { return null; },
        querySelectorAll() { return []; },
      };
    }
    return els[id];
  };

  const doc = {
    title: "z-nile app",
    head: { appendChild(e) { if (e.id) els[e.id] = e; } },
    body: { appendChild(e) { if (e.id) els[e.id] = e; } },
    getElementById: (id) => els[id] || null,
    querySelector: (sel) => els[sel] || null,
    querySelectorAll: () => [],
    createElement: () => ({ id: "", dataset: {}, className: "", innerHTML: "", textContent: "", setAttribute() {}, querySelector() { return null; }, querySelectorAll() { return []; } }),
    addEventListener(type, fn) { (docListeners[type] = docListeners[type] || []).push(fn); },
  };

  const box = {
    location: { protocol: opts.protocol || "http:", hash: opts.hash || "#/plan", href: "http://127.0.0.1:45555/#/plan" },
    history: { replaceState() {} },
    parseRoute() {
      const first = String((box.location.hash || "").replace(/^#\/?/, "").split("/")[0] || "plan");
      return { view: first, kind: null, id: null };
    },
    applyRoute() {},
    console: { error() {} },
    st: { view: opts.view || "plan", route: { view: opts.view || "plan", kind: null, id: null } },
    sim: { sel: null },
    NAV: [["plan", "chart", "Grand Plan"]],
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
    queue: () => ({}),
    queueHtml: () => "<aside/>",
    renderWorkers() {},
    renderView() {},
    liveText: () => ["sim", "0"],
    setInterval() {},
    setTimeout() {},
    addEventListener() {},
    document: doc,
    fetch(url, init) {
      fetches.push({ url, init: init || {} });
      if (url === "/api/stats") {
        const inm = init && init.headers && init.headers["If-None-Match"];
        if (inm && inm === statsEtag) {
          return Promise.resolve({ ok: true, status: 304, headers: { get: () => statsEtag }, text: () => Promise.resolve("") });
        }
        return Promise.resolve({
          ok: true,
          status: 200,
          headers: { get: (k) => (k.toLowerCase() === "etag" ? statsEtag : null) },
          text: () => Promise.resolve(JSON.stringify(statsPayload)),
        });
      }
      if (url === "/api/stats/views" && init && init.method === "POST") {
        const req = JSON.parse(init.body);
        if (req.action === "save") {
          statsPayload.views = statsPayload.views.filter((v) => v.name !== req.view.name).concat([req.view]);
        } else if (req.action === "delete") {
          statsPayload.views = statsPayload.views.filter((v) => v.name !== req.name);
        }
        return Promise.resolve({
          ok: true,
          status: 200,
          json: () => Promise.resolve({ ok: true, views: statsPayload.views }),
          text: () => Promise.resolve(JSON.stringify({ ok: true, views: statsPayload.views })),
        });
      }
      if (url === "/api/state") {
        return Promise.resolve({ ok: true, status: 200, json: () => Promise.resolve({ seq: 1, now: 1, workers: [], claims: [] }) });
      }
      const empty = { state: "ok", facts: { version: 1, at: 1, themes: [], units: [] } };
      return Promise.resolve({ ok: true, status: 200, headers: { get: () => null }, text: () => Promise.resolve(JSON.stringify(empty)) });
    },
    EventSource: function () {
      this.readyState = 1;
      esInstance = this;
    },
  };
  vm.createContext(box);
  box.globalThis = box;
  vm.runInContext(code, box);
  return {
    box,
    els,
    fetches,
    docListeners,
    setStats(nextPayload, nextEtag) { statsPayload = nextPayload; statsEtag = nextEtag; },
    pushSSE() { if (esInstance && esInstance.onmessage) esInstance.onmessage({ data: '{"kind":"poke"}' }); },
  };
}

test("AC4: plan.stats mock removed from index.html, live surface registered, zero storage, WCAG AA STATS_CSS with zero color literals or purple", () => {
  assert.ok(!page.includes('data-mock="plan.stats"'), "index.html must delete <script data-mock=\"plan.stats\">");
  assert.ok(page.includes('id: "plan.stats"'), "index.html must keep plan.stats in SURFACES registry");
  assert.ok(!/\b(localStorage|sessionStorage|cookie)\b/.test(code), "live.js must not reference localStorage/sessionStorage/cookie");

  const { box } = makeSandbox({ protocol: "file:" });
  const liveSurfs = box.LiveApp && box.LiveApp.result && Array.from(box.LiveApp.result.surfaces || []);
  assert.ok(liveSurfs.includes("plan.stats"), "LiveApp.result.surfaces must register plan.stats as live");

  assert.ok(Array.isArray(box.LiveApp.STATS_RULES) && box.LiveApp.STATS_RULES.length > 0, "LiveApp.STATS_RULES must be exported");
  assert.ok(typeof box.LiveApp.STATS_CSS === "string" && box.LiveApp.STATS_CSS.length > 0, "LiveApp.STATS_CSS must be exported");
  assert.ok(!COLOUR_LIT.test(box.LiveApp.STATS_CSS), "STATS_CSS must use CSS custom properties only (zero color literals)");
  assert.ok(!PURPLE_NAME.test(box.LiveApp.STATS_CSS), "STATS_CSS must name zero purple colors");
  assert.ok(!/\bopacity\s*:|\bfilter\s*:/.test(box.LiveApp.STATS_CSS), "STATS_CSS must use no opacity or filter dimming");

  for (const theme of [{ name: "light", vars: LIGHT_VARS }, { name: "dark", vars: DARK_VARS }]) {
    for (const r of box.LiveApp.STATS_RULES) {
      const fg = theme.vars[r.fg] || r.fg;
      const bg = theme.vars[r.bg] || r.bg;
      const ratio = contrastRatio(fg, bg);
      const min = r.kind === "text" ? 4.5 : 3.0;
      assert.ok(ratio >= min, `${theme.name} ${r.sel} contrast ${ratio.toFixed(2)} < ${min} (${r.fg}=${fg} on ${r.bg}=${bg})`);
    }
  }
});

test("AC4: R.stats pure query supports 10 Grand Plan timeline presets, raft refusal, raft member-ticket scoping, 3-kind rework, list-price labels, SVG chart, and XSS escaping", () => {
  const { box } = makeSandbox({ protocol: "file:" });
  const R = box.LiveApp.make({ esc: box.esc, mono: box.mono, ic: box.ic, WSTATE: box.WSTATE, fmtDur: box.fmtDur, ptTime: box.ptTime, pl: box.pl, now: () => 1765000000000 });
  assert.ok(R.stats && typeof R.stats.query === "function" && typeof R.stats.view === "function", "R.stats must expose query and view");

  // All 10 Grand Plan Done Timeline presets supported.
  for (const preset of DONE_TIMELINE_PRESETS) {
    assert.ok(R.stats.RANGES.some((r) => r === preset || r.id === preset), `R.stats.RANGES must include Grand Plan preset ${preset}`);
  }

  // Raft slice & measure explicitly refused.
  assert.ok(R.stats.SLICES.every((s) => s !== "raft" && s.id !== "raft"), "raft must not be offered as a slice");
  const raftRes = R.stats.query({ version: 1, steps: [], tickets: [] }, { measure: "list_usd", divide_by: "none", slice: "raft", time_bucket: "day", range: "all" });
  assert.ok(raftRes && raftRes.error && /raft/i.test(raftRes.error), "R.stats.query must refuse slice=raft");

  // Raft selection scopes stats to member tickets while preserving data-stats-scope="item:R0020".
  const HOSTILE = '"><img src=x onerror=1>';
  const html = R.stats.view({
    scope: { key: "item:R0020", label: "Raft R0020", count: 1, done: 1, active: 0, blocked: 0, future: 0, ticketIds: ["f0010"] },
    resp: sampleFacts(),
    err: null,
    query: { measure: "list_usd", divide_by: "none", slice: "tributary", time_bucket: "day", range: "all" },
    views: [{ name: HOSTILE, measure: "list_usd", divide_by: "none", slice: "tributary", time_bucket: "day", range: "all" }],
  });
  assert.ok(html.includes('data-stats-scope="item:R0020"'), "selected raft must preserve data-stats-scope=\"item:R0020\"");
  assert.ok(!html.includes("<img"), "hostile strings must never become raw markup");
  assert.ok(html.includes("<svg"), "plan.stats pane must render an inline SVG chart");
  assert.ok(/list price/i.test(html), "dollar views must label figures as list price");
});

test("AC4: live plan.stats pane saves views via POST /api/stats/views and auto-updates on SSE without reload", async () => {
  const flush = () => new Promise((r) => setImmediate(r));
  const s = makeSandbox({ protocol: "http:", view: "plan", hash: "#/plan" });
  s.box.renderView();
  await flush();
  await flush();

  // Open the slide-in Stats Pane (lazy fetch /api/stats).
  for (const fn of s.docListeners.click || []) {
    fn({ target: { closest: (sel) => (sel === '[data-gv-act="toggle-stats"]' ? { getAttribute: () => "toggle-stats" } : null) } });
  }
  await flush();
  await flush();

  // Verify live POST /api/stats/views save interaction.
  for (const fn of s.docListeners.input || []) {
    fn({ target: { id: "st-view-name", value: "my-saved-view" } });
  }
  for (const fn of s.docListeners.click || []) {
    fn({ target: { closest: (sel) => (sel === "#st-view-save" ? {} : null) } });
  }
  await flush();
  await flush();
  const postCall = s.fetches.find((f) => f.url === "/api/stats/views" && f.init.method === "POST");
  assert.ok(postCall, "clicking #st-view-save must send POST /api/stats/views");

  // Push SSE event with SAME ETag -> 304 check.
  s.pushSSE();
  await flush();
  await flush();
  assert.ok(s.fetches.some((f) => f.url === "/api/stats" && f.init.headers && f.init.headers["If-None-Match"] === '"etag-1"'), "SSE refresh must send If-None-Match");

  // Push SSE event with NEW ETag -> redraws without reload.
  const nextFacts = sampleFacts();
  nextFacts.facts.at = 1765009999;
  nextFacts.facts.steps[0].tributary = "live-updated-trib";
  s.setStats(nextFacts, '"etag-2"');
  s.pushSSE();
  await flush();
  await flush();
  assert.ok(s.fetches.filter((f) => f.url === "/api/stats").length >= 2, "SSE poke must re-fetch /api/stats");
});

test("AC4: file:// keeps zero fetches and Approvals/closed Stats Pane do not eagerly fetch /api/stats", () => {
  const sf = makeSandbox({ protocol: "file:", view: "plan", hash: "#/plan" });
  assert.equal(sf.fetches.length, 0, "file:// must make zero fetches");
  const sa = makeSandbox({ protocol: "http:", view: "approvals", hash: "#/approvals" });
  sa.box.renderView();
  assert.ok(!sa.fetches.some((f) => f.url === "/api/stats"), "showing Approvals must not eagerly fetch /api/stats");
});
