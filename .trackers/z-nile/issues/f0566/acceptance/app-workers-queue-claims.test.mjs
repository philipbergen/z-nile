import test from "node:test";
import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";
import vm from "node:vm";
import { fileURLToPath } from "node:url";

const here = path.dirname(fileURLToPath(import.meta.url));
const appDir = process.env.ZN_APP_DIR
  ? path.resolve(process.env.ZN_APP_DIR)
  : path.resolve(process.cwd(), "app");
const testsDir = path.resolve(appDir, "..", "tests");

const page = fs.readFileSync(path.join(appDir, "index.html"), "utf8");
const code = fs.readFileSync(path.join(appDir, "live.js"), "utf8");
const escLine = /const esc = (s => String\(s == null[^\n]*);\n/.exec(page);
assert.ok(escLine, "index.html must define esc");
const esc = eval(escLine[1]);

const SECRET = "d4".repeat(32);
const HOSTILE = '"><img src=x onerror=1><script>alert(1)</script>';

function interactiveNesting(html) {
  const out = [];
  const stack = [];
  for (const m of html.matchAll(/<(\/?)(a|button)\b[^>]*>/g)) {
    if (m[1]) {
      const i = stack.lastIndexOf(m[2]);
      if (i >= 0) stack.length = i;
      continue;
    }
    if (stack.length) out.push(`<${m[2]}> inside <${stack[stack.length - 1]}>`);
    stack.push(m[2]);
  }
  return out;
}

const lum = (h) => {
  const c = [1, 3, 5]
    .map((i) => parseInt(h.slice(i, i + 2), 16) / 255)
    .map((v) => (v <= 0.03928 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4)));
  return 0.2126 * c[0] + 0.7152 * c[1] + 0.0722 * c[2];
};
const cr = (a, b) => {
  const x = lum(a);
  const y = lum(b);
  return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05);
};
const rgbToHsl = (r, g, b) => {
  r /= 255;
  g /= 255;
  b /= 255;
  const max = Math.max(r, g, b);
  const min = Math.min(r, g, b);
  const l = (max + min) / 2;
  if (max === min) return [0, 0, l * 100];
  const d = max - min;
  const s = l > 0.5 ? d / (2 - max - min) : d / (max + min);
  const h =
    max === r ? (g - b) / d + (g < b ? 6 : 0) : max === g ? (b - r) / d + 2 : (r - g) / d + 4;
  return [h * 60, s * 100, l * 100];
};
const isPurpleHsl = (hue, sat) => {
  const h = ((hue % 360) + 360) % 360;
  return sat >= 15 && h >= 235 && h <= 322;
};

const flush = async () => {
  for (let i = 0; i < 12; i++) await new Promise((r) => setImmediate(r));
};

