import test from "node:test";
import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";
import vm from "node:vm";

const appDir = process.env.ZN_APP_DIR
  ? path.resolve(process.env.ZN_APP_DIR)
  : path.resolve(process.cwd(), "app");
const znHome = process.env.ZN_HOME
  ? path.resolve(process.env.ZN_HOME)
  : path.resolve(appDir, "..");
const repoRoot = path.resolve(znHome, "..");
const testsDir = path.join(znHome, "tests");
const harnessPath = path.join(testsDir, "tooling", "app-page-harness.js");

function boardTemplatePath() {
  const cutover = path.join(znHome, "templates", "board.html");
  if (fs.existsSync(cutover)) return cutover;
  return path.join(znHome, "engine", "board.html");
}

function runNodeScript(scriptPath, args) {
  execFileSync(process.execPath, [scriptPath, ...args], {
    stdio: "pipe",
    encoding: "utf8",
  });
}

function nestedInteractive(H, html) {
  const out = [];
  const walk = (n, inside) => {
    if (!n || n.nodeType === 3) return;
    const isI = n.tag === "a" || n.tag === "button";
    if (isI && inside) out.push(inside + " > " + n.tag);
    for (const k of n.kids || []) walk(k, isI ? n.tag : inside);
  };
  walk(H.parse(html), "");
  return out;
}

const SECRET = "c3".repeat(32);
const NOW_MS = Date.parse("2026-12-25T12:00:00Z");
const NOW_S = NOW_MS / 1000;
const HOSTILE = '"><img src=x onerror=1>';
const HASH1 = "1".repeat(64);

function buildGodFacts() {
  return {
    "/api/state": {
      seq: 2,
      now: NOW_S,
      workers: [
        {
          id: "claude-1",
          cli: "claude",
          state: "working",
          mode: "session",
          started: NOW_S - 60,
          heard: NOW_S - 5,
          can: ["design/normal"],
          holds: { unit: "R0010", activity: "code", since: NOW_S - 30 },
        },
      ],
      claims: [{ unit: "R0010", activity: "code", worker: "claude-1", since: NOW_S - 30 }],
    },
    "/api/units": {
      state: "ok",
      facts: {
        version: 1,
        at: NOW_S - 5,
        commit: "abc",
        sig: "f0432-s1",
        withdrawn_cut: 0,
        dropped: 0,
        units: [
          {
            id: "f0010",
            kind: "ticket",
            title: "Ticket ten " + HOSTILE,
            project: "z-nile",
            state: "backlog",
            tributary: "ui",
            themes: ["ui"],
            raft: "R0010",
            members: [],
            depends_on: [],
            risk: "normal",
            design_stage: "ready",
            problem: "P1",
            solution: "S1",
            design: [{ heading: "Design", text: "D1" }],
          },
          {
            id: "R0010",
            kind: "raft",
            title: "Raft ten",
            project: "z-nile",
            state: "active",
            tributary: "ui",
            themes: ["ui"],
            raft: "",
            members: ["f0010"],
            depends_on: [],
            risk: "normal",
          },
        ],
      },
    },
    "/api/themes": {
      state: "ok",
      facts: {
        version: 1,
        at: NOW_S - 5,
        live: true,
        approvalsScope: "",
        commit: "abc",
        dropped: 0,
        themes: [
          {
            id: "ui",
            project: "z-nile",
            title: "UI",
            purpose: "UI theme",
            counts: { done: 0, flight: 1, approval: 1, owner: 0, open: 1 },
            workers: ["claude claude-1"],
            units: [{ id: "R0010", title: "Raft ten", stage: "code", phase: "flight", holder: "claude claude-1", since: NOW_S - 30 }],
          },
        ],
      },
    },
    "/api/approvals": {
      state: "ok",
      facts: {
        version: 2,
        at: NOW_S - 5,
        run: "20261225T120000Z-a1b2",
        scope: "",
        projects: ["z-nile"],
        questions: [],
        themes: [
          {
            id: "ui",
            project: "z-nile",
            title: "UI",
            purpose: "UI theme",
            rafts: [
              {
                id: "R0010",
                title: "Raft ten",
                single: false,
                themes: ["ui"],
                tickets: [
                  {
                    id: "f0010",
                    title: "Ticket ten " + HOSTILE,
                    why: "no approval (1 guesses)",
                    place: "origin/main",
                    hash: HASH1,
                    idea: { problem: "P1", solution: "S1" },
                    design: [{ heading: "Design", text: "D1" }],
                    guesses: [{ id: "G1", step: "design", when: "2026-12-20", open: "O", chose: "C", why: "W" }],
                    reviews: [],
                    cost: { tokens: 100, minutes: 2 },
                    links: {},
                  },
                ],
              },
            ],
          },
        ],
      },
    },
  };
}

