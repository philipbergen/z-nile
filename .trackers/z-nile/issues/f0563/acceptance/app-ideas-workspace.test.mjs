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
const HASH1 = "1".repeat(64);
const HASH2 = "2".repeat(64);
const HASH3 = "3".repeat(64);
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

const SAMPLE_IDEAS = {
  state: "ok",
  facts: {
    version: 1,
    at: 200,
    commit: "abc1234",
    sig: "sig-ideas-1",
    projects: ["pickman", "z-nile"],
    tributaries: [
      { project: "pickman", id: "gameplay", title: "Gameplay" },
      { project: "z-nile", id: "approval-and-escalation", title: "Approval and escalation" },
    ],
    ideas: [
      {
        id: "f0101",
        type: "feature",
        title: "Captured UI idea " + HOSTILE,
        slug: "captured-ui-idea",
        project: "z-nile",
        tributary: "approval-and-escalation",
        status: "new",
        design: "draft",
        idea: "challenged",
        ideaState: "challenged",
        captured: true,
        hash: HASH1,
        problem: "- Problem line " + HOSTILE,
        solution: "- Solution line " + HOSTILE,
        nonGoals: "- Non-goal line",
        openHuman: [],
        reviews: [
          {
            name: "idea-review-001",
            verdict: "approve",
            findings: [{ id: "F1", text: "Clarify scope " + HOSTILE }],
            answers: [{ id: "F1", text: "revised " + HOSTILE }],
          },
        ],
      },
      {
        id: "d0102",
        type: "defect",
        title: "Queued pickman defect",
        slug: "queued-pickman-defect",
        project: "pickman",
        tributary: "gameplay",
        status: "new",
        design: "draft",
        idea: "queued",
        ideaState: "queued",
        captured: false,
        hash: HASH2,
        problem: "- Ghost corner stutter",
        solution: "",
        nonGoals: "",
        openHuman: [],
        reviews: [],
      },
      {
        id: "c0103",
        type: "chore",
        title: "Paused needs ruling",
        slug: "paused-needs-ruling",
        project: "z-nile",
        tributary: "unsorted",
        status: "new",
        design: "draft",
        idea: "challenged",
        ideaState: "needs-ruling",
        captured: true,
        hash: HASH3,
        problem: "- Needs owner call",
        solution: "- Wait for ruling",
        nonGoals: "",
        openHuman: ["- idea-review-001 F2: Unanswered finding " + HOSTILE],
        reviews: [{ name: "idea-review-001", verdict: "revise", findings: [{ id: "F2", text: "Unanswered finding" }], answers: [] }],
      },
      {
        id: "c0104",
        type: "chore",
        title: "Already in design",
        slug: "already-in-design",
        project: "z-nile",
        tributary: "approval-and-escalation",
        status: "prepared",
        design: "ready",
        idea: "challenged",
        ideaState: "in-design",
        captured: true,
        hash: "4".repeat(64),
        problem: "- Designed problem",
        solution: "- Designed solution",
        nonGoals: "",
        openHuman: [],
        reviews: [],
      },
    ],
  },
};

