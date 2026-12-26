import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import test from "node:test";
import vm from "node:vm";
import { createRequire } from "node:module";

const require = createRequire(import.meta.url);
const APP_DIR = process.env.ZN_APP_DIR || path.resolve(process.cwd(), "app");
const REPO_ROOT = path.resolve(APP_DIR, "..", "..");
const H = require(path.join(REPO_ROOT, "z-nile", "tests", "tooling", "app-page-harness.js"));
const surfacesCheck = require(path.join(REPO_ROOT, "z-nile", "tests", "tooling", "app-surfaces.node.js"));

const SECRET = "a1".repeat(32);
const HASH1 = "11".repeat(32);
const HASH2 = "22".repeat(32);
const HASH3 = "33".repeat(32);

function makeFacts() {
  const units = [
    {
      id: "c0101", kind: "ticket", title: "Queued idea", project: "z-nile",
      state: "backlog", tributary: "ui", themes: ["ui"], raft: "", members: [], depends_on: [],
      design_stage: "draft", idea: "queued", idea_stage: "queued",
      problem: "Rough problem.", solution: "Rough solution.", design: [],
    },
    {
      id: "c0102", kind: "ticket", title: "Unchallenged idea", project: "z-nile",
      state: "backlog", tributary: "pipeline", themes: ["pipeline"], raft: "", members: [], depends_on: [],
      design_stage: "draft", idea: "unchallenged", idea_stage: "unchallenged",
      problem: "Stub.", solution: "Stub.", design: [],
    },
    {
      id: "c0103", kind: "ticket", title: "Needs ruling <img src=x onerror=alert(1)>", project: "pickman",
      state: "backlog", tributary: "ui", themes: ["ui"], raft: "", members: [], depends_on: [],
      design_stage: "draft", idea: "challenged", idea_stage: "needs-ruling",
      has_open_human: true, open_human: ["idea-review-001 F1: Unruled <script>alert(1)</script>"],
      problem: "Old problem.", solution: "Old solution.", design: [],
    },
    {
      id: "c0104", kind: "ticket", title: "Challenged idea", project: "z-nile",
      state: "backlog", tributary: "ui", themes: ["ui"], raft: "", members: [], depends_on: [],
      design_stage: "draft", idea: "challenged", idea_stage: "challenged",
      problem: "Clean.", solution: "Clean.", design: [],
    },
  ];
  const itemC103 = {
    state: "ok",
    item: {
      id: "c0103", kind: "ticket", title: "Needs ruling <img src=x onerror=alert(1)>", project: "pickman",
      state: "backlog", status: "new", tributary: "ui", raft: "", members: [], depends_on: [],
      design_stage: "draft", idea: "challenged", idea_stage: "needs-ruling",
      captured: true, doc_hash: HASH1,
      problem: "Old problem.", non_goals: "Keep scope.", solution: "Old solution.",
      design: [], extra: [], specs: [], guesses: [],
      reviews: [{ name: "idea-review-001.md", verdict: "revise", text: "F1: <img src=x onerror=alert(2)>", size: 32 }],
      refutes: [{ name: "idea-refute-001.md", text: "- F1: disputed: needs owner call", size: 32 }],
      open_human: ["idea-review-001 F1: Unruled <script>alert(1)</script>"],
      rework: [], links: {},
    },
  };
  return {
    "/api/state": {
      seq: 1, now: 1000,
      workers: [{ id: "w-1", cli: "claude", state: "working", mode: "auto", started: 900, heard: 999, can: ["idea/normal"], holds: { unit: "c0101", activity: "idea", since: 950 } }],
      claims: [{ unit: "c0101", activity: "idea", worker: "w-1", since: 950 }],
    },
    "/api/units": {
      state: "ok",
      facts: { version: 1, at: 1000, commit: "abc1234", sig: "s1", dropped: 0, withdrawn_cut: 0, units },
    },
    "/api/themes": {
      state: "ok",
      facts: {
        version: 1, at: 1000, live: true, approvalsScope: "", commit: "abc1234", dropped: 0,
        themes: [
          { id: "ui", project: "z-nile", title: "UI", purpose: "God View", counts: {}, workers: [], units: ["c0101"] },
          { id: "pipeline", project: "z-nile", title: "Pipeline", purpose: "Flow", counts: {}, workers: [], units: ["c0102"] },
          { id: "gameplay", project: "pickman", title: "Gameplay", purpose: "Game", counts: {}, workers: [], units: [] },
        ],
      },
    },
    "/api/approvals": {
      state: "ok",
      facts: { version: 2, at: 1000, run: "r", scope: "", questions: [], projects: ["z-nile", "pickman"], themes: [] },
    },
    "/api/item/c0103": itemC103,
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

function lum(h) {
  const c = [1, 3, 5].map((i) => parseInt(h.slice(i, i + 2), 16) / 255).map((v) => (v <= 0.03928 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4)));
  return 0.2126 * c[0] + 0.7152 * c[1] + 0.0722 * c[2];
}
function ratio(a, b) {
  const x = lum(a), y = lum(b);
  return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05);
}
function isPurple(hex) {
  const [r, g, b] = [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16) / 255);
  const mx = Math.max(r, g, b), mn = Math.min(r, g, b), d = mx - mn;
  if (!d) return false;
  let h = mx === r ? ((g - b) / d) % 6 : mx === g ? (b - r) / d + 2 : (r - g) / d + 4;
  h *= 60;
  if (h < 0) h += 360;
  const s = (d / (1 - Math.abs(mx + mn - 1))) * 100;
  return h >= 235 && h <= 322 && s >= 15;
}