test("Grand Plan (index.html + live.js): plan.sidepane-talk live, mock removed, Outbox/Stats/River Talk triggers, owner-only launch, 429/401, XSS, zero web storage", async () => {
  const page = fs.readFileSync(path.join(appDir, "index.html"), "utf8");
  const code = fs.readFileSync(path.join(appDir, "live.js"), "utf8");
  assert.ok(!/\b(localStorage|sessionStorage|cookie)\b/.test(code), "live.js must never use localStorage, sessionStorage, or cookie");
  assert.ok(!/<script\b[^>]*\bdata-mock\s*=\s*["']plan\.sidepane-talk["']/i.test(page), 'index.html must delete <script data-mock="plan.sidepane-talk">');
  assert.ok(/id\s*:\s*["']plan\.sidepane-talk["']/.test(page), "index.html must keep plan.sidepane-talk in SURFACES registry");

  const { createRequire } = await import("node:module");
  const req = createRequire(import.meta.url);
  const H = req(harnessPath);

  function mountGod(hash, postResponses = {}) {
    const facts = buildGodFacts();
    const posts = [];
    const replaced = [];
    const h = H.loadPage({ dir: appDir, protocol: "http:", hash, live: false, facts });
    h.box.Date = class extends Date {
      constructor(...a) { super(...(a.length ? a : [NOW_MS])); }
      static now() { return NOW_MS; }
    };
    const origReplace = h.box.history.replaceState;
    h.box.history.replaceState = function (s, t, url) {
      replaced.push(String(url));
      return origReplace.call(this, s, t, url);
    };
    h.box.fetch = function (u, init) {
      const method = ((init && init.method) || "GET").toUpperCase();
      h.registry.fetches.push({ url: u, init: init || {} });
      if (method === "POST") {
        let body = null;
        try { body = JSON.parse(init && init.body ? init.body : "null"); } catch { body = init && init.body; }
        posts.push({ url: u, headers: (init && init.headers) || {}, body });
        const fn = postResponses[u];
        const res = fn
          ? fn(body, posts.length)
          : { status: 200, body: { ok: true, address: body && body.address, command: "zn talk " + (body && body.address) } };
        return Promise.resolve({
          ok: res.status >= 200 && res.status < 300,
          status: res.status,
          headers: { get: (k) => (res.headers && res.headers[k]) || (k.toLowerCase() === "content-type" ? "application/json" : null) },
          text: () => Promise.resolve(JSON.stringify(res.body)),
          json: () => Promise.resolve(res.body),
        });
      }
      if (!Object.prototype.hasOwnProperty.call(facts, u)) return new Promise(() => {});
      const body = JSON.stringify(facts[u]);
      return Promise.resolve({
        ok: true,
        status: 200,
        headers: { get: () => "application/json" },
        text: () => Promise.resolve(body),
        json: () => Promise.resolve(JSON.parse(body)),
      });
    };
    const { live } = H.readApp(appDir);
    vm.runInContext(live, h.box, { filename: "live.js" });
    return { h, posts, replaced };
  }

  // 1. Read-only Grand Plan: plan.sidepane-talk registered live, non-empty, zero mock mark, zero data-owner-act
  const ro = mountGod("#/plan");
  await ro.h.flush();
  const registered = ro.h.json("Array.from(LiveApp.result.surfaces)");
  assert.ok(registered.includes("plan.sidepane-talk"), "plan.sidepane-talk must be registered live at install");

  const R = ro.h.run("LiveApp.make({ esc, mono, ic, WSTATE, fmtDur, ptTime, pl, now: () => " + NOW_MS + " })");
  assert.ok(R.talk && typeof R.talk.bar === "function", "LiveApp.make must export R.talk.bar");
  const roBar = R.talk.bar("f0010", { ownerMode: false });
  assert.ok(roBar.includes("zn talk f0010") && roBar.includes('data-copy="zn talk f0010"') && !roBar.includes("data-owner-act"));
  assert.ok(!R.talk.bar(HOSTILE, { ownerMode: true }).includes("<img"), "hostile address must never emit raw HTML");

  // Select ticket f0010 in read-only mode
  const roLink = ro.h.all('.gv-outbox [data-outbox-id="f0010"] a[data-gv-link], .gv-river [data-node-id="f0010"] a[data-gv-link]')[0];
  if (roLink) {
    ro.h.click(roLink);
    await ro.h.flush();
  }
  const roTalkSlot = ro.h.all('[data-slot="plan.sidepane-talk"]')[0];
  assert.ok(roTalkSlot && roTalkSlot.innerHTML.trim().length > 0, "read-only plan.sidepane-talk slot must be non-empty");
  assert.ok(!roTalkSlot.querySelector('[data-mock-of="plan.sidepane-talk"]'), "read-only plan.sidepane-talk must contain no mock mark");
  assert.equal(ro.h.all("[data-owner-act]").length, 0, "read-only Grand Plan must render zero [data-owner-act] buttons");
  assert.deepEqual(nestedInteractive(H, ro.h.elOf("#pg-body").innerHTML), [], "read-only Grand Plan must have zero nested interactive elements");

  // 2. Owner Grand Plan: strips #t=, renders Talk/Copy/launch in Sidepane, Outbox, River, and Stats Pane
  let postIdx = 0;
  const ow = mountGod("#/plan#t=" + SECRET, {
    "/api/talk": () => {
      postIdx++;
      if (postIdx === 1) return { status: 200, body: { ok: true, address: "f0010", command: "zn talk f0010" } };
      if (postIdx === 2) return { status: 429, headers: { "Retry-After": "4" }, body: { ok: false, error: "rate limit: wait 4s" } };
      return { status: 401, body: { ok: false, error: "stale owner token" } };
    },
  });
  await ow.h.flush();
  assert.ok(ow.replaced.length > 0 && !ow.h.box.location.hash.includes(SECRET), "owner token must be stripped from hash");
  assert.ok(!Object.values(ow.h.box).some((v) => typeof v === "string" && v.includes(SECRET)), "owner token must stay closure-private");

  // Open ticket f0010 sidepane
  const f10Link = ow.h.all('.gv-outbox [data-outbox-id="f0010"] a[data-gv-link], .gv-river [data-node-id="f0010"] a[data-gv-link]')[0];
  assert.ok(f10Link, "Grand Plan must render a link to f0010");
  ow.h.click(f10Link);
  await ow.h.flush();

  const owTalkSlot = ow.h.all('[data-slot="plan.sidepane-talk"]')[0];
  assert.ok(owTalkSlot && owTalkSlot.innerHTML.includes("zn talk f0010"), "owner plan.sidepane-talk slot must show zn talk f0010");
  assert.ok(owTalkSlot.innerHTML.includes('data-copy="zn talk f0010"'), "owner plan.sidepane-talk slot must include Copy");
  assert.ok(owTalkSlot.innerHTML.includes('data-owner-act="talk-open"'), "owner plan.sidepane-talk slot must include Talk launch button");
  assert.ok(!owTalkSlot.innerHTML.includes("<img src=x"), "hostile ticket prose must stay escaped");

  const outboxHtml = ow.h.elOf(".gv-outbox").innerHTML;
  assert.ok(outboxHtml.includes("zn talk "), "Outbox must expose zn talk command");
  assert.ok(ow.h.elOf(".gv-river").innerHTML.includes("zn talk "), "River nodes must expose zn talk command");

  // Slide-in Stats Pane exposes stat: talk trigger
  const statsBtn = ow.h.all('[data-gv-act="toggle-stats"]')[0];
  if (statsBtn) {
    ow.h.click(statsBtn);
    await ow.h.flush();
  }
  const statsPane = ow.h.all(".gv-stats-pane")[0];
  assert.ok(statsPane && statsPane.innerHTML.includes("zn talk stat:"), "Slide-In Stats Pane must expose zn talk stat: trigger");
  assert.deepEqual(nestedInteractive(H, ow.h.elOf("#pg-body").innerHTML), [], "owner Grand Plan must have zero nested interactive elements");

  // Click talk-open -> type note -> click talk-launch -> POST /api/talk with X-Zn-Token + address + note
  const talkOpen = owTalkSlot.querySelector('[data-owner-act="talk-open"]');
  assert.ok(talkOpen, "talk-open button must exist in plan.sidepane-talk");
  ow.h.click(talkOpen);
  await ow.h.flush();
  const noteInput = ow.h.all("[data-talk-note]")[0];
  assert.ok(noteInput, "clicking talk-open must render [data-talk-note] input");
  noteInput.value = "Check AC2";
  const talkLaunch = ow.h.all('[data-owner-act="talk-launch"]')[0];
  assert.ok(talkLaunch, "clicking talk-open must render talk-launch submit button");
  ow.h.click(talkLaunch);
  await ow.h.flush();
  const firstPost = ow.posts.find((p) => p.url === "/api/talk");
  assert.ok(
    firstPost && firstPost.headers["X-Zn-Token"] === SECRET && firstPost.body && firstPost.body.address === "f0010" && firstPost.body.note === "Check AC2",
    "talk-launch must POST /api/talk with X-Zn-Token, address, and note",
  );

  // Second launch returns 429: keeps owner mode active and displays rate-limit notice
  ow.h.click(ow.h.all('[data-owner-act="talk-launch"]')[0] || talkLaunch);
  await ow.h.flush();
  assert.ok(ow.h.all("[data-owner-act]").length > 0, "HTTP 429 must keep owner mode active");
  assert.ok(/429|rate limit|wait 4/i.test(ow.h.elOf("#pg-body").innerHTML), "HTTP 429 must show inline rate-limit message");

  // Third launch returns 401: immediately downgrades to zero [data-owner-act] buttons
  ow.h.click(ow.h.all('[data-owner-act="talk-launch"]')[0] || talkLaunch);
  await ow.h.flush();
  assert.equal(ow.h.all("[data-owner-act]").length, 0, "HTTP 401 on /api/talk must clear all [data-owner-act] buttons");
});

test("board.html: zero web storage, local owner launch, file:// copy+hint, published mode zero start controls, legacy DOM compat", async () => {
  const htmlPath = boardTemplatePath();
  const html = fs.readFileSync(htmlPath, "utf8");
  assert.ok(!/\b(localStorage|sessionStorage|cookie)\b/.test(html), "board.html must never use localStorage/sessionStorage/cookie");

  const scripts = [...html.matchAll(/<script([^>]*)>([\s\S]*?)<\/script>/g)];
  const appScript = scripts.find((s) => !/type="application\/json"/.test(s[1]) && !s[2].includes("{{MARKED}}"));
  assert.ok(appScript, "board.html must contain main inline script");

  function sampleModel(published) {
    const m = {
      initialView: "flow",
      window: 86400,
      windows: [3600, 86400],
      range: "90d",
      ranges: [{ key: "90d", label: "90 days" }, { key: "all", label: "All time" }],
      asOf: 1700000000,
      history: true,
      projects: [{ name: "z-nile" }],
      rafts: [{ id: "R0010", project: "z-nile", title: "Raft ten", label: "feature", stage: "prepared", design: "ready", issues: ["f0010"], blockedBy: [], dependsOn: [], dependents: [], rounds: { design: 1, code: 0 }, tributary: "alpha", work: true, inFlight: false, band: 0, unblocks: 0, waitsOn: [], body: "" }],
      issues: [{ id: "f0010", project: "z-nile", title: "Ticket ten", label: "feature", stage: "prepared", design: "ready", column: "raft", raft: "R0010", tributary: "alpha", work: false, waitsOn: [], dependsOn: [], dependents: [], spend: { minutes: 5, tokens: 1000, added: 10, removed: 2, models: ["claude-opus-5-5-high"] }, body: "" }],
      views: { rafts: { ready: ["R0010"], not: [], done: [] }, issues: { ready: ["f0010"], not: [], done: [] } },
      home: { R0010: true, f0010: true },
      columns: { "z-nile": { ticket: [], design: [], raft: [{ raft: "R0010", ids: ["f0010"] }], ready: [], run: [], done: [] } },
      flow: { bands: [{ n: 0, ids: ["R0010"] }] },
      tributaries: { "z-nile": [{ name: "alpha", purpose: "Alpha", done: 0, inFlight: 0, waiting: 0, notStarted: 1 }] },
      charts: { "z-nile": { rounds: { "90d": "<svg>r90</svg>", all: "<svg>rall</svg>" }, tokens: { "90d": "<svg>t90</svg>", all: "<svg>tall</svg>" } } },
      live: { at: 1700000000, workers: [{ id: "claude-1", cli: "claude", state: "working", heard: 1699999990, can: [] }], claims: [{ worker: "claude-1", unit: "R0010", activity: "code" }] },
      problems: [],
    };
    if (published) m.published = true;
    return m;
  }

  function runBoard(opts) {
    const els = {};
    const fetches = [];
    const replaced = [];
    function mkEl(id) {
      const ls = {}, cl = new Set(), attrs = {};
      return (els[id] = {
        id, innerHTML: "", textContent: "", value: "", scrollTop: 0,
        classList: {
          add: (c) => cl.add(c), remove: (c) => cl.delete(c), contains: (c) => cl.has(c),
          toggle: (c, f) => { const on = f === undefined ? !cl.has(c) : !!f; on ? cl.add(c) : cl.delete(c); return on; },
        },
        addEventListener: (t, f) => (ls[t] = ls[t] || []).push(f),
        dispatch: (t, e) => (ls[t] || []).forEach((f) => f(e)),
        setAttribute: (n, v) => (attrs[n] = String(v)),
        removeAttribute: (n) => delete attrs[n],
        hasAttribute: (n) => n in attrs,
        getAttribute: (n) => (n in attrs ? attrs[n] : null),
        focus() {}, blur() {}, select() {}, scrollIntoView() {},
        querySelectorAll: () => [],
      });
    }
    const ids = opts.legacyMinimal
      ? ["tab-rafts", "tab-issues", "search", "list", "pane", "board-data"]
      : ["tab-flow", "flow", "tab-board", "tab-rafts", "tab-issues", "search", "projects", "board", "columns", "charts", "window", "range", "as-of", "list", "pane", "board-data", "stats"];
    ids.forEach(mkEl);
    els["board-data"].textContent = JSON.stringify(sampleModel(!!opts.published));
    const doc = mkEl("document");
    const loc = opts.legacyMinimal
      ? { hash: opts.hash || "" }
      : { protocol: opts.protocol, hostname: opts.hostname || "", href: opts.href || "", pathname: opts.pathname || "/board", hash: opts.hash || "" };
    const box = {
      marked: { use() {}, parse: (s) => s },
      document: { getElementById: (i) => els[i] || null, querySelector: () => null, addEventListener: doc.addEventListener },
      location: loc,
      history: {
        replaceState(_a, _b, next) {
          replaced.push(next);
          loc.hash = String(next).includes("#") ? String(next).slice(String(next).indexOf("#")) : "";
        },
      },
      navigator: {},
      console, JSON, Math, String, Array, Object, Number, Date, decodeURIComponent, encodeURIComponent,
    };
    if (!opts.legacyMinimal) {
      box.fetch = (url, init) => {
        fetches.push({ url, method: (init && init.method) || "GET", headers: (init && init.headers) || {}, body: init && init.body ? JSON.parse(init.body) : null });
        return Promise.resolve({ ok: true, status: 200, json: () => Promise.resolve({ ok: true, address: "R0010", command: "zn talk R0010" }) });
      };
    }
    box.window = box;
    box.globalThis = box;
    vm.createContext(box);
    vm.runInContext(appScript[2], box);
    return { els, fetches, replaced, box };
  }

  // 1. Legacy minimal DOM stub runs without throwing
  assert.doesNotThrow(() => runBoard({ legacyMinimal: true, hash: "" }));

  // 2. Local owner-authenticated board over 127.0.0.1 strips #t=, shows command+Copy+launch on items & charts
  {
    const b = runBoard({
      protocol: "http:", hostname: "127.0.0.1", pathname: "/board",
      href: "http://127.0.0.1:45555/board#t=" + SECRET,
      hash: "#t=" + SECRET, published: false,
    });
    assert.ok(b.replaced.length > 0 && !b.box.location.hash.includes(SECRET), "board.html must strip #t= from hash");
    assert.ok(b.els.pane.innerHTML.includes("zn talk R0010"), "raft pane must show zn talk R0010");
    assert.ok(b.els.pane.innerHTML.includes('data-talk-launch="R0010"'), "local owner board must render Talk launch control");
    b.els.pane.dispatch("click", {
      target: {
        closest: (sel) =>
          sel === "[data-talk-launch]" || sel === "button[data-talk-launch]"
            ? { getAttribute: (k) => (k === "data-talk-launch" ? "R0010" : null) }
            : null,
      },
      preventDefault() {},
    });
    await new Promise((r) => setImmediate(r));
    const boardPost = b.fetches.find((f) => f.url === "/api/talk" && f.method === "POST");
    assert.ok(
      boardPost && boardPost.headers["X-Zn-Token"] === SECRET && boardPost.body && boardPost.body.address === "R0010",
      "clicking board Talk launch button must POST /api/talk with X-Zn-Token and address",
    );
    assert.ok(b.els.flow.innerHTML.includes("zn talk worker:claude-1"), "worker chip must expose zn talk worker:claude-1");
    assert.ok(b.els.flow.innerHTML.includes("zn talk theme:z-nile/alpha"), "tributary chip must expose zn talk theme:z-nile/alpha");

    // Board tab charts carry stat:<measure>/<project>/<range> and follow range switch
    b.els["tab-board"].dispatch("click", {});
    assert.ok(b.els.charts.innerHTML.includes("zn talk stat:rounds/z-nile/90d"), "chart must show zn talk stat:rounds/z-nile/90d");
    assert.ok(b.els.charts.innerHTML.includes("zn talk stat:tokens/z-nile/90d"), "chart must show zn talk stat:tokens/z-nile/90d");
    b.els.range.value = "all";
    b.els.range.dispatch("change", {});
    assert.ok(b.els.charts.innerHTML.includes("zn talk stat:rounds/z-nile/all"), "chart talk command must follow range change");
  }

  // 3. Local file:// board shows command + Copy + owner hint and never fetches /api/talk
  {
    const b = runBoard({ protocol: "file:", hostname: "", href: "file:///tmp/board.html", hash: "", published: false });
    assert.ok(b.els.pane.innerHTML.includes("zn talk R0010"), "file:// board must show zn talk R0010");
    assert.ok(!b.els.pane.innerHTML.includes("data-talk-launch"), "file:// board has no token so no direct POST launch");
    assert.equal(b.fetches.length, 0, "file:// board must never call fetch");
  }

  // 4. Published board (model.published = true OR non-loopback https) shows command + Copy and ZERO start control
  for (const pubOpts of [
    { protocol: "http:", hostname: "127.0.0.1", href: "http://127.0.0.1:45555/board", hash: "", published: true },
    { protocol: "https:", hostname: "owner.github.io", href: "https://owner.github.io/board.html", hash: "", published: false },
  ]) {
    const b = runBoard(pubOpts);
    b.els["tab-board"].dispatch("click", {});
    const allHtml = b.els.pane.innerHTML + b.els.flow.innerHTML + b.els.charts.innerHTML;
    assert.ok(allHtml.includes("zn talk R0010"), "published board must show zn talk R0010");
    assert.ok(allHtml.includes('data-command="zn talk R0010"'), "published board must show Copy button");
    assert.ok(!allHtml.includes("data-talk-launch") && !allHtml.includes("data-talk-hint"), "published board must render ZERO start controls");
    assert.equal(b.fetches.length, 0);
  }
});

test("existing app UI regression suites (app-live, app-md, app-links, app-surfaces, f0482/app-owner-ui, f0483/setup-ui) pass", () => {
  const suites = [
    [path.join(testsDir, "tooling", "app-live.node.js"), [appDir]],
    [path.join(testsDir, "tooling", "app-md.node.js"), [appDir]],
    [path.join(testsDir, "tooling", "app-links.node.js"), [appDir]],
    [path.join(testsDir, "tooling", "app-surfaces.node.js"), [appDir, repoRoot]],
    [path.join(testsDir, "acceptance", "f0482", "app-owner-ui.node.js"), [appDir]],
    [path.join(testsDir, "acceptance", "f0483", "setup-ui.node.js"), [appDir]],
  ];
  for (const [script, args] of suites) {
    assert.ok(fs.existsSync(script), `expected regression test script ${script}`);
    runNodeScript(script, args);
  }
});
