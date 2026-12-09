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

function runNodeScript(scriptPath, targetDir) {
  execFileSync(process.execPath, [scriptPath, targetDir], {
    stdio: "pipe",
    encoding: "utf8",
  });
}

test("app-owner-ui.node.js: token hygiene, OWNER_RULES WCAG AA, zero purple, 4 POST flows, 409/401, read-only, keys, XSS", () => {
  const script = path.join(here, "app-owner-ui.node.js");
  assert.ok(fs.existsSync(script), "acceptance/app-owner-ui.node.js must exist");
  runNodeScript(script, appDir);
});

test("R0243 F3/F4 UI invariants: bare #t= URL preservation, zero-section free-text and multi-section partial-answer validation", async () => {
  const page = fs.readFileSync(path.join(appDir, "index.html"), "utf8");
  const code = fs.readFileSync(path.join(appDir, "live.js"), "utf8");
  const escLine = /const esc = (s => String\(s == null[^\n]*);\n/.exec(page);
  assert.ok(escLine, "missing esc in index.html");
  const esc = eval(escLine[1]);

  const SECRET = "b2".repeat(32);
  const QHASH1 = "3".repeat(64);
  const QHASH2 = "4".repeat(64);

  function makeBox(url, opts = {}) {
    const u = new URL(url);
    const els = {};
    const fetches = [];
    const replaced = [];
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
    const APPROVALS = {
      state: "ok",
      facts: {
        version: 2,
        at: 100,
        run: "",
        scope: "",
        projects: ["z-nile"],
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
          box.location.href = String(nextUrl).startsWith("http")
            ? String(nextUrl)
            : u.origin + u.pathname + box.location.hash;
        },
      },
      console: { error() {} },
      st: {
        view: opts.initView || "approvals",
        route: { view: opts.initView || "approvals", kind: null, id: null },
        sel: null,
      },
      sim: { sel: null },
      NAV: [
        ["workers", "robot", "Workers"],
        ["approvals", "inbox", "Approvals"],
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
        box.st.view = box.parseRoute().view;
        box.renderView();
      },
      fetch(fUrl, init) {
        const m = (init && init.method) || "GET";
        const body = init && init.body ? JSON.parse(init.body) : null;
        fetches.push({ method: m, url: fUrl, headers: (init && init.headers) || {}, body });
        if (m === "GET") {
          const resBody =
            fUrl === "/api/approvals"
              ? APPROVALS
              : fUrl === "/api/themes"
                ? THEMES
                : { seq: 1, now: 100, workers: [], claims: [] };
          return Promise.resolve({
            ok: true,
            status: 200,
            headers: { get: () => null },
            text: () => Promise.resolve(JSON.stringify(resBody)),
            json: () => Promise.resolve(resBody),
          });
        }
        return Promise.resolve({
          ok: true,
          status: 200,
          headers: { get: () => null },
          text: () => Promise.resolve('{"ok":true}'),
          json: () => Promise.resolve({ ok: true }),
        });
      },
      EventSource: function () {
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
        createElement: () => ({
          dataset: {},
          className: "",
          innerHTML: "",
          textContent: "",
          setAttribute() {},
        }),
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
      replaced,
      elOf,
      click(matches) {
        const target = {
          closest(sel) {
            return matches[sel] || null;
          },
        };
        for (const f of docHandlers.click || []) f({ target, preventDefault() {} });
      },
      input(target) {
        for (const f of docHandlers.input || []) f({ target });
      },
    };
  }

  const flush = async () => {
    for (let i = 0; i < 12; i++) await new Promise((r) => setImmediate(r));
  };

  // Bare http://127.0.0.1:PORT/#t=<64-hex> strips to exact URL without #/setup and stays on approvals
  {
    const h = makeBox("http://127.0.0.1:45555/#t=" + SECRET, { initView: "approvals" });
    await flush();
    assert.equal(h.replaced[0], "http://127.0.0.1:45555/");
    assert.equal(h.box.st.view, "approvals");
    assert.ok(!h.fetches.some((f) => f.url === "/api/setup"));
  }

  // Explicit #/setup#t=<64-hex> preserves #/setup and fetches /api/setup with X-Zn-Token
  {
    const h = makeBox("http://127.0.0.1:45555/#/setup#t=" + SECRET, { initView: "approvals" });
    await flush();
    assert.equal(h.replaced[0], "http://127.0.0.1:45555/#/setup");
    assert.equal(h.box.st.view, "setup");
    const sg = h.fetches.find((f) => f.url === "/api/setup");
    assert.ok(sg && sg.headers["X-Zn-Token"] === SECRET);
  }

  // Plain / (no #t=) still opens themes
  {
    const h = makeBox("http://127.0.0.1:45555/", { initView: "approvals" });
    await flush();
    assert.equal(h.box.st.view, "themes");
  }

  // Zero-section questions.md renders free-text textarea, blocks empty submit, posts [{ choice }]
  {
    const h = makeBox("http://127.0.0.1:45555/#t=" + SECRET, {
      initView: "approvals",
      questions: [
        {
          id: "f0012",
          title: "Free text question",
          project: "z-nile",
          tributary: "alpha",
          source: "dispatch",
          path: ".cache/dispatch/f0012/questions.md",
          sha256: QHASH1,
          raw: "# questions\nNeed ruling.",
          answered: false,
          sections: [],
        },
      ],
    });
    await flush();
    assert.ok(h.elOf("#pg-body").innerHTML.includes('data-q-free="1"'));
    h.click({ "[data-owner-act]": { dataset: { ownerAct: "answer-submit" } } });
    await flush();
    assert.ok(!h.fetches.some((f) => f.url === "/api/answer"));
    assert.ok(h.elOf("#pg-body").innerHTML.includes("Enter an answer before submitting."));
    h.input({ dataset: { qFree: "1" }, value: "Keep legacy flag" });
    h.click({ "[data-owner-act]": { dataset: { ownerAct: "answer-submit" } } });
    await flush();
    const post = h.fetches.find((f) => f.url === "/api/answer" && f.method === "POST");
    assert.ok(post && Array.isArray(post.body.answers) && post.body.answers.length === 1);
    assert.equal(post.body.answers[0].choice, "Keep legacy flag");
  }

  // Multi-section questions.md pre-fills existing answer, blocks partial submit naming Q2, posts both once complete
  {
    const h = makeBox("http://127.0.0.1:45555/#t=" + SECRET, {
      initView: "approvals",
      questions: [
        {
          id: "f0013",
          title: "Two questions",
          project: "z-nile",
          tributary: "alpha",
          source: "tracker",
          path: ".trackers/z-nile/issues/f0013/questions.md",
          sha256: QHASH2,
          raw: "## Q1\n## Q2\n",
          answered: false,
          sections: [
            {
              key: "Q1",
              heading: "Q1: First",
              prompt: "Pick first",
              options: [
                { key: "A", label: "Opt A" },
                { key: "B", label: "Opt B" },
              ],
              answer: "Opt A",
            },
            {
              key: "Q2",
              heading: "Q2: Second",
              prompt: "Pick second",
              options: [{ key: "C", label: "Opt C" }],
              answer: "",
            },
          ],
        },
      ],
    });
    await flush();
    assert.ok(h.elOf("#pg-body").innerHTML.includes("✓ Selected: Opt A"));
    h.click({ "[data-owner-act]": { dataset: { ownerAct: "answer-submit" } } });
    await flush();
    assert.ok(!h.fetches.some((f) => f.url === "/api/answer"));
    assert.ok(
      h.elOf("#pg-body").innerHTML.includes("Answer all open questions before submitting (Q2)."),
    );
    h.click({ "[data-q-choice]": { dataset: { qKey: "Q2", qChoice: "Opt C" } } });
    h.click({ "[data-owner-act]": { dataset: { ownerAct: "answer-submit" } } });
    await flush();
    const post = h.fetches.find((f) => f.url === "/api/answer" && f.method === "POST");
    assert.ok(post && post.body.answers.length === 2);
    assert.equal(post.body.answers[0].key, "Q1");
    assert.equal(post.body.answers[0].choice, "Opt A");
    assert.equal(post.body.answers[1].key, "Q2");
    assert.equal(post.body.answers[1].choice, "Opt C");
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
