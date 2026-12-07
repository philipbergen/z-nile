"use strict";
// Tooling DOM checks for f0482 F3 (#t= URL preservation without redirecting to #/setup)
// and F4 (zero-section free-text questions.md input + multi-section partial-answer validation & prefill).
const fs = require("fs");
const path = require("path");
const vm = require("vm");

const dir = process.argv[2];
const page = fs.readFileSync(path.join(dir, "index.html"), "utf8");
const code = fs.readFileSync(path.join(dir, "live.js"), "utf8");
const escLine = /const esc = (s => String\(s == null[^\n]*);\n/.exec(page);
if (!escLine) { console.error("missing esc in index.html"); process.exit(1); }
const esc = eval(escLine[1]);

let failed = 0;
function check(name, ok, detail) {
  if (!ok) {
    failed++;
    console.error("FAIL " + name + (detail ? ": " + detail : ""));
  }
}

const SECRET = "b2".repeat(32);
const QHASH1 = "3".repeat(64);
const QHASH2 = "4".repeat(64);

function makeBox(url, opts) {
  opts = opts || {};
  const u = new URL(url);
  const els = {}, fetches = [], replaced = [], docHandlers = {}, handlers = {};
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
        focus() {}, scrollIntoView() {}, setAttribute() {}, getAttribute() { return null; }, closest() { return null; },
      };
    }
    return els[sel];
  };
  const APPROVALS = {
    state: "ok",
    facts: {
      version: 2, at: 100, run: "", scope: "", projects: ["z-nile"],
      themes: [],
      questions: opts.questions || [],
    },
  };
  const THEMES = { state: "ok", facts: { version: 1, at: 100, live: true, themes: [] } };
  const box = {
    location: { protocol: u.protocol, href: u.href, pathname: u.pathname, hash: u.hash },
    history: {
      replaceState(_s, _t, nextUrl) {
        replaced.push(nextUrl);
        const hi = String(nextUrl).indexOf("#");
        box.location.hash = hi >= 0 ? String(nextUrl).slice(hi) : "";
        box.location.href = String(nextUrl).startsWith("http") ? String(nextUrl) : (u.origin + u.pathname + box.location.hash);
      },
    },
    console: { error() {} },
    st: { view: opts.initView || "approvals", route: { view: opts.initView || "approvals", kind: null, id: null }, sel: null },
    sim: { sel: null },
    NAV: [["workers", "robot", "Workers"], ["approvals", "inbox", "Approvals"], ["settings", "gear", "Settings", 1]],
    WSTATE: { working: ["c-ok", "spark", "Working"], idle: ["c-trib", "moon", "Idle"], lost: ["c-risky", "alert", "Lost"] },
    esc, mono: s => '<span class="mono">' + esc(s) + "</span>", ic: n => '<svg class="' + n + '"/>',
    fmtDur: ms => ms + "ms", ptTime: () => "00:00:00", pl: (n, w) => n + " " + w + (n === 1 ? "" : "s"),
    $: sel => elOf(sel), $$: () => [], withFocus: f => f(), ensurePage(k) { elOf("#view").dataset.page = k; },
    renderDetail() {}, updateLive() {}, queue: () => ({}), queueHtml: () => "", renderWorkers() {}, liveText: () => ["ok", "0"],
    renderView() {},
    parseRoute() {
      const h = String(box.location.hash || "").replace(/^#\/?/, "").split("/")[0] || "approvals";
      return { view: h, kind: null, id: null };
    },
    applyRoute() { box.st.view = box.parseRoute().view; box.renderView(); },
    fetch(fUrl, init) {
      const m = (init && init.method) || "GET";
      const body = init && init.body ? JSON.parse(init.body) : null;
      fetches.push({ method: m, url: fUrl, headers: (init && init.headers) || {}, body });
      if (m === "GET") {
        const resBody = fUrl === "/api/approvals" ? APPROVALS : fUrl === "/api/themes" ? THEMES : { seq: 1, now: 100, workers: [], claims: [] };
        return Promise.resolve({ ok: true, status: 200, headers: { get: () => null }, text: () => Promise.resolve(JSON.stringify(resBody)), json: () => Promise.resolve(resBody) });
      }
      return Promise.resolve({ ok: true, status: 200, headers: { get: () => null }, text: () => Promise.resolve('{"ok":true}'), json: () => Promise.resolve({ ok: true }) });
    },
    EventSource: function () { this.readyState = 1; },
    setInterval() {}, setTimeout(f) { f(); },
    addEventListener(type, fn) { (handlers[type] = handlers[type] || []).push(fn); },
    document: {
      title: "z-nile app",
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
    box, fetches, replaced, elOf,
    click(matches) {
      const target = { closest(sel) { return matches[sel] || null; } };
      for (const f of docHandlers.click || []) f({ target, preventDefault() {} });
    },
    input(target) {
      for (const f of docHandlers.input || []) f({ target });
    },
  };
}

const flush = async () => { for (let i = 0; i < 12; i++) await new Promise(r => setImmediate(r)); };

(async () => {
  // F3a: bare http://127.0.0.1:PORT/#t=<64-hex> strips to exact http://127.0.0.1:PORT/, opens approvals, never fetches /api/setup
  {
    const h = makeBox("http://127.0.0.1:45555/#t=" + SECRET, { initView: "approvals" });
    await flush();
    check("F3 bare #t= replaceState exact URL without #/setup", h.replaced[0] === "http://127.0.0.1:45555/", JSON.stringify(h.replaced));
    check("F3 bare #t= stays on approvals (not setup)", h.box.st.view === "approvals", h.box.st.view);
    check("F3 bare #t= does not fetch /api/setup", !h.fetches.some(f => f.url === "/api/setup"), JSON.stringify(h.fetches));
  }

  // F3b: explicit #/setup#t=<64-hex> preserves #/setup, opens setup, fetches /api/setup with X-Zn-Token
  {
    const h = makeBox("http://127.0.0.1:45555/#/setup#t=" + SECRET, { initView: "approvals" });
    await flush();
    check("F3 #/setup#t= preserves #/setup", h.replaced[0] === "http://127.0.0.1:45555/#/setup", JSON.stringify(h.replaced));
    check("F3 #/setup#t= switches view to setup", h.box.st.view === "setup", h.box.st.view);
    const sg = h.fetches.find(f => f.url === "/api/setup");
    check("F3 #/setup#t= fetches /api/setup with X-Zn-Token", !!sg && sg.headers["X-Zn-Token"] === SECRET, JSON.stringify(h.fetches));
  }

  // F3c: plain http://127.0.0.1:PORT/ (no #t=) still opens themes (f0437)
  {
    const h = makeBox("http://127.0.0.1:45555/", { initView: "approvals" });
    await flush();
    check("F3 plain / opens themes", h.box.st.view === "themes", h.box.st.view);
  }

  // F4a: zero-section questions.md renders free-text textarea, blocks empty submit, submits [{ choice }]
  {
    const h = makeBox("http://127.0.0.1:45555/#t=" + SECRET, {
      initView: "approvals",
      questions: [{
        id: "f0012", title: "Free text question", project: "z-nile", tributary: "alpha", source: "dispatch",
        path: ".cache/dispatch/f0012/questions.md", sha256: QHASH1, raw: "# questions\nNeed ruling.", answered: false,
        sections: [],
      }],
    });
    await flush();
    const html = h.elOf("#pg-body").innerHTML;
    check("F4 zero-section renders data-q-free textarea", html.includes('data-q-free="1"'), html.slice(0, 600));
    h.click({ "[data-owner-act]": { dataset: { ownerAct: "answer-submit" } } });
    await flush();
    check("F4 zero-section blank submit does not POST /api/answer", !h.fetches.some(f => f.url === "/api/answer"));
    check("F4 zero-section blank submit shows inline error", h.elOf("#pg-body").innerHTML.includes("Enter an answer before submitting."));
    h.input({ dataset: { qFree: "1" }, value: "Keep legacy flag" });
    h.click({ "[data-owner-act]": { dataset: { ownerAct: "answer-submit" } } });
    await flush();
    const post = h.fetches.find(f => f.url === "/api/answer" && f.method === "POST");
    check("F4 zero-section posts single free-text answer", !!post && Array.isArray(post.body.answers) && post.body.answers.length === 1 && post.body.answers[0].choice === "Keep legacy flag", JSON.stringify(post));
  }

  // F4b: multi-section questions.md blocks partial submit, prefills existing sec.answer, and posts once all answered
  {
    const h = makeBox("http://127.0.0.1:45555/#t=" + SECRET, {
      initView: "approvals",
      questions: [{
        id: "f0013", title: "Two questions", project: "z-nile", tributary: "alpha", source: "tracker",
        path: ".trackers/z-nile/issues/backlog/f0013/questions.md", sha256: QHASH2, raw: "## Q1\n## Q2\n", answered: false,
        sections: [
          { key: "Q1", heading: "Q1: First", prompt: "Pick first", options: [{ key: "A", label: "Opt A" }, { key: "B", label: "Opt B" }], answer: "Opt A" },
          { key: "Q2", heading: "Q2: Second", prompt: "Pick second", options: [{ key: "C", label: "Opt C" }], answer: "" },
        ],
      }],
    });
    await flush();
    const html = h.elOf("#pg-body").innerHTML;
    check("F4 multi-section pre-fills existing sec.answer as selected", html.includes("✓ Selected: Opt A"), html.slice(0, 800));
    h.click({ "[data-owner-act]": { dataset: { ownerAct: "answer-submit" } } });
    await flush();
    check("F4 multi-section partial submit does not POST /api/answer", !h.fetches.some(f => f.url === "/api/answer"));
    check("F4 multi-section partial submit shows inline error naming Q2", h.elOf("#pg-body").innerHTML.includes("Answer all open questions before submitting (Q2)."), h.elOf("#pg-body").innerHTML);
    h.click({ "[data-q-choice]": { dataset: { qKey: "Q2", qChoice: "Opt C" } } });
    h.click({ "[data-owner-act]": { dataset: { ownerAct: "answer-submit" } } });
    await flush();
    const post = h.fetches.find(f => f.url === "/api/answer" && f.method === "POST");
    check("F4 multi-section posts both Q1 (prefilled) and Q2 once complete", !!post && post.body.answers.length === 2 && post.body.answers[0].key === "Q1" && post.body.answers[0].choice === "Opt A" && post.body.answers[1].key === "Q2" && post.body.answers[1].choice === "Opt C", JSON.stringify(post));
  }

  if (failed === 0) console.log("app-owner-fixes: ok");
  process.exit(failed ? 1 : 0);
})();
