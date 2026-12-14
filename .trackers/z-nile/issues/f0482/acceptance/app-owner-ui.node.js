"use strict";
// f0482 AC4: Browser SPA synchronous token hygiene (#t=, #/<route>#t=, #/<route>&t=), zero storage/cookie identifiers,
// non-vacuous owner action buttons, one-click approval, clickable G<n> option-card rework, blocking questions.md
// ## Q<n> cards, all 4 POST flows (/api/approve, /api/rework, /api/answer, /api/ideas) with X-Zn-Token,
// HTTP 409 inline conflict banner + draft preservation, zero-button read-only mode & HTTP 401 downgrade,
// keyboard shortcuts (a, r, q, i, j, k, preserving n/N and omitting 1-4/T), waitingItems deduplication,
// hostile XSS escaping, f0481/app-links invariants, zero purple (all CSS color syntaxes),
// and LiveApp.OWNER_RULES / OWNER_CSS WCAG 2.1 AA contrast in light & dark themes.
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

/* ---- Color helpers (WCAG 2.1 AA + all CSS color syntaxes for zero-purple check) */
const lum = h => {
  const c = [1, 3, 5].map(i => parseInt(h.slice(i, i + 2), 16) / 255).map(v => v <= 0.03928 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4));
  return 0.2126 * c[0] + 0.7152 * c[1] + 0.0722 * c[2];
};
const cr = (a, b) => {
  const x = lum(a), y = lum(b);
  return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05);
};
const rgbToHsl = (r, g, b) => {
  r /= 255; g /= 255; b /= 255;
  const max = Math.max(r, g, b), min = Math.min(r, g, b), l = (max + min) / 2;
  if (max === min) return [0, 0, l * 100];
  const d = max - min;
  const s = l > 0.5 ? d / (2 - max - min) : d / (max + min);
  const h = max === r ? (g - b) / d + (g < b ? 6 : 0) : max === g ? (b - r) / d + 2 : (r - g) / d + 4;
  return [h * 60, s * 100, l * 100];
};
const isPurpleHsl = (hue, sat) => {
  const h = ((hue % 360) + 360) % 360;
  return sat >= 15 && h >= 235 && h <= 322;
};

