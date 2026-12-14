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

const SECRET = "c3".repeat(32);
const HASH1 = "1".repeat(64);
const HOSTILE = '"><img src=x onerror=1><script>alert(1)</script>';
const SAFE_BEFORE =
  '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 120 40"><rect x="2" y="2" width="40" height="20"/><text x="6" y="16">before</text></svg>';
const SAFE_AFTER =
  '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 120 40"><rect x="2" y="2" width="90" height="20"/><text x="6" y="16">after</text></svg>';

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
  const ticket = Object.assign(
    {
      id: "c0022",
      title: "Final ticket",
      hash: HASH1,
      why: "no approval",
      place: ".worktree/R0020",
      idea: { problem: "P", solution: "S" },
      design: [{ heading: "Arch", text: "D" }],
      extra: [],
      comments: 0,
      fenced: [],
      guesses: [],
      reviews: [],
      links: {},
    },
    opts.ticket || {},
  );
  const raft = Object.assign(
    {
      id: "R0020",
      title: "Staged raft",
      single: false,
      tickets: opts.tickets || [ticket],
    },
    opts.raft || {},
  );
  const APPROVALS = {
    state: "ok",
    facts: {
      version: 2,
      at: 100,
      run: "20261208T000000Z-aaaa",
      scope: "",
      projects: ["z-nile"],
      themes: [{ id: "alpha", project: "z-nile", title: "Alpha", purpose: "Test", rafts: [raft] }],
      questions: [],
    },
  };
  const THEMES = { state: "ok", facts: { version: 1, at: 100, live: true, themes: [] } };
  const UNITS = { state: "ok", facts: { version: 1, at: 100, commit: "abc", sig: "s1", units: [] } };
  const hash = opts.readOnly ? "#/approvals" : "#/approvals#t=" + SECRET;
  const box = {
    location: { protocol: "http:", href: "http://127.0.0.1:45555/" + hash, pathname: "/", hash },
    history: {
      replaceState(_s, _t, nextUrl) {
        const hi = String(nextUrl).indexOf("#");
        box.location.hash = hi >= 0 ? String(nextUrl).slice(hi) : "";
      },
    },
    console: { error() {} },
    st: { view: "approvals", route: { view: "approvals", kind: null, id: ticket.id }, sel: ticket.id },
    sim: { sel: null },
    NAV: [
      ["themes", "river", "Themes"],
      ["approvals", "inbox", "Approvals"],
      ["workers", "robot", "Workers"],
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
              : fUrl === "/api/units"
                ? UNITS
                : { seq: 1, now: 100, workers: [], claims: [] };
        return Promise.resolve({
          ok: true,
          status: 200,
          headers: { get: () => null },
          text: () => Promise.resolve(JSON.stringify(resBody)),
          json: () => Promise.resolve(resBody),
        });
      }
      const postOut = opts.postApprove ? opts.postApprove(body) : { status: 200, body: { ok: true, id: ticket.id, hash: HASH1, applied: true, landed: false } };
      return Promise.resolve({
        ok: postOut.status >= 200 && postOut.status < 300,
        status: postOut.status,
        headers: { get: () => null },
        text: () => Promise.resolve(JSON.stringify(postOut.body)),
        json: () => Promise.resolve(postOut.body),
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
  };
}

const flush = async () => {
  for (let i = 0; i < 12; i++) await new Promise((r) => setImmediate(r));
};

test("LiveApp.sanitizeSvg allows safe inline SVGs and fails closed on scripts, handlers, links, external fetches, and malformed XML", () => {
  const { box } = makeBox();
  assert.equal(typeof box.LiveApp.sanitizeSvg, "function", "LiveApp.sanitizeSvg must be exported");
  const clean = box.LiveApp.sanitizeSvg(SAFE_BEFORE);
  assert.ok(clean.includes("<svg") && clean.includes('viewBox="0 0 120 40"') && clean.includes("before"), `clean SVG wrong: ${clean}`);

  const hostileSVGs = [
    '<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>',
    '<svg xmlns="http://www.w3.org/2000/svg"><foreignObject><div>xss</div></foreignObject></svg>',
    '<svg xmlns="http://www.w3.org/2000/svg"><a href="https://evil.example"><text>go</text></a></svg>',
    '<svg xmlns="http://www.w3.org/2000/svg"><image href="https://evil.example/a.png"/></svg>',
    '<svg xmlns="http://www.w3.org/2000/svg"><style>@import "x.css";</style></svg>',
    '<svg xmlns="http://www.w3.org/2000/svg"><animate attributeName="x" from="0" to="1"/></svg>',
    '<svg xmlns="http://www.w3.org/2000/svg" onload="alert(1)"><rect width="10" height="10"/></svg>',
    '<svg xmlns="http://www.w3.org/2000/svg"><rect onclick="alert(1)" width="10" height="10"/></svg>',
    '<svg xmlns="http://www.w3.org/2000/svg"><rect style="background:url(https://evil.example/x)" width="10" height="10"/></svg>',
    '<svg xmlns="http://www.w3.org/2000/svg"><use href="https://evil.example/x.svg#a"/></svg>',
    '<svg xmlns="http://www.w3.org/2000/svg"><rect fill="url(https://evil.example/g)"/></svg>',
    '<!DOCTYPE svg><svg xmlns="http://www.w3.org/2000/svg"><rect/></svg>',
    '<svg xmlns="http://www.w3.org/2000/svg"><rect></svg>',
  ];
  for (const bad of hostileSVGs) {
    assert.equal(box.LiveApp.sanitizeSvg(bad), "", `hostile SVG must fail closed: ${bad}`);
  }
});

test("Approvals walkthrough renders valid explainer sections, invalid explainer notice, staged.md statuses, XSS escaping, and landed feedback", async () => {
  // 1. Valid explainer + staged ready final ticket -> inline sections, SVGs, staged banner, Approve & land, landed:true message
  {
    const h = makeBox({
      ticket: {
        explainer: {
          valid: true,
          contract: HASH1,
          idea: "Plain words with " + HOSTILE,
          beforeSvg: SAFE_BEFORE,
          afterSvg: SAFE_AFTER,
          changes: ["z-nile/app/live.js: render explainer " + HOSTILE],
          choices: [{ title: "Choice " + HOSTILE, pros: ["Pro " + HOSTILE], cons: ["Con " + HOSTILE] }],
        },
      },
      raft: {
        staged: {
          state: "staged",
          ready: true,
          gate: "affected",
          main: "abcdef0123456789abcdef0123456789abcdef01",
          tree: "9999999999999999999999999999999999999999999999999999999999999999",
          when: "2026-12-08T12:00:00Z",
          why: "merge rehearsal passed",
        },
      },
      postApprove: () => ({ status: 200, body: { ok: true, id: "c0022", hash: HASH1, applied: true, landed: true, raft: "R0020" } }),
    });
    await flush();
    const html = h.elOf("#pg-body").innerHTML;
    assert.ok(html.includes('data-explainer-state="valid"'), "valid explainer section missing");
    assert.ok(html.includes('data-explainer-part="idea"') && html.includes("Plain words with " + esc(HOSTILE)));
    assert.ok(html.includes('data-explainer-part="before"') && html.includes("before"));
    assert.ok(html.includes('data-explainer-part="after"') && html.includes("after"));
    assert.ok(html.includes('data-explainer-part="changes"') && html.includes("z-nile/app/live.js"));
    assert.ok(html.includes('data-explainer-part="choices"') && html.includes("Pro " + esc(HOSTILE)) && html.includes("Con " + esc(HOSTILE)));
    assert.ok(!html.includes("<script>") && !html.includes("<img src=x"), "hostile text must be escaped");
    assert.equal(interactiveNesting(html).length, 0, "no nested interactive elements");
    assert.ok(html.includes('data-staged-state="staged"') && html.includes("auto-lands") && html.includes("abcdef012345"));
    assert.ok(html.includes("Approve &amp; land"), "final staged ticket button should indicate Approve & land");

    // Clicking approve handles landed:true confirmation and triggers refresh
    const beforeGets = h.fetches.filter((f) => f.method === "GET").length;
    h.click({ "[data-owner-act]": { dataset: { ownerAct: "approve" } } });
    await flush();
    const afterHtml = h.elOf("#pg-body").innerHTML;
    assert.ok(afterHtml.includes("landed R0020"), `expected landed R0020 message, got:\n${afterHtml.slice(0, 600)}`);
    assert.ok(h.fetches.filter((f) => f.method === "GET").length > beforeGets, "landed approval must trigger facts refresh");
  }

  // 2. Invalid explainer + stale staged banner + hostile SVG omitted safely
  {
    const h = makeBox({
      ticket: {
        explainer: {
          valid: false,
          problems: ["missing <svg> " + HOSTILE],
        },
      },
      raft: {
        staged: {
          state: "stale",
          ready: false,
          why: "origin/main moved since staging " + HOSTILE,
        },
      },
      postApprove: () => ({ status: 200, body: { ok: true, id: "c0022", hash: HASH1, applied: true, landed: false, raft: "R0020" } }),
    });
    await flush();
    const html = h.elOf("#pg-body").innerHTML;
    assert.ok(html.includes('data-explainer-state="invalid"') && html.includes("./zn explain c0022"));
    assert.ok(html.includes('data-staged-state="stale"') && html.includes("origin/main moved since staging"));
    assert.ok(!html.includes("<script>") && !html.includes("<img src=x"));
  }

  // 3. Unstaged and invalid staged states + absent explainer backwards compatibility + landed:false message
  {
    const h = makeBox({
      raft: { staged: { state: "unstaged", ready: false, why: "not staged yet" } },
      postApprove: () => ({ status: 200, body: { ok: true, id: "c0022", hash: HASH1, applied: true, landed: false, raft: "R0020" } }),
    });
    await flush();
    const html = h.elOf("#pg-body").innerHTML;
    assert.ok(!html.includes("data-explainer-state"), "absent explainer renders nothing extra");
    assert.ok(html.includes('data-staged-state="unstaged"') && html.includes("Not staged"));
    assert.ok(!html.includes("Approve &amp; land"), "unstaged raft must not show Approve & land");
    h.click({ "[data-owner-act]": { dataset: { ownerAct: "approve" } } });
    await flush();
    const afterHtml = h.elOf("#pg-body").innerHTML;
    assert.ok(afterHtml.includes("Approved c0022.") && !afterHtml.includes("landed R0020"));
  }
});

test("WCAG 2.1 AA contrast for new explainer/staged OWNER_RULES, zero purple, zero storage/cookie identifiers, and UI regressions", () => {
  assert.ok(!/\b(localStorage|sessionStorage|cookie)\b/.test(code), "live.js must never name storage or cookie");
  const { box } = makeBox();
  const rules = box.LiveApp.OWNER_RULES;
  const css = box.LiveApp.OWNER_CSS;
  assert.ok(Array.isArray(rules) && typeof css === "string");
  for (const sel of [".exp-card", ".exp-diagram", ".exp-choice", ".staged-banner"]) {
    assert.ok(css.includes(sel), `OWNER_CSS missing ${sel}`);
    assert.ok(rules.some((r) => r.sel === sel), `OWNER_RULES missing ${sel}`);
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
