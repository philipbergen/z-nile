"use strict";
// f0484 AC5: New Idea modal paste detection, inline sign-in error preservation, and escaped "Source changed"
// notices across idea, design, and landing approval pages (preserving f0482/f0483 hygiene invariants).
const fs = require("fs");
const path = require("path");
const vm = require("vm");

const dir = process.argv[2];
const page = fs.readFileSync(path.join(dir, "index.html"), "utf8");
const code = fs.readFileSync(path.join(dir, "live.js"), "utf8");
const escLine = /const esc = (s => String\(s == null[^\n]*);\n/.exec(page);
if (!escLine) {
  console.error("index.html no longer defines esc the way live.js expects");
  process.exit(1);
}
const esc = eval(escLine[1]);

let failed = 0;
function check(name, ok, detail) {
  if (!ok) {
    failed++;
    console.error("FAIL " + name + (detail ? ": " + detail : ""));
  }
}

const SECRET = "b2".repeat(32);
const HOSTILE = '"><img src=x onerror=1><script>x</script>';
const HASH1 = "1".repeat(64);
const HASH2 = "2".repeat(64);
const QHASH = "3".repeat(64);

check(
  "live.js hygiene: never names localStorage, sessionStorage, or cookie",
  !/\b(localStorage|sessionStorage|cookie)\b/.test(code)
);

function makeHarness(opts) {
  opts = opts || {};
  const els = {}, fetchCalls = [], docHandlers = {};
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
  const scDesign = {
    origin: "ENG-123 " + HOSTILE,
    diff: "--- snapshot\n+++ current\n-old\n+new " + HOSTILE + "\n",
    checked_at: 1700000000,
    digest: "d1",
  };
  const scLanding = {
    origin: "https://docs.google.com/document/d/doc_1/edit",
    diff: "--- snapshot\n+++ current\n-before\n+after landing\n",
    checked_at: 1700000001,
    digest: "d2",
  };
  const scIdea = {
    origin: "notes/idea.md",
    diff: "--- snapshot\n+++ current\n-idea v1\n+idea v2 " + HOSTILE + "\n",
    checked_at: 1700000002,
    digest: "d3",
  };
  const APPROVALS = {
    state: "ok",
    facts: {
      version: 2,
      at: 100,
      run: "20261129T000000Z-aaaa",
      scope: "",
      projects: ["pickman", "z-nile"],
      themes: [{
        id: "alpha",
        title: "Alpha",
        purpose: "First",
        rafts: [{
          id: "R0001",
          title: "Raft One",
          single: false,
          tickets: [
            {
              id: "f0001",
              title: "Design approval ticket",
              unit: "R0001",
              unitTitle: "Raft One",
              tributary: "alpha",
              state: "waits",
              why: "no approval (1 guesses)",
              place: "origin/main",
              hash: HASH1,
              project: "pickman",
              idea: { problem: "P1", solution: "S1" },
              design: [{ heading: "Arch", text: "D1" }],
              guesses: [],
              reviews: [],
              links: {},
              source_change: scDesign,
            },
            {
              id: "f0002",
              title: "Landing approval ticket",
              unit: "R0001",
              unitTitle: "Raft One",
              tributary: "alpha",
              state: "waits",
              why: "waiting to land (built)",
              place: "R0001",
              hash: HASH2,
              project: "pickman",
              idea: { problem: "P2", solution: "S2" },
              design: [{ heading: "Arch", text: "D2" }],
              guesses: [],
              reviews: [],
              links: {},
              source_change: scLanding,
            },
          ],
        }],
      }],
      questions: [{
        id: "f0003",
        title: "Idea approval question",
        project: "pickman",
        tributary: "alpha",
        source: "tracker",
        path: ".trackers/pickman/issues/f0003/questions.md",
        sha256: QHASH,
        raw: "## Q1\nProceed?",
        answered: false,
        sections: [{ key: "Q1", heading: "Q1: Proceed", prompt: "Proceed?", options: [{ key: "A", label: "Yes", cost: "0" }] }],
        source_change: scIdea,
      }],
    },
  };
  const UNITS = {
    state: "ok",
    facts: {
      version: 1,
      at: 100,
      commit: "abc1234",
      sig: "s1",
      withdrawn_cut: 0,
      dropped: 0,
      units: [{
        id: "f0003",
        kind: "ticket",
        title: "Idea ticket detail",
        project: "pickman",
        state: "backlog",
        tributary: "alpha",
        themes: ["alpha"],
        raft: "",
        members: [],
        depends_on: [],
        problem: "P3",
        solution: "S3",
        design: [],
        source_change: scIdea,
      }],
    },
  };
  const THEMES = {
    state: "ok",
    facts: {
      version: 1,
      at: 100,
      live: true,
      themes: [{ id: "alpha", project: "pickman", title: "Alpha", purpose: "First", counts: { done: 0, flight: 0, approval: 2, owner: 1, open: 3 }, workers: [], units: [] }],
    },
  };
  const box = {
    location: { protocol: "http:", hash: opts.initHash || "#/approvals#t=" + SECRET },
    history: {
      replaceState(_s, _t, u) {
        const hi = String(u).indexOf("#");
        box.location.hash = hi >= 0 ? String(u).slice(hi) : "";
      },
    },
    console: { error() {} },
    st: { view: "approvals", route: { view: "approvals", kind: null, id: "f0001" }, sel: "f0001" },
    sim: { sel: null },
    NAV: [["themes", "river", "Themes"], ["approvals", "inbox", "Approvals"], ["workers", "robot", "Workers"]],
    WSTATE: { working: ["c-ok", "spark", "Working"], idle: ["c-trib", "moon", "Idle"], lost: ["c-risky", "alert", "Lost"] },
    esc,
    mono: s => '<span class="mono">' + esc(s) + "</span>",
    ic: n => '<svg class="' + n + '"/>',
    fmtDur: ms => ms + "ms",
    ptTime: () => "00:00:00",
    pl: (n, w) => n + " " + w + (n === 1 ? "" : "s"),
    $: sel => elOf(sel),
    $$: () => [],
    withFocus: f => f(),
    ensurePage(k) { elOf("#view").dataset.page = k; },
    renderDetail() {},
    updateLive() {},
    queue: () => ({}),
    queueHtml: () => "",
    renderWorkers() {},
    liveText: () => ["ok", "0"],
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
        const resBody = url === "/api/approvals" ? APPROVALS : url === "/api/units" ? UNITS : url === "/api/themes" ? THEMES : { seq: 1, now: 100, workers: [], claims: [] };
        return Promise.resolve({ ok: true, status: 200, headers: { get: () => null }, text: () => Promise.resolve(JSON.stringify(resBody)), json: () => Promise.resolve(resBody) });
      }
      const handler = opts.postIdeas || (() => ({ status: 200, body: { ok: true, id: "f0099", path: ".trackers/pickman/issues/f0099/f0099.md" } }));
      const out = handler(bodyObj, hdrs);
      return Promise.resolve({
        ok: out.status >= 200 && out.status < 300,
        status: out.status,
        headers: { get: () => null },
        text: () => Promise.resolve(JSON.stringify(out.body)),
        json: () => Promise.resolve(out.body),
      });
    },
    EventSource: function () { this.readyState = 1; },
    setInterval() {},
    setTimeout(f) { f(); },
    addEventListener() {},
    document: {
      title: "z-nile app",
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
    box,
    fetchCalls,
    elOf,
    APPROVALS,
    UNITS,
    key(k) {
      for (const f of docHandlers.keydown || []) f({ key: k, preventDefault() {}, target: { tagName: "BODY" } });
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
  // 1. Pure helpers on LiveApp.make()
  const h = makeHarness();
  await flush();
  const R = h.box.LiveApp.make({
    esc: h.box.esc,
    mono: h.box.mono,
    ic: h.box.ic,
    WSTATE: h.box.WSTATE,
    fmtDur: h.box.fmtDur,
    ptTime: h.box.ptTime,
    pl: h.box.pl,
    now: () => 10000,
  });
  check("LiveApp.make exposes detectSource", typeof R.detectSource === "function");
  check("LiveApp.make exposes sourceChangeNotice", typeof R.sourceChangeNotice === "function");
  if (typeof R.detectSource === "function") {
    const dLin = R.detectSource("ENG-123");
    check("detectSource: Linear key", !!dLin && dLin.kind === "linear", JSON.stringify(dLin));
    const dLinUrl = R.detectSource("https://linear.app/acme/issue/ENG-456/foo");
    check("detectSource: Linear URL", !!dLinUrl && dLinUrl.kind === "linear", JSON.stringify(dLinUrl));
    const dNot = R.detectSource("https://acme.notion.site/Spec-0123456789abcdef0123456789abcdef");
    check("detectSource: Notion URL", !!dNot && dNot.kind === "notion", JSON.stringify(dNot));
    const dDoc = R.detectSource("https://docs.google.com/document/d/abc_123/edit");
    check("detectSource: Google Docs URL", !!dDoc && dDoc.kind === "docs", JSON.stringify(dDoc));
    const dGh = R.detectSource("#42");
    check("detectSource: GitHub #42", !!dGh && dGh.kind === "github", JSON.stringify(dGh));
    const dObs = R.detectSource("./notes/idea.md");
    check("detectSource: local Markdown/Obsidian path", !!dObs && dObs.kind === "obsidian", JSON.stringify(dObs));
    check("detectSource: rejects plain prose", R.detectSource("Write a better bridge") === null);
    check("detectSource: rejects tracker ID", R.detectSource("f0484") === null);
    check("detectSource: rejects multi-line text", R.detectSource("ENG-123\nmore") === null);
  }
  if (typeof R.sourceChangeNotice === "function") {
    const notice = R.sourceChangeNotice({
      origin: "ENG-123 " + HOSTILE,
      diff: "-a\n+b " + HOSTILE,
      checked_at: 100,
    });
    check("sourceChangeNotice renders data-k=source-changed and Source changed", notice.includes('data-k="source-changed"') && /source changed/i.test(notice), notice);
    check("sourceChangeNotice escapes hostile HTML", !/<img|<script/i.test(notice) && notice.includes("&lt;img"), notice);
  }

  // 2. Design, landing, and idea approval views render escaped "Source changed" notices
  const A = R.approvals;
  const designHtml = A.view({ resp: h.APPROVALS, err: null, idx: 0, stage: "design", msg: "" });
  check("design approval view renders Source changed notice + escaped diff", designHtml.includes('data-k="source-changed"') && /source changed/i.test(designHtml) && !/<img|<script/i.test(designHtml) && designHtml.includes("&lt;img"));
  const landingHtml = A.view({ resp: h.APPROVALS, err: null, idx: 1, stage: "code", msg: "" });
  check("landing approval view renders Source changed notice + diff", landingHtml.includes('data-k="source-changed"') && landingHtml.includes("+after landing"));

  // Blocking idea question in live Approvals workspace renders Source changed notice + escaped diff
  h.key("j"); // f0002
  await flush();
  h.key("j"); // f0003 blocking question
  await flush();
  const ideaQHtml = h.elOf("#pg-body").innerHTML;
  check("idea approval question view renders Source changed notice + escaped diff", ideaQHtml.includes('data-k="source-changed"') && ideaQHtml.includes("+idea v2") && !/<img|<script/i.test(ideaQHtml));

  // Ticket detail view (#/ticket/f0003) renders Source changed notice + escaped diff
  if (R.units && typeof R.units.body === "function") {
    const uHtml = R.units.body(h.UNITS.facts.units[0], { units: h.UNITS.facts.units, byId: new Map([["f0003", h.UNITS.facts.units[0]]]), rows: [] }, {});
    check("ticket detail view renders Source changed notice + escaped diff", uHtml.includes('data-k="source-changed"') && uHtml.includes("+idea v2") && !/<img|<script/i.test(uHtml));
  }

  // 3. New Idea modal paste detection & inline 422 sign-in error preservation
  const errHarness = makeHarness({
    postIdeas: () => ({ status: 422, body: { error: "Linear import requires LINEAR_API_KEY or linear CLI sign-in" } }),
  });
  await flush();
  errHarness.key("i");
  await flush();
  check("New Idea modal opens on key i", !errHarness.elOf("#modal").hidden);
  errHarness.change("idea-project", "pickman");
  errHarness.input("idea-desc", "ENG-123");
  await flush();
  const modalAfterPaste = errHarness.elOf("#modal").innerHTML;
  check("modal shows source-detected indicator for pasted Linear key", modalAfterPaste.includes('data-k="source-detected"') && /linear/i.test(modalAfterPaste) && modalAfterPaste.includes("ENG-123"), modalAfterPaste.slice(0, 500));

  errHarness.click({ matches: { "[data-owner-act]": { dataset: { ownerAct: "idea-submit" } } } });
  await flush();
  const postCall = errHarness.fetchCalls.find(c => c.method === "POST" && c.url === "/api/ideas");
  check("modal submits pasted source to POST /api/ideas with X-Zn-Token", !!postCall && postCall.headers["X-Zn-Token"] === SECRET && postCall.body && postCall.body.desc === "ENG-123", JSON.stringify(postCall));
  const modalAfterErr = errHarness.elOf("#modal").innerHTML;
  check("HTTP 422 missing sign-in keeps modal open, keeps input, and displays error inline", !errHarness.elOf("#modal").hidden && errHarness.elOf("#idea-desc").value === "ENG-123" && modalAfterErr.includes("LINEAR_API_KEY"), modalAfterErr.slice(0, 500));

  // Plain prose clears source-detected indicator
  errHarness.input("idea-desc", "Plain text idea description");
  await flush();
  check("plain prose clears source-detected indicator", !errHarness.elOf("#modal").innerHTML.includes('data-k="source-detected"'));

  if (failed) {
    console.error(failed + " case(s) failed");
    process.exit(1);
  }
  console.log("bridge-ui: ok");
})().catch(e => {
  console.error("bridge-ui crashed:", (e && e.stack) || e);
  process.exit(1);
});
