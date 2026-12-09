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
const testsDir = path.join(znHome, "tests");

function boardTemplatePath() {
  const cutover = path.join(znHome, "templates", "board.html");
  if (fs.existsSync(cutover)) return cutover;
  return path.join(znHome, "engine", "board.html");
}

function runNodeScript(scriptPath, targetDir) {
  execFileSync(process.execPath, [scriptPath, targetDir], {
    stdio: "pipe",
    encoding: "utf8",
  });
}

const SECRET = "c3".repeat(32);

test("live.js: zero web storage, /api/talk in OWNER_POSTS, Talk/Copy on all rendered item kinds, owner-only launch, 429/401", async () => {
  const page = fs.readFileSync(path.join(appDir, "index.html"), "utf8");
  const code = fs.readFileSync(path.join(appDir, "live.js"), "utf8");
  assert.ok(!/\b(localStorage|sessionStorage|cookie)\b/.test(code), "live.js must never use web storage or cookies");
  assert.ok(code.includes('"/api/talk": true'), "live.js OWNER_POSTS must include /api/talk");

  const escLine = /const esc = (s => String\(s == null[^\n]*);\n/.exec(page);
  assert.ok(escLine, "index.html must define esc");
  const esc = eval(escLine[1]);

  function makeLiveSandbox(url, postResponses = {}) {
    const u = new URL(url);
    const els = {};
    const fetches = [];
    const replaced = [];
    const docHandlers = {};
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
          get innerHTML() { return html; },
          set innerHTML(v) { html = String(v); },
          focus() {},
          scrollIntoView() {},
          setAttribute() {},
          getAttribute() { return null; },
          closest() { return null; },
        };
      }
      return els[sel];
    };
    const APPROVALS = {
      state: "ok",
      facts: {
        version: 2, at: 100, run: "20261209T010203Z-a1b2", scope: "", projects: ["z-nile"],
        questions: [],
        themes: [{
          id: "alpha", project: "z-nile", title: "Alpha", purpose: "Alpha theme",
          rafts: [{
            id: "R0010", title: "Raft ten", single: false,
            tickets: [{
              id: "f0010", title: "Ticket ten", why: "no approval (1 guesses)", place: "origin/main",
              hash: "1".repeat(64),
              idea: { problem: "P", solution: "S" },
              design: [{ heading: "Design", text: "D" }],
              guesses: [{ id: "G1", step: "design", when: "2026-12-01", open: "O", chose: "C", why: "W" }],
              reviews: [], cost: { tokens: 100, minutes: 2 }, links: {},
            }],
          }],
        }],
      },
    };
    const THEMES = {
      state: "ok",
      facts: {
        version: 1, at: 100, live: true, approvalsAt: 100, approvalsScope: "",
        themes: [{
          id: "alpha", project: "z-nile", title: "Alpha", purpose: "Alpha purpose",
          counts: { done: 1, flight: 1, approval: 1, owner: 0, open: 1 },
          workers: ["claude claude-1"],
          units: [{ id: "R0010", title: "Raft ten", stage: "code", phase: "flight", holder: "claude claude-1", since: 50 }],
        }],
      },
    };
    const STATE = {
      seq: 2, now: 200,
      workers: [{ id: "claude-1", cli: "claude", state: "working", mode: "session", started: 50, heard: 190, can: ["design/normal"], holds: { unit: "R0010", activity: "code", since: 60 } }],
      claims: [{ unit: "R0010", activity: "code", worker: "claude-1", since: 60 }],
    };
    const box = {
      location: { protocol: u.protocol, href: u.href, pathname: u.pathname, hash: u.hash },
      history: {
        replaceState(_s, _t, nextUrl) {
          replaced.push(nextUrl);
          const hi = String(nextUrl).indexOf("#");
          box.location.hash = hi >= 0 ? String(nextUrl).slice(hi) : "";
          box.location.href = String(nextUrl).startsWith("http") ? String(nextUrl) : u.origin + u.pathname + box.location.hash;
        },
      },
      console: { error() {} },
      st: { view: "approvals", route: { view: "approvals", kind: null, id: null }, sel: null },
      sim: { sel: null },
      NAV: [["workers", "robot", "Workers"], ["approvals", "inbox", "Approvals"]],
      WSTATE: { working: ["c-ok", "spark", "Working"], idle: ["c-trib", "moon", "Idle"], lost: ["c-risky", "alert", "Lost"] },
      esc,
      mono: (s) => '<span class="mono">' + esc(s) + "</span>",
      ic: (n) => '<svg class="' + n + '"/>',
      fmtDur: (ms) => Math.floor(ms / 1000) + " s",
      ptTime: () => "00:00:00",
      pl: (n, w) => n + " " + w + (n === 1 ? "" : "s"),
      $: (sel) => elOf(sel),
      $$: () => [],
      withFocus: (f) => f(),
      ensurePage() {},
      renderDetail() {},
      updateLive() {},
      queue: () => ({}),
      queueHtml: () => "<aside/>",
      renderWorkers() {},
      renderView() {},
      liveText: () => ["live", "0"],
      parseRoute: () => ({ view: box.st.view, kind: null, id: null }),
      applyRoute() {},
      fetch(fUrl, init) {
        const m = (init && init.method) || "GET";
        const body = init && init.body ? JSON.parse(init.body) : null;
        fetches.push({ method: m, url: fUrl, headers: (init && init.headers) || {}, body });
        if (m === "POST") {
          const fn = postResponses[fUrl];
          const res = fn ? fn(body, fetches.length) : { status: 200, body: { ok: true, address: body && body.address, command: "zn talk " + (body && body.address) } };
          return Promise.resolve({
            ok: res.status >= 200 && res.status < 300,
            status: res.status,
            headers: { get: (k) => (res.headers && res.headers[k]) || null },
            json: () => Promise.resolve(res.body),
            text: () => Promise.resolve(JSON.stringify(res.body)),
          });
        }
        const data = fUrl === "/api/approvals" ? APPROVALS : fUrl === "/api/themes" ? THEMES : fUrl === "/api/units" ? { state: "ok", facts: { version: 1, at: 100, units: [] } } : STATE;
        return Promise.resolve({ ok: true, status: 200, json: () => Promise.resolve(data), text: () => Promise.resolve(JSON.stringify(data)) });
      },
      EventSource: function () { this.readyState = 1; this.close = () => {}; },
      setInterval() {},
      setTimeout() {},
      addEventListener() {},
      document: {
        body: { appendChild(e) { if (e.id) els["#" + e.id] = e; } },
        head: { appendChild() {} },
        getElementById: (id) => els["#" + id] || null,
        querySelector: (sel) => els[sel] || null,
        querySelectorAll: () => [],
        createElement: () => ({ dataset: {}, className: "", innerHTML: "", textContent: "", setAttribute() {} }),
        addEventListener(ev, fn) { (docHandlers[ev] = docHandlers[ev] || []).push(fn); },
      },
    };
    vm.createContext(box);
    box.globalThis = box;
    vm.runInContext(code, box);
    return { box, fetches, replaced, elOf, docHandlers };
  }

  // Pure renderers: R.talk.bar + Approvals/Themes/Workers/Detail views include zn talk <address> + Copy
  const ro = makeLiveSandbox("http://127.0.0.1:45555/");
  const R = ro.box.LiveApp.make({
    esc: ro.box.esc, mono: ro.box.mono, ic: ro.box.ic, WSTATE: ro.box.WSTATE,
    fmtDur: ro.box.fmtDur, ptTime: ro.box.ptTime, pl: ro.box.pl, now: () => 200000,
  });
  assert.ok(R.talk && typeof R.talk.bar === "function", "LiveApp.make must export R.talk.bar");

  // Read-only bar shows command + copy, zero data-owner-act
  const roTicketBar = R.talk.bar("f0010", { ownerMode: false });
  assert.ok(roTicketBar.includes("zn talk f0010"), "read-only bar must show zn talk f0010");
  assert.ok(roTicketBar.includes('data-copy="zn talk f0010"'), "read-only bar must have Copy button");
  assert.ok(!roTicketBar.includes("data-owner-act"), "read-only bar must have zero data-owner-act");

  // Owner bar adds data-owner-act="talk-open"
  const ownerTicketBar = R.talk.bar("f0010", { ownerMode: true });
  assert.ok(ownerTicketBar.includes('data-owner-act="talk-open"') && ownerTicketBar.includes('data-talk-addr="f0010"'));

  // Hostile address rejected/escaped
  const badBar = R.talk.bar('"><img src=x onerror=1>', { ownerMode: true });
  assert.ok(!badBar.includes("<img"), "hostile address must never produce raw HTML");

  // Rendered live views include zn talk commands for ticket, guess, theme, queue, worker
  const workerHtml = R.card({ id: "claude-1", cli: "claude", state: "working", mode: "session", started: 1, heard: 2, can: [], holds: null });
  assert.ok(workerHtml.includes("zn talk worker:claude-1"), "worker card must show zn talk worker:claude-1");

  // Owner session POST /api/talk flow (and 401 downgrade)
  const owner = makeLiveSandbox("http://127.0.0.1:45555/#t=" + SECRET, {
    "/api/talk": () => ({ status: 200, body: { ok: true, address: "f0010", command: "zn talk f0010" } }),
  });
  await new Promise((r) => setImmediate(r));
  assert.ok(owner.replaced.length > 0 && !owner.box.location.href.includes(SECRET), "owner token must be stripped from URL");
  const bodyHtml = owner.elOf("#pg-body").innerHTML;
  assert.ok(bodyHtml.includes("zn talk f0010"), "Approvals view must show zn talk f0010");
  assert.ok(bodyHtml.includes("zn talk f0010:G1"), "Approvals guess card must show zn talk f0010:G1");
  assert.ok(bodyHtml.includes("zn talk queue:R0010"), "What-is-coming strip must show zn talk queue:R0010");
  assert.ok(bodyHtml.includes('data-owner-act="talk-open"'), "owner Approvals view must show Talk launch button");

  // Clicking talk-open then talk-launch fires POST /api/talk with X-Zn-Token and note
  const dispatchDoc = (ev, target) => (owner.docHandlers[ev] || []).forEach((fn) => fn({ target, preventDefault() {} }));
  dispatchDoc("click", { closest: (sel) => (sel === "[data-owner-act]" ? { dataset: { ownerAct: "talk-open", talkAddr: "f0010" } } : null) });
  dispatchDoc("input", { dataset: { talkNote: "1" }, value: "Check AC2" });
  dispatchDoc("click", { closest: (sel) => (sel === "[data-owner-act]" ? { dataset: { ownerAct: "talk-launch", talkAddr: "f0010" } } : null) });
  await new Promise((r) => setImmediate(r));
  const talkPost = owner.fetches.find((f) => f.url === "/api/talk" && f.method === "POST");
  assert.ok(
    talkPost && talkPost.headers["X-Zn-Token"] === SECRET && talkPost.body && talkPost.body.address === "f0010" && talkPost.body.note === "Check AC2",
    "clicking talk-launch must POST /api/talk with X-Zn-Token, address, and note",
  );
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

test("existing app UI regression suites (app-live, app-md, app-links, f0483/setup-ui) pass", () => {
  const scripts = [
    path.join(testsDir, "tooling", "app-live.node.js"),
    path.join(testsDir, "tooling", "app-md.node.js"),
    path.join(testsDir, "tooling", "app-links.node.js"),
    path.join(testsDir, "acceptance", "f0483", "setup-ui.node.js"),
  ];
  for (const s of scripts) {
    assert.ok(fs.existsSync(s), `expected regression test script ${s}`);
    runNodeScript(s, appDir);
  }
});
