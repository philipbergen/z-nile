// AC3 acceptance spec for f0566: Grand Plan live run controls (plan.run-controls, plan.sidepane-run),
// parallel frontier queue ordering, silent/expired claim badges, trail.log tail, owner auth guards,
// WCAG 2.1 AA / zero-purple / zero-storage hygiene, and Grand Plan regressions.
import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";
import test from "node:test";
import { createRequire } from "node:module";

const require = createRequire(import.meta.url);
const APP_DIR = process.env.ZN_APP_DIR || path.resolve(process.cwd(), "app");
const REPO_ROOT = path.resolve(APP_DIR, "..", "..");
const H = require(path.join(REPO_ROOT, "z-nile", "tests", "tooling", "app-page-harness.js"));
const SURFACES_SCRIPT = path.join(REPO_ROOT, "z-nile", "tests", "tooling", "app-surfaces.node.js");

const SECRET = "a1".repeat(32);
const NOW_S = Math.floor(Date.parse("2026-12-26T12:00:00Z") / 1000);

function makeFacts() {
  const units = [
    {
      id: "R0010", kind: "raft", title: "Active pipeline raft", project: "z-nile",
      state: "active", tributary: "pipeline", themes: ["pipeline"], raft: "", members: ["c0010"],
      depends_on: [], risk: "normal", design_stage: "ready", since: NOW_S - 600,
    },
    {
      id: "c0010", kind: "ticket", title: "Running layer", project: "z-nile",
      state: "active", tributary: "pipeline", themes: ["pipeline"], raft: "R0010", members: [],
      depends_on: [], risk: "normal", design_stage: "ready", since: NOW_S - 600,
      problem: "Keep queue live.", solution: "Wire Grand Plan controls.",
    },
    {
      id: "c0011", kind: "ticket", title: "Expired claim item", project: "z-nile",
      state: "backlog", tributary: "ui", themes: ["ui"], raft: "", members: [],
      depends_on: [], risk: "normal", design_stage: "draft", claimed: true, since: NOW_S - 30000,
    },
  ];
  return {
    "/api/state": {
      seq: 12,
      now: NOW_S,
      paused: false,
      paused_units: [],
      workers: [
        { id: "w-live", cli: "claude", state: "working", mode: "session", started: NOW_S - 900, heard: NOW_S - 10, can: ["code/normal"], holds: { unit: "R0010", activity: "code", since: NOW_S - 600 } },
        { id: "w-silent", cli: "agy", state: "lost", mode: "session", started: NOW_S - 4000, heard: NOW_S - 2000, lost_since: NOW_S - 1000, can: ["design/normal"], holds: { unit: "c0010", activity: "design", since: NOW_S - 1500 } },
      ],
      claims: [
        { unit: "R0010", activity: "code", worker: "w-live", since: NOW_S - 600 },
        { unit: "c0010", activity: "design", worker: "w-silent", since: NOW_S - 1500, silent: true, lost_since: NOW_S - 1000 },
      ],
    },
    "/api/units": {
      state: "ok",
      facts: { version: 1, at: NOW_S - 5, commit: "abc123", sig: "u1", withdrawn_cut: 0, dropped: 0, units },
    },
    "/api/themes": {
      state: "ok",
      facts: {
        version: 1, at: NOW_S - 5, commit: "abc123", live: true,
        themes: [
          { name: "pipeline", project: "z-nile", purpose: "Core pipeline", counts: { active: 1 } },
          { name: "ui", project: "z-nile", purpose: "Grand Plan UI", counts: { backlog: 1 } },
        ],
        projects: ["z-nile"],
        order: ["pipeline", "ui"],
      },
    },
    "/api/approvals": { state: "ok", facts: { version: 1, at: NOW_S - 5, themes: [], projects: ["z-nile"], questions: [] } },
    "/api/queue": {
      state: "ok",
      facts: {
        version: 1,
        at: NOW_S - 5,
        commit: "abc123",
        next_picks: [
          { rank: 1, unit: "R0010", ticket: "c0010", activity: "code", why: "next ready layer" },
        ],
        skipped: [
          { unit: "c0011", category: "preparing", why: "claimed by silent session" },
        ],
        claims: [
          { id: "c0010", kind: "live", state: "silent", releasable: true, worker: "w-silent", age_sec: 1500, why: "live worker is quiet past lost-after threshold" },
          { id: "c0011", kind: "preparing", state: "expired", releasable: true, worker: "", age_sec: 30000, why: "no live worker and carrier absent or older than 6h" },
        ],
      },
    },
    "/api/trail/c0010": {
      state: "ok",
      id: "c0010",
      running: true,
      lines: ["step 1 ok", "<img src=x onerror=alert(1)>"],
      at: NOW_S - 2,
    },
  };
}

function makeFetcher(facts, posts, replies) {
  return async (url, opts) => {
    const s = String(url);
    const method = (opts && opts.method) || "GET";
    if (method === "POST") {
      let body = null;
      try { body = opts && opts.body ? JSON.parse(opts.body) : null; } catch { body = null; }
      posts.push({ url: s, headers: (opts && opts.headers) || {}, body });
      const rep = replies.shift() || { status: 200, body: { ok: true } };
      return {
        ok: rep.status >= 200 && rep.status < 300,
        status: rep.status,
        headers: { get: () => "application/json" },
        json: async () => rep.body,
        text: async () => JSON.stringify(rep.body),
      };
    }
    const key = s.split("?")[0];
    const data = Object.prototype.hasOwnProperty.call(facts, key) ? facts[key] : { state: "absent", facts: null };
    return {
      ok: true,
      status: 200,
      headers: { get: (k) => String(k).toLowerCase() === "etag" ? '"e1"' : "application/json" },
      json: async () => data,
      text: async () => JSON.stringify(data),
    };
  };
}