function makeBox(opts = {}) {
  const els = {};
  const fetches = [];
  const docHandlers = {};
  const handlers = {};
  let simQueueCalled = false;
  let esInstance = null;
  const elOf = (sel) => {
    if (!els[sel]) {
      let html = "";
      els[sel] = {
        id: sel.replace(/^#/, ""),
        hidden: sel === "#modal",
        value: "",
        scrollTop: 0,
        dataset: {},
        className: "",
        textContent: "",
        get innerHTML() {
          return html;
        },
        set innerHTML(v) {
          html = String(v);
        },
        focus() {},
        scrollIntoView() {},
        setAttribute() {},
        getAttribute() {
          return null;
        },
        closest() {
          return null;
        },
      };
    }
    return els[sel];
  };

  let curState = opts.state || {
    seq: 10,
    now: 2000,
    workers: [
      {
        id: "claude-1@host",
        cli: "claude",
        state: "working",
        mode: "session",
        started: 1000,
        heard: 1995,
        can: ["code/normal"],
        holds: { unit: "R0005", activity: "code", since: 1500 },
      },
      {
        id: "grok-2@host",
        cli: "grok",
        state: "lost",
        mode: "session",
        started: 900,
        heard: 1100,
        lost_since: 1400,
        can: ["design/normal"],
        holds: { unit: "f0510", activity: "design", since: 1050 },
      },
    ],
    claims: [
      { unit: "R0005", activity: "code", worker: "claude-1@host", since: 1500 },
      { unit: "f0510", activity: "design", worker: "grok-2@host", since: 1050, silent: true, lost_since: 1400 },
    ],
  };

  let curQueue =
    opts.queueResp !== undefined
      ? opts.queueResp
      : {
          state: "ok",
          facts: {
            version: 1,
            at: 1990,
            commit: "abc1234",
            live: true,
            next_picks: [
              {
                rank: 1,
                unit: "f0566",
                kind: "ticket",
                ticket: "f0566",
                title: "Live Workers queue " + HOSTILE,
                project: "z-nile",
                tributary: "worker",
                action: "draft",
                activity: "design",
                level: "normal",
                needs: "design/normal",
                unblocks: 3,
                why: "next workable design " + HOSTILE,
              },
              {
                rank: 2,
                unit: "R0012",
                kind: "raft",
                raft: "R0012",
                title: "Ready raft",
                project: "z-nile",
                tributary: "worker",
                action: "ready",
                activity: "code",
                level: "normal",
                needs: "code/normal",
                unblocks: 1,
                why: "R0012 is prepared",
              },
            ],
            skipped: [
              {
                id: "R0099",
                kind: "raft",
                title: "Waiting approval raft",
                project: "z-nile",
                tributary: "worker",
                status: "active",
                category: "approval",
                reason: "waits for approval: f0099 " + HOSTILE,
              },
            ],
            claims: [
              {
                id: "f0510",
                kind: "live-silent",
                state: "silent",
                title: "Silent worker ticket",
                project: "z-nile",
                tributary: "worker",
                status: "preparing",
                live_worker: "grok-2@host",
                live_worker_state: "lost",
                lost_since: 1400,
                releasable: true,
                release_action: "live-release",
                why: "live worker is quiet past lost-after threshold",
              },
              {
                id: "c0020",
                kind: "preparing-issue",
                state: "expired",
                title: "Expired prep " + HOSTILE,
                project: "z-nile",
                tributary: "worker",
                status: "preparing",
                stamp: "preparing-old-fox-oak",
                claimed_at: "2026-12-01",
                age_seconds: 86400,
                releasable: true,
                release_action: "status-new",
                why: "no live worker and carrier absent or older than 6h",
              },
              {
                id: "R0021",
                kind: "active-raft",
                state: "expired",
                title: "Orphan active raft",
                project: "z-nile",
                tributary: "worker",
                status: "active",
                stamp: "active-old-fox-oak",
                claimed_at: "2026-12-01",
                age_seconds: 90000,
                releasable: true,
                release_action: "stop-raft",
                why: "no live worker holds active raft",
              },
            ],
          },
        };

  const hash = opts.hash !== undefined ? opts.hash : opts.readOnly ? "#/workers" : "#/workers#t=" + SECRET;
  const box = {
    location: { protocol: "http:", href: "http://127.0.0.1:45555/" + hash, pathname: "/", hash },
    history: {
      replaceState(_s, _t, nextUrl) {
        const hi = String(nextUrl).indexOf("#");
        box.location.hash = hi >= 0 ? String(nextUrl).slice(hi) : "";
      },
    },
    console: { error() {} },
    st: { view: opts.view || "workers", route: { view: opts.view || "workers", kind: null, id: null }, sel: null },
    sim: { sel: null },
    NAV: [
      ["workers", "robot", "Workers"],
      ["approvals", "inbox", "Approvals"],
    ],
    WSTATE: {
      working: ["c-ok", "spark", "Working"],
      idle: ["c-trib", "moon", "Idle"],
      lost: ["c-risky", "alert", "Lost"],
    },
    esc,
    mono: (s) => '<span class="mono">' + esc(s) + "</span>",
    ic: (n) => '<svg class="' + n + '"/>',
    fmtDur: (ms) => Math.max(0, Math.floor(ms / 1000)) + " s",
    ptTime: () => "00:00:00",
    pl: (n, w) => n + " " + w + (n === 1 ? "" : "s"),
    $: (sel) => elOf(sel),
    $$: () => [],
    withFocus: (f) => f(),
    ensurePage(k) {
      elOf("#view").dataset.page = k;
    },
    renderDetail() {},
    updateLive() {},
    queue: () => {
      simQueueCalled = true;
      return { work: [], appr: [] };
    },
    queueHtml: () => {
      simQueueCalled = true;
      return '<aside><h2 id="qph">Simulated Queue</h2></aside>';
    },
    renderWorkers() {},
    liveText: () => ["ok", "0"],
    renderView() {},
    parseRoute() {
      const h = String(box.location.hash || "").replace(/^#\/?/, "").split("/")[0] || "workers";
      return { view: h, kind: null, id: null };
    },
    applyRoute() {
      const r = box.parseRoute();
      box.st.route = r;
      box.st.view = r.view;
      if (r.view === "workers") box.renderWorkers();
      else box.renderView();
    },
    fetch(fUrl, init) {
      const m = (init && init.method) || "GET";
      const body = init && init.body ? JSON.parse(init.body) : null;
      fetches.push({ method: m, url: fUrl, headers: (init && init.headers) || {}, body });
      if (m === "GET") {
        let resBody = { state: "ok", facts: { version: 1, at: 1, themes: [] } };
        let status = 200;
        let etag = null;
        if (fUrl === "/api/state") resBody = curState;
        else if (fUrl === "/api/queue") {
          resBody = curQueue;
          etag = opts.queueEtag || '"q1"';
          if (init && init.headers && init.headers["If-None-Match"] === etag) {
            return Promise.resolve({ ok: false, status: 304, headers: { get: () => etag }, text: () => Promise.resolve(""), json: () => Promise.resolve(null) });
          }
        } else if (fUrl === "/api/approvals") {
          resBody = { state: "ok", facts: { version: 2, at: 1, run: "", scope: "", themes: [], questions: [], projects: ["z-nile"] } };
        }
        return Promise.resolve({
          ok: status >= 200 && status < 300,
          status,
          headers: { get: (k) => (String(k).toLowerCase() === "etag" ? etag : null) },
          text: () => Promise.resolve(JSON.stringify(resBody)),
          json: () => Promise.resolve(resBody),
        });
      }
      const handler = opts.postHandlers && opts.postHandlers[fUrl];
      const out = handler
        ? handler(body)
        : fUrl === "/api/workers/spawn"
          ? { status: 200, body: { ok: true, launched: true, command: "./zn work" } }
          : { status: 200, body: { ok: true, id: body.id, action: "status-new", summary: "released " + body.id } };
      return Promise.resolve({
        ok: out.status >= 200 && out.status < 300,
        status: out.status,
        headers: { get: () => null },
        text: () => Promise.resolve(JSON.stringify(out.body)),
        json: () => Promise.resolve(out.body),
      });
    },
    EventSource: function () {
      this.readyState = 1;
      esInstance = this;
    },
    setInterval() {},
    setTimeout(f) {
      f();
    },
    addEventListener(type, fn) {
      (handlers[type] = handlers[type] || []).push(fn);
    },
    document: {
      title: "z-nile app",
      head: { appendChild(e) { if (e && e.id) els["#" + e.id] = e; } },
      body: { appendChild(e) { if (e && e.id) els["#" + e.id] = e; } },
      getElementById: (id) => elOf("#" + id),
      createElement: () => ({ dataset: {}, className: "", innerHTML: "", textContent: "", setAttribute() {} }),
      addEventListener(type, fn) {
        (docHandlers[type] = docHandlers[type] || []).push(fn);
      },
    },
  };
  vm.createContext(box);
  box.globalThis = box;
  vm.runInContext(code, box);
  return {
    box,
    fetches,
    elOf,
    wasSimQueueCalled: () => simQueueCalled,
    setQueue: (q) => {
      curQueue = q;
    },
    pushEvent: () => {
      if (esInstance && esInstance.onmessage) esInstance.onmessage({ data: '{"kind":"poke"}' });
    },
    click(matches) {
      const target = { closest: (sel) => matches[sel] || null };
      for (const f of docHandlers.click || []) f({ target, preventDefault() {} });
    },
  };
}

test("Live #/workers queue replaces simulated panel, refreshes over SSE, escapes XSS, and preserves lazy fetch", async () => {
  const h = makeBox();
  await flush();
  h.box.renderWorkers();
  await flush();

  const html = h.elOf("#pg-h").innerHTML + h.elOf("#pg-body").innerHTML;
  assert.equal(h.wasSimQueueCalled(), false, "live #/workers must never call simulated queue()/queueHtml()");
  assert.ok(!html.includes('srcbadge sim'), "live #/workers must not render simulated badge");
  assert.ok(html.includes('data-live-queue="1"'), "live queue panel marker missing");
  assert.ok(html.includes("f0566") && html.includes("R0012"), "next_picks must render in order");
  assert.ok(html.indexOf("f0566") < html.indexOf("R0012"), "rank-1 f0566 must appear before rank-2 R0012");
  assert.ok(html.includes("design/normal") && html.includes("unblocks 3"), "activity need and unblocks badge expected");
  assert.ok(html.includes("R0099") && html.includes("waits for approval"), "skipped queue entries expected");
  assert.ok(html.includes('data-claims-part="stale"'), "silent and expired claims section missing");
  assert.ok(html.includes("f0510") && html.includes("c0020") && html.includes("R0021"), "silent and expired claims must be visible");
  assert.ok(!/<img|<script/i.test(html), "hostile strings must be escaped");
  assert.deepEqual(interactiveNesting(html), [], "zero nested <a>/<button> allowed");
  assert.ok(!h.fetches.some((f) => f.url === "/api/units"), "#/workers must never fetch /api/units");

  // SSE event triggers /api/queue refresh with If-None-Match ETag
  const qCountBefore = h.fetches.filter((f) => f.url === "/api/queue").length;
  h.pushEvent();
  await flush();
  const qCalls = h.fetches.filter((f) => f.url === "/api/queue");
  assert.ok(qCalls.length > qCountBefore, "SSE event must refresh /api/queue when on #/workers");
  assert.equal(qCalls[qCalls.length - 1].headers["If-None-Match"], '"q1"');
});

test("Owner controls fire POST /api/claims/release and POST /api/workers/spawn with X-Zn-Token; 409/401/read-only handled", async () => {
  const h = makeBox();
  await flush();
  h.box.renderWorkers();
  await flush();
  const html = h.elOf("#pg-h").innerHTML + h.elOf("#pg-body").innerHTML;
  assert.ok(html.includes('data-owner-act="worker-spawn"'), "owner mode must render Launch background worker button");
  assert.ok(html.includes('data-owner-act="claim-release"'), "owner mode must render claim release button");

  // Click Launch background worker -> POST /api/workers/spawn with strictly {}
  h.click({ "[data-owner-act]": { dataset: { ownerAct: "worker-spawn" } } });
  await flush();
  const spawnPost = h.fetches.find((f) => f.method === "POST" && f.url === "/api/workers/spawn");
  assert.ok(spawnPost, "clicking worker-spawn must POST /api/workers/spawn");
  assert.equal(spawnPost.headers["X-Zn-Token"], SECRET);
  assert.deepEqual(spawnPost.body, {});

  // Click Release claim on c0020 -> POST /api/claims/release
  h.click({
    "[data-owner-act]": {
      dataset: { ownerAct: "claim-release", claimId: "c0020", claimKind: "preparing", claimWorker: "" },
    },
  });
  await flush();
  const relPost = h.fetches.find((f) => f.method === "POST" && f.url === "/api/claims/release");
  assert.ok(relPost, "clicking claim-release must POST /api/claims/release");
  assert.equal(relPost.headers["X-Zn-Token"], SECRET);
  assert.equal(relPost.body.id, "c0020");
  assert.equal(relPost.body.kind, "preparing");

  // 409 conflict keeps owner session active and shows inline error
  const h409 = makeBox({
    postHandlers: {
      "/api/claims/release": () => ({ status: 409, body: { error: "c0003 is actively held by live worker active-w2" } }),
    },
  });
  await flush();
  h409.box.renderWorkers();
  await flush();
  h409.click({
    "[data-owner-act]": {
      dataset: { ownerAct: "claim-release", claimId: "c0003", claimKind: "preparing", claimWorker: "" },
    },
  });
  await flush();
  const after409 = h409.elOf("#pg-h").innerHTML + h409.elOf("#pg-body").innerHTML;
  assert.ok(after409.includes("actively held by live worker active-w2"));
  assert.ok(after409.includes("data-owner-act"), "409 must keep owner session active");

  // 401 stale token downgrades to read-only (zero owner action buttons, names ./zn app --owner)
  const h401 = makeBox({
    postHandlers: {
      "/api/workers/spawn": () => ({ status: 401, body: { error: "invalid owner token; run ./zn app --owner" } }),
    },
  });
  await flush();
  h401.box.renderWorkers();
  await flush();
  h401.click({ "[data-owner-act]": { dataset: { ownerAct: "worker-spawn" } } });
  await flush();
  const after401 = h401.elOf("#pg-h").innerHTML + h401.elOf("#pg-body").innerHTML;
  assert.ok(!after401.includes("data-owner-act"), "401 must remove owner action buttons");
  assert.ok(after401.includes("./zn app --owner"), "401 must name ./zn app --owner");

  // Read-only boot (no token): zero owner action buttons, zero POSTs
  const ro = makeBox({ readOnly: true });
  await flush();
  ro.box.renderWorkers();
  await flush();
  const roHtml = ro.elOf("#pg-h").innerHTML + ro.elOf("#pg-body").innerHTML;
  assert.ok(!roHtml.includes("data-owner-act"), "read-only #/workers must render zero owner action buttons");
  assert.equal(ro.fetches.filter((f) => f.method === "POST").length, 0);
});

test("Static hygiene: WCAG 2.1 AA contrast, zero purple, zero storage/cookie identifiers, and UI regressions", () => {
  assert.ok(!/\b(localStorage|sessionStorage|cookie)\b/.test(code), "live.js must not reference storage or cookie");
  const rootM = /:root\{([^}]*)\}/.exec(page);
  const darkM = /\[data-theme="dark"\]\{([^}]*)\}/.exec(page);
  assert.ok(rootM && darkM, "index.html must define light and dark tokens");
  const parse = (s) =>
    Object.fromEntries([...s.matchAll(/(--[a-z0-9-]+):\s*(#[0-9a-fA-F]{6})/g)].map((m) => [m[1], m[2]]));
  const themes = { light: parse(rootM[1]), dark: parse(darkM[1]) };

  const box = makeBox().box;
  const rules = box.LiveApp.OWNER_RULES || [];
  const wkRules = rules.filter((r) => String(r.sel || "").includes(".wk-"));
  assert.ok(wkRules.length >= 6, "LiveApp.OWNER_RULES must declare WCAG-checked .wk-* rules");
  for (const th of ["light", "dark"]) {
    for (const r of wkRules) {
      const fg = themes[th][r.fg];
      const bg = themes[th][r.bg];
      assert.ok(fg && bg, `missing token for ${r.sel} in ${th}`);
      const min = r.kind === "text" ? 4.5 : 3.0;
      assert.ok(cr(fg, bg) >= min, `${th} ${r.sel} contrast ${cr(fg, bg).toFixed(2)} < ${min}`);
    }
  }

  const cleanCode = code.replace(/\/\*[\s\S]*?\*\//g, "");
  assert.ok(!/\b(purple|violet|indigo|magenta|plum|lavender|rebeccapurple|blueviolet)\b/i.test(cleanCode));
  for (const m of cleanCode.matchAll(/#([0-9a-fA-F]{3,8})\b/g)) {
    const h = m[1];
    let r, g, b;
    if (h.length === 3 || h.length === 4) {
      r = parseInt(h[0] + h[0], 16);
      g = parseInt(h[1] + h[1], 16);
      b = parseInt(h[2] + h[2], 16);
    } else if (h.length === 6 || h.length === 8) {
      r = parseInt(h.slice(0, 2), 16);
      g = parseInt(h.slice(2, 4), 16);
      b = parseInt(h.slice(4, 6), 16);
    } else continue;
    const [hue, sat] = rgbToHsl(r, g, b);
    assert.ok(!isPurpleHsl(hue, sat), `purple hex #${h} disallowed`);
  }

  // Run existing UI regression harnesses
  const scripts = [
    path.join(testsDir, "tooling", "app-live.node.js"),
    path.join(testsDir, "tooling", "app-md.node.js"),
    path.join(testsDir, "tooling", "app-links.node.js"),
    path.join(testsDir, "acceptance", "f0483", "setup-ui.node.js"),
    path.join(testsDir, "acceptance", "f0482", "app-owner-ui.node.js"),
  ];
  for (const s of scripts) {
    if (fs.existsSync(s)) {
      execFileSync(process.execPath, [s, appDir], { stdio: "pipe", encoding: "utf8" });
    }
  }
});
