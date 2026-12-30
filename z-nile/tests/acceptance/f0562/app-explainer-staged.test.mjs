// f0562 AC3: Grand Plan Control Center explainer and staged auto-land UI suite.
// Verifies:
//   - <script data-mock="plan.outbox-staged"> and <script data-mock="plan.sidepane-explainer"> deleted from z-nile/app/index.html
//   - plan.outbox-staged and plan.sidepane-explainer registered live at install in LiveApp.result.surfaces
//   - LiveApp.sanitizeSvg allowlist and hostile-SVG fail-closed checks
//   - inline explainer sections inside [data-slot="plan.sidepane-explainer"] (idea, before/after SVG, changes, choices, invalid, absent)
//   - inline staged.md banner inside [data-slot="plan.outbox-staged"] (staged/stale/unstaged/invalid + "Approve & land")
//   - POST /api/approve landed:true vs landed:false feedback and facts refresh
//   - XSS escaping, OWNER_RULES/OWNER_CSS WCAG 2.1 AA contrast & zero purple, zero storage/cookie identifiers
//   - existing UI regression suites (app-live, app-md, app-links, app-surfaces, f0483/setup-ui, f0482/app-owner-ui)
import test from "node:test";
import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";
import { createRequire } from "node:module";

const require = createRequire(import.meta.url);
const appDir = process.env.ZN_APP_DIR
  ? path.resolve(process.env.ZN_APP_DIR)
  : path.resolve(process.cwd(), "app");
const testsDir = path.resolve(appDir, "..", "tests");
const repoRoot = process.env.ZN_ROOT || path.resolve(appDir, "..", "..");
const H = require(path.join(testsDir, "tooling", "app-page-harness.js"));

const page = fs.readFileSync(path.join(appDir, "index.html"), "utf8");
const code = fs.readFileSync(path.join(appDir, "live.js"), "utf8");
const escLine = /const esc = (s => String\(s == null[^\n]*);\n/.exec(page);
assert.ok(escLine, "index.html must define esc");
const esc = eval(escLine[1]);
const escText = (s) => String(s).replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");

const SECRET = "c3".repeat(32);
const HASH1 = "1".repeat(64);
const NOW_S = Math.floor(Date.parse("2026-12-20T12:00:00Z") / 1000);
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

function makeFacts(opts = {}) {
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
      themes: ["ui"],
      tickets: opts.tickets || [ticket],
    },
    opts.raft || {},
  );
  return {
    "/api/state": { seq: 1, now: NOW_S, workers: [], claims: [] },
    "/api/units": {
      state: "ok",
      facts: {
        version: 1,
        at: NOW_S,
        commit: "abc1234",
        sig: "s1",
        dropped: 0,
        withdrawn_cut: 0,
        units: [
          {
            id: raft.id,
            kind: "raft",
            title: raft.title,
            project: "z-nile",
            state: "active",
            tributary: "ui",
            themes: ["ui"],
            raft: "",
            members: raft.tickets.map((t) => t.id),
            depends_on: [],
            risk: "normal",
            since: NOW_S - 600,
          },
          ...raft.tickets.map((t) => ({
            id: t.id,
            kind: "ticket",
            title: t.title,
            project: "z-nile",
            state: "active",
            tributary: "ui",
            themes: ["ui"],
            raft: raft.id,
            members: [],
            depends_on: [],
            risk: "normal",
            since: NOW_S - 600,
            problem: t.idea.problem,
            solution: t.idea.solution,
            design: [{ heading: "Arch", text: "D", size: 1 }],
          })),
        ],
      },
    },
    "/api/themes": {
      state: "ok",
      facts: {
        version: 1,
        at: NOW_S,
        live: true,
        approvalsScope: "",
        commit: "abc1234",
        dropped: 0,
        themes: [{ id: "ui", project: "z-nile", title: "ui", purpose: "UI", units: [] }],
      },
    },
    "/api/approvals": {
      state: "ok",
      facts: {
        version: 2,
        at: NOW_S,
        run: "20261220T000000Z-aaaa",
        scope: "",
        projects: ["z-nile"],
        themes: [{ id: "ui", project: "z-nile", title: "ui", purpose: "UI", rafts: [raft] }],
        questions: [],
      },
    },
  };
}