/* ---- 1. Static source hygiene, gold-e tokens, zero purple across all CSS syntaxes */
let themeTokens = null;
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
    themeTokens = { light: parse(rootMatch[1]), dark: parse(darkMatch[1]) };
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
        const a = themeTokens[theme][fg], b = themeTokens[theme][bg];
        check("text token pair " + fg + "/" + bg + " in " + theme, !!a && !!b && cr(a, b) >= 4.5, a + " vs " + b);
      }
      for (const [fg, bg] of borderPairs) {
        const a = themeTokens[theme][fg], b = themeTokens[theme][bg];
        check("border token pair " + fg + "/" + bg + " in " + theme, !!a && !!b && cr(a, b) >= 3.0, a + " vs " + b);
      }
    }
  }

  const checkNoPurple = (label, cssText) => {
    const cleanCss = cssText.replace(/\/\*[\s\S]*?\*\//g, "");
    const purpleName = /\b(purple|violet|indigo|magenta|plum|lavender|rebeccapurple|blueviolet)\b/i.exec(cleanCss);
    check(label + ": zero named purple/violet colors", !purpleName, purpleName && purpleName[0]);
    for (const m of cleanCss.matchAll(/#([0-9a-fA-F]{3,8})\b/g)) {
      const h = m[1];
      let r, g, b;
      if (h.length === 3 || h.length === 4) {
        r = parseInt(h[0] + h[0], 16); g = parseInt(h[1] + h[1], 16); b = parseInt(h[2] + h[2], 16);
      } else if (h.length === 6 || h.length === 8) {
        r = parseInt(h.slice(0, 2), 16); g = parseInt(h.slice(2, 4), 16); b = parseInt(h.slice(4, 6), 16);
      } else continue;
      const [hue, sat] = rgbToHsl(r, g, b);
      check(label + ": no purple hex #" + h + " (hue=" + Math.round(hue) + ")", !isPurpleHsl(hue, sat));
    }
    for (const m of cleanCss.matchAll(/\brgba?\(\s*(\d+)\s*[,\s]\s*(\d+)\s*[,\s]\s*(\d+)/gi)) {
      const [hue, sat] = rgbToHsl(Number(m[1]), Number(m[2]), Number(m[3]));
      check(label + ": no purple rgb(" + m[1] + "," + m[2] + "," + m[3] + ")", !isPurpleHsl(hue, sat));
    }
    for (const m of cleanCss.matchAll(/\bhsla?\(\s*(-?\d+(?:\.\d+)?)\s*(?:deg)?\s*[,\s]\s*(\d+(?:\.\d+)?)%/gi)) {
      check(label + ": no purple hsl(" + m[1] + "," + m[2] + "%)", !isPurpleHsl(Number(m[1]), Number(m[2])));
    }
  };
  checkNoPurple("index.html CSS", (page.match(/<style>([\s\S]*?)<\/style>/i) || ["", ""])[1]);
  checkNoPurple("live.js injected CSS", code);
  check("f0482 ruling-bar style present in live.js", code.includes("ruling-bar"));
  check("f0482 option-card / q-card style present in live.js", code.includes("option-card") && code.includes("q-card"));
}

/* ---- 2. live.js synchronous token hygiene, OWNER_RULES contrast, non-vacuous DOM, clicks, POSTs, 409, 401, XSS */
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

const unescAttr = s => String(s).replace(/&quot;/g, '"').replace(/&#39;/g, "'").replace(/&lt;/g, "<").replace(/&gt;/g, ">").replace(/&amp;/g, "&");

function findElementDataset(html, attrName, expectedVal) {
  const re = /<[a-z0-9-]+\b([^>]*)>/gi;
  for (const m of html.matchAll(re)) {
    const attrs = m[1];
    const dataset = {};
    for (const a of attrs.matchAll(/\bdata-([a-z0-9-]+)="([^"]*)"/gi)) {
      const camel = a[1].replace(/-([a-z0-9])/g, (_, ch) => ch.toUpperCase());
      dataset[camel] = unescAttr(a[2]);
    }
    const wantKey = attrName.replace(/^data-/, "").replace(/-([a-z0-9])/g, (_, ch) => ch.toUpperCase());
    if (wantKey in dataset && (expectedVal === undefined || dataset[wantKey] === expectedVal)) {
      return dataset;
    }
  }
  return null;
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
  const THEMES = {
    state: "ok",
    facts: {
      version: 1, at: 100, live: true,
      themes: [{
        id: "alpha", project: "pickman", title: "Alpha", purpose: "First",
        counts: { done: 0, flight: 0, approval: 1, owner: 1, open: 2 },
        workers: [],
        // f0010 appears in both themes.json (phase: "owner") and approvals.json questions[]: must count once!
        units: opts.emptyApprovals ? [] : [{ id: "f0010", title: "Blocked", stage: "design", phase: "owner", holder: "" }],
      }],
    },
  };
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
      head: { appendChild(e) { if (e && e.id) els["#" + e.id] = e; } },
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
  // 1. Synchronous #t= stripping BEFORE any async fetch across #t=, #/<route>#t=, and #/<route>&t=
  {
    const bare = makeHarness("#t=" + SECRET, { emptyApprovals: true, initView: "themes" });
    check("bare #t= stripped synchronously before flush", !bare.box.location.hash.includes("t=") && bare.box.history.replaced.length > 0, bare.box.location.hash);
    const routed = makeHarness("#/approvals#t=" + SECRET, { emptyApprovals: true, initView: "approvals" });
    check("#/approvals#t= stripped synchronously keeping #/approvals", routed.box.location.hash === "#/approvals" && !routed.box.location.hash.includes(SECRET), routed.box.location.hash);
    const ampersand = makeHarness("#/approvals&t=" + SECRET, { emptyApprovals: true, initView: "approvals" });
    check("#/approvals&t= stripped synchronously keeping #/approvals", ampersand.box.location.hash === "#/approvals" && !ampersand.box.location.hash.includes(SECRET), ampersand.box.location.hash);

    // 1b. LiveApp.OWNER_RULES & OWNER_CSS WCAG 2.1 AA verification (like f0437's LiveApp.MD_RULES / MD_CSS)
    const ownerRules = bare.box.LiveApp && bare.box.LiveApp.OWNER_RULES;
    const ownerCss = bare.box.LiveApp && bare.box.LiveApp.OWNER_CSS;
    check("LiveApp.OWNER_RULES exported with text and border rules", Array.isArray(ownerRules) && ownerRules.some(r => r.kind === "text") && ownerRules.some(r => r.kind === "border"));
    check("LiveApp.OWNER_CSS exported with ruling-bar, option-card, and q-card rules", typeof ownerCss === "string" && ownerCss.includes(".ruling-bar") && ownerCss.includes(".option-card") && ownerCss.includes(".q-card"));
    if (Array.isArray(ownerRules) && typeof ownerCss === "string" && themeTokens) {
      const resolveColor = (theme, spec) => {
        const m = /^var\((--[a-z0-9-]+)\)$/.exec(String(spec || "").trim());
        if (m) return themeTokens[theme][m[1]] || null;
        if (/^#[0-9a-fA-F]{6}$/.test(String(spec || "").trim())) return String(spec).trim();
        return null;
      };
      for (const rule of ownerRules) {
        check("OWNER_CSS includes rule selector " + rule.sel, ownerCss.includes(rule.sel), rule.sel);
        const minRatio = rule.kind === "text" ? 4.5 : 3.0;
        for (const theme of ["light", "dark"]) {
          const fg = resolveColor(theme, rule.fg);
          const bg = resolveColor(theme, rule.bg);
          const ratio = fg && bg ? cr(fg, bg) : 0;
          check("OWNER_RULES " + rule.sel + " (" + rule.kind + ") " + rule.fg + "/" + rule.bg + " >= " + minRatio + " in " + theme, !!fg && !!bg && ratio >= minRatio, ratio.toFixed(2));
        }
      }
      // Forbid low-contrast decorative --line on interactive control borders (.option-card, .q-card, button)
      check("OWNER_CSS never uses decorative var(--line) for .option-card borders", !/\.option-card[^}]*border[^;]*var\(--line\)/.test(ownerCss));
    }
  }

  // 2. Owner session boot, non-vacuous rendered controls, XSS escaping, deduped title, clicks, all 4 POSTs, shortcuts
  const owner = makeHarness("#/approvals#t=" + SECRET);
  check("owner #t= stripped synchronously before flush", !owner.box.location.hash.includes("t="), owner.box.location.hash);
  await flush();
  check("token never stored in localStorage/sessionStorage", owner.storageSets.length === 0);
  check("token never stored in cookie", owner.box.document.cookie === "");
  check("token never leaked on global window or LIVE", !JSON.stringify(owner.box.LIVE || {}).includes(SECRET) && !("OWNER_TOKEN" in owner.box));
  for (const g of owner.fetchCalls.filter(c => c.method === "GET")) {
    check("GET " + g.url + " sends no X-Zn-Token header", !g.headers["X-Zn-Token"]);
  }
  // Deduped waiting count: c0001 (approval) + f0010 (question in both approvals.json and themes.json) = 2, NOT 3
  check("waitingItems deduplicates f0010 across approvals.json and themes.json -> (2)", owner.box.document.title.startsWith("(2) "), owner.box.document.title);

  const domHtml = owner.elOf("#pg-body").innerHTML;
  const fullOwnerHtml = domHtml + owner.elOf("#top").innerHTML;
  const escHostile = owner.esc(HOSTILE);
  check("untrusted hostile text in ticket title is rendered escaped", domHtml.includes("Ticket " + escHostile) && !domHtml.includes("<img src=x"));
  check("untrusted hostile text in questions[] queue entry is rendered escaped", domHtml.includes("Blocked " + escHostile));
  check("no nested interactive elements (<a>/<button> inside <a>/<button>)", interactiveNesting(domHtml).length === 0, interactiveNesting(domHtml).join("; "));
  check("f0481 board refresh wording preserved in Approvals view", domHtml.includes("board refresh"));

  // Non-vacuous owner DOM assertions (proves action buttons actually exist before read-only/401 checks assert absence)
  const approveBtnDs = findElementDataset(fullOwnerHtml, "data-owner-act", "approve");
  const reworkOpenDs = findElementDataset(fullOwnerHtml, "data-owner-act", "rework-open");
  const ideaOpenDs = findElementDataset(fullOwnerHtml, "data-owner-act", "idea-open");
  const gAltChoiceDs = findElementDataset(domHtml, "data-g-choice", "X-Other");
  check("owner mode renders [data-owner-act=\"approve\"] button", !!approveBtnDs);
  check("owner mode renders [data-owner-act=\"rework-open\"] button", !!reworkOpenDs);
  check("owner mode renders [data-owner-act=\"idea-open\"] button", !!ideaOpenDs);
  check("owner mode renders clickable G1 alternative option [data-g-choice=\"X-Other\"]", !!gAltChoiceDs && gAltChoiceDs.gId === "G1", JSON.stringify(gAltChoiceDs));
  check("owner mode omits read-only copy-paste --ruling/--apply CLI block", !domHtml.includes("./zn approve --ruling") && !domHtml.includes("./zn approve --apply"));

  // Step 6 n/N guess stepping changes active guess indicator (fails if n/N removed)
  const beforeN = owner.elOf("#pg-body").innerHTML;
  owner.key("n");
  await flush();
  const afterN = owner.elOf("#pg-body").innerHTML;
  check("key n advances active guess from G1 to G2", afterN !== beforeN && afterN.includes("G2"));
  owner.key("N");
  await flush();
  check("key N steps back from G2 to G1", owner.elOf("#pg-body").innerHTML.includes("G1"));

  // One-click Approve via rendered [data-owner-act="approve"] button, then key 'a' + typing guard
  if (approveBtnDs) {
    owner.click({ matches: { "[data-owner-act]": { dataset: approveBtnDs } } });
    await flush();
  }
  const clickApprovePost = owner.fetchCalls.find(c => c.url === "/api/approve");
  check("clicking rendered Approve button sends POST /api/approve with X-Zn-Token and hash", !!clickApprovePost && clickApprovePost.headers["X-Zn-Token"] === SECRET && clickApprovePost.body && clickApprovePost.body.id === "c0001" && clickApprovePost.body.hash === HASH1, JSON.stringify(clickApprovePost));

  owner.key("a");
  await flush();
  check("key a also triggers POST /api/approve", owner.fetchCalls.filter(c => c.url === "/api/approve").length === 2);
  owner.key("a", { target: { tagName: "TEXTAREA" } });
  await flush();
  check("key a ignored while typing in TEXTAREA", owner.fetchCalls.filter(c => c.url === "/api/approve").length === 2);

  // Clicking non-chosen G1 option card pre-opens rework drawer targeting G1, then submitting fires POST /api/rework
  if (gAltChoiceDs) {
    owner.click({ matches: { "[data-g-choice]": { dataset: gAltChoiceDs } } });
    await flush();
  }
  const afterGClickHtml = owner.elOf("#pg-body").innerHTML;
  const rwSubmitDs = findElementDataset(afterGClickHtml, "data-owner-act", "rework-submit");
  check("clicking G1 non-chosen option renders rework drawer with [data-owner-act=\"rework-submit\"]", !!rwSubmitDs);
  owner.change("ap-stage", "design");
  owner.input("ap-msg", "Prefer X-Other header");
  if (rwSubmitDs) {
    owner.click({ matches: { "[data-owner-act]": { dataset: rwSubmitDs } } });
    await flush();
  }
  const rwPost = owner.fetchCalls.find(c => c.url === "/api/rework");
  check("rework submit sends POST /api/rework with X-Zn-Token, stage, reason, guess G1, and hash", !!rwPost && rwPost.headers["X-Zn-Token"] === SECRET && rwPost.body && rwPost.body.id === "c0001" && rwPost.body.stage === "design" && rwPost.body.reason === "Prefer X-Other header" && rwPost.body.hash === HASH1 && rwPost.body.guess === "G1", JSON.stringify(rwPost));

  // Key 'j' moves to blocking question f0010, renders escaped Q1 heading & [data-q-choice], clicks option & submits
  owner.key("j");
  await flush();
  const qHtml = owner.elOf("#pg-body").innerHTML;
  check("blocking question Q1 heading and option render escaped", qHtml.includes("Q1: Pick " + escHostile) && qHtml.includes("Choice " + escHostile) && !qHtml.includes("<img src=x"));
  const qChoiceDs = findElementDataset(qHtml, "data-q-choice");
  const ansSubmitDs = findElementDataset(qHtml, "data-owner-act", "answer-submit");
  check("blocking question renders [data-q-choice] and [data-owner-act=\"answer-submit\"]", !!qChoiceDs && !!ansSubmitDs, JSON.stringify({ qChoiceDs, ansSubmitDs }));
  if (qChoiceDs) {
    owner.click({ matches: { "[data-q-choice]": { dataset: qChoiceDs } } });
    await flush();
  }
  const qPickedHtml = owner.elOf("#pg-body").innerHTML;
  check("picking Q1 option renders a non-color selected indicator", /aria-(?:pressed|selected)="true"|✓|Selected/i.test(qPickedHtml));
  if (ansSubmitDs) {
    owner.click({ matches: { "[data-owner-act]": { dataset: ansSubmitDs } } });
    await flush();
  }
  const ansPost = owner.fetchCalls.find(c => c.url === "/api/answer");
  check("clicking Submit Answer sends POST /api/answer with X-Zn-Token, hash, source, and answers", !!ansPost && ansPost.headers["X-Zn-Token"] === SECRET && ansPost.body && ansPost.body.id === "f0010" && ansPost.body.hash === QHASH && ansPost.body.source === "dispatch" && Array.isArray(ansPost.body.answers) && ansPost.body.answers.length === 1, JSON.stringify(ansPost));
  owner.key("q");
  await flush();
  check("key q also submits POST /api/answer", owner.fetchCalls.filter(c => c.url === "/api/answer").length === 2);

  // Key 'i' opens New Idea modal with rendered [data-owner-act="idea-submit"], submitting fires POST /api/ideas
  owner.key("i");
  await flush();
  check("key i opens New Idea modal", !owner.elOf("#modal").hidden);
  const modalHtml = owner.elOf("#modal").innerHTML;
  const ideaSubmitDs = findElementDataset(modalHtml, "data-owner-act", "idea-submit");
  check("New Idea modal renders [data-owner-act=\"idea-submit\"]", !!ideaSubmitDs);
  owner.change("idea-kind", "feature");
  owner.change("idea-project", "pickman");
  owner.input("idea-title", "Fast modal idea");
  owner.input("idea-desc", "Capture directly from app");
  if (ideaSubmitDs) {
    owner.click({ matches: { "[data-owner-act]": { dataset: ideaSubmitDs } } });
    await flush();
  }
  const ideaPost = owner.fetchCalls.find(c => c.url === "/api/ideas");
  check("New Idea submit sends POST /api/ideas with X-Zn-Token, kind, project, title, desc", !!ideaPost && ideaPost.headers["X-Zn-Token"] === SECRET && ideaPost.body && ideaPost.body.kind === "feature" && ideaPost.body.project === "pickman" && ideaPost.body.title === "Fast modal idea" && ideaPost.body.desc === "Capture directly from app", JSON.stringify(ideaPost));

  // Keys 1-4 and T remain unbound
  owner.key("1"); owner.key("2"); owner.key("3"); owner.key("4"); owner.key("T");
  check("keys 1-4 and T do not switch views", owner.box.st.view === "approvals");

  // 3. HTTP 409 conflict displays inline error banner AND preserves unsent rework draft text
  {
    const conflict = makeHarness("#/approvals#t=" + SECRET, {
      postHandlers: {
        "/api/rework": () => ({ status: 409, body: { error: "contract hash changed since page load" } }),
      },
    });
    await flush();
    conflict.key("r");
    await flush();
    const cHtml = conflict.elOf("#pg-body").innerHTML;
    const cSubmitDs = findElementDataset(cHtml, "data-owner-act", "rework-submit");
    conflict.change("ap-stage", "design");
    conflict.input("ap-msg", "Keep my unsent rework note intact");
    if (cSubmitDs) {
      conflict.click({ matches: { "[data-owner-act]": { dataset: cSubmitDs } } });
      await flush();
    }
    const after409 = conflict.elOf("#pg-body").innerHTML;
    check("HTTP 409 displays inline conflict reason", after409.includes("contract hash changed since page load"));
    check("HTTP 409 preserves unsent draft text in rework box", after409.includes("Keep my unsent rework note intact") || conflict.elOf("#ap-msg").value === "Keep my unsent rework note intact");
    check("HTTP 409 keeps owner session active (action buttons remain)", after409.includes("data-owner-act"));
  }

  // 4. HTTP 401 stale-token downgrade clears token, removes all action buttons, names ./zn app --owner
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

  // 5. Read-only session boot (no token): ZERO action buttons, names ./zn app --owner, zero POSTs on shortcuts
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