test("AC3: God View + Idea modal (live surface), Backlog rung status/worker badges, Sidepane Edit & Re-challenge, security, contrast, and regressions", async () => {
  const page = fs.readFileSync(path.join(APP_DIR, "index.html"), "utf8");
  const live = fs.readFileSync(path.join(APP_DIR, "live.js"), "utf8");

  // 1. Surface migration per f0578: mock block "idea" deleted, "idea.attach" preserved, no #rail, no storage/cookies.
  assert.ok(!/<script[^>]+data-mock="idea"/.test(page), "index.html must delete <script data-mock=\"idea\"> once live");
  assert.ok(/<script[^>]+data-mock="idea\.attach"/.test(page), "index.html must keep <script data-mock=\"idea.attach\"> for f0438");
  assert.ok(!/<nav\b[^>]*\bid="rail"/i.test(page), "single-screen God View must not re-introduce #rail");
  assert.ok(!/\b(localStorage|sessionStorage|cookie)\b/.test(live), "live.js must not touch localStorage, sessionStorage, or cookie");

  // 2. app-surfaces.node.js passes whole app folder.
  const surfFails = await surfacesCheck.run(APP_DIR, REPO_ROOT);
  assert.deepEqual(surfFails, [], "app-surfaces.node.js failed:\n" + surfFails.join("\n"));

  // 3. Read-only mode: zero data-owner-act buttons, Backlog rung status + worker badges visible, no #/ideas route.
  const roFacts = makeFacts();
  const ro = H.loadPage({ dir: APP_DIR, protocol: "http:", hash: "#/god", live: true, fetch: makeFetcher(roFacts, [], []) });
  await ro.flush();
  const liveSurfs = Array.from(ro.json("LiveApp.result && LiveApp.result.surfaces ? LiveApp.result.surfaces : []") || []);
  assert.ok(liveSurfs.includes("idea"), "live.js must register surface 'idea' in SURF at install");
  assert.equal(ro.all("[data-owner-act]").length, 0, "read-only mode must render zero data-owner-act buttons");
  const riverHtml = ro.elOf(".gv-river").innerHTML;
  assert.ok(riverHtml.includes("gv-idea-st-queued"), "Backlog rung must display queued badge");
  assert.ok(riverHtml.includes("Maturing now") && riverHtml.includes("w-1"), "Backlog rung must show live worker badge for active idea claim");
  assert.ok(riverHtml.includes("gv-idea-st-unchallenged"), "Backlog rung must display unchallenged badge");
  assert.ok(riverHtml.includes("gv-idea-st-needs-ruling"), "Backlog rung must display needs-ruling badge");
  assert.ok(riverHtml.includes("gv-idea-st-challenged"), "Backlog rung must display challenged badge");
  assert.ok(!riverHtml.includes("<img src=x"), "Backlog rung must escape hostile XSS title");

  // 4. Owner mode: + Idea modal with tributary picker (zero file inputs), Sidepane Edit (Scope decision guard + hash refresh) & Re-challenge, 409/401, Non-goals 1-3.
  const posts = [];
  const replies = [];
  const owFacts = makeFacts();
  const ow = H.loadPage({ dir: APP_DIR, protocol: "http:", hash: "#/god#t=" + SECRET, live: true, fetch: makeFetcher(owFacts, posts, replies) });
  await ow.flush();

  // Open + Idea modal from God View top bar.
  ow.click('[data-gv-act="open-idea"]');
  await ow.flush();
  const modalHtml = ow.elOf("#modal").innerHTML;
  assert.ok(!/<input[^>]+type=["']?file/i.test(modalHtml), "Non-goal 1: + Idea modal must have zero file inputs");
  assert.ok(modalHtml.includes("data-owner-idea-tributary"), "+ Idea modal must offer a tributary selector");
  assert.ok(modalHtml.includes("data-owner-act=\"idea-submit\""), "+ Idea modal must use live owner submit action");
  const tribSel = ow.elOf("[data-owner-idea-tributary]");
  const descEl = ow.elOf("[data-owner-idea-desc]");
  if (tribSel) tribSel.value = "ui";
  if (descEl) descEl.value = "Queue me automatically.";
  replies.push({ status: 200, body: { ok: true, id: "c0199", path: ".trackers/z-nile/issues/c0199/c0199.md", idea: "queued" } });
  ow.click('[data-owner-act="idea-submit"]');
  await ow.flush();
  const createPost = posts.find((p) => p.url === "/api/ideas");
  assert.ok(createPost, "expected POST /api/ideas");
  assert.equal(createPost.headers["X-Zn-Token"], SECRET);
  assert.equal(createPost.body.tributary, "ui");

  // Open c0103 in Item Sidepane (captured, needs-ruling, doc_hash HASH1).
  ow.click('.gv-river [data-node-id="c0103"] a[data-gv-link="ticket"]');
  await ow.flush();
  const spHtml = ow.elOf(".gv-sidepane").innerHTML;
  assert.ok(!spHtml.includes("<img src=x") && !spHtml.includes("<script>alert(1)"), "Sidepane must escape hostile XSS");
  assert.ok(!/data-owner-act=["'](?:z-design|z-raft|z-code)/i.test(spHtml), "Non-goal 2: zero z-design/z-raft/z-code controls");
  assert.ok(spHtml.includes("data-owner-act=\"idea-edit-open\""), "Sidepane must offer Edit idea button for draft idea");
  assert.ok(spHtml.includes("data-owner-act=\"idea-challenge\""), "Sidepane must offer Re-challenge button for draft idea");

  // Open Edit form, attempt scope edit without Scope decision note -> blocked client-side.
  ow.click('[data-owner-act="idea-edit-open"]');
  await ow.flush();
  const probEl = ow.elOf("[data-owner-idea-edit-problem]");
  const scopeEl = ow.elOf("[data-owner-idea-edit-scope]");
  assert.ok(probEl && scopeEl, "Edit form must expose problem textarea and scope decision input");
  probEl.value = "Updated problem text.";
  scopeEl.value = "";
  const preEditCount = posts.length;
  ow.click('[data-owner-act="idea-edit-submit"]');
  await ow.flush();
  assert.equal(posts.length, preEditCount, "captured scope edit without Scope decision note must be blocked before POST");

  // Supply Scope decision note -> 200 OK updates in-memory doc_hash to HASH2.
  scopeEl.value = "Narrow wording for clarity";
  replies.push({ status: 200, body: { ok: true, id: "c0103", hash: HASH2, scopeChanged: true, scopeLine: 'Scope decision (user, 2026-12-25): "Narrow wording for clarity"' } });
  ow.click('[data-owner-act="idea-edit-submit"]');
  await ow.flush();
  const editPost = posts.find((p) => p.url === "/api/ideas/edit");
  assert.ok(editPost, "expected POST /api/ideas/edit");
  assert.equal(editPost.body.hash, HASH1);
  assert.equal(editPost.body.scopeDecision, "Narrow wording for clarity");

  // Immediate Re-challenge sends updated HASH2 (not stale HASH1).
  replies.push({ status: 200, body: { ok: true, id: "c0103", hash: HASH3, idea: "queued" } });
  ow.click('[data-owner-act="idea-challenge"]');
  await ow.flush();
  const chalPost = posts.find((p) => p.url === "/api/ideas/challenge");
  assert.ok(chalPost, "expected POST /api/ideas/challenge");
  assert.equal(chalPost.body.hash, HASH2, "Re-challenge after Edit must send updated doc_hash");

  // HTTP 409 preserves unsent edit draft text.
  ow.click('[data-owner-act="idea-edit-open"]');
  await ow.flush();
  ow.elOf("[data-owner-idea-edit-problem]").value = "Keep my draft on conflict.";
  ow.elOf("[data-owner-idea-edit-scope]").value = "Owner conflict note";
  replies.push({ status: 409, body: { ok: false, error: "hash mismatch" } });
  ow.click('[data-owner-act="idea-edit-submit"]');
  await ow.flush();
  assert.equal(ow.elOf("[data-owner-idea-edit-problem]").value, "Keep my draft on conflict.", "409 must preserve edit draft text");
  assert.ok(ow.all('[data-owner-act="idea-edit-submit"]').length >= 1, "409 must keep owner session active");

  // HTTP 401 downgrades to zero data-owner-act buttons.
  replies.push({ status: 401, body: { ok: false, error: "token rejected" } });
  ow.click('[data-owner-act="idea-challenge"]');
  await ow.flush();
  assert.equal(ow.all("[data-owner-act]").length, 0, "401 must clear owner controls");

  // 5. Contrast & zero purple check on LiveApp.OWNER_CSS / OWNER_RULES.
  const ownerCss = String(ow.json("typeof LiveApp !== 'undefined' && LiveApp.OWNER_CSS ? LiveApp.OWNER_CSS : ''") || "");
  for (const cls of [".gv-idea-st-queued", ".gv-idea-st-unchallenged", ".gv-idea-st-needs-ruling", ".gv-idea-st-challenged", ".gv-idea-worker", ".gv-idea-edit-box"]) {
    assert.ok(ownerCss.includes(cls), "OWNER_CSS missing " + cls);
  }
  const parseTok = (re) => {
    const m = re.exec(page);
    const out = {};
    if (m) for (const x of m[1].matchAll(/(--[a-z0-9-]+):\s*(#[0-9a-fA-F]{6})\b/g)) out[x[1]] = x[2].toLowerCase();
    return out;
  };
  const themes = { light: parseTok(/:root\{([^}]*)\}/), dark: parseTok(/\[data-theme="dark"\]\{([^}]*)\}/) };
  for (const m of ownerCss.matchAll(/#[0-9a-fA-F]{6}\b/g)) assert.ok(!isPurple(m[0].toLowerCase()), "OWNER_CSS literal purple " + m[0]);
  assert.ok(!/\b(?:purple|violet|magenta|indigo|lavender|plum|orchid)\b/i.test(ownerCss), "OWNER_CSS must not use named purple");
  const rules = ow.json("typeof LiveApp !== 'undefined' && Array.isArray(LiveApp.OWNER_RULES) ? LiveApp.OWNER_RULES : []") || [];
  for (const [tn, T] of Object.entries(themes)) {
    for (const r of rules) {
      if (r.fg && r.bg && T[r.fg] && T[r.bg]) assert.ok(ratio(T[r.fg], T[r.bg]) >= 4.5, `${tn} ${r.sel} text contrast < 4.5`);
      if (r.bdr && r.on && T[r.bdr] && T[r.on]) assert.ok(ratio(T[r.bdr], T[r.on]) >= 3.0, `${tn} ${r.sel} border contrast < 3.0`);
    }
  }
});
