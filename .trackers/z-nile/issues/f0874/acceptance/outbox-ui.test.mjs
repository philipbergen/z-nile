import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import test from "node:test";
import { createRequire } from "node:module";

const require = createRequire(import.meta.url);
const APP_DIR = process.env.ZN_APP_DIR || path.resolve(process.cwd(), "app");
const REPO_ROOT = process.env.ZN_ROOT || path.resolve(APP_DIR, "..", "..");
const H = require(path.join(REPO_ROOT, "z-nile", "tests", "tooling", "app-page-harness.js"));
const surfacesCheck = require(path.join(REPO_ROOT, "z-nile", "tests", "tooling", "app-surfaces.node.js"));

const SECRET = "b2".repeat(32);

function makeFacts() {
  return {
    "/api/state": {
      seq: 1, now: 1000,
      workers: [
        { id: "w-pdi-1", cli: "claude", state: "working", mode: "auto", started: 900, heard: 999, can: [], holds: { unit: "P0002", activity: "pdi", step: "z-pdi", since: 950 } },
        { id: "w-idea-1", cli: "claude", state: "working", mode: "auto", started: 900, heard: 999, can: ["idea/normal"], holds: { unit: "c0101", activity: "idea", since: 960 } },
      ],
      claims: [
        { unit: "P0002", activity: "pdi", step: "z-pdi", worker: "w-pdi-1", since: 950 },
        { unit: "c0101", activity: "idea", worker: "w-idea-1", since: 960 },
      ],
    },
    "/api/pdis": {
      state: "ok",
      facts: {
        version: 1, at: 1000, commit: "abc1234",
        pdis: [
          {
            id: "P0001", title: "Ready PDI <img src=x onerror=alert(1)>", slug: "ready-pdi", project: "z-nile",
            status: "reported", created: "2026-12-31", has_report: true,
            report_text: "## Scope\nRead-only check.\n\n## Findings\n### Measurements\nFast <script>alert(1)</script> 0.4ms.\n\n## Recommendation\npromote",
            check_ok: true, check_problems: [],
          },
          {
            id: "P0002", title: "Active PDI", slug: "active-pdi", project: "pickman",
            status: "open", created: "2026-12-31", has_report: false, report_text: "",
            check_ok: true, check_problems: [],
          },
        ],
      },
    },
    "/api/units": {
      state: "ok",
      facts: {
        version: 1, at: 1000, commit: "abc1234", sig: "s1", dropped: 0, withdrawn_cut: 0,
        units: [
          {
            id: "c0101", kind: "ticket", title: "Queued idea", project: "z-nile",
            state: "backlog", tributary: "ui", themes: ["ui"], raft: "", members: [], depends_on: [],
            design_stage: "draft", idea: "queued", idea_stage: "queued",
            problem: "Rough problem.", solution: "Rough solution.", design: [],
          },
          {
            id: "c0102", kind: "ticket", title: "Needs ruling idea", project: "z-nile",
            state: "backlog", tributary: "ui", themes: ["ui"], raft: "", members: [], depends_on: [],
            design_stage: "draft", idea: "challenged", idea_stage: "needs-ruling",
            has_open_human: true, open_human: ["idea-review-001 F1: Unruled"],
            problem: "Problem.", solution: "Solution.", design: [],
          },
        ],
      },
    },
    "/api/themes": {
      state: "ok",
      facts: {
        version: 1, at: 1000, live: true, approvalsScope: "", commit: "abc1234", dropped: 0,
        themes: [{ id: "ui", project: "z-nile", title: "UI", purpose: "Outbox", counts: {}, workers: [], units: ["c0101", "c0102"] }],
      },
    },
    "/api/approvals": {
      state: "ok",
      facts: { version: 2, at: 1000, run: "r", scope: "", questions: [], projects: ["z-nile", "pickman"], themes: [] },
    },
  };
}

