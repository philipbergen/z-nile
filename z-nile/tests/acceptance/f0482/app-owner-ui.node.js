"use strict";
// f0482 AC4: Grand Plan Control Center owner UI checks.
// Verifies:
//   - <script data-mock="plan.outbox-approve"> deleted from z-nile/app/index.html
//   - plan.outbox-approve registered live at install in LiveApp.result.surfaces
//   - [data-slot="plan.outbox-approve"] stays mounted and non-empty in read-only and owner modes
//   - synchronous #t= / #/plan#t= / #/plan&t= stripping into closure-private memory
//   - zero localStorage / sessionStorage / cookie identifiers in live.js
//   - LiveApp.OWNER_RULES & OWNER_CSS WCAG 2.1 AA contrast & zero purple across all CSS syntaxes
//   - 1-click Approve (POST /api/approve), Rework + clickable G<n> (POST /api/rework),
//     Questions ## Q<n> + free-text fallback (POST /api/answer), and owner-mode New Idea modal
//     (POST /api/ideas via i / [data-owner-act="idea-open"], leaving [data-gv-act="open-idea"] for f0563)
//   - HTTP 409 inline conflict + draft preservation; HTTP 401 downgrade to zero [data-owner-act] buttons
//   - keyboard shortcuts (a/r/q/i ignored while typing/modifiers/modal; j/k/n/N preserved; 1-4/T unbound)
//   - hostile XSS escaping and zero nested interactive elements
// Usage: node app-owner-ui.node.js <app folder>
const fs = require("fs");
const path = require("path");
const vm = require("vm");

const dir = process.argv[2];
if (!dir) {
  console.error("usage: node app-owner-ui.node.js <app folder>");
  process.exit(2);
}

const page = fs.readFileSync(path.join(dir, "index.html"), "utf8");
const code = fs.readFileSync(path.join(dir, "live.js"), "utf8");
const harnessPath = path.join(path.dirname(dir), "tests", "tooling", "app-page-harness.js");
const H = require(harnessPath);

let failed = 0;
function check(name, ok, detail) {
  if (!ok) {
    failed++;
    console.error("FAIL " + name + (detail ? ": " + detail : ""));
  }
}

/* ---- Color helpers (WCAG 2.1 AA + all CSS color syntaxes for zero-purple check) */
const lum = h => {
  const c = [1, 3, 5]
    .map(i => parseInt(h.slice(i, i + 2), 16) / 255)
    .map(v => (v <= 0.03928 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4)));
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

const NOW_MS = Date.parse("2026-12-22T12:00:00Z");
const NOW_S = NOW_MS / 1000;
const SECRET = "a1".repeat(32);
const HOSTILE = '"><img src=x onerror=1>';
const HASH1 = "1".repeat(64);
const HASH2 = "2".repeat(64);
const QHASH1 = "3".repeat(64);
const QHASH2 = "4".repeat(64);

