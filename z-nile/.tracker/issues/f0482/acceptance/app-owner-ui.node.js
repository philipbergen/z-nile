"use strict";
// f0482 AC4: Browser SPA token hygiene, read-only disabled states, blocking questions.md ## Q<n> cards,
// rework & new-idea actions, keyboard shortcuts (a, r, q, i, j, k, preserving n/N and omitting 1-4/T),
// hostile XSS escaping, zero purple, and WCAG 2.1 AA contrast in light & dark themes.
const fs = require("fs");
const path = require("path");
const vm = require("vm");

const dir = process.argv[2];
const page = fs.readFileSync(path.join(dir, "index.html"), "utf8");
const code = fs.readFileSync(path.join(dir, "live.js"), "utf8");
let failed = 0;
function check(name, ok, detail) {
  if (!ok) {
    failed++;
    console.error("FAIL " + name + (detail ? ": " + detail : ""));
  }
}

/* ---- 1. index.html gold-e tokens, zero purple, WCAG 2.1 AA contrast (>=4.5 text, >=3.0 large/borders) */
{
  check("app-md compatibility: :root{ has no leading space", /:root\{([^}]*)\}/.test(page));
  check("app-md compatibility: [data-theme=\"dark\"]{ exists", /\[data-theme="dark"\]\{([^}]*)\}/.test(page));
  const escLine = /const esc = (s => String\(s == null[^\n]*);\n/.exec(page);
  check("app-links compatibility: const esc line preserved", !!escLine);

  const rootMatch = /:root\{([^}]*)\}/.exec(page);
  const darkMatch = /\[data-theme="dark"\]\{([^}]*)\}/.exec(page);
  if (rootMatch && darkMatch) {
    const parse = s => Object.fromEntries([...s.matchAll(/(--[a-z0-9-]+):\s*(#[0-9a-fA-F]{6})/g)].map(m => [m[1], m[2]]));
    const lum = h => {
      const c = [1, 3, 5].map(i => parseInt(h.slice(i, i + 2), 16) / 255).map(v => v <= 0.03928 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4));
      return 0.2126 * c[0] + 0.7152 * c[1] + 0.0722 * c[2];
    };
    const cr = (a, b) => {
      const x = lum(a), y = lum(b);
      return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05);
    };
    const tokens = { light: parse(rootMatch[1]), dark: parse(darkMatch[1]) };
    const textPairs = [
      ["--text", "--bg"], ["--text-2", "--bg"], ["--text", "--surface"], ["--text-2", "--surface"],
      ["--text", "--surface-2"], ["--text-2", "--surface-2"], ["--text", "--surface-3"],
      ["--accent", "--surface"], ["--accent", "--surface-2"], ["--accent", "--tint"],
      ["--on-accent", "--accent-strong"], ["--easy", "--easy-bg"], ["--normal", "--normal-bg"],
      ["--risky", "--risky-bg"], ["--wait", "--wait-bg"], ["--ok", "--ok-bg"], ["--back", "--back-bg"],
      ["--land", "--land-bg"], ["--bg", "--text"],
    ];
    const borderPairs = [
      ["--line-ui", "--bg"], ["--line-ui", "--surface"], ["--line-ui", "--surface-2"],
      ["--focus", "--bg"], ["--focus", "--surface"], ["--tint-line", "--tint"],
    ];
    for (const theme of ["light", "dark"]) {
      for (const [fg, bg] of textPairs) {
        const a = tokens[theme][fg], b = tokens[theme][bg];
        check("text token pair " + fg + "/" + bg + " in " + theme, !!a && !!b && cr(a, b) >= 4.5, a + " vs " + b);
      }
      for (const [fg, bg] of borderPairs) {
        const a = tokens[theme][fg], b = tokens[theme][bg];
        check("border token pair " + fg + "/" + bg + " in " + theme, !!a && !!b && cr(a, b) >= 3.0, a + " vs " + b);
      }
    }
  }
  const styleBlock = (page.match(/<style>([\s\S]*?)<\/style>/i) || ["", ""])[1].replace(/\/\*[\s\S]*?\*\//g, "");
  const purpleName = /\b(purple|violet|indigo|magenta|plum|lavender|rebeccapurple|blueviolet)\b/i.exec(styleBlock);
  check("zero named purple/violet colors in CSS", !purpleName, purpleName && purpleName[0]);
  const rgbToHsl = (r, g, b) => {
    r /= 255; g /= 255; b /= 255;
    const max = Math.max(r, g, b), min = Math.min(r, g, b), l = (max + min) / 2;
    if (max === min) return [0, 0, l * 100];
    const d = max - min;
    const s = l > 0.5 ? d / (2 - max - min) : d / (max + min);
    const h = max === r ? (g - b) / d + (g < b ? 6 : 0) : max === g ? (b - r) / d + 2 : (r - g) / d + 4;
    return [h * 60, s * 100, l * 100];
  };
  const hexes = [...styleBlock.matchAll(/#([0-9a-fA-F]{6})\b/g)].map(m => m[1]);
  for (const h of hexes) {
    const r = parseInt(h.slice(0, 2), 16), g = parseInt(h.slice(2, 4), 16), b = parseInt(h.slice(4, 6), 16);
    const [hue, sat] = rgbToHsl(r, g, b);
    const isPurpleHue = sat >= 15 && hue >= 235 && hue <= 322;
    check("no purple hex #" + h + " in CSS (hue=" + Math.round(hue) + ")", !isPurpleHue);
  }
  check("f0482 ruling-bar style present", page.includes("ruling-bar"));
  check("f0482 option-card / q-card style present", page.includes("option-card") || page.includes("q-card"));
}

/* ---- 2. live.js token hygiene, read-only mode, POST forms, shortcuts, and XSS */
const SECRET = "a1".repeat(32);
const HOSTILE = '"><img src=x onerror=1>';
const HASH1 = "1".repeat(64);
const QHASH = "2".repeat(64);

function makeHarness(initHash, postHandlers) {
  const els = {}, fetchCalls = [], storageSets = [], handlers = {}, docHandlers = {};
  const elOf = sel => {
    if (!els[sel]) {
      let html = "";
      els[sel] = {
        id: sel.replace(/^#/, ""),
        hidden: sel === "#modal",
        value: "",
        scrollTop: 0,
        dataset: {},
        className: "",
        get innerHTML() { return html; },
        set innerHTML(v) { html = v; },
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
      version: 2, at: 100, run: "20261129T000000Z-aaaa", scope: "",
      themes: [{
        id: "alpha", title: "Alpha", purpose: "First",
        rafts: [{
          id: "R0001", title: "Raft One", single: true,
          tickets: [{
            id: "c0001", title: "Ticket " + HOSTILE, unit: "R0001", unitTitle: "Raft One", tributary: "alpha",
            state: "waits", why: "no approval", place: "origin/main", hash: HASH1, project: "pickman",
            idea: { problem: "P", solution: "S" }, design: [{ heading: "Arch", text: "D" }], guesses: [], reviews: [], links: {},
          }],
        }],
      }],
      questions: [{
        id: "f0010", title: "Blocked " + HOSTILE, project: "pickman", tributary: "alpha", source: "dispatch",
        path: ".cache/dispatch/f0010/questions.md", sha256: QHASH, raw: "## Q1\n" + HOSTILE,
        sections: [{ key: "Q1", heading: "Q1: Pick " + HOSTILE, prompt: "Choose " + HOSTILE, options: [{ key: "A", label: "Choice " + HOSTILE, cost: "cheap" }] }],
      }],
    },
  };
  const THEMES = { state: "ok", facts: { version: 1, at: 100, live: true, themes: [{ id: "alpha", project: "pickman", title: "Alpha", purpose: "First", counts: { done: 0, flight: 0, approval: 1, owner: 1, open: 2 }, workers: [], units: [] }] } };
  const esc = eval(/const esc = (s => String\(s == null[^\n]*);\n/.exec(page)[1]);
  const box = {
    location: { protocol: "http:", hash: initHash || "" },
    history: {
      replaced: [],
      replaceState(_s, _t, u) { this.replaced.push(u); box.location.hash = u; },
    },
    localStorage: { setItem(k, v) { storageSets.push(["local", k, v]); }, getItem() { return null; } },
    sessionStorage: { setItem(k, v) { storageSets.push(["session", k, v]); }, getItem() { return null; } },
    console: { error() {} },
    st: { view: "approvals", route: { view: "approvals", kind: null, id: "c0001" }, sel: "c0001" },
    sim: { sel: null },
    NAV: [["themes", "river", "Themes"], ["approvals", "inbox", "Approvals"], ["workers", "robot", "Workers"]],
    WSTATE: { working: ["c-ok", "spark", "Working"], idle: ["c-trib", "moon", "Idle"], lost: ["c-risky", "alert", "Lost"] },
    esc, mono: s => '<span class="mono">' + esc(s) + "</span>", ic: n => '<svg class="' + n + '"/>',
    fmtDur: ms => ms + "ms", ptTime: () => "00:00:00", pl: (n, w) => n + " " + w + (n === 1 ? "" : "s"),
    $: sel => elOf(sel), $$: () => [], withFocus: f => f(), ensurePage(k) { elOf("#view").dataset.page = k; },
    renderDetail() {}, updateLive() {}, queue: () => ({}), queueHtml: () => "", renderWorkers() {}, liveText: () => ["ok", "0"],
    renderView() {},
    parseRoute() { return { view: "approvals", kind: null, id: null }; },
    applyRoute() {},
    fetch(url, init) {
      const m = (init && init.method) || "GET";
      const hdrs = (init && init.headers) || {};
      const bodyObj = init && init.body ? JSON.parse(init.body) : null;
      fetchCalls.push({ method: m, url, headers: hdrs, body: bodyObj });
      if (m === "GET") {
        const resBody = url === "/api/approvals" ? APPROVALS : url === "/api/themes" ? THEMES : { seq: 1, now: 100, workers: [], claims: [] };
        return Promise.resolve({ ok: true, status: 200, headers: { get: () => null }, text: () => Promise.resolve(JSON.stringify(resBody)), json: () => Promise.resolve(resBody) });
      }
      const h = (postHandlers && postHandlers[url]) || (() => ({ ok: true }));
      const out = h(bodyObj, hdrs);
      return Promise.resolve({ ok: true, status: 200, headers: { get: () => null }, text: () => Promise.resolve(JSON.stringify(out)), json: () => Promise.resolve(out) });
    },
    EventSource: function () { this.readyState = 1; },
    setInterval() {}, setTimeout(f) { f(); },
    addEventListener(type, fn) { (handlers[type] = handlers[type] || []).push(fn); },
    document: {
      cookie: "",
      body: { appendChild() {} },
      getElementById: id => elOf("#" + id),
      createElement: () => ({ dataset: {}, className: "", innerHTML: "", setAttribute() {} }),
      addEventListener(type, fn) { (docHandlers[type] = docHandlers[type] || []).push(fn); },
    },
  };
  vm.createContext(box);
  box.globalThis = box;
  vm.runInContext(code, box);
  return {
    box, fetchCalls, storageSets, elOf,
    key(k, extra) {
      for (const f of docHandlers.keydown || []) f(Object.assign({ key: k, preventDefault() {}, target: { tagName: "BODY" } }, extra || {}));
    },
  };
}

const flush = async () => { for (let i = 0; i < 15; i++) await new Promise(r => setImmediate(r)); };

(async () => {
  // Owner session boot
  const owner = makeHarness("#t=" + SECRET);
  await flush();
  check("URL fragment stripped immediately on load", !owner.box.location.hash.includes("t="), owner.box.location.hash);
  check("token never stored in localStorage/sessionStorage", owner.storageSets.length === 0);
  check("token never stored in cookie", owner.box.document.cookie === "");
  check("token never leaked on global window or LIVE", !JSON.stringify(owner.box.LIVE || {}).includes(SECRET) && !("OWNER_TOKEN" in owner.box));
  for (const g of owner.fetchCalls.filter(c => c.method === "GET")) {
    check("GET " + g.url + " sends no X-ZN-Owner header", !g.headers["X-ZN-Owner"]);
  }

  const domHtml = owner.elOf("#pg-body").innerHTML;
  check("untrusted hostile text in questions/titles is escaped", !domHtml.includes("<img src=x") && !domHtml.includes('onerror=1">'));

  // Keyboard shortcuts
  owner.key("a");
  await flush();
  const appPost = owner.fetchCalls.find(c => c.url === "/api/approve");
  check("key a triggers POST /api/approve with X-ZN-Owner", !!appPost && appPost.headers["X-ZN-Owner"] === SECRET && appPost.body && appPost.body.hash === HASH1);

  owner.key("a", { target: { tagName: "TEXTAREA" } });
  await flush();
  check("key a ignored while typing in TEXTAREA", owner.fetchCalls.filter(c => c.url === "/api/approve").length === 1);

  owner.key("r");
  await flush();
  check("key r opens rework panel", owner.elOf("#pg-body").innerHTML.includes("rework") || !owner.elOf("#modal").hidden);

  owner.key("i");
  await flush();
  check("key i opens New Idea modal", !owner.elOf("#modal").hidden && owner.elOf("#modal").innerHTML.includes("idea"));
  owner.key("Escape");

  // Preserve step 6's n/N and j/k navigation, keep 1-4 and T unbound
  owner.key("n");
  owner.key("N");
  check("n/N do not trigger New Idea modal", owner.elOf("#modal").hidden);
  owner.key("j");
  await flush();
  owner.key("q");
  await flush();
  check("key j navigates and key q targets open blocking question", !owner.elOf("#modal").hidden || owner.elOf("#pg-body").innerHTML.includes("Q1") || owner.fetchCalls.some(c => c.url === "/api/answer"));

  owner.key("1"); owner.key("2"); owner.key("3"); owner.key("4"); owner.key("T");
  check("keys 1-4 and T do not switch views", owner.box.st.view === "approvals");

  // Read-only session boot (no token)
  const ro = makeHarness("#/approvals");
  await flush();
  const roHtml = ro.elOf("#pg-body").innerHTML + ro.elOf("#top").innerHTML;
  check("read-only mode mentions ./zn app --owner", roHtml.includes("./zn app --owner"));
  check("read-only mode renders disabled controls", /disabled/.test(roHtml));
  ro.key("a"); ro.key("r"); ro.key("q"); ro.key("i");
  await flush();
  check("read-only mode fires zero POST requests on shortcuts", ro.fetchCalls.filter(c => c.method === "POST").length === 0);

  if (failed) {
    console.error(failed + " case(s) failed");
    process.exit(1);
  }
  console.log("app-owner-ui: ok");
})().catch(e => {
  console.error("app-owner-ui crashed:", e && e.stack || e);
  process.exit(1);
});
