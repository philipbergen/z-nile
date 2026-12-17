"use strict";
const fs = require("fs");
const path = require("path");
const vm = require("vm");

const dir = process.argv[2];
const code = fs.readFileSync(path.join(dir, "live.js"), "utf8");
const page = fs.readFileSync(path.join(dir, "index.html"), "utf8");
const escLine = /const esc = (s => String\(s == null[^\n]*);\n/.exec(page);
if (!escLine) { console.error("missing esc in index.html"); process.exit(1); }

let failed = 0;
function check(name, ok, detail) {
  if (!ok) { failed++; console.error("FAIL " + name + (detail ? ": " + detail : "")); }
}

// Check static source: no localStorage, sessionStorage, or document.cookie usage in live.js
check("live.js never uses localStorage/sessionStorage/cookie", !/\b(localStorage|sessionStorage|cookie)\b/.test(code));

const replacedHashes = [];
const fetchCalls = [];
const els = {};
const box = {
  location: { protocol: "http:", hash: "#/setup#t=deadbeef01234567" },
  history: {
    replaceState(_st, _t, nextUrl) {
      replacedHashes.push(nextUrl);
      const hi = String(nextUrl).indexOf("#");
      box.location.hash = hi >= 0 ? String(nextUrl).slice(hi) : "";
    }
  },
  parseRoute() {
    const h = String(box.location.hash || "").replace(/^#\/?/, "").split("/")[0] || "themes";
    return { view: h, kind: null, id: null };
  },
  applyRoute() { box.st.view = box.parseRoute().view; },
  console: { error() {} },
  st: { view: "setup", route: {} },
  sim: { sel: "x" },
  NAV: [["workers", "robot", "Workers"], ["approvals", "inbox", "Approvals"], ["settings", "gear", "Settings", 1]],
  WSTATE: { working: ["c-ok", "spark", "Working"], idle: ["c-trib", "moon", "Idle"], lost: ["c-risky", "alert", "Lost"] },
  esc: eval(escLine[1]),
  mono: s => '<span class="mono">' + box.esc(s) + "</span>",
  ic: n => '<svg class="' + n + '"/>',
  fmtDur: ms => Math.floor(ms / 1000) + " s",
  ptTime: () => "00:00:00",
  pl: (n, w) => n + " " + w + (n === 1 ? "" : "s"),
  $: id => els[id] || (els[id] = { scrollTop: 0, innerHTML: "" }),
  $$: () => [],
  withFocus: f => f(),
  ensurePage() {},
  renderDetail() {},
  updateLive() {},
  queue: () => ({}),
  queueHtml: () => "<aside/>",
  renderWorkers() {},
  renderView() {},
  liveText: () => ["sim", "0"],
  fetch(url, init) {
    fetchCalls.push({ url, init: init || {} });
    return new Promise(() => {});
  },
  EventSource: function () { this.readyState = 1; },
  setInterval() {},
  setTimeout() {},
  addEventListener() {},
  document: {
    body: { appendChild(e) { if (e.id) els[e.id] = e; } },
    getElementById: id => els[id] || null,
    createElement: () => ({ dataset: {}, className: "", innerHTML: "", setAttribute() {} }),
    addEventListener() {},
  },
};
vm.createContext(box);
box.globalThis = box;
vm.runInContext(code, box);

check("token stripped from location.hash via replaceState", replacedHashes.length > 0 && !box.location.hash.includes("deadbeef01234567"), JSON.stringify({ replacedHashes, hash: box.location.hash }));
check("token is never exposed on globalThis", !Object.values(box).some(v => typeof v === "string" && v.includes("deadbeef01234567")));
const setupNav = Array.isArray(box.NAV) ? box.NAV.find(x => x[0] === "setup") : null;
check("Setup entry (when NAV lists it) is enabled over http", !setupNav || !setupNav[3], JSON.stringify(box.NAV));
check("initial startup does not fetch /api/setup before Setup view is shown", !fetchCalls.some(c => c.url === "/api/setup"), JSON.stringify(fetchCalls));

box.st.view = "setup";
box.renderView();
const setupGet = fetchCalls.find(c => c.url === "/api/setup");
check("Setup view sends X-Zn-Token on GET /api/setup", !!setupGet && setupGet.init && setupGet.init.headers && setupGet.init.headers["X-Zn-Token"] === "deadbeef01234567", JSON.stringify(fetchCalls));

const R = box.LiveApp.make({ esc: box.esc, mono: box.mono, ic: box.ic, WSTATE: box.WSTATE, fmtDur: box.fmtDur, ptTime: box.ptTime, pl: box.pl, now: () => 10000 });
check("R.setup exists", !!R.setup && typeof R.setup.view === "function");
if (R.setup && typeof R.setup.view === "function") {
  const locked = R.setup.view({ hasToken: false, err: null, data: null });
  check("locked Setup view names zn app --owner", locked.includes("zn app --owner"));
  const HOSTILE = '"><img src=x onerror=1>';
  const html = R.setup.view({
    hasToken: true,
    err: null,
    data: {
      mode: "in-repo",
      recommended_mode: "in-repo",
      project: HOSTILE,
      test_command: HOSTILE,
      webhook_url: "",
      clis: [{ name: "agy", installed: true, models: [{ id: "gemini-4-neon-high", label: "Gemini 4 Neon", family: "gemini-4-neon", effort: "high", is_new: true }] }],
      warnings: {
        xhigh: [{ activity: "code", level: "risky", cli: "agy", model: "gemini-4-hydrogen-xhigh" }],
        same_family: [{ writer: "code", reviewer: "final-review", level: "normal", family: "gemini-4-hydrogen" }],
      },
    },
  });
  check("Setup view escapes hostile strings", !html.includes("<img") && html.includes("&quot;&gt;&lt;img"));
  check("Setup view shows NEW badge, xhigh warning, and same-family flag", /new/i.test(html) && /xhigh/i.test(html) && /same-model=yes|same model family/i.test(html));
}

process.exit(failed ? 1 : 0);