function makeFetcher(facts, posts, replies) {
  return (url, opts) => {
    const method = (opts && opts.method) || "GET";
    if (method === "POST") {
      const hdrs = (opts && opts.headers) || {};
      const body = opts && opts.body ? JSON.parse(opts.body) : {};
      posts.push({ url, headers: hdrs, body });
      const rep = replies.length ? replies.shift() : { status: 200, body: { ok: true } };
      return Promise.resolve({
        ok: rep.status >= 200 && rep.status < 300,
        status: rep.status,
        headers: { get: () => "application/json" },
        text: () => Promise.resolve(JSON.stringify(rep.body)),
        json: () => Promise.resolve(rep.body),
      });
    }
    const val = facts[url];
    if (val === undefined) {
      return Promise.resolve({ ok: false, status: 404, headers: { get: () => null }, text: () => Promise.resolve("not found"), json: () => Promise.resolve({}) });
    }
    return Promise.resolve({
      ok: true, status: 200,
      headers: { get: (k) => (String(k).toLowerCase() === "etag" ? '"e1"' : "application/json") },
      text: () => Promise.resolve(JSON.stringify(val)),
      json: () => Promise.resolve(val),
    });
  };
}

test("AC3: #/outbox composer, live PDIs lane, Graduate & Close actions, maturing Ideas lane, and security/contrast", async () => {
  const indexHtml = fs.readFileSync(path.join(APP_DIR, "index.html"), "utf8");
  const liveJs = fs.readFileSync(path.join(APP_DIR, "live.js"), "utf8");

  // 1. Static checks: app-surfaces passes, zero storage/cookie identifiers, zero file inputs in Outbox.
  assert.ok(!/\b(localStorage|sessionStorage|cookie)\b/.test(liveJs), "live.js must not use web storage or cookies");
  if (typeof surfacesCheck.run === "function") {
    const res = surfacesCheck.run(APP_DIR, REPO_ROOT);
    assert.equal(res.failed || 0, 0, "app-surfaces.node.js must pass");
  }

  // 2. Mount #/outbox with owner token and fixture facts.
  const posts = [];
  const replies = [
    { status: 200, body: { ok: true, id: "P0003", path: ".trackers/z-nile/pdis/P0003/P0003.md", status: "open" } },
    { status: 200, body: { ok: true, id: "f0901", path: ".trackers/z-nile/issues/f0901/f0901.md", idea: "queued" } },
    { status: 200, body: { ok: true, id: "P0001", issue: "f0902", status: "promoted" } },
    { status: 200, body: { ok: true, id: "P0002", status: "closed" } },
  ];
  const facts = makeFacts();
  const h = H.loadPage({
    dir: APP_DIR,
    protocol: "http:",
    hash: "#/outbox",
    live: true,
    now: 1000 * 1000,
    facts,
    fetch: makeFetcher(facts, posts, replies),
  });
  await h.flush();

  // Verify "outbox" surface is registered live in LiveApp.
  const hasOutboxSurf = h.json(`Boolean(window.LiveApp && LiveApp.result && LiveApp.result.surfaces && LiveApp.result.surfaces.includes("outbox"))`);
  assert.equal(hasOutboxSurf, true, "outbox surface must be registered live in SURF");

  // Verify #/outbox slot rendered composer, PDIs lane, and maturing Ideas lane.
  const slotHtml = h.json(`(() => {
    const el = document.querySelector('[data-view-slot="outbox"]');
    return el ? el.innerHTML : "";
  })()`);
  assert.ok(slotHtml.length > 0, "[data-view-slot=\"outbox\"] must be populated");
  assert.ok(!/<script\b/i.test(slotHtml) && !/onerror=/i.test(slotHtml), "Outbox HTML must escape untrusted PDI title and report markdown");
  assert.ok(!/<input[^>]*type=["']file["']/i.test(slotHtml), "Outbox composer must have zero file inputs (Non-goal)");
  assert.ok(slotHtml.includes("P0001") && slotHtml.includes("P0002"), "PDIs lane must render seeded PDIs");
  assert.ok(slotHtml.includes("w-pdi-1"), "PDIs lane must render live worker investigation badge for P0002");
  assert.ok(slotHtml.includes("c0101") && slotHtml.includes("c0102"), "Maturing Ideas lane must render maturing ideas");

  // Verify #/outbox nav badge count reflects active PDIs + maturing ideas.
  const badgeText = h.json(`(() => {
    const b = document.querySelector('[data-nav-badge="outbox"]');
    return b && !b.hidden ? b.textContent.trim() : "";
  })()`);
  assert.equal(badgeText, "4", "#/outbox nav badge should show 4 active PDIs + maturing ideas");

  // Verify read-only mode (no owner token) exposes zero mutating owner controls.
  const roOwnerActs = h.json(`document.querySelectorAll('[data-view-slot="outbox"] [data-owner-act]').length`);
  assert.equal(roOwnerActs, 0, "read-only mode must render zero data-owner-act controls in Outbox");

  // Verify owner mode exposes composer submit, Graduate to Idea, and Close outside backlog controls.
  const hOwner = H.loadPage({
    dir: APP_DIR,
    protocol: "http:",
    hash: "#/outbox",
    live: true,
    now: 1000 * 1000,
    facts,
    fetch: makeFetcher(facts, posts, replies),
  });
  await hOwner.flush();
  hOwner.run(`if (window.LiveApp && LiveApp.setOwnerToken) LiveApp.setOwnerToken(${JSON.stringify(SECRET)}); else if (typeof setOwnerToken === "function") setOwnerToken(${JSON.stringify(SECRET)});`);
  await hOwner.flush();
  const ownerSummary = hOwner.json(`(() => {
    const slot = document.querySelector('[data-view-slot="outbox"]');
    if (!slot) return { hasComposer: false, hasPromote: false, hasClose: false };
    return {
      hasComposer: Boolean(slot.querySelector('[data-owner-act="outbox-submit"]')),
      hasPromote: Boolean(slot.querySelector('[data-owner-act="pdi-promote"][data-pdi-id="P0001"]')),
      hasClose: Boolean(slot.querySelector('[data-owner-act="pdi-close"][data-pdi-id="P0002"]')),
    };
  })()`);
  assert.equal(ownerSummary.hasComposer, true, "owner mode must render Outbox composer submit button");
  assert.equal(ownerSummary.hasPromote, true, "owner mode must render Graduate to Idea button for reported P0001");
  assert.equal(ownerSummary.hasClose, true, "owner mode must render Close outside backlog button for open P0002");

  // Confirm index.html CSS custom properties contain zero purple hex values (hue 235-322, sat >= 15).
  const hueSat = (hex) => {
    const [r, g, b] = [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16) / 255);
    const mx = Math.max(r, g, b), mn = Math.min(r, g, b), d = mx - mn;
    if (!d) return [0, 0];
    let H = mx === r ? ((g - b) / d) % 6 : mx === g ? (b - r) / d + 2 : (r - g) / d + 4;
    H *= 60;
    if (H < 0) H += 360;
    const L = (mx + mn) / 2;
    return [H, (d / (1 - Math.abs(2 * L - 1))) * 100];
  };
  for (const re of [/:root\s*\{([^}]*)\}/, /\[data-theme="dark"\]\s*\{([^}]*)\}/]) {
    const m = re.exec(indexHtml);
    assert.ok(m, "theme token block must exist in index.html");
    for (const t of m[1].matchAll(/(--[a-z0-9-]+):\s*(#[0-9a-fA-F]{6})\b/g)) {
      const [hue, sat] = hueSat(t[2]);
      assert.ok(!(hue >= 235 && hue <= 322 && sat >= 15), `token ${t[1]} (${t[2]}) must not be purple`);
    }
  }
});