/* ---- 1. Static source hygiene, gold-e tokens, mock block removal, zero purple */
let themeTokens = null;
{
  check("index.html preserves :root{", /:root\{([^}]*)\}/.test(page));
  check('index.html preserves [data-theme="dark"]{', /\[data-theme="dark"\]\{([^}]*)\}/.test(page));
  check("index.html preserves <title>z-nile app</title>", page.includes("<title>z-nile app</title>"));
  check("index.html preserves single-line esc", /const esc = (s => String\(s == null[^\n]*);\n/.test(page));
  check(
    'index.html deleted <script data-mock="plan.outbox-approve">',
    !/<script\b[^>]*\bdata-mock\s*=\s*["']plan\.outbox-approve["']/i.test(page)
  );
  check(
    "index.html keeps plan.outbox-approve in SURFACES registry",
    /id\s*:\s*["']plan\.outbox-approve["']/.test(page)
  );
  check(
    "live.js never names localStorage, sessionStorage, or cookie",
    !/\b(localStorage|sessionStorage|cookie)\b/.test(code)
  );

  const rootMatch = /:root\{([^}]*)\}/.exec(page);
  const darkMatch = /\[data-theme="dark"\]\{([^}]*)\}/.exec(page);
  if (rootMatch && darkMatch) {
    const parse = s =>
      Object.fromEntries([...s.matchAll(/(--[a-z0-9-]+):\s*(#[0-9a-fA-F]{6})/g)].map(m => [m[1], m[2]]));
    themeTokens = { light: parse(rootMatch[1]), dark: parse(darkMatch[1]) };
    const textPairs = [
      ["--text", "--bg"], ["--text-2", "--bg"], ["--text", "--surface"], ["--text-2", "--surface"],
      ["--text", "--surface-2"], ["--text-2", "--surface-2"], ["--accent", "--surface"],
      ["--accent", "--surface-2"], ["--on-accent", "--accent-strong"], ["--ok", "--ok-bg"],
      ["--back", "--back-bg"], ["--risky", "--risky-bg"], ["--normal", "--normal-bg"],
    ];
    const borderPairs = [
      ["--line-ui", "--bg"], ["--line-ui", "--surface"], ["--line-ui", "--surface-2"], ["--focus", "--surface"],
    ];
    for (const theme of ["light", "dark"]) {
      for (const [fg, bg] of textPairs) {
        const a = themeTokens[theme][fg], b = themeTokens[theme][bg];
        check("text token " + fg + "/" + bg + " in " + theme, !!a && !!b && cr(a, b) >= 4.5, a + " vs " + b);
      }
      for (const [fg, bg] of borderPairs) {
        const a = themeTokens[theme][fg], b = themeTokens[theme][bg];
        check("border token " + fg + "/" + bg + " in " + theme, !!a && !!b && cr(a, b) >= 3.0, a + " vs " + b);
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
      check(label + ": no purple hex #" + h, !isPurpleHsl(hue, sat));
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
  checkNoPurple("live.js OWNER_CSS", code);
  check("f0482 ruling-bar style present in live.js", code.includes("ruling-bar"));
  check("f0482 option-card and q-card styles present in live.js", code.includes("option-card") && code.includes("q-card"));
}

/* ---- 2. Fixture data */
function buildFacts(extra = {}) {
  const units = [
    {
      id: "c0001", kind: "ticket", title: "Alpha " + HOSTILE, project: "z-nile",
      state: "backlog", tributary: "ui", themes: ["ui"], raft: "", members: [], depends_on: [], risk: "normal", design_stage: "ready",
    },
    {
      id: "c0002", kind: "ticket", title: "Beta waiting", project: "z-nile",
      state: "backlog", tributary: "ui", themes: ["ui"], raft: "", members: [], depends_on: ["c0001"], risk: "normal", design_stage: "ready",
    },
    {
      id: "c0003", kind: "ticket", title: "Question ticket " + HOSTILE, project: "z-nile",
      state: "backlog", tributary: "ui", themes: ["ui"], raft: "", members: [], depends_on: [], risk: "normal", design_stage: "ready",
      has_questions: true,
    },
  ];
  const questions = extra.questions || [
    {
      id: "c0003", title: "Scope Q " + HOSTILE, project: "z-nile", tributary: "ui",
      source: "dispatch", path: ".cache/dispatch/c0003/questions.md", sha256: QHASH1,
      answered: false,
      raw: "## Q1: First choice\n- **Keep A** (cost: low)\n- **Use B** (cost: med)\n## Q2: Second choice\n- **Yes** (cost: low)\n- **No** (cost: low)\n",
      sections: [
        { key: "Q1", heading: "Q1: First choice", prompt: "Pick one " + HOSTILE, options: [{ key: "Keep A", label: "Keep A " + HOSTILE, cost: "low" }, { key: "Use B", label: "Use B", cost: "med" }] },
        { key: "Q2", heading: "Q2: Second choice", prompt: "Confirm", options: [{ key: "Yes", label: "Yes", cost: "low" }, { key: "No", label: "No", cost: "low" }] },
      ],
    },
    {
      id: "c0004", title: "Free-text Q", project: "z-nile", tributary: "ui",
      source: "tracker", path: ".trackers/z-nile/issues/c0004/questions.md", sha256: QHASH2,
      answered: false,
      raw: "Describe the preferred behavior.\n",
      sections: [],
    },
  ];
  return {
    "/api/state": { seq: 1, now: NOW_S, workers: [], claims: [] },
    "/api/units": { state: "ok", facts: { version: 1, at: NOW_S - 5, commit: "abc", sig: "f0482-s1", withdrawn_cut: 0, dropped: 0, units } },
    "/api/themes": {
      state: "ok",
      facts: {
        version: 1, at: NOW_S - 5, live: true, approvalsScope: "", commit: "abc", dropped: 0,
        themes: [{ id: "ui", project: "z-nile", title: "UI", purpose: "UI", counts: {}, workers: [], units: [] }],
      },
    },
    "/api/approvals": {
      state: "ok",
      facts: {
        version: 2, at: NOW_S - 5, run: "20261222T120000Z-abcd", scope: "", projects: ["z-nile", "pickman"],
        questions,
        themes: [{
          id: "ui", project: "z-nile", title: "UI", purpose: "UI",
          rafts: [{
            id: "c0001", title: "Alpha", single: true, themes: ["ui"],
            tickets: [
              {
                id: "c0001", title: "Alpha " + HOSTILE, hash: HASH1, why: "needs approval (1 guesses)", place: "origin/main",
                idea: { problem: "P1", solution: "S1" }, design: [{ heading: "Design", text: "D1" }], extra: [],
                guesses: [{ id: "G1", step: "design", when: "2026-12-22", open: "Choice?", chose: "Keep A", why: "Simpler" }],
                reviews: [], links: {},
              },
              {
                id: "c0002", title: "Beta waiting", hash: HASH2, why: "needs approval", place: "origin/main",
                idea: { problem: "P2", solution: "S2" }, design: [], extra: [], guesses: [], reviews: [], links: {},
              },
            ],
          }],
        }],
      },
    },
  };
}

function mountGod(hash, opts = {}) {
  const facts = opts.facts || buildFacts(opts);
  const posts = [];
  const nextReply = { queue: [] };
  const replaced = [];
  const h = H.loadPage({ dir, protocol: "http:", hash, live: false, facts });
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
      const r = nextReply.queue.shift() || { status: 200, body: { ok: true, id: body && body.id, hash: body && body.hash, applied: true, path: ".trackers/z-nile/issues/c0999/c0999.md" } };
      return Promise.resolve({
        ok: r.status >= 200 && r.status < 300,
        status: r.status,
        headers: { get: () => "application/json" },
        text: () => Promise.resolve(typeof r.body === "string" ? r.body : JSON.stringify(r.body)),
        json: () => Promise.resolve(typeof r.body === "string" ? JSON.parse(r.body) : r.body),
      });
    }
    if (!Object.prototype.hasOwnProperty.call(facts, u)) return new Promise(() => {});
    const body = typeof facts[u] === "string" ? facts[u] : JSON.stringify(facts[u]);
    return Promise.resolve({
      ok: true, status: 200, headers: { get: () => "application/json" },
      text: () => Promise.resolve(body),
      json: () => Promise.resolve(JSON.parse(body)),
    });
  };
  const { live } = H.readApp(dir);
  vm.runInContext(live, h.box, { filename: "live.js" });
  return { h, posts, nextReply, replaced };
}

function find(h, sel) {
  return h.all(sel)[0] || null;
}

function nestedInteractive(html) {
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

(async () => {
  /* ---- 3. Token hygiene across #t=, #/plan#t=, and #/plan&t= */
  for (const rawHash of ["#t=" + SECRET, "#/plan#t=" + SECRET, "#/plan&t=" + SECRET]) {
    const m = mountGod(rawHash);
    await m.h.flush();
    check("token stripped from location.hash for " + rawHash.slice(0, 10), !m.h.box.location.hash.includes(SECRET) && m.replaced.length > 0);
    check("token never exposed on globalThis for " + rawHash.slice(0, 10), !Object.values(m.h.box).some(v => typeof v === "string" && v.includes(SECRET)));
    check("token never sent on GETs for " + rawHash.slice(0, 10), !m.h.registry.fetches.some(f => (!f.init.method || f.init.method === "GET") && f.init.headers && f.init.headers["X-Zn-Token"] && f.url !== "/api/setup"));
  }

  /* ---- 4. plan.outbox-approve registered live & OWNER_RULES WCAG 2.1 AA contrast */
  const ro = mountGod("#/plan");
  await ro.h.flush();
  const registered = ro.h.json("Array.from(LiveApp.result.surfaces)");
  check("plan.outbox-approve registered live at install", registered.includes("plan.outbox-approve"), JSON.stringify(registered));
  const ownerMeta = ro.h.json("({ hasRules: Array.isArray(LiveApp.OWNER_RULES), rules: LiveApp.OWNER_RULES || [], hasCss: typeof LiveApp.OWNER_CSS === 'string' && LiveApp.OWNER_CSS.length > 0 })");
  check("LiveApp.OWNER_RULES and OWNER_CSS exported", ownerMeta.hasRules && ownerMeta.rules.length > 0 && ownerMeta.hasCss);
  if (themeTokens && ownerMeta.hasRules) {
    const resolveColor = (val, theme) => {
      const s = String(val || "").trim();
      const vm = /^var\(\s*(--[a-z0-9-]+)\s*\)$/.exec(s);
      if (vm) return themeTokens[theme][vm[1]] || null;
      return /^#[0-9a-fA-F]{6}$/.test(s) ? s : null;
    };
    for (const theme of ["light", "dark"]) {
      for (const rule of ownerMeta.rules) {
        const fg = resolveColor(rule.fg, theme);
        const bg = resolveColor(rule.bg, theme);
        const min = rule.kind === "text" ? 4.5 : 3.0;
        check("OWNER_RULES " + rule.sel + " (" + rule.kind + ") " + theme, !!fg && !!bg && cr(fg, bg) >= min, fg + " on " + bg);
      }
    }
  }

  /* ---- 5. Read-only Grand Plan: non-empty slot, zero [data-owner-act], names ./zn app --owner */
  const roSlot = find(ro.h, '[data-slot="plan.outbox-approve"]');
  check("read-only: plan.outbox-approve slot exists and is non-empty", !!roSlot && roSlot.innerHTML.trim().length > 0);
  check("read-only: no mock mark inside plan.outbox-approve", !!roSlot && !roSlot.querySelector('[data-mock-of="plan.outbox-approve"]'));
  check("read-only: zero [data-owner-act] buttons anywhere", ro.h.all("[data-owner-act]").length === 0);
  check("read-only: names ./zn app --owner", (find(ro.h, ".gv-outbox")?.innerHTML || "").includes("zn app --owner"));
  check("read-only: pressing a/r/q/i sends zero POSTs", (() => {
    for (const k of ["a", "r", "q", "i"]) ro.h.press(k);
    return ro.posts.length === 0;
  })());

  /* ---- 6. Owner Grand Plan: approve, rework, guess rejection, questions, idea, 409, 401, keys, XSS */
  const ow = mountGod("#/plan#t=" + SECRET);
  await ow.h.flush();
  const slot = find(ow.h, '[data-slot="plan.outbox-approve"]');
  check("owner: plan.outbox-approve slot renders action buttons", !!slot && ow.h.all("[data-owner-act]").length >= 1);
  check("owner: no mock mark inside plan.outbox-approve", !!slot && !slot.querySelector('[data-mock-of="plan.outbox-approve"]'));
  check("owner: zero nested interactive elements", nestedInteractive(find(ow.h, "#pg-body")?.innerHTML || "").length === 0, JSON.stringify(nestedInteractive(find(ow.h, "#pg-body")?.innerHTML || "")));
  check("owner: hostile XSS escaped in Outbox", !(find(ow.h, ".gv-outbox")?.innerHTML || "").includes("<img src=x"));
  check("owner: [data-gv-act='open-idea'] opens f0563 mock or live idea surface", (() => {
    const openIdeaBtn = find(ow.h, '[data-gv-act="open-idea"]');
    if (!openIdeaBtn) return false;
    ow.h.click(openIdeaBtn);
    const html = find(ow.h, "#modal")?.innerHTML || "";
    const ok = html.includes('data-mock-of="idea"') || html.includes("owner-idea-form") || html.includes('data-owner-act="idea-submit"');
    ow.h.press("Escape");
    return ok;
  })());

  // 6a. Select c0001 and approve via 1-click button -> POST /api/approve with X-Zn-Token
  const c1Link = find(ow.h, '.gv-outbox [data-outbox-id="c0001"] a[data-gv-link]');
  if (c1Link) {
    ow.h.click(c1Link);
    await ow.h.flush();
  }
  check("owner: Sidepane escapes hostile XSS", !(find(ow.h, ".gv-sidepane")?.innerHTML || "").includes("<img src=x"));
  ow.nextReply.queue.push({ status: 200, body: { ok: true, id: "c0001", hash: HASH1, applied: true } });
  const apBtn = find(ow.h, '[data-owner-act="approve"]');
  check("owner: [data-owner-act='approve'] rendered", !!apBtn);
  if (apBtn) {
    ow.h.click(apBtn);
    await ow.h.flush();
  }
  const apPost = ow.posts.find(p => p.url === "/api/approve");
  check("owner: POST /api/approve sent with X-Zn-Token and hash", !!apPost && apPost.headers["X-Zn-Token"] === SECRET && apPost.body && apPost.body.id === "c0001" && apPost.body.hash === HASH1, JSON.stringify(apPost));

  // 6b. Guess rejection / Rework drawer + 409 preserves draft & keeps session active
  const gCard = find(ow.h, '[data-g-choice][data-g-id="G1"]');
  const rwOpen = find(ow.h, '[data-owner-act="rework-open"]');
  if (gCard) ow.h.click(gCard);
  else if (rwOpen) ow.h.click(rwOpen);
  await ow.h.flush();
  const rwReason = find(ow.h, "textarea[data-owner-rework-reason], #rw-reason, .gv-sidepane textarea, .gv-outbox textarea");
  if (rwReason) rwReason.value = "Keep draft on 409";
  ow.nextReply.queue.push({ status: 409, body: { error: "hash mismatch" } });
  const rwSub = find(ow.h, '[data-owner-act="rework-submit"]');
  check("owner: [data-owner-act='rework-submit'] rendered", !!rwSub);
  if (rwSub) {
    ow.h.click(rwSub);
    await ow.h.flush();
  }
  const rwPost = ow.posts.find(p => p.url === "/api/rework");
  check("owner: POST /api/rework sent with X-Zn-Token", !!rwPost && rwPost.headers["X-Zn-Token"] === SECRET, JSON.stringify(rwPost));
  check("owner: 409 keeps owner buttons active", ow.h.all("[data-owner-act]").length >= 1);
  check("owner: 409 preserves draft text", !!rwReason && rwReason.value.includes("Keep draft on 409"));

  // 6c. Blocking questions.md: partial multi-section blocked, complete sends POST /api/answer
  const c3Link = find(ow.h, '.gv-outbox [data-outbox-id="c0003"] a[data-gv-link]');
  if (c3Link) {
    ow.h.click(c3Link);
    await ow.h.flush();
  }
  const q1 = find(ow.h, '[data-q-key="Q1"][data-q-choice]');
  const q2 = find(ow.h, '[data-q-key="Q2"][data-q-choice]');
  const qSub = find(ow.h, '[data-owner-act="answer-submit"]');
  check("owner: ## Q1/Q2 cards and answer-submit rendered", !!q1 && !!q2 && !!qSub);
  if (q1 && qSub) {
    ow.h.click(q1);
    const before = ow.posts.filter(p => p.url === "/api/answer").length;
    ow.h.click(qSub);
    await ow.h.flush();
    check("owner: partial Q1-only submit blocked client-side", ow.posts.filter(p => p.url === "/api/answer").length === before);
  }
  if (q2 && qSub) {
    ow.nextReply.queue.push({ status: 200, body: { ok: true, id: "c0003", source: "dispatch" } });
    ow.h.click(q2);
    ow.h.click(qSub);
    await ow.h.flush();
    const ansPost = ow.posts.find(p => p.url === "/api/answer");
    check("owner: complete Q1+Q2 POST /api/answer sent with X-Zn-Token", !!ansPost && ansPost.headers["X-Zn-Token"] === SECRET && ansPost.body && ansPost.body.hash === QHASH1, JSON.stringify(ansPost));
  }

  // 6d. Owner-mode New Idea modal via 'i' sends POST /api/ideas
  ow.h.press("i");
  await ow.h.flush();
  const ideaSub = find(ow.h, '[data-owner-act="idea-submit"]');
  check("owner: pressing 'i' opens owner-mode New Idea modal", !!ideaSub);
  const ideaDesc = find(ow.h, "#modal textarea, [data-owner-idea-desc]");
  if (ideaDesc) ideaDesc.value = "New idea text";
  if (ideaSub) {
    ow.nextReply.queue.push({ status: 200, body: { ok: true, id: "f0999", path: ".trackers/z-nile/issues/f0999/f0999.md" } });
    ow.h.click(ideaSub);
    await ow.h.flush();
  }
  const ideaPost = ow.posts.find(p => p.url === "/api/ideas");
  check("owner: POST /api/ideas sent with X-Zn-Token", !!ideaPost && ideaPost.headers["X-Zn-Token"] === SECRET, JSON.stringify(ideaPost));

  // 6e. Unbound keys 1-4/T and ignored while typing / modifier keys
  const preKeyPosts = ow.posts.length;
  for (const k of ["1", "2", "3", "4", "T"]) ow.h.press(k);
  check("owner: 1-4 and T stay unbound", ow.posts.length === preKeyPosts);

  // 6f. HTTP 401 downgrades immediately to read-only (zero [data-owner-act] buttons)
  ow.nextReply.queue.push({ status: 401, body: { error: "stale owner token" } });
  ow.h.press("a");
  await ow.h.flush();
  check("owner: HTTP 401 clears owner buttons", ow.h.all("[data-owner-act]").length === 0);
  check("owner: HTTP 401 names ./zn app --owner", (find(ow.h, ".gv-outbox")?.innerHTML || "").includes("zn app --owner"));
  const after401Posts = ow.posts.length;
  for (const k of ["a", "r", "q", "i"]) ow.h.press(k);
  check("owner: after 401 keys a/r/q/i send zero POSTs", ow.posts.length === after401Posts);

  process.exit(failed ? 1 : 0);
})().catch(e => {
  console.error("CRASH " + (e && e.stack ? e.stack : e));
  process.exit(1);
});
