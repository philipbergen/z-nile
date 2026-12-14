import test from "node:test";
import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";
import vm from "node:vm";

const appDir = process.env.ZN_APP_DIR
  ? path.resolve(process.env.ZN_APP_DIR)
  : path.resolve(process.cwd(), "app");
const repoRoot = path.resolve(appDir, "..", "..");
const testsDir = path.resolve(appDir, "..", "tests");

const page = fs.readFileSync(path.join(appDir, "index.html"), "utf8");
const code = fs.readFileSync(path.join(appDir, "live.js"), "utf8");
const escLine = /const esc = (s => String\(s == null[^\n]*);\n/.exec(page);
assert.ok(escLine, "index.html must define esc");
const esc = eval(escLine[1]);

const SECRET = "e5".repeat(32);
const HASH1 = "a".repeat(64);
const HASH2 = "b".repeat(64);
const HASH3 = "c".repeat(64);
const HASH4 = "d".repeat(64);
const HASH_NEW = "9".repeat(64);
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

function makeOpenRulings() {
  return [
    {
      id: "c0101",
      kind: "ticket",
      title: "Idea ruling target " + HOSTILE,
      project: "z-nile",
      tributary: "pipeline",
      state: "backlog",
      place: "origin/main",
      hash: HASH1,
      bullets: [
        {
          id: "idea-review-001 F2",
          review: "idea-review-001",
          review_kind: "idea",
          text:
            "idea-review-001 F2: Should we split scope " +
            HOSTILE +
            "? Answer: keep single ticket. Decision: (a) keep single ticket, (b) split into two tickets.",
          answer: "keep single ticket.",
          decision: "(a) keep single ticket, (b) split into two tickets.",
          options: ["(a) keep single ticket", "(b) split into two tickets"],
        },
      ],
    },
    {
      id: "d0102",
      kind: "ticket",
      title: "Design ruling defect",
      project: "z-nile",
      tributary: "pipeline",
      state: "backlog",
      place: "prep-design-ruling-defect",
      hash: HASH2,
      bullets: [
        {
          id: "F1",
          review: "",
          review_kind: "design",
          text: "F1: Retry cap choice. Answer: cap at 3. Decision: (a) cap at 3, (b) cap at 5.",
          answer: "cap at 3.",
          decision: "(a) cap at 3, (b) cap at 5.",
          options: ["(a) cap at 3", "(b) cap at 5"],
          guessed: "G2",
        },
      ],
    },
    {
      id: "R0001",
      kind: "raft",
      title: "Active raft final ruling",
      project: "z-nile",
      tributary: "pipeline",
      state: "active",
      place: ".worktree/R0001",
      hash: HASH3,
      bullets: [
        {
          id: "final-review-002 F3",
          review: "final-review-002",
          review_kind: "final",
          text: "final-review-002 F3: Keep strict check? Answer: yes, keep strict. Decision: keep strict or relax?",
          answer: "yes, keep strict.",
          decision: "keep strict or relax?",
          options: [],
        },
      ],
    },
  ];
}

function makeUnitsResp() {
  return {
    state: "ok",
    facts: {
      version: 1,
      at: 200,
      commit: "abc1234",
      sig: "u-sig-1",
      project_tributaries: [
        { project: "z-nile", id: "pipeline", title: "Pipeline" },
        { project: "z-nile", id: "web-app", title: "Web app" },
        { project: "pickman", id: "gameplay", title: "Gameplay" },
      ],
      units: [
        {
          id: "d0102",
          kind: "ticket",
          title: "Open backlog defect " + HOSTILE,
          project: "z-nile",
          tributary: "pipeline",
          state: "backlog",
          stage: "new",
          issue_type: "defect",
          status: "new",
          risk: "normal",
          depends_on: ["c0101"],
          fixes: ["f0109"],
          rank: 15,
          wont_do: "",
          doc_hash: HASH2,
        },
        {
          id: "f0103",
          kind: "ticket",
          title: "Open backlog feature",
          project: "z-nile",
          tributary: "pipeline",
          state: "backlog",
          stage: "prepared",
          issue_type: "feature",
          status: "prepared",
          risk: "risky",
          depends_on: [],
          fixes: [],
          rank: null,
          wont_do: "",
          doc_hash: HASH4,
        },
        {
          id: "c0104",
          kind: "ticket",
          title: "Preparing ticket",
          project: "z-nile",
          tributary: "pipeline",
          state: "backlog",
          stage: "preparing",
          issue_type: "chore",
          status: "preparing-brave-calm-otter",
          risk: "normal",
          depends_on: [],
          fixes: [],
          rank: 5,
          wont_do: "",
          doc_hash: "4".repeat(64),
        },
        {
          id: "f0108",
          kind: "ticket",
          title: "Rafted backlog ticket",
          project: "z-nile",
          tributary: "pipeline",
          state: "backlog",
          stage: "prepared",
          issue_type: "feature",
          status: "prepared-amber-fox-oak",
          risk: "normal",
          raft: "R0002",
          grouped_by: "R0002",
          depends_on: [],
          fixes: [],
          rank: null,
          wont_do: "",
          doc_hash: "8".repeat(64),
        },
        {
          id: "c0105",
          kind: "ticket",
          title: "Closed wont do ticket",
          project: "z-nile",
          tributary: "pipeline",
          state: "closed",
          stage: "closed",
          issue_type: "chore",
          status: "closed-2026-12-10",
          risk: "easy",
          depends_on: [],
          fixes: [],
          rank: null,
          wont_do: "superseded " + HOSTILE,
          doc_hash: "5".repeat(64),
        },
        {
          id: "f0106",
          kind: "ticket",
          title: "Active ticket",
          project: "z-nile",
          tributary: "pipeline",
          state: "active",
          stage: "coding",
          issue_type: "feature",
          status: "active",
          risk: "normal",
          depends_on: [],
          fixes: [],
          rank: null,
          wont_do: "",
          doc_hash: "6".repeat(64),
        },
        {
          id: "f0109",
          kind: "ticket",
          title: "Done ticket",
          project: "z-nile",
          tributary: "pipeline",
          state: "done",
          stage: "done",
          issue_type: "feature",
          status: "done",
          risk: "normal",
          depends_on: [],
          fixes: [],
          rank: null,
          wont_do: "",
          doc_hash: "7".repeat(64),
        },
        {
          id: "c0101",
          kind: "ticket",
          title: "Idea ruling target " + HOSTILE,
          project: "z-nile",
          tributary: "pipeline",
          state: "backlog",
          stage: "new",
          issue_type: "chore",
          status: "new",
          risk: "easy",
          depends_on: [],
          fixes: [],
          rank: null,
          wont_do: "",
          doc_hash: HASH1,
        },
        {
          id: "R0001",
          kind: "raft",
          title: "Active raft final ruling",
          project: "z-nile",
          tributary: "pipeline",
          state: "active",
          stage: "review",
          doc_hash: HASH3,
        },
      ],
    },
  };
}

function makeIdeasResp() {
  return {
    state: "ok",
    facts: {
      version: 1,
      at: 200,
      commit: "abc1234",
      sig: "i-sig-1",
      projects: ["z-nile", "pickman"],
      tributaries: [
        { project: "z-nile", id: "pipeline", title: "Pipeline" },
        { project: "pickman", id: "gameplay", title: "Gameplay" },
      ],
      ideas: [
        {
          id: "c0101",
          type: "chore",
          title: "Idea ruling target " + HOSTILE,
          slug: "idea-ruling-target",
          project: "z-nile",
          tributary: "pipeline",
          status: "new",
          design: "draft",
          idea: "challenged",
          ideaState: "needs-ruling",
          captured: true,
          hash: HASH1,
          problem: "- Needs owner call",
          solution: "- Wait for ruling",
          nonGoals: "",
          openHuman: ["- idea-review-001 F2: Should we split scope " + HOSTILE + "?"],
          reviews: [],
        },
      ],
    },
  };
}

function makeBox(opts = {}) {
  const els = {};
  const fetches = [];
  const docHandlers = {};
  const winHandlers = {};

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
        children: [],
        get innerHTML() {
          return html;
        },
        set innerHTML(v) {
          html = String(v);
        },
        insertAdjacentHTML(_pos, chunk) {
          html += String(chunk);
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

  const SURFACES = [
    { id: "approvals", title: "Approvals", route: "#/approvals" },
    { id: "approvals.rulings", title: "Open to the human", route: "#/approvals", owner: "f0564", layout: "provisional" },
    { id: "ticket", title: "Ticket", route: "#/ticket/d0102" },
    { id: "ticket.triage", title: "Backlog triage", route: "#/ticket/d0102", owner: "f0564", layout: "provisional" },
    { id: "raft", title: "Raft", route: "#/raft/R0001" },
    { id: "themes", title: "Themes", route: "#/themes" },
    { id: "workers", title: "Workers", route: "#/workers" },
    { id: "ideas", title: "Ideas", route: "#/ideas" },
    { id: "setup", title: "Setup", route: "#/setup" },
    { id: "coverage", title: "Coverage", route: "#/coverage" },
  ];

  const STATE = { seq: 1, now: 200, workers: [], claims: [] };
  const THEMES = { state: "ok", facts: { version: 1, at: 200, live: true, themes: [] } };
  const APPROVALS = opts.approvalsResp || {
    state: "ok",
    facts: {
      version: 2,
      at: 200,
      run: "",
      scope: "",
      projects: ["z-nile", "pickman"],
      themes: [],
      questions: [],
      open_rulings: opts.openRulings !== undefined ? opts.openRulings : makeOpenRulings(),
    },
  };
  const UNITS = opts.unitsResp || makeUnitsResp();
  const IDEAS = opts.ideasResp || makeIdeasResp();

  const initRoute = opts.route || "#/approvals";
  const baseHash = opts.hash || (opts.readOnly ? initRoute : `${initRoute}#t=${SECRET}`);

  function parseRouteImpl(rawHash) {
    const h = String(rawHash || "").split("#t=")[0].replace(/^#\/?/, "");
    const parts = h.split("/").filter(Boolean);
    const first = parts[0] || "themes";
    const id = parts[1] ? decodeURIComponent(parts[1]) : null;
    if (first === "ticket" || first === "raft" || first === "tributary") {
      return { view: "tickets", kind: first, id };
    }
    return { view: first, kind: null, id };
  }

  const initParsed = parseRouteImpl(baseHash);

  const box = {
    location: { protocol: "http:", href: "http://127.0.0.1:45555/" + baseHash, pathname: "/", hash: baseHash },
    history: {
      replaceState(_s, _t, nextUrl) {
        const hi = String(nextUrl).indexOf("#");
        box.location.hash = hi >= 0 ? String(nextUrl).slice(hi) : "";
      },
    },
    console: { error() {} },
    SURFACES,
    surfaceOf(r) {
      return r && r.kind ? r.kind : r ? r.view : "themes";
    },
    fillSlots(html) {
      return html;
    },
    liveIds: () => [],
    st: { view: initParsed.view, route: initParsed, sel: null },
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
    renderRail() {},
    queue: () => ({}),
    queueHtml: () => "",
    renderWorkers() {},
    liveText: () => ["ok", "0"],
    renderView() {},
    parseRoute() {
      return parseRouteImpl(box.location.hash);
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
        const resBody =
          fUrl === "/api/approvals"
            ? APPROVALS
            : fUrl === "/api/themes"
              ? THEMES
              : fUrl === "/api/units"
                ? UNITS
                : fUrl === "/api/ideas/list"
                  ? IDEAS
                  : STATE;
        return Promise.resolve({
          ok: true,
          status: 200,
          headers: { get: () => null },
          text: () => Promise.resolve(JSON.stringify(resBody)),
          json: () => Promise.resolve(JSON.parse(JSON.stringify(resBody))),
        });
      }
      const handler = opts.postHandlers && opts.postHandlers[fUrl];
      const out = handler
        ? handler(body, hdrs)
        : fUrl === "/api/rule"
          ? {
              status: 200,
              body: {
                ok: true,
                id: body && body.id,
                bullet: body && body.bullet,
                place: "origin/main",
                hash: HASH_NEW,
                ruledLine: "  Ruled (user, 2026-12-14): " + (body && body.ruling),
                remaining: 0,
              },
            }
          : {
              status: 200,
              body: {
                ok: true,
                id: body && body.id,
                hash: HASH_NEW,
                closed: !!(body && body.close),
                changed: ["risk"],
              },
            };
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
      (winHandlers[type] = winHandlers[type] || []).push(fn);
    },
    document: {
      title: "z-nile app",
      head: {
        appendChild(e) {
          if (e && e.id) els["#" + e.id] = e;
        },
      },
      body: {
        appendChild(e) {
          if (e && e.id) els["#" + e.id] = e;
        },
      },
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
  };
}

const flush = async () => {
  for (let i = 0; i < 12; i++) await new Promise((r) => setImmediate(r));
};

test("mock blocks deleted, SURFACES kept verbatim, live surfaces registered at install, and app-surfaces + f0580 pass", async () => {
  assert.ok(!page.includes('<script data-mock="approvals.rulings">'), "approvals.rulings mock script must be deleted from index.html");
  assert.ok(!page.includes('<script data-mock="ticket.triage">'), "ticket.triage mock script must be deleted from index.html");
  assert.ok(page.includes('id: "approvals.rulings"'), "SURFACES entry for approvals.rulings must remain in index.html");
  assert.ok(page.includes('id: "ticket.triage"'), "SURFACES entry for ticket.triage must remain in index.html");

  const { box } = makeBox({ route: "#/approvals" });
  await flush();
  const liveList = Array.from(box.LiveApp.result.surfaces);
  assert.ok(liveList.includes("approvals.rulings"), "approvals.rulings must be registered live at install");
  assert.ok(liveList.includes("ticket.triage"), "ticket.triage must be registered live at install");

  const surfacesOut = execFileSync(
    process.execPath,
    [path.join(testsDir, "tooling", "app-surfaces.node.js"), appDir, repoRoot],
    { stdio: "pipe", encoding: "utf8" },
  );
  assert.ok(surfacesOut.trim().includes("ok"), `app-surfaces.node.js must report ok, got: ${surfacesOut}`);

  const f0580Surfaces = path.join(testsDir, "acceptance", "f0580", "surfaces.test.mjs");
  const f0580Approvals = path.join(testsDir, "acceptance", "f0580", "approvals.test.mjs");
  if (fs.existsSync(f0580Surfaces) && fs.existsSync(f0580Approvals)) {
    execFileSync(process.execPath, ["--test", f0580Surfaces, f0580Approvals], {
      stdio: "pipe",
      encoding: "utf8",
      env: { ...process.env, ZN_APP_DIR: appDir },
    });
  }
});

test("unresolved Open to the human bullets render in Approvals Inbox, #/ticket/<id>, #/raft/<id>, and #/ideas/<id> with waitingItems & XSS escaping", async () => {
  // 1. Approvals Inbox (#/approvals) with ZERO waiting contract approvals still shows all 3 open_rulings entries
  {
    const h = makeBox({ route: "#/approvals" });
    h.box.applyRoute();
    await flush();
    const html = h.elOf("#pg-body").innerHTML;
    assert.ok(html.includes("Open to the human"), "Approvals Inbox renders Open to the human section");
    assert.ok(html.includes("c0101") && html.includes("d0102") && html.includes("R0001"), "Approvals Inbox shows all open_rulings items even when themes has 0 contract approvals");
    assert.ok(html.includes("idea-review-001") && html.includes("final-review-002"), "Approvals Inbox shows review labels across idea, design, and final reviews");
    assert.ok(!html.includes("<script>") && !html.includes("<img src=x") && html.includes(esc(HOSTILE)), "Approvals Inbox escapes hostile strings");
    assert.equal(interactiveNesting(html).length, 0, "zero nested interactive elements in Approvals Inbox");

    // Empty open_rulings still returns non-empty HTML for approvals.rulings slot
    const emptyBox = makeBox({ route: "#/approvals", openRulings: [] });
    emptyBox.box.applyRoute();
    await flush();
    const emptyHtml = emptyBox.elOf("#pg-body").innerHTML;
    assert.ok(emptyHtml.includes('data-slot="approvals.rulings"') && !emptyHtml.includes('data-slot="approvals.rulings"></div>'), "approvals.rulings slot returns non-empty HTML even with zero open_rulings");
  }

  // 2. Ticket item view (#/ticket/d0102)
  {
    const h = makeBox({ route: "#/ticket/d0102" });
    h.box.applyRoute();
    await flush();
    const html = h.elOf("#pg-body").innerHTML;
    assert.ok(html.includes("Open to the human") && html.includes("Retry cap choice"), "#/ticket/d0102 renders open_rulings for d0102");
    assert.ok(html.includes("G2"), "#/ticket/d0102 renders string guessed reference G2 matching Go JSON wire shape");
    assert.ok(!html.includes("<script>") && !html.includes("<img src=x"), "#/ticket/d0102 escapes hostile text");
    assert.equal(interactiveNesting(html).length, 0, "zero nested interactive elements on #/ticket/d0102");
  }

  // 3. Raft item view (#/raft/R0001)
  {
    const h = makeBox({ route: "#/raft/R0001" });
    h.box.applyRoute();
    await flush();
    const html = h.elOf("#pg-body").innerHTML;
    assert.ok(html.includes("Open to the human") && html.includes("final-review-002 F3"), "#/raft/R0001 renders open_rulings for R0001");
    assert.equal(interactiveNesting(html).length, 0, "zero nested interactive elements on #/raft/R0001");
  }

  // 4. Ideas item view (#/ideas/c0101)
  {
    const h = makeBox({ route: "#/ideas/c0101" });
    h.box.applyRoute();
    await flush();
    const html = h.elOf("#pg-body").innerHTML;
    assert.ok(html.includes("Open to the human") && html.includes("idea-review-001 F2"), "#/ideas/c0101 renders open_rulings for c0101");
    assert.ok(!html.includes("<script>") && !html.includes("<img src=x"), "#/ideas/c0101 escapes hostile strings");
  }

  // 5. Pure renderers R.rulings, R.triage, and waitingItems
  {
    const h = makeBox({ route: "#/approvals" });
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
    assert.ok(R.rulings && typeof R.rulings.panel === "function" && typeof R.rulings.inbox === "function", "LiveApp exposes R.rulings.{panel,inbox}");
    assert.ok(R.triage && typeof R.triage.panel === "function", "LiveApp exposes R.triage.panel");
    const waiting = Array.from(
      R.waitingItems(
        { state: "ok", facts: { themes: [], questions: [], open_rulings: makeOpenRulings() } },
        { state: "ok", facts: { themes: [] } },
      ),
      (x) => x.key,
    );
    assert.ok(waiting.includes("c0101:open-ruling:" + HASH1.slice(0, 12)), "waitingItems includes open_rulings entries");
    assert.ok(waiting.includes("R0001:open-ruling:" + HASH3.slice(0, 12)), "waitingItems includes active raft open_rulings");
  }
});

test("owner ruling flow validates empty choices, submits POST /api/rule with X-Zn-Token + hash, updates state, and supports Accept answer & custom text", async () => {
  const h = makeBox({ route: "#/approvals" });
  h.box.applyRoute();
  await flush();

  // Empty selection blocked client-side
  h.click({
    "[data-owner-act]": {
      dataset: { ownerAct: "rule-record", ruleId: "c0101", ruleBullet: "idea-review-001 F2" },
    },
  });
  await flush();
  assert.equal(h.fetches.filter((f) => f.url === "/api/rule").length, 0, "empty ruling must not POST /api/rule");
  assert.ok(h.elOf("#pg-body").innerHTML.includes("Choose a ruling first."), "empty selection shows Choose a ruling first.");

  // Selecting "Something else" with empty custom text blocked client-side
  h.change({
    dataset: { ruleSel: "1", ruleId: "c0101", ruleBullet: "idea-review-001 F2" },
    value: "other",
  });
  h.click({
    "[data-owner-act]": {
      dataset: { ownerAct: "rule-record", ruleId: "c0101", ruleBullet: "idea-review-001 F2" },
    },
  });
  await flush();
  assert.equal(h.fetches.filter((f) => f.url === "/api/rule").length, 0, "blank custom ruling must not POST /api/rule");
  assert.ok(h.elOf("#pg-body").innerHTML.includes("Write your ruling first."), "blank custom text shows Write your ruling first.");

  // Entering custom text and clicking Record ruling sends POST /api/rule
  h.input({
    dataset: { ruleText: "1", ruleId: "c0101", ruleBullet: "idea-review-001 F2" },
    value: "Keep single ticket with focused scope",
  });
  h.click({
    "[data-owner-act]": {
      dataset: { ownerAct: "rule-record", ruleId: "c0101", ruleBullet: "idea-review-001 F2" },
    },
  });
  await flush();
  const post = h.fetches.find((f) => f.url === "/api/rule" && f.method === "POST");
  assert.ok(post, "valid ruling must POST /api/rule");
  assert.equal(post.headers["X-Zn-Token"], SECRET, "POST /api/rule sends X-Zn-Token");
  assert.equal(post.body.id, "c0101");
  assert.equal(post.body.bullet, "idea-review-001 F2");
  assert.equal(post.body.ruling, "Keep single ticket with focused scope");
  assert.equal(post.body.hash, HASH1);
  assert.ok(h.elOf("#pg-body").innerHTML.includes("Ruled (user, 2026-12-14)"), "200 OK renders Ruled confirmation line");

  // Accept the author's answer path on d0102
  h.change({
    dataset: { ruleSel: "1", ruleId: "d0102", ruleBullet: "F1" },
    value: "answer",
  });
  h.click({
    "[data-owner-act]": {
      dataset: { ownerAct: "rule-record", ruleId: "d0102", ruleBullet: "F1" },
    },
  });
  await flush();
  const post2 = h.fetches.filter((f) => f.url === "/api/rule" && f.method === "POST")[1];
  assert.ok(post2, "Accept the author's answer must POST /api/rule");
  assert.equal(post2.body.id, "d0102");
  assert.equal(post2.body.bullet, "F1");
  assert.equal(post2.body.ruling, "Accept the author's answer");
  assert.equal(post2.body.hash, HASH2);
});

test("backlog triage & close on #/ticket/<id> enforces validation, project tributaries, defect-only fixes, rank set/clear, states, and Non-goals", async () => {
  // 1. Open backlog defect d0102: project-filtered tributaries, live ID checks, metadata save, rank clear, and close validation
  {
    const h = makeBox({ route: "#/ticket/d0102" });
    h.box.applyRoute();
    await flush();
    const html = h.elOf("#pg-body").innerHTML;
    assert.ok(html.includes('name="tr-risk"') && html.includes('name="tr-trib"'), "triage form renders risk and tributary controls");
    assert.ok(html.includes('name="tr-deps"') && html.includes('name="tr-fixes"'), "defect ticket renders depends_on and fixes inputs");
    assert.ok(html.includes('name="tr-rank"') && html.includes('name="tr-rank-clear"'), "triage form renders priority rank and clear checkbox");
    assert.ok(html.includes("pipeline") && html.includes("web-app") && !html.includes('value="gameplay"'), "tributary select only includes tributaries for the ticket's project (z-nile)");
    // Non-goals: zero ticket creation, prose editing, check.sh editing, pipeline transitions, or bulk triage
    assert.ok(!/data-owner-act=["'](?:create-ticket|idea-new|edit-prose|edit-check|ready|work|land|bulk-triage)["']/.test(html), "Non-goals: zero creation/prose/check.sh/transition/bulk buttons");

    // Live bad ID in depends_on blocks save
    h.input({ name: "tr-deps", dataset: { triageField: "dependsOn", triageId: "d0102" }, value: "c0101, badid" });
    h.click({ "[data-owner-act]": { dataset: { ownerAct: "triage-save", triageId: "d0102" } } });
    await flush();
    assert.equal(h.fetches.filter((f) => f.url === "/api/triage").length, 0, "bad depends_on ID blocks POST /api/triage");
    assert.ok(h.elOf("#pg-body").innerHTML.includes("Fix the ids first:"), "bad ID shows Fix the ids first:");

    // Fix depends_on, update risk, tributary, fixes, and rank -> POST /api/triage
    h.change({ name: "tr-risk", dataset: { triageField: "risk", triageId: "d0102" }, value: "risky" });
    h.change({ name: "tr-trib", dataset: { triageField: "tributary", triageId: "d0102" }, value: "web-app" });
    h.input({ name: "tr-deps", dataset: { triageField: "dependsOn", triageId: "d0102" }, value: "c0101" });
    h.input({ name: "tr-fixes", dataset: { triageField: "fixes", triageId: "d0102" }, value: "f0109" });
    h.input({ name: "tr-rank", dataset: { triageField: "rank", triageId: "d0102" }, value: "3" });
    h.click({ "[data-owner-act]": { dataset: { ownerAct: "triage-save", triageId: "d0102" } } });
    await flush();
    const savePost = h.fetches.find((f) => f.url === "/api/triage" && f.method === "POST");
    assert.ok(savePost, "valid triage save posts /api/triage");
    assert.equal(savePost.headers["X-Zn-Token"], SECRET, "POST /api/triage sends X-Zn-Token");
    assert.equal(savePost.body.id, "d0102");
    assert.equal(savePost.body.hash, HASH2);
    assert.equal(savePost.body.risk, "risky");
    assert.equal(savePost.body.tributary, "web-app");
    assert.deepEqual(Array.from(savePost.body.dependsOn), ["c0101"]);
    assert.deepEqual(Array.from(savePost.body.fixes), ["f0109"]);
    assert.equal(savePost.body.rank, 3);

    // Clear rank checkbox sends rank: 0 using updated HASH_NEW
    h.change({ name: "tr-rank-clear", dataset: { triageField: "rankClear", triageId: "d0102" }, checked: true });
    h.click({ "[data-owner-act]": { dataset: { ownerAct: "triage-save", triageId: "d0102" } } });
    await flush();
    const clearPost = h.fetches.filter((f) => f.url === "/api/triage" && f.method === "POST")[1];
    assert.ok(clearPost, "clearing rank posts /api/triage");
    assert.equal(clearPost.body.hash, HASH_NEW, "subsequent save uses updated doc_hash from prior 200 OK");
    assert.equal(clearPost.body.rank, 0, "clear rank sends rank: 0");

    // Close as won't do: empty reason blocked, multiline reason blocked, valid reason posts close: true
    h.click({ "[data-owner-act]": { dataset: { ownerAct: "triage-close", triageId: "d0102" } } });
    await flush();
    assert.equal(h.fetches.filter((f) => f.url === "/api/triage" && f.body && f.body.close).length, 0, "empty reason blocks close");
    assert.ok(h.elOf("#pg-body").innerHTML.includes("Give a one-line reason to close it."), "empty close reason shows prompt");

    h.input({ name: "tr-reason", dataset: { triageField: "reason", triageId: "d0102" }, value: "line1\nline2" });
    h.click({ "[data-owner-act]": { dataset: { ownerAct: "triage-close", triageId: "d0102" } } });
    await flush();
    assert.equal(h.fetches.filter((f) => f.url === "/api/triage" && f.body && f.body.close).length, 0, "multiline reason blocks close");

    h.input({ name: "tr-reason", dataset: { triageField: "reason", triageId: "d0102" }, value: "duplicate of f0109" });
    h.click({ "[data-owner-act]": { dataset: { ownerAct: "triage-close", triageId: "d0102" } } });
    await flush();
    const closePost = h.fetches.find((f) => f.url === "/api/triage" && f.body && f.body.close === true);
    assert.ok(closePost, "valid one-line reason posts close: true");
    assert.equal(closePost.body.reason, "duplicate of f0109");
  }

  // 2. Non-defect feature f0103: fixes is read-only / disabled (not editable)
  {
    const h = makeBox({ route: "#/ticket/f0103" });
    h.box.applyRoute();
    await flush();
    const html = h.elOf("#pg-body").innerHTML;
    assert.ok(!/<input[^>]*name="tr-fixes"/.test(html) || /<input[^>]*name="tr-fixes"[^>]*disabled/.test(html), "non-defect feature does not offer editable fixes input");
  }

  // 3. Preparing, rafted, closed, active, done, and unknown tickets render non-empty read-only HTML with zero triage buttons
  for (const [route, wantText] of [
    ["#/ticket/c0104", "preparing"],
    ["#/ticket/f0108", "./zn unfold R0002 f0108"],
    ["#/ticket/c0105", "Closed (won't do):"],
    ["#/ticket/f0106", "Only open backlog tickets can be triaged."],
    ["#/ticket/f0109", "Only open backlog tickets can be triaged."],
    ["#/ticket/c9999", "No unit c9999 in the tracker."],
  ]) {
    const h = makeBox({ route });
    h.box.applyRoute();
    await flush();
    const html = h.elOf("#pg-body").innerHTML;
    assert.ok(html.includes(wantText), `${route} renders expected status text (${wantText})`);
    assert.ok(!/data-owner-act="triage-/.test(html), `${route} must render zero triage owner action buttons`);
    assert.ok(!html.includes("<script>") && !html.includes("<img src=x"), `${route} escapes hostile strings`);
  }
});

test("409 Conflict preserves unsent drafts; 401 Unauthorized and read-only boot remove all [data-owner-act] buttons and name ./zn app --owner", async () => {
  // 1. 409 on POST /api/rule preserves custom ruling draft and keeps owner session active
  {
    const h = makeBox({
      route: "#/approvals",
      postHandlers: {
        "/api/rule": () => ({ status: 409, body: { error: "hash changed on origin/main" } }),
      },
    });
    h.box.applyRoute();
    await flush();
    h.change({ dataset: { ruleSel: "1", ruleId: "c0101", ruleBullet: "idea-review-001 F2" }, value: "other" });
    h.input({ dataset: { ruleText: "1", ruleId: "c0101", ruleBullet: "idea-review-001 F2" }, value: "Preserve my ruling text" });
    h.click({ "[data-owner-act]": { dataset: { ownerAct: "rule-record", ruleId: "c0101", ruleBullet: "idea-review-001 F2" } } });
    await flush();
    const html = h.elOf("#pg-body").innerHTML;
    assert.ok(html.includes("hash changed on origin/main"), "409 on /api/rule shows inline alert");
    assert.ok(html.includes("Preserve my ruling text"), "409 preserves unsent custom ruling text");
    assert.ok(html.includes("data-owner-act"), "409 keeps owner session active");
  }

  // 2. 409 on POST /api/triage preserves unsent reason and keeps owner session active
  {
    const h = makeBox({
      route: "#/ticket/d0102",
      postHandlers: {
        "/api/triage": () => ({ status: 409, body: { error: "triage conflict: hash changed" } }),
      },
    });
    h.box.applyRoute();
    await flush();
    h.input({ name: "tr-reason", dataset: { triageField: "reason", triageId: "d0102" }, value: "Keep my close reason" });
    h.click({ "[data-owner-act]": { dataset: { ownerAct: "triage-close", triageId: "d0102" } } });
    await flush();
    const html = h.elOf("#pg-body").innerHTML;
    assert.ok(html.includes("triage conflict: hash changed"), "409 on /api/triage shows inline alert");
    assert.ok(html.includes("Keep my close reason"), "409 preserves unsent close reason");
    assert.ok(html.includes("data-owner-act"), "409 on /api/triage keeps owner session active");
  }

  // 3. 401 on POST /api/rule downgrades to read-only
  {
    const h = makeBox({
      route: "#/approvals",
      postHandlers: {
        "/api/rule": () => ({ status: 401, body: { error: "invalid owner token; run ./zn app --owner" } }),
      },
    });
    h.box.applyRoute();
    await flush();
    h.change({ dataset: { ruleSel: "1", ruleId: "c0101", ruleBullet: "idea-review-001 F2" }, value: "answer" });
    h.click({ "[data-owner-act]": { dataset: { ownerAct: "rule-record", ruleId: "c0101", ruleBullet: "idea-review-001 F2" } } });
    await flush();
    const html = h.elOf("#pg-body").innerHTML;
    assert.ok(!html.includes("data-owner-act"), "401 removes all [data-owner-act] buttons");
    assert.ok(html.includes("./zn app --owner"), "401 names ./zn app --owner");
  }

  // 4. Read-only boot (no token) on #/approvals and #/ticket/d0102
  for (const route of ["#/approvals", "#/ticket/d0102"]) {
    const ro = makeBox({ route, readOnly: true });
    ro.box.applyRoute();
    await flush();
    const html = ro.elOf("#pg-body").innerHTML;
    assert.ok(!html.includes("data-owner-act"), `read-only ${route} renders zero [data-owner-act] buttons`);
    assert.ok(html.includes("./zn app --owner"), `read-only ${route} names ./zn app --owner`);
    assert.equal(ro.fetches.filter((f) => f.method === "POST").length, 0, `read-only ${route} sends zero POSTs`);
  }
});

test("WCAG 2.1 AA contrast for OWNER_RULES/OWNER_CSS, zero purple, zero storage/cookie identifiers, and UI regressions", () => {
  assert.ok(!/\b(localStorage|sessionStorage|cookie)\b/.test(code), "live.js must never name storage or cookie");
  const rootMatch = /:root\{([^}]*)\}/.exec(page);
  const darkMatch = /\[data-theme="dark"\]\{([^}]*)\}/.exec(page);
  assert.ok(rootMatch && darkMatch, "theme tokens must exist in index.html");
  const parse = (s) => Object.fromEntries([...s.matchAll(/(--[a-z0-9-]+):\s*(#[0-9a-fA-F]{6})/g)].map((m) => [m[1], m[2]]));
  const tokens = { light: parse(rootMatch[1]), dark: parse(darkMatch[1]) };

  const { box } = makeBox({ route: "#/approvals" });
  const rules = box.LiveApp.OWNER_RULES;
  const css = box.LiveApp.OWNER_CSS;
  assert.ok(Array.isArray(rules) && typeof css === "string", "LiveApp exposes OWNER_RULES and OWNER_CSS");
  for (const sel of [".rt-rulings", ".rt-card", ".rt-ruled", ".rt-triage", ".rt-closed", ".rt-close-btn"]) {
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

  if (process.env.ZN_SKIP_F0564_NESTED !== "1") {
    const childEnv = { ...process.env, ZN_SKIP_F0564_NESTED: "1" };
    const scripts = [
      path.join(testsDir, "tooling", "app-live.node.js"),
      path.join(testsDir, "tooling", "app-md.node.js"),
      path.join(testsDir, "tooling", "app-links.node.js"),
      path.join(testsDir, "acceptance", "f0483", "setup-ui.node.js"),
    ];
    for (const s of scripts) {
      assert.ok(fs.existsSync(s), `expected regression script ${s}`);
      execFileSync(process.execPath, [s, appDir], {
        stdio: "pipe",
        encoding: "utf8",
        env: childEnv,
      });
    }
    const f0482Ui = path.join(testsDir, "acceptance", "f0482", "app-owner-ui.node.js");
    if (fs.existsSync(f0482Ui)) {
      execFileSync(process.execPath, [f0482Ui, appDir], {
        stdio: "pipe",
        encoding: "utf8",
        env: childEnv,
      });
    }
    const f0563Ui = path.join(testsDir, "acceptance", "f0563", "app-ideas-workspace.test.mjs");
    if (fs.existsSync(f0563Ui)) {
      execFileSync(process.execPath, ["--test", f0563Ui], {
        stdio: "pipe",
        encoding: "utf8",
        env: { ...childEnv, ZN_APP_DIR: appDir },
      });
    }
  }
});