async function openGod(opts = {}) {
  const facts = makeFacts(opts);
  const hash = opts.readOnly ? "#/ticket/c0022" : "#/ticket/c0022#t=" + SECRET;
  const h = H.loadPage({
    dir: appDir,
    protocol: "http:",
    hash,
    live: true,
    now: NOW_S * 1000,
    facts,
    after(s, box) {
      if (s.attrs.id !== "shell") return;
      const origFetch = box.fetch;
      box.fetch = function (url, init) {
        const method = (init && init.method) || "GET";
        if (method === "POST" && url === "/api/approve") {
          h.registry.fetches.push({ url, init: init || {} });
          const body = init && init.body ? JSON.parse(init.body) : {};
          const postOut = opts.postApprove
            ? opts.postApprove(body)
            : { status: 200, body: { ok: true, id: "c0022", hash: HASH1, applied: true, landed: false } };
          return Promise.resolve({
            ok: postOut.status >= 200 && postOut.status < 300,
            status: postOut.status,
            headers: { get: () => null },
            text: () => Promise.resolve(JSON.stringify(postOut.body)),
            json: () => Promise.resolve(postOut.body),
          });
        }
        return origFetch.call(this, url, init);
      };
    },
  });
  await h.flush();
  return h;
}

test("Grand Plan deletes both mock blocks, registers both live slots, sanitizes SVGs, renders explainer and staged controls, handles landed POST feedback, meets WCAG AA, and keeps UI regressions green", async () => {
  // 1. Mock-block deletion in z-nile/app/index.html & live registration in live.js
  for (const id of ["plan.outbox-staged", "plan.sidepane-explainer"]) {
    assert.ok(!new RegExp(`<script\\s+data-mock=["']${id.replace(".", "\\.")}["']`).test(page), `index.html must delete <script data-mock="${id}">`);
  }
  assert.ok(!/\b(localStorage|sessionStorage|cookie)\b/.test(code), "live.js must never name storage or cookie");

  // 2. LiveApp.sanitizeSvg allowlist & hostile SVGs
  const probe = await openGod();
  const liveIds = probe.json("Array.from(LiveApp.result.surfaces)");
  for (const id of ["plan.outbox-staged", "plan.sidepane-explainer"]) {
    assert.ok(liveIds.includes(id), `${id} must be registered live at install: ${JSON.stringify(liveIds)}`);
  }
  assert.equal(probe.run("typeof LiveApp.sanitizeSvg"), "function", "LiveApp.sanitizeSvg must be exported");
  const clean = probe.run(`LiveApp.sanitizeSvg(${JSON.stringify(SAFE_BEFORE)})`);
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
    assert.equal(probe.run(`LiveApp.sanitizeSvg(${JSON.stringify(bad)})`), "", `hostile SVG must fail closed: ${bad}`);
  }

  // 3. Valid explainer + staged ready final ticket inside Grand Plan slots
  {
    const h = await openGod({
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
          tree: "9".repeat(64),
          when: "2026-12-20T12:00:00Z",
          why: "merge rehearsal passed",
        },
      },
      postApprove: () => ({ status: 200, body: { ok: true, id: "c0022", hash: HASH1, applied: true, landed: true, raft: "R0020" } }),
    });
    const expSlot = h.elOf('[data-slot="plan.sidepane-explainer"]').innerHTML;
    const stSlot = h.elOf('[data-slot="plan.outbox-staged"]').innerHTML;
    assert.ok(!expSlot.includes('data-mock-of="plan.sidepane-explainer"'), "sidepane-explainer slot must have no mock mark");
    assert.ok(!stSlot.includes('data-mock-of="plan.outbox-staged"'), "outbox-staged slot must have no mock mark");
    assert.ok(expSlot.includes('data-explainer-state="valid"'), "valid explainer section missing");
    assert.ok(expSlot.includes('data-explainer-part="idea"') && expSlot.includes("Plain words with " + escText(HOSTILE)));
    assert.ok(expSlot.includes('data-explainer-part="before"') && expSlot.includes("before"));
    assert.ok(expSlot.includes('data-explainer-part="after"') && expSlot.includes("after"));
    assert.ok(expSlot.includes('data-explainer-part="changes"') && expSlot.includes("z-nile/app/live.js"));
    assert.ok(expSlot.includes('data-explainer-part="choices"') && expSlot.includes("Pro " + escText(HOSTILE)) && expSlot.includes("Con " + escText(HOSTILE)));
    assert.ok(!expSlot.includes("<script>") && !expSlot.includes("<img src=x"), "hostile text must be escaped");
    assert.equal(interactiveNesting(expSlot).length, 0, "no nested interactive elements in explainer slot");
    assert.ok(stSlot.includes('data-staged-state="staged"') && stSlot.includes("auto-lands") && stSlot.includes("abcdef012345"));
    assert.ok(stSlot.includes("Approve &amp; land"), "final staged ticket slot should offer Approve & land");
    assert.equal(interactiveNesting(stSlot).length, 0, "no nested interactive elements in staged slot");

    const beforeGets = h.registry.fetches.filter((f) => !f.init.method || f.init.method === "GET").length;
    h.click('[data-slot="plan.outbox-staged"] [data-owner-act="approve"]');
    await h.flush();
    const bodyHtml = h.elOf("#pg-body").innerHTML;
    assert.ok(bodyHtml.includes("landed R0020"), `expected landed R0020 message, got:\n${bodyHtml.slice(0, 800)}`);
    assert.ok(h.registry.fetches.filter((f) => !f.init.method || f.init.method === "GET").length > beforeGets, "landed approval must trigger facts refresh");
  }

  // 4. Invalid explainer + stale staged banner
  {
    const h = await openGod({
      ticket: { explainer: { valid: false, problems: ["missing <svg> " + HOSTILE] } },
      raft: { staged: { state: "stale", ready: false, why: "origin/main moved since staging " + HOSTILE } },
    });
    const expSlot = h.elOf('[data-slot="plan.sidepane-explainer"]').innerHTML;
    const stSlot = h.elOf('[data-slot="plan.outbox-staged"]').innerHTML;
    assert.ok(expSlot.includes('data-explainer-state="invalid"') && expSlot.includes("./zn explain c0022"));
    assert.ok(stSlot.includes('data-staged-state="stale"') && stSlot.includes("origin/main moved since staging"));
    assert.ok(!expSlot.includes("<script>") && !stSlot.includes("<img src=x"));
  }

  // 5. Unstaged raft + absent explainer compatibility + landed:false feedback
  {
    const h = await openGod({
      raft: { staged: { state: "unstaged", ready: false, why: "not staged yet" } },
      postApprove: () => ({ status: 200, body: { ok: true, id: "c0022", hash: HASH1, applied: true, landed: false, raft: "R0020" } }),
    });
    const expSlot = h.elOf('[data-slot="plan.sidepane-explainer"]').innerHTML;
    const stSlot = h.elOf('[data-slot="plan.outbox-staged"]').innerHTML;
    assert.ok(!expSlot.includes('data-explainer-state="valid"') && !expSlot.includes('data-explainer-state="invalid"'));
    assert.ok(stSlot.includes('data-staged-state="unstaged"') && stSlot.includes("Not staged"));
    assert.ok(!stSlot.includes("Approve &amp; land"), "unstaged raft must not offer Approve & land");
    h.click('[data-owner-act="approve"]');
    await h.flush();
    const bodyHtml = h.elOf("#pg-body").innerHTML;
    assert.ok(bodyHtml.includes("Approved c0022") && !bodyHtml.includes("landed R0020"));
  }

  // 6. OWNER_RULES / OWNER_CSS entries and UI regressions
  const rules = probe.json("LiveApp.OWNER_RULES");
  const css = probe.run("LiveApp.OWNER_CSS");
  assert.ok(Array.isArray(rules) && typeof css === "string");
  for (const sel of [".exp-card", ".exp-diagram", ".exp-choice", ".staged-banner"]) {
    assert.ok(css.includes(sel), `OWNER_CSS missing ${sel}`);
    assert.ok(rules.some((r) => r.sel === sel), `OWNER_RULES missing ${sel}`);
  }
  for (const [script, extra] of [
    [path.join(testsDir, "tooling", "app-live.node.js"), [appDir]],
    [path.join(testsDir, "tooling", "app-md.node.js"), [appDir]],
    [path.join(testsDir, "tooling", "app-links.node.js"), [appDir]],
    [path.join(testsDir, "tooling", "app-surfaces.node.js"), [appDir, repoRoot]],
    [path.join(testsDir, "acceptance", "f0483", "setup-ui.node.js"), [appDir]],
    [path.join(testsDir, "acceptance", "f0482", "app-owner-ui.node.js"), [appDir]],
  ]) {
    assert.ok(fs.existsSync(script), `expected regression script ${script}`);
    execFileSync(process.execPath, [script, ...extra], { stdio: "pipe", encoding: "utf8" });
  }
});