function makeBox(opts = {}) {
  const els = {};
  const fetches = [];
  const docHandlers = {};
  const handlers = {};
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
  const STATE = {
    seq: 1,
    now: 200,
    workers: [{ id: "claude-42", cli: "claude", state: "working", mode: "session", started: 100, heard: 200, can: ["idea/normal"], holds: { unit: "d0102", activity: "idea", since: 190 } }],
    claims: [{ unit: "d0102", activity: "idea", worker: "claude-42", since: 190 }],
  };
  const THEMES = { state: "ok", facts: { version: 1, at: 200, live: true, themes: [] } };
  const APPROVALS = { state: "ok", facts: { version: 2, at: 200, run: "", scope: "", projects: ["pickman", "z-nile"], themes: [], questions: [] } };
  const UNITS = { state: "ok", facts: { version: 1, at: 200, commit: "abc", sig: "u1", units: [] } };
  const initView = opts.initView || "ideas";
  const initPath = opts.routeId ? `#/${initView}/${opts.routeId}` : `#/${initView}`;
  const baseHash = opts.hash || (opts.readOnly ? initPath : `${initPath}#t=${SECRET}`);
  const box = {
    location: { protocol: "http:", href: "http://127.0.0.1:45555/" + baseHash, pathname: "/", hash: baseHash },
    history: {
      replaceState(_s, _t, nextUrl) {
        const hi = String(nextUrl).indexOf("#");
        box.location.hash = hi >= 0 ? String(nextUrl).slice(hi) : "";
      },
    },
    console: { error() {} },
    st: { view: initView, route: { view: initView, kind: null, id: opts.routeId || null }, sel: null },
    sim: { sel: null },
    NAV: [
      ["approvals", "inbox", "Approvals"],
      ["workers", "robot", "Workers"],
      ["settings", "gear", "Settings", 1],
    ],
    WSTATE: {
      working: ["c-ok", "spark", "Working"],
      idle: ["c-trib", "moon", "Idle"],
      lost: ["c-risky", "alert", "Lost"],
    },
    esc,
    mono: (s) => '<span class="mono">' + esc(s) + "</span>",
    ic: (n) => '<svg class="' + n + '"/>',
    fmtDur: (ms) => ms + "ms",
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
    queue: () => ({}),
    queueHtml: () => "",
    renderWorkers() {},
    liveText: () => ["ok", "0"],
    renderView() {},
    parseRoute() {
      const h = String(box.location.hash || "").replace(/^#\/?/, "").split("/")[0] || "approvals";
      return { view: h, kind: null, id: null };
    },
    applyRoute() {
      const r = box.parseRoute();
      box.st.route = r;
      box.st.view = r.view;
      box.renderView();
    },
    fetch(fUrl, init) {
      const m = (init && init.method) || "GET";
      const hdrs = (init && init.headers) || {};
      const body = init && init.body ? JSON.parse(init.body) : null;
      fetches.push({ method: m, url: fUrl, headers: hdrs, body });
      if (m === "GET") {
        if (fUrl === "/api/ideas/list") {
          if (hdrs["If-None-Match"] === '"i1"') {
            return Promise.resolve({ ok: false, status: 304, headers: { get: () => '"i1"' }, text: () => Promise.resolve(""), json: () => Promise.resolve({}) });
          }
          const resp = opts.ideasResp || SAMPLE_IDEAS;
          return Promise.resolve({
            ok: true,
            status: 200,
            headers: { get: (n) => (String(n).toLowerCase() === "etag" ? '"i1"' : null) },
            text: () => Promise.resolve(JSON.stringify(resp)),
            json: () => Promise.resolve(JSON.parse(JSON.stringify(resp))),
          });
        }
        const resBody =
          fUrl === "/api/approvals"
            ? APPROVALS
            : fUrl === "/api/themes"
              ? THEMES
              : fUrl === "/api/units"
                ? UNITS
                : STATE;
        return Promise.resolve({
          ok: true,
          status: 200,
          headers: { get: () => null },
          text: () => Promise.resolve(JSON.stringify(resBody)),
          json: () => Promise.resolve(resBody),
        });
      }
      const handler = opts.postHandlers && opts.postHandlers[fUrl];
      const out = handler ? handler(body, hdrs) : { status: 200, body: { ok: true, id: body && body.id, hash: "9".repeat(64), idea: "queued", scopeChanged: true } };
      return Promise.resolve({
        ok: out.status >= 200 && out.status < 300,
        status: out.status,
        headers: { get: () => null },
        text: () => Promise.resolve(JSON.stringify(out.body)),
        json: () => Promise.resolve(out.body),
      });
    },
    EventSource: function () {
      box.es = this;
      this.readyState = 1;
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
    click(matches) {
      const target = { closest: (sel) => matches[sel] || null };
      for (const f of docHandlers.click || []) f({ target, preventDefault() {} });
    },
    change(target) {
      for (const f of docHandlers.change || []) f({ target });
    },
    input(target) {
      for (const f of docHandlers.input || []) f({ target });
    },
    event() {
      if (box.es && box.es.onmessage) box.es.onmessage({});
    },
  };
}

const flush = async () => {
  for (let i = 0; i < 12; i++) await new Promise((r) => setImmediate(r));
};

test("NAV keeps themes first, adds Ideas entry, and lazy-fetches /api/ideas/list only on #/ideas with ETag 304", async () => {
  const th = makeBox({ initView: "themes", hash: "#/themes" });
  await flush();
  assert.equal(th.box.NAV[0][0], "themes", "themes must remain first in NAV");
  assert.ok(th.box.NAV.some((x) => x[0] === "ideas" && x[2] === "Ideas"), "NAV must include Ideas entry");
  assert.ok(!th.fetches.some((f) => f.url === "/api/ideas/list"), "themes view must not fetch /api/ideas/list");

  const idView = makeBox({ initView: "ideas" });
  idView.box.applyRoute();
  await flush();
  assert.ok(idView.fetches.some((f) => f.url === "/api/ideas/list" && f.method === "GET"), "#/ideas must fetch /api/ideas/list");
  const before = idView.fetches.filter((f) => f.url === "/api/ideas/list").length;
  idView.event();
  await flush();
  const afterCalls = idView.fetches.filter((f) => f.url === "/api/ideas/list");
  assert.ok(afterCalls.length > before, "SSE event on #/ideas refreshes /api/ideas/list");
  assert.equal(afterCalls[afterCalls.length - 1].headers["If-None-Match"], '"i1"', "conditional refresh sends ETag");
});

test("#/ideas filters by project, tributary, type, and state, renders live worker badge, XSS escaping, and obeys Non-goals 1-3", async () => {
  const h = makeBox({ initView: "ideas" });
  h.box.applyRoute();
  await flush();
  const R = h.box.LiveApp.make({
    esc: h.box.esc,
    mono: h.box.mono,
    ic: h.box.ic,
    WSTATE: h.box.WSTATE,
    fmtDur: h.box.fmtDur,
    ptTime: h.box.ptTime,
    pl: h.box.pl,
    now: () => 200000,
  });
  assert.ok(R.ideas && typeof R.ideas.filter === "function" && typeof R.ideas.view === "function", "LiveApp must expose R.ideas.{filter,view}");

  const items = SAMPLE_IDEAS.facts.ideas;
  // Array.isArray holds across vm realms; Array.from copies each result into this realm before the strict comparison.
  assert.ok(Array.isArray(R.ideas.filter(items, { project: "pickman" })), "R.ideas.filter returns an array");
  assert.deepEqual(Array.from(R.ideas.filter(items, { project: "pickman" }), (x) => x.id), ["d0102"]);
  assert.deepEqual(Array.from(R.ideas.filter(items, { tributary: "unsorted" }), (x) => x.id), ["c0103"]);
  assert.deepEqual(Array.from(R.ideas.filter(items, { type: "defect" }), (x) => x.id), ["d0102"]);
  assert.deepEqual(Array.from(R.ideas.filter(items, { state: "needs-ruling" }), (x) => x.id), ["c0103"]);
  assert.deepEqual(Array.from(R.ideas.filter(items, { project: "z-nile", state: "in-design" }), (x) => x.id), ["c0104"]);

  const html = h.elOf("#pg-body").innerHTML;
  assert.ok(html.includes("f0101") && html.includes("d0102") && html.includes("c0103"), "ideas list renders items");
  assert.ok(html.includes("idea-review-001") && html.includes("revised "), "detail pane renders idea-review-001 and refute answers");
  assert.ok(html.includes("claude-42") || html.includes("Maturing"), "queued idea claimed by live worker shows maturation badge");
  assert.ok(!html.includes("<script>") && !html.includes("<img src=x") && html.includes(esc(HOSTILE)), "hostile strings escaped");
  assert.equal(interactiveNesting(html).length, 0, "zero nested interactive elements");
  assert.ok(!/<input[^>]*type=["']?file/i.test(html), "Non-goal 1: zero file upload inputs in #/ideas");
  assert.ok(!/data-owner-act=["'](?:start-design|raft|code|ready)["']/.test(html), "Non-goal 2: zero z-design/z-raft/z-code buttons in #/ideas");

  // Deep-link route #/ideas/c0103 selects c0103 in the detail pane
  const deep = makeBox({ initView: "ideas", routeId: "c0103" });
  deep.box.applyRoute();
  await flush();
  // Field by field: the route object is built inside the vm context, and deepEqual (strict) would compare its realm's prototype.
  const pr = deep.box.parseRoute();
  assert.equal(pr.view, "ideas", "parseRoute parses #/ideas/<id> view");
  assert.equal(pr.kind, null, "parseRoute parses #/ideas/<id> kind");
  assert.equal(pr.id, "c0103", "parseRoute parses #/ideas/<id> id");
  const deepHtml = deep.elOf("#pg-body").innerHTML;
  assert.ok(deepHtml.includes("Paused needs ruling") && deepHtml.includes("Unanswered finding"), "#/ideas/c0103 selects c0103 detail");
});

test("#/ideas owner Edit (with Scope decision guard), Re-challenge, 409 draft preservation, 401 and read-only downgrade", async () => {
  // 1. Owner Edit requires Scope decision note for captured f0101, then posts /api/ideas/edit and /api/ideas/challenge
  {
    const h = makeBox({ initView: "ideas" });
    h.box.applyRoute();
    await flush();
    h.click({ "[data-owner-act]": { dataset: { ownerAct: "idea-edit-open" } } });
    await flush();
    h.input({ id: "idea-edit-problem", dataset: { ideaEditField: "problem" }, value: "- Widened problem scope" });
    h.click({ "[data-owner-act]": { dataset: { ownerAct: "idea-edit-submit" } } });
    await flush();
    assert.ok(!h.fetches.some((f) => f.url === "/api/ideas/edit"), "captured scope edit with empty scopeDecision must be blocked");
    assert.ok(h.elOf("#pg-body").innerHTML.toLowerCase().includes("scope decision"), "blocked edit names scope decision");

    h.input({ id: "idea-edit-scope", dataset: { ideaEditField: "scopeDecision" }, value: "Owner approved scope update" });
    h.click({ "[data-owner-act]": { dataset: { ownerAct: "idea-edit-submit" } } });
    await flush();
    const editPost = h.fetches.find((f) => f.url === "/api/ideas/edit" && f.method === "POST");
    assert.ok(editPost && editPost.headers["X-Zn-Token"] === SECRET, "edit POST sends X-Zn-Token");
    assert.equal(editPost.body.id, "f0101");
    assert.equal(editPost.body.hash, HASH1);
    assert.equal(editPost.body.scopeDecision, "Owner approved scope update");

    h.click({ "[data-owner-act]": { dataset: { ownerAct: "idea-challenge" } } });
    await flush();
    const chPost = h.fetches.find((f) => f.url === "/api/ideas/challenge" && f.method === "POST");
    assert.ok(chPost && chPost.headers["X-Zn-Token"] === SECRET, "challenge POST sends X-Zn-Token");
    assert.equal(chPost.body.id, "f0101");
    assert.equal(chPost.body.hash, "9".repeat(64));
  }

  // 2. HTTP 409 preserves unsent edit draft text and keeps owner session active
  {
    const h = makeBox({
      initView: "ideas",
      postHandlers: {
        "/api/ideas/edit": () => ({ status: 409, body: { error: "idea hash changed on origin/main" } }),
      },
    });
    h.box.applyRoute();
    await flush();
    h.click({ "[data-owner-act]": { dataset: { ownerAct: "idea-edit-open" } } });
    await flush();
    h.input({ id: "idea-edit-problem", dataset: { ideaEditField: "problem" }, value: "- Keep unsent idea edit text" });
    h.input({ id: "idea-edit-scope", dataset: { ideaEditField: "scopeDecision" }, value: "Owner note" });
    h.click({ "[data-owner-act]": { dataset: { ownerAct: "idea-edit-submit" } } });
    await flush();
    const after409 = h.elOf("#pg-body").innerHTML;
    assert.ok(after409.includes("idea hash changed on origin/main"), "409 displays inline conflict error");
    assert.ok(after409.includes("Keep unsent idea edit text"), "409 preserves unsent edit draft text");
    assert.ok(after409.includes("data-owner-act"), "409 keeps owner session active");
  }

  // 3. HTTP 401 downgrades to read-only (zero data-owner-act buttons, names ./zn app --owner)
  {
    const h = makeBox({
      initView: "ideas",
      postHandlers: {
        "/api/ideas/challenge": () => ({ status: 401, body: { error: "invalid or superseded owner token" } }),
      },
    });
    h.box.applyRoute();
    await flush();
    h.click({ "[data-owner-act]": { dataset: { ownerAct: "idea-challenge" } } });
    await flush();
    const after401 = h.elOf("#pg-body").innerHTML;
    assert.ok(!after401.includes("data-owner-act"), "401 removes all owner action buttons");
    assert.ok(after401.includes("./zn app --owner"), "401 names ./zn app --owner");
  }

  // 4. Read-only mode (no token) renders zero data-owner-act buttons and fires zero POSTs
  {
    const ro = makeBox({ initView: "ideas", readOnly: true });
    ro.box.applyRoute();
    await flush();
    const roHtml = ro.elOf("#pg-body").innerHTML;
    assert.ok(!roHtml.includes("data-owner-act"), "read-only #/ideas has zero owner action buttons");
    assert.ok(roHtml.includes("./zn app --owner"), "read-only #/ideas names ./zn app --owner");
    assert.equal(ro.fetches.filter((f) => f.method === "POST").length, 0);
  }
});

test("WCAG 2.1 AA contrast for #/ideas OWNER_RULES, zero purple, zero storage/cookie identifiers, and UI regressions", () => {
  assert.ok(!/\b(localStorage|sessionStorage|cookie)\b/.test(code), "live.js must never name storage or cookie");
  const rootMatch = /:root\{([^}]*)\}/.exec(page);
  const darkMatch = /\[data-theme="dark"\]\{([^}]*)\}/.exec(page);
  assert.ok(rootMatch && darkMatch, "theme tokens must exist in index.html");
  const parse = (s) => Object.fromEntries([...s.matchAll(/(--[a-z0-9-]+):\s*(#[0-9a-fA-F]{6})/g)].map((m) => [m[1], m[2]]));
  const tokens = { light: parse(rootMatch[1]), dark: parse(darkMatch[1]) };

  const { box } = makeBox({ initView: "ideas" });
  const rules = box.LiveApp.OWNER_RULES;
  const css = box.LiveApp.OWNER_CSS;
  assert.ok(Array.isArray(rules) && typeof css === "string");
  for (const sel of [".ideas-bar", ".ideas-card", ".ideas-detail", ".ideas-edit-box", ".idea-st-queued"]) {
    assert.ok(css.includes(sel), `OWNER_CSS missing ${sel}`);
    assert.ok(rules.some((r) => r.sel === sel), `OWNER_RULES missing ${sel}`);
  }
  const resolve = (th, spec) => {
    const m = /^var\((--[a-z0-9-]+)\)$/.exec(String(spec || "").trim());
    if (m) return tokens[th][m[1]] || null;
    return /^#[0-9a-fA-F]{6}$/.test(String(spec || "").trim()) ? String(spec).trim() : null;
  };
  for (const r of rules) {
    const min = r.kind === "text" ? 4.5 : 3.0;
    for (const th of ["light", "dark"]) {
      const a = resolve(th, r.fg);
      const b = resolve(th, r.bg);
      assert.ok(a && b && cr(a, b) >= min, `${r.sel} (${r.kind}) ${r.fg}/${r.bg} in ${th} below ${min}`);
    }
  }
  const cleanCss = css.replace(/\/\*[\s\S]*?\*\//g, "");
  assert.ok(!/\b(purple|violet|indigo|magenta|plum|lavender|rebeccapurple|blueviolet)\b/i.test(cleanCss), "zero named purple colors");
  for (const m of cleanCss.matchAll(/#([0-9a-fA-F]{3,8})\b/g)) {
    const h = m[1];
    const [r, g, b] =
      h.length <= 4
        ? [parseInt(h[0] + h[0], 16), parseInt(h[1] + h[1], 16), parseInt(h[2] + h[2], 16)]
        : [parseInt(h.slice(0, 2), 16), parseInt(h.slice(2, 4), 16), parseInt(h.slice(4, 6), 16)];
    const [hue, sat] = rgbToHsl(r, g, b);
    assert.ok(!isPurpleHsl(hue, sat), `purple hex #${h} forbidden`);
  }
  for (const m of cleanCss.matchAll(/rgba?\(\s*(\d+)\s*[,\s]\s*(\d+)\s*[,\s]\s*(\d+)/gi)) {
    const [hue, sat] = rgbToHsl(Number(m[1]), Number(m[2]), Number(m[3]));
    assert.ok(!isPurpleHsl(hue, sat), `purple rgb(${m[1]},${m[2]},${m[3]}) forbidden`);
  }
  for (const m of cleanCss.matchAll(/hsla?\(\s*(\d+(?:\.\d+)?)\s*(?:deg)?\s*[,\s]\s*(\d+(?:\.\d+)?)%/gi)) {
    assert.ok(!isPurpleHsl(Number(m[1]), Number(m[2])), `purple hsl(${m[1]},${m[2]}%) forbidden`);
  }

  const scripts = [
    path.join(testsDir, "tooling", "app-live.node.js"),
    path.join(testsDir, "tooling", "app-md.node.js"),
    path.join(testsDir, "tooling", "app-links.node.js"),
    path.join(testsDir, "acceptance", "f0483", "setup-ui.node.js"),
  ];
  const f0482Ui = path.join(testsDir, "acceptance", "f0482", "app-owner-ui.node.js");
  if (fs.existsSync(f0482Ui)) scripts.push(f0482Ui);
  for (const s of scripts) {
    assert.ok(fs.existsSync(s), `expected regression script ${s}`);
    execFileSync(process.execPath, [s, appDir], { stdio: "pipe", encoding: "utf8" });
  }
});