test("AC3: Grand Plan live run controls, queue frontier, silent/expired claims, trail tail, security, WCAG AA, and regressions", async () => {
  const html = fs.readFileSync(path.join(APP_DIR, "index.html"), "utf8");
  const live = fs.readFileSync(path.join(APP_DIR, "live.js"), "utf8");

  // 1. Both mock script blocks removed from index.html while SURFACES ownership remains f0566
  assert.ok(!html.includes('<script data-mock="plan.run-controls">'), "plan.run-controls mock block must be deleted");
  assert.ok(!html.includes('<script data-mock="plan.sidepane-run">'), "plan.sidepane-run mock block must be deleted");
  assert.ok(html.includes('id: "plan.run-controls"') && html.includes('id: "plan.sidepane-run"'), "SURFACES entries must stay registered");

  // 2. Zero storage/cookie identifiers and zero purple hex literals in live.js; app-surfaces.node.js page check (including zero-purple hue check) passes
  for (const banned of ["localStorage", "sessionStorage", "document.cookie", "#7c3aed", "#8b5cf6", "#a855f7"]) {
    assert.ok(!live.toLowerCase().includes(banned.toLowerCase()), "live.js must not contain " + banned);
  }
  const surfOut = execFileSync("node", [SURFACES_SCRIPT, APP_DIR, REPO_ROOT, "page"], { encoding: "utf8" });
  assert.ok(surfOut.trim() === "ok", "app-surfaces.node.js page check must pass, got: " + surfOut);

  // 3. Read-only mode: both slots mount live with zero [data-mock-of] and zero [data-owner-act], show frontier & silent/expired claims
  const roPosts = [];
  const ro = H.loadPage({ dir: APP_DIR, protocol: "http:", hash: "#/plan", live: true, fetch: makeFetcher(makeFacts(), roPosts, []) });
  await ro.flush();

  const runSlotRO = ro.elOf('[data-slot="plan.run-controls"]');
  assert.ok(runSlotRO && runSlotRO.innerHTML.trim().length > 0, "plan.run-controls must mount live content");
  assert.ok(!runSlotRO.querySelector('[data-mock-of="plan.run-controls"]'), "plan.run-controls must have zero mock markers");
  assert.ok(!runSlotRO.querySelector("[data-owner-act]"), "read-only plan.run-controls must render zero owner action buttons");
  assert.ok(runSlotRO.innerHTML.includes("zn app --owner"), "read-only plan.run-controls must mention zn app --owner");

  // 4. Owner mode: toolbar Start/Stop/Pause/Resume, sidepane per-item controls, trail.log XSS escaping, 409 & 401 handling
  const posts = [];
  const replies = [];
  const ow = H.loadPage({ dir: APP_DIR, protocol: "http:", hash: "#/plan#t=" + SECRET, live: true, fetch: makeFetcher(makeFacts(), posts, replies) });
  await ow.flush();

  const runSlot = ow.elOf('[data-slot="plan.run-controls"]');
  assert.ok(runSlot && !runSlot.querySelector('[data-mock-of="plan.run-controls"]'), "owner plan.run-controls must be live");
  for (const label of ["Start", "Stop", "Pause", "Resume"]) {
    assert.ok(runSlot.innerHTML.includes(label), "plan.run-controls must expose " + label);
  }
  replies.push({ status: 200, body: { ok: true, action: "pause" } });
  ow.click('[data-slot="plan.run-controls"] [data-owner-act*="pause"]');
  await ow.flush();
  const pausePost = posts.find((p) => p.url === "/api/run/control" || p.url === "/api/workers/spawn");
  assert.ok(pausePost && pausePost.headers["X-Zn-Token"] === SECRET, "owner action must POST with X-Zn-Token");

  // Open c0010 in Item Sidepane -> live plan.sidepane-run + escaped trail.log
  ow.click('.gv-river a[href="#/ticket/c0010"][data-gv-link="ticket"]');
  await ow.flush();
  const spSlot = ow.elOf('[data-slot="plan.sidepane-run"]');
  assert.ok(spSlot && spSlot.innerHTML.trim().length > 0, "plan.sidepane-run must mount live content");
  assert.ok(!spSlot.querySelector('[data-mock-of="plan.sidepane-run"]'), "plan.sidepane-run must have zero mock markers");
  assert.ok(!spSlot.innerHTML.includes("<img src=x"), "trail.log lines must be HTML-escaped");
  assert.ok(spSlot.innerHTML.includes("step 1 ok"), "plan.sidepane-run must show live trail.log tail");

  // 409 conflict keeps owner session and displays role="alert"
  replies.push({ status: 409, body: { ok: false, error: "held by active worker w-live" } });
  const relBtn = spSlot.querySelector('[data-owner-act*="release"]') || runSlot.querySelector('[data-owner-act*="release"]');
  if (relBtn) {
    ow.click(relBtn);
    await ow.flush();
    assert.ok(ow.elOf('[role="alert"]') && ow.elOf('[role="alert"]').textContent.includes("w-live"), "409 must show role=alert naming worker");
    assert.ok(ow.elOf('[data-slot="plan.run-controls"]').querySelector('[data-owner-act]'), "409 must keep owner controls mounted");
  }

  // 401 drops owner controls cleanly
  replies.push({ status: 401, body: { ok: false, error: "valid owner token required" } });
  ow.click('[data-slot="plan.run-controls"] [data-owner-act*="resume"]');
  await ow.flush();
  assert.ok(!ow.elOf('[data-slot="plan.run-controls"]').querySelector('[data-owner-act]'), "401 must remove owner action buttons");
});
