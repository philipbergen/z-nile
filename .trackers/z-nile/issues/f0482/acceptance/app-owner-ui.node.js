"use strict";
// f0482 AC4: Browser SPA synchronous token hygiene (#t=, #/<route>#t=), zero storage/cookie identifiers,
// zero-button read-only mode & HTTP 401 downgrade, blocking questions.md ## Q<n> cards, clickable G<n> guesses,
// all 4 POST flows (/api/approve, /api/rework, /api/answer, /api/ideas) with X-Zn-Token, keyboard shortcuts
// (a, r, q, i, j, k, preserving n/N and omitting 1-4/T), hostile XSS escaping, f0481/app-links invariants,
// zero purple, and WCAG 2.1 AA contrast in light & dark themes.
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

/* ---- 1. Static source hygiene, gold-e tokens, zero purple, WCAG 2.1 AA contrast */
{
  check("app-md compatibility: :root{ has no leading space", /:root\{([^}]*)\}/.test(page));
  check("app-md compatibility: [data-theme=\"dark\"]{ exists", /\[data-theme="dark"\]\{([^}]*)\}/.test(page));
  check("f0481 compatibility: <title>z-nile app</title> preserved", page.includes("<title>z-nile app</title>"));
  const escLine = /const esc = (s => String\(s == null[^\n]*);\n/.exec(page);
  check("app-links compatibility: const esc line preserved", !!escLine);
  // Matches f0483/acceptance/setup-ui.node.js:18 — zero storage/cookie tokens even in comments
  check("live.js never names localStorage, sessionStorage, or cookie", !/\b(localStorage|sessionStorage|cookie)\b/.test(code));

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

  const rgbToHsl = (r, g, b) => {
    r /= 255; g /= 255; b /= 255;
    const max = Math.max(r, g, b), min = Math.min(r, g, b), l = (max + min) / 2;
    if (max === min) return [0, 0, l * 100];
    const d = max - min;
    const s = l > 0.5 ? d / (2 - max - min) : d / (max + min);
    const h = max === r ? (g - b) / d + (g < b ? 6 : 0) : max === g ? (b - r) / d + 2 : (r - g) / d + 4;
    return [h * 60, s * 100, l * 100];
  };
  const checkNoPurple = (label, cssText) => {
    const cleanCss = cssText.replace(/\/\*[\s\S]*?\*\//g, "");
    const purpleName = /\b(purple|violet|indigo|magenta|plum|lavender|rebeccapurple|blueviolet)\b/i.exec(cleanCss);
    check(label + ": zero named purple/violet colors", !purpleName, purpleName && purpleName[0]);
    for (const m of cleanCss.matchAll(/#([0-9a-fA-F]{6})\b/g)) {
      const h = m[1];
      const r = parseInt(h.slice(0, 2), 16), g = parseInt(h.slice(2, 4), 16), b = parseInt(h.slice(4, 6), 16);
      const [hue, sat] = rgbToHsl(r, g, b);
      const isPurpleHue = sat >= 15 && hue >= 235 && hue <= 322;
      check(label + ": no purple hex #" + h + " (hue=" + Math.round(hue) + ")", !isPurpleHue);
    }
  };
  checkNoPurple("index.html CSS", (page.match(/<style>([\s\S]*?)<\/style>/i) || ["", ""])[1]);
  checkNoPurple("live.js injected CSS", code);
  check("f0482 ruling-bar style present in live.js", code.includes("ruling-bar"));
  check("f0482 option-card / q-card style present in live.js", code.includes("option-card") && code.includes("q-card"));
}

/* ---- 2. live.js synchronous token hygiene, read-only zero buttons, 401 downgrade, all 4 POSTs, shortcuts, XSS */
const SECRET = "a1".repeat(32);
const HOSTILE = '"><img src=x onerror=1>';
const HASH1 = "1".repeat(64);
const QHASH = "2".repeat(64);

function interactiveNesting(html) {
  const out = [], stack = [];
  for (const m of html.matchAll(/<(\/?)(a|button)\b[^>]*>/g)) {
    if (m[1]) { const i = stack.lastIndexOf(m[2]); if (i >= 0) stack.length = i; continue; }
    if (stack.length) out.push("<" + m[2] + "> inside <" + stack[stack.length - 1] + ">");
    stack.push(m[2]);
  }
  return out;
}

function makeHarness(initHash, opts) {
  opts = opts || {};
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
  const APPROVALS = opts.emptyApprovals ? {
    state: "ok",
    facts: { version: 2, at: 100, run: "", scope: "", projects: ["pickman"], themes: [], questions: [] },
  } : {
    state: "ok",
    facts: {
      version: 2, at: 100, run: "20261129T000000Z-aaaa", scope: "", projects: ["pickman", "z-nile"],
      themes: [{
        id: "alpha", title: "Alpha", purpose: "First",
        rafts: [{
          id: "R0001", title: "Raft One", single: true,
          tickets: [{
            id: "c0001", title: "Ticket " + HOSTILE, unit: "R0001", unitTitle: "Raft One", tributary: "alpha",
            state: "waits", why: "no approval", place: "origin/main", hash: HASH1, project: "pickman",
            idea: { problem: "P", solution: "S" }, design: [{ heading: "Arch", text: "D" }],
            guesses: [
              { id: "G1", step: "design", when: "2026-11-29", open: "Header name?", chose: "X-Zn-Token", why: "shared", options: ["X-Zn-Token", "X-Other"] },
              { id: "G2", step: "design", when: "2026-11-29", open: "Retry cap?", chose: "3 rounds", why: "risky" },
            ],
            reviews: [], links: {},
          }],
        }],
      }],
      questions: [{
        id: "f0010", title: "Blocked " + HOSTILE, project: "pickman", tributary: "alpha", source: "dispatch",
        path: ".cache/dispatch/f0010/questions.md", sha256: QHASH, raw: "## Q1\n" + HOSTILE, answered: false,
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
      replaceState(_s, _t, u) {
        this.replaced.push(u);
        const hi = String(u).indexOf("#");
        box.location.hash = hi >= 0 ? String(u).slice(hi) : "";
      },
    },
    localStorage: { setItem(k, v) { storageSets.push(["local", k, v]); }, getItem() { return null; } },
    sessionStorage: { setItem(k, v) { storageSets.push(["session", k, v]); }, getItem() { return null; } },
    console: { error() {} },
    st: { view: opts.initView || "approvals", route: { view: opts.initView || "approvals", kind: null, id: "c0001" }, sel: "c0001" },
    sim: { sel: null },
    NAV: [["themes", "river", "Themes"], ["approvals", "inbox", "Approvals"], ["workers", "robot", "Workers"]],
    WSTATE: { working: ["c-ok", "spark", "Working"], idle: ["c-trib", "moon", "Idle"], lost: ["c-risky", "alert", "Lost"] },
    esc, mono: s => '<span class="mono">' + esc(s) + "</span>", ic: n => '<svg class="' + n + '"/>',
    fmtDur: ms => ms + "ms", ptTime: () => "00:00:00", pl: (n, w) => n + " " + w + (n === 1 ? "" : "s"),
    $: sel => elOf(sel), $$: () => [], withFocus: f => f(), ensurePage(k) { elOf("#view").dataset.page = k; },
    renderDetail() {}, updateLive() {}, queue: () => ({}), queueHtml: () => "", renderWorkers() {}, liveText: () => ["ok", "0"],
    renderView() {},
    parseRoute() {
      const h = String(box.location.hash || "").replace(/^#\/?/, "").split("/")[0] || "themes";
      return { view: h, kind: null, id: null };
    },
    applyRoute() { box.st.view = box.parseRoute().view; },
    fetch(url, init) {
      const m = (init && init.method) || "GET";
      const hdrs = (init && init.headers) || {};
      const bodyObj = init && init.body ? JSON.parse(init.body) : null;
      fetchCalls.push({ method: m, url, headers: hdrs, body: bodyObj });
      if (m === "GET") {
        const resBody = url === "/api/approvals" ? APPROVALS : url === "/api/themes" ? THEMES : { seq: 1, now: 100, workers: [], claims: [] };
        return Promise.resolve({ ok: true, status: 200, headers: { get: () => null }, text: () => Promise.resolve(JSON.stringify(resBody)), json: () => Promise.resolve(resBody) });
      }
      const h = (opts.postHandlers && opts.postHandlers[url]) || (() => ({ status: 200, body: { ok: true } }));
      const out = h(bodyObj, hdrs);
      const status = (out && out.status) || 200;
      const payload = out && "body" in out ? out.body : out;
      return Promise.resolve({
        ok: status >= 200 && status < 300,
        status,
        headers: { get: () => null },
        text: () => Promise.resolve(JSON.stringify(payload)),
        json: () => Promise.resolve(payload),
      });
    },
    EventSource: function () { this.readyState = 1; },
    setInterval() {}, setTimeout(f) { f(); },
    addEventListener(type, fn) { (handlers[type] = handlers[type] || []).push(fn); },
    document: {
      title: "z-nile app",
      cookie: "",
      body: { appendChild(e) { if (e && e.id) els["#" + e.id] = e; } },
      getElementById: id => elOf("#" + id),
      createElement: () => ({ dataset: {}, className: "", innerHTML: "", textContent: "", setAttribute() {} }),
      addEventListener(type, fn) { (docHandlers[type] = docHandlers[type] || []).push(fn); },
    },
  };
  vm.createContext(box);
  box.globalThis = box;
  vm.runInContext(code, box);
  return {
    box, fetchCalls, storageSets, elOf, esc,
    key(k, extra) {
      for (const f of docHandlers.keydown || []) f(Object.assign({ key: k, preventDefault() {}, target: { tagName: "BODY" } }, extra || {}));
    },
    click(attrs) {
      const target = {
        dataset: attrs.dataset || {},
        value: attrs.value || "",
        id: attrs.id || "",
        closest(sel) {
          for (const key of Object.keys(attrs.matches || {})) {
            if (sel === key) return attrs.matches[key];
          }
          return null;
        },
      };
      for (const f of docHandlers.click || []) f({ target, preventDefault() {} });
    },
    input(id, value) {
      elOf("#" + id).value = value;
      for (const f of docHandlers.input || []) f({ target: elOf("#" + id) });
    },
    change(id, value) {
      elOf("#" + id).value = value;
      for (const f of docHandlers.change || []) f({ target: elOf("#" + id) });
    },
  };
}

const flush = async () => { for (let i = 0; i < 15; i++) await new Promise(r => setImmediate(r)); };

(async () => {
  // 1. Synchronous #t= stripping BEFORE any async fetch, across bare #t= and #/<route>#t= with empty approvals
  {
    const bare = makeHarness("#t=" + SECRET, { emptyApprovals: true, initView: "themes" });
    check("bare #t= stripped synchronously before flush", !bare.box.location.hash.includes("t=") && bare.box.history.replaced.length > 0, bare.box.location.hash);
    const routed = makeHarness("#/approvals#t=" + SECRET, { emptyApprovals: true, initView: "approvals" });
    check("#/approvals#t= stripped synchronously keeping #/approvals", routed.box.location.hash === "#/approvals" && !routed.box.location.hash.includes(SECRET), routed.box.location.hash);
  }

  // 2. Owner session boot, XSS escaping, f0481/app-links invariants, all 4 POST flows, and shortcuts
  const owner = makeHarness("#/approvals#t=" + SECRET);
  check("owner #t= stripped synchronously before flush", !owner.box.location.hash.includes("t="), owner.box.location.hash);
  await flush();
  check("token never stored in localStorage/sessionStorage", owner.storageSets.length === 0);
  check("token never stored in cookie", owner.box.document.cookie === "");
  check("token never leaked on global window or LIVE", !JSON.stringify(owner.box.LIVE || {}).includes(SECRET) && !("OWNER_TOKEN" in owner.box));
  for (const g of owner.fetchCalls.filter(c => c.method === "GET")) {
    check("GET " + g.url + " sends no X-Zn-Token header", !g.headers["X-Zn-Token"]);
  }

  const domHtml = owner.elOf("#pg-body").innerHTML;
  const escHostile = owner.esc(HOSTILE);
  check("untrusted hostile text in ticket title is rendered escaped", domHtml.includes("Ticket " + escHostile) && !domHtml.includes("<img src=x"));
  check("untrusted hostile text in questions[] queue entry is rendered escaped", domHtml.includes("Blocked " + escHostile));
  check("no nested interactive elements (<a>/<button> inside <a>/<button>)", interactiveNesting(domHtml).length === 0, interactiveNesting(domHtml).join("; "));
  check("f0481 board refresh wording preserved in Approvals view", domHtml.includes("board refresh"));

  // Step 6 n/N guess stepping changes active guess indicator (fails if n/N removed)
  const beforeN = owner.elOf("#pg-body").innerHTML;
  owner.key("n");
  await flush();
  const afterN = owner.elOf("#pg-body").innerHTML;
  check("key n advances active guess from G1 to G2", afterN !== beforeN && afterN.includes("G2"));
  owner.key("N");
  await flush();
  check("key N steps back from G2 to G1", owner.elOf("#pg-body").innerHTML.includes("G1"));

  // Key 'a' triggers POST /api/approve with X-Zn-Token + hash, ignored while typing in TEXTAREA
  owner.key("a");
  await flush();
  const appPost = owner.fetchCalls.find(c => c.url === "/api/approve");
  check("key a triggers POST /api/approve with X-Zn-Token and hash", !!appPost && appPost.headers["X-Zn-Token"] === SECRET && appPost.body && appPost.body.id === "c0001" && appPost.body.hash === HASH1, JSON.stringify(appPost));
  owner.key("a", { target: { tagName: "TEXTAREA" } });
  await flush();
  check("key a ignored while typing in TEXTAREA", owner.fetchCalls.filter(c => c.url === "/api/approve").length === 1);

  // Key 'r' opens rework drawer/form and submitting fires POST /api/rework with X-Zn-Token + stage + reason + hash
  owner.key("r");
  await flush();
  owner.change("ap-stage", "design");
  owner.input("ap-msg", "Need clearer retry contract");
  owner.click({ matches: { "[data-owner-act]": { dataset: { ownerAct: "rework-submit" } } } });
  await flush();
  const rwPost = owner.fetchCalls.find(c => c.url === "/api/rework");
  check("rework submit sends POST /api/rework with X-Zn-Token, stage, reason, and hash", !!rwPost && rwPost.headers["X-Zn-Token"] === SECRET && rwPost.body && rwPost.body.id === "c0001" && rwPost.body.stage === "design" && rwPost.body.reason === "Need clearer retry contract" && rwPost.body.hash === HASH1, JSON.stringify(rwPost));

  // Key 'j' moves to blocking question f0010, renders escaped Q1 heading/option, selects option & posts /api/answer
  owner.key("j");
  await flush();
  const qHtml = owner.elOf("#pg-body").innerHTML;
  check("blocking question Q1 heading and option render escaped", qHtml.includes("Q1: Pick " + escHostile) && qHtml.includes("Choice " + escHostile) && !qHtml.includes("<img src=x"));
  owner.click({ matches: { "[data-q-choice]": { dataset: { qChoice: "Choice " + HOSTILE, qKey: "Q1" } } } });
  owner.key("q");
  await flush();
  const ansPost = owner.fetchCalls.find(c => c.url === "/api/answer");
  check("key q submits POST /api/answer with X-Zn-Token, hash, source, and answers", !!ansPost && ansPost.headers["X-Zn-Token"] === SECRET && ansPost.body && ansPost.body.id === "f0010" && ansPost.body.hash === QHASH && ansPost.body.source === "dispatch" && Array.isArray(ansPost.body.answers) && ansPost.body.answers.length === 1, JSON.stringify(ansPost));

  // Key 'i' opens New Idea modal and submitting fires POST /api/ideas with X-Zn-Token
  owner.key("i");
  await flush();
  check("key i opens New Idea modal", !owner.elOf("#modal").hidden);
  owner.change("idea-kind", "feature");
  owner.change("idea-project", "pickman");
  owner.input("idea-title", "Fast modal idea");
  owner.input("idea-desc", "Capture directly from app");
  owner.click({ matches: { "[data-owner-act]": { dataset: { ownerAct: "idea-submit" } } } });
  await flush();
  const ideaPost = owner.fetchCalls.find(c => c.url === "/api/ideas");
  check("New Idea submit sends POST /api/ideas with X-Zn-Token, kind, project, title, desc", !!ideaPost && ideaPost.headers["X-Zn-Token"] === SECRET && ideaPost.body && ideaPost.body.kind === "feature" && ideaPost.body.project === "pickman" && ideaPost.body.title === "Fast modal idea" && ideaPost.body.desc === "Capture directly from app", JSON.stringify(ideaPost));

  // Keys 1-4 and T remain unbound
  owner.key("1"); owner.key("2"); owner.key("3"); owner.key("4"); owner.key("T");
  check("keys 1-4 and T do not switch views", owner.box.st.view === "approvals");

  // 3. HTTP 401 stale-token downgrade clears token, removes all action buttons, names ./zn app --owner
  {
    const stale = makeHarness("#/approvals#t=" + SECRET, {
      postHandlers: {
        "/api/approve": () => ({ status: 401, body: { error: "invalid or superseded owner token" } }),
      },
    });
    await flush();
    stale.key("a");
    await flush();
    const after401 = stale.elOf("#pg-body").innerHTML + stale.elOf("#top").innerHTML;
    check("HTTP 401 clears owner action buttons", !after401.includes("data-owner-act"));
    check("HTTP 401 names ./zn app --owner", after401.includes("./zn app --owner"));
    const countBefore = stale.fetchCalls.filter(c => c.method === "POST").length;
    stale.key("a"); stale.key("r"); stale.key("q"); stale.key("i");
    await flush();
    check("after HTTP 401 downgrade, shortcuts fire zero further POSTs", stale.fetchCalls.filter(c => c.method === "POST").length === countBefore);
  }

  // 4. Read-only session boot (no token): ZERO action buttons, names ./zn app --owner, zero POSTs on shortcuts
  {
    const ro = makeHarness("#/approvals");
    await flush();
    const roHtml = ro.elOf("#pg-body").innerHTML + ro.elOf("#top").innerHTML;
    check("read-only mode mentions ./zn app --owner", roHtml.includes("./zn app --owner"));
    check("read-only mode renders zero owner action buttons", !roHtml.includes("data-owner-act"));
    ro.key("a"); ro.key("r"); ro.key("q"); ro.key("i");
    await flush();
    check("read-only mode fires zero POST requests on shortcuts and keeps modal hidden", ro.fetchCalls.filter(c => c.method === "POST").length === 0 && ro.elOf("#modal").hidden);
  }

  if (failed) {
    console.error(failed + " case(s) failed");
    process.exit(1);
  }
  console.log("app-owner-ui: ok");
})().catch(e => {
  console.error("app-owner-ui crashed:", e && e.stack || e);
  process.exit(1);
});
