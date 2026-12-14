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
const repoRoot = process.env.ZN_REPO_ROOT
  ? path.resolve(process.env.ZN_REPO_ROOT)
  : path.resolve(appDir, "..", "..");
const testsDir = path.resolve(appDir, "..", "tests");
const H = require(path.join(testsDir, "tooling", "app-page-harness.js"));

const page = fs.readFileSync(path.join(appDir, "index.html"), "utf8");
const liveSrc = fs.readFileSync(path.join(appDir, "live.js"), "utf8");

const SECRET = "a7".repeat(32);
const HOSTILE = '"><img src=x onerror=alert(1)><script>evil()</script>';
const SAFE_SVG = '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 30"><rect x="1" y="1" width="98" height="28"/></svg>';
const BAD_SVG = '<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script><rect width="10" height="10"/></svg>';

function flowFixture() {
  return {
    state: "ok",
    facts: {
      version: 1,
      at: 1700000000,
      commit: "abc1234",
      stats_available: true,
      projects: ["z-nile"],
      tributaries: [
        {
          id: "alpha",
          project: "z-nile",
          title: "Alpha River",
          purpose: "Core river",
          open_feature: 2,
          open_chore: 0,
          open_defect: 1,
          done_count: 1,
          waiting_on_owner: 1,
          active_now: 1,
          active_seconds: 3600,
          owner_wait_seconds: 1800,
          queue_wait_seconds: 600,
          flow_eff_pct: 60,
          list_usd: 12.5,
          list_usd_per_1k_lines: 6.25,
          list_usd_count: 3,
          list_usd_missing: 0,
          cache_hit_pct: 91,
          rework_review_seconds: 360,
          rework_sendback_seconds: 0,
          rework_defect_seconds: 180,
          rework_total_seconds: 540,
          rework_pct: 15,
          first_round_finding_pct: 88,
          guesses_total: 5,
          guesses_kept: 4,
          guesses_kept_pct: 80,
          weekly_done: [0, 1, 0, 2, 1, 0, 1],
          weekly_done_sum: 5,
        },
        {
          id: "beta",
          project: "z-nile",
          title: "Beta River",
          purpose: "Unmeasured cost river",
          open_feature: 1,
          open_chore: 0,
          open_defect: 0,
          done_count: 0,
          waiting_on_owner: 0,
          active_now: 0,
          active_seconds: 600,
          owner_wait_seconds: 0,
          queue_wait_seconds: 1200,
          flow_eff_pct: 33,
          list_usd: null,
          list_usd_per_1k_lines: null,
          list_usd_count: 0,
          list_usd_missing: 1,
          cache_hit_pct: null,
          rework_review_seconds: 0,
          rework_sendback_seconds: 0,
          rework_defect_seconds: 0,
          rework_total_seconds: 0,
          rework_pct: 0,
          first_round_finding_pct: null,
          guesses_total: 0,
          guesses_kept: 0,
          guesses_kept_pct: null,
          weekly_done: [0, 0, 0, 0, 0, 0, 0],
          weekly_done_sum: 0,
        },
      ],
      tickets: [
        {
          id: "c0001", type: "chore", title: "Done base", project: "z-nile", tributary: "alpha",
          state: "done", status: "done", design: "ready", risk: "easy", size: 120, raft: "",
          depends_on: [], band: -1, unblocks: 0, waiting_now: "done",
          active_seconds: 600, owner_wait_seconds: 120, queue_wait_seconds: 60,
          list_usd: 2.0, cache_hit_pct: 90, rework_review_seconds: 0, rework_sendback_seconds: 0, rework_defect_seconds: 0, rework_pct: 0,
          guesses_total: 1, guesses_kept: 1,
        },
        {
          id: "f0002", type: "feature", title: "Ready alpha one " + HOSTILE, project: "z-nile", tributary: "alpha",
          state: "prepared", status: "prepared", design: "ready", risk: "risky", size: 420, raft: "",
          depends_on: ["c0001"], band: 1, unblocks: 2, waiting_now: "owner",
          active_seconds: 1800, owner_wait_seconds: 1200, queue_wait_seconds: 300,
          stage_seconds: { design: 600, build: 1200 },
          list_usd: 6.5, cache_hit_pct: 92, rework_review_seconds: 360, rework_sendback_seconds: 0, rework_defect_seconds: 0, rework_pct: 20,
          guesses_total: 2, guesses_kept: 2, has_diff: true,
        },
        {
          id: "f0003", type: "feature", title: "Ready alpha two", project: "z-nile", tributary: "alpha",
          state: "prepared", status: "prepared", design: "ready", risk: "normal", size: 300, raft: "",
          depends_on: ["f0002"], band: 2, unblocks: 0, waiting_now: "queue",
          active_seconds: 600, owner_wait_seconds: 0, queue_wait_seconds: 120,
          list_usd: 2.5, cache_hit_pct: 89, rework_review_seconds: 0, rework_sendback_seconds: 0, rework_defect_seconds: 0, rework_pct: 0,
          guesses_total: 1, guesses_kept: 1,
        },
        {
          id: "d0004", type: "defect", title: "Stale defect", project: "z-nile", tributary: "alpha",
          state: "active", status: "active", design: "ready", risk: "normal", size: 90, raft: "R0010",
          depends_on: [], band: 0, unblocks: 0, waiting_now: "stale",
          active_seconds: 600, owner_wait_seconds: 480, queue_wait_seconds: 120,
          list_usd: 1.5, cache_hit_pct: 88, rework_review_seconds: 0, rework_sendback_seconds: 0, rework_defect_seconds: 180, rework_pct: 30,
          guesses_total: 1, guesses_kept: 0,
        },
        {
          id: "f0005", type: "feature", title: "Cross-trib beta", project: "z-nile", tributary: "beta",
          state: "prepared", status: "prepared", design: "ready", risk: "normal", size: 250, raft: "",
          depends_on: ["f0002"], band: 2, unblocks: 0, waiting_now: "queue",
          active_seconds: 600, owner_wait_seconds: 0, queue_wait_seconds: 1200,
          list_usd: null, cache_hit_pct: null, rework_review_seconds: 0, rework_sendback_seconds: 0, rework_defect_seconds: 0, rework_pct: 0,
          guesses_total: 0, guesses_kept: 0,
        },
        {
          id: "f0006", type: "feature", title: "Bundled alpha one", project: "z-nile", tributary: "alpha",
          state: "prepared", status: "prepared", design: "ready", risk: "normal", size: 180, raft: "R0011",
          depends_on: [], band: 1, unblocks: 1, waiting_now: "queue",
          active_seconds: 300, owner_wait_seconds: 0, queue_wait_seconds: 60,
          list_usd: 1.0, cache_hit_pct: 90, rework_review_seconds: 0, rework_sendback_seconds: 0, rework_defect_seconds: 0, rework_pct: 0,
          guesses_total: 1, guesses_kept: 1,
        },
        {
          id: "f0007", type: "feature", title: "Bundled alpha two", project: "z-nile", tributary: "alpha",
          state: "prepared", status: "prepared", design: "ready", risk: "normal", size: 200, raft: "R0011",
          depends_on: ["f0006"], band: 1, unblocks: 0, waiting_now: "queue",
          active_seconds: 300, owner_wait_seconds: 0, queue_wait_seconds: 60,
          list_usd: 1.0, cache_hit_pct: 90, rework_review_seconds: 0, rework_sendback_seconds: 0, rework_defect_seconds: 0, rework_pct: 0,
          guesses_total: 1, guesses_kept: 1,
        },
      ],
      rafts: [
        {
          id: "R0010", title: "Active defect raft", type: "defect", project: "z-nile", tributary: "alpha",
          state: "active", stage: "running", band: 0, members: ["d0004"], depends_on: [], unblocks: 0,
          worker: "claude-1", active_seconds: 600, owner_wait_seconds: 480, queue_wait_seconds: 120, list_usd: 1.5,
        },
        {
          id: "R0011", title: "Backlog feature raft", type: "feature", project: "z-nile", tributary: "alpha",
          state: "backlog", stage: "bundled", band: 1, members: ["f0006", "f0007"], depends_on: [], unblocks: 0,
          worker: "", active_seconds: 600, owner_wait_seconds: 0, queue_wait_seconds: 120, list_usd: 2.0,
        },
      ],
      edges: [
        { from: "c0001", to: "f0002", cross_tributary: false, backward: false },
        { from: "f0002", to: "f0003", cross_tributary: false, backward: false },
        { from: "f0002", to: "f0005", cross_tributary: true, backward: false },
      ],
      cycles: [],
    },
  };
}

function itemFixture(id, badSvg = false) {
  const longText = "FULL_SECTION_BODY ".repeat(500) + "UNCLIPPED_TAIL_SENTINEL";
  return {
    version: 1,
    id,
    kind: id.startsWith("R") ? "raft" : "ticket",
    type: id.startsWith("R") ? "defect" : "feature",
    title: "Item " + id + " " + HOSTILE,
    project: "z-nile",
    tributary: "alpha",
    state: "backlog",
    status: "prepared",
    design: "ready",
    risk: "risky",
    size: 420,
    raft: "",
    place: "origin/main",
    contract_hash: "a".repeat(64),
    depends_on: ["c0001"],
    unblocks: ["f0003", "f0005"],
    sections: [
      { heading: "Problem", body: "- Problem text for " + id + ".", bytes: 32 },
      { heading: "Design", body: longText, bytes: longText.length },
    ],
    explainer: id.startsWith("R") ? null : {
      valid: true,
      contract: "a".repeat(64),
      idea: "Plain idea " + HOSTILE,
      beforeSvg: badSvg ? BAD_SVG : SAFE_SVG,
      afterSvg: SAFE_SVG,
      changes: ["z-nile/app/live.js: live flow"],
      choices: [{ title: "Diff mode", pros: ["Fast"], cons: ["None"] }],
    },
    guesses: [{ id: "G1", step: "design", when: "2026-12-09", open: "Which way?", chose: "Native Go", why: "Zero Luau" }],
    reviews: [
      { name: "design-review-001.md", kind: "design-review", round: 1, verdict: "revise", body: "Full design review finding F1." },
      { name: "design-refute-001.md", kind: "design-refute", round: 1, body: "- F1: fixed: addressed cleanly; consequences: none" },
    ],
    rework: [{ id: "W1", when: "2026-12-09T10:00:00Z", stage: "design", guess: "G1", note: "Clarify edge", open: false }],
    attachments: [{ name: "sketch.png", kind: "image", size_bytes: 2048, url: "/api/attachment/" + id + "/sketch.png" }],
    provenance: [{ when: "2026-12-08T10:00:00Z", event: "approved", actor: "human:Owner", detail: "design=aaaaaaaaaaaa", source: "record" }],
    diff: id.startsWith("R") ? null : {
      state: "changed",
      approved_when: "2026-12-08T10:00:00Z",
      approved_who: "Owner",
      approved_hash: "b".repeat(64),
      current_hash: "a".repeat(64),
      base_commit: "1234567",
      changed_parts: ["design"],
      added_lines: 1,
      removed_lines: 1,
      sections: [
        {
          part: "problem",
          heading: "Problem",
          changed: false,
          added: 0,
          removed: 0,
          lines: [{ kind: "same", text: "WHOLE_CONTRACT_UNCHANGED_PROBLEM_LINE" }],
        },
        {
          part: "design",
          heading: "Design",
          changed: true,
          added: 1,
          removed: 1,
          lines: [
            { kind: "same", text: "Unchanged contract line" },
            { kind: "del", text: "Removed old line" },
            { kind: "add", text: "Added new line " + HOSTILE },
          ],
        },
      ],
    },
    members: id.startsWith("R") ? [{ id: "d0004", type: "defect", title: "Stale defect", state: "active", risk: "normal", layer: 1 }] : [],
  };
}

function baseFacts(extra = {}) {
  const f = flowFixture();
  return Object.assign({
    "/api/state": { seq: 1, now: 1700000000, workers: [{ id: "claude-1", cli: "claude", state: "working", mode: "auto", started: 1699999000, heard: 1699999990, can: ["code"], holds: null }], claims: [] },
    "/api/units": {
      state: "ok",
      facts: {
        version: 1, at: 1700000000, commit: "abc1234", sig: "s1", dropped: 0, withdrawn_cut: 0,
        units: [
          { id: "f0002", kind: "ticket", title: "Ready alpha one", project: "z-nile", state: "backlog", tributary: "alpha", themes: ["alpha"], raft: "", members: [], depends_on: ["c0001"], problem: "P", solution: "S", design: [] },
          { id: "R0010", kind: "raft", title: "Active defect raft", project: "z-nile", state: "active", tributary: "alpha", themes: ["alpha"], raft: "", members: ["d0004"], depends_on: [], problem: "", solution: "", design: [] },
        ],
      },
    },
    "/api/themes": { state: "ok", facts: { version: 1, at: 1700000000, themes: [{ id: "alpha", project: "z-nile", title: "Alpha River", purpose: "Core", counts: { done: 1, flight: 1, approval: 1, owner: 0, open: 3 }, workers: [], units: [] }] } },
    "/api/approvals": {
      state: "ok",
      facts: {
        version: 2, at: 1700000000, run: "r1", scope: "", questions: [], projects: ["z-nile"],
        themes: [{
          id: "alpha", project: "z-nile", title: "Alpha River", purpose: "Core",
          rafts: [{
            id: "R0010", title: "Active defect raft", single: true,
            tickets: [{
              id: "f0002", title: "Ready alpha one", hash: "a".repeat(64), why: "changed since approval", place: "origin/main",
              idea: { problem: "P", solution: "S" }, design: [{ heading: "Design", text: "D" }], extra: [], comments: 0, fenced: [],
              guesses: [], reviews: [], cost: { tokens: 100, minutes: 5 }, links: {},
              diff: itemFixture("f0002").diff,
            }],
          }],
        }],
      },
    },
    "/api/flow": f,
    "/api/item/f0002": itemFixture("f0002"),
    "/api/item/R0010": itemFixture("R0010"),
  }, extra);
}

function interactiveNesting(html) {
  const out = [];
  const stack = [];
  for (const m of html.matchAll(/<(\/?)(a|button)\b[^>]*>/gi)) {
    const tag = m[2].toLowerCase();
    if (m[1]) {
      const i = stack.lastIndexOf(tag);
      if (i >= 0) stack.length = i;
      continue;
    }
    if (stack.length) out.push(`<${tag}> inside <${stack[stack.length - 1]}>`);
    stack.push(tag);
  }
  return out;
}

function rgbToHsl(r, g, b) {
  r /= 255; g /= 255; b /= 255;
  const max = Math.max(r, g, b), min = Math.min(r, g, b), d = max - min;
  let h = 0;
  const l = (max + min) / 2;
  const s = d === 0 ? 0 : d / (1 - Math.abs(2 * l - 1));
  if (d !== 0) {
    if (max === r) h = ((g - b) / d + (g < b ? 6 : 0)) * 60;
    else if (max === g) h = ((b - r) / d + 2) * 60;
    else h = ((r - g) / d + 4) * 60;
  }
  return [h, s * 100, l * 100];
}

function assertNoPurple(src, label) {
  const isPurple = (h, s) => h >= 245 && h <= 335 && s >= 12;
  for (const m of src.matchAll(/#([0-9a-fA-F]{6}|[0-9a-fA-F]{3})\b/g)) {
    const hex = m[1].length === 3 ? m[1].split("").map(c => c + c).join("") : m[1];
    const [h, s] = rgbToHsl(parseInt(hex.slice(0, 2), 16), parseInt(hex.slice(2, 4), 16), parseInt(hex.slice(4, 6), 16));
    assert.ok(!isPurple(h, s), `${label} contains purple hex #${m[1]} (h=${h.toFixed(1)}, s=${s.toFixed(1)}%)`);
  }
  for (const m of src.matchAll(/rgba?\(\s*(\d+)\s*,\s*(\d+)\s*,\s*(\d+)/gi)) {
    const [h, s] = rgbToHsl(+m[1], +m[2], +m[3]);
    assert.ok(!isPurple(h, s), `${label} contains purple rgb(${m[1]},${m[2]},${m[3]})`);
  }
  for (const m of src.matchAll(/hsla?\(\s*([\d.]+)\s*,\s*([\d.]+)%/gi)) {
    assert.ok(!isPurple(+m[1], +m[2]), `${label} contains purple hsl(${m[1]},${m[2]}%)`);
  }
}

test("AC5.1: All 6 f0565 surfaces are registered live, their 6 mock blocks and provisional flag are removed, zero purple and zero storage/cookie identifiers exist", async () => {
  assert.ok(!/\b(localStorage|sessionStorage|cookie)\b/.test(liveSrc), "live.js must contain zero localStorage/sessionStorage/cookie identifiers");
  assertNoPurple(liveSrc, "z-nile/app/live.js");
  for (const id of ["tickets", "flow", "designs", "raftlist", "reader", "approvals.diff"]) {
    assert.ok(!page.includes(`<script data-mock="${id}">`), `index.html still contains retired mock block ${id}`);
  }
  const p = H.loadPage({ dir: appDir, protocol: "http:", hash: "#/flow", live: true, facts: baseFacts() });
  await p.flush();
  for (const st of p.all("style")) {
    assertNoPurple(st.textContent || "", "rendered <style>");
  }
  const registered = p.json("Array.from(LiveApp.result.surfaces)");
  for (const id of ["tickets", "flow", "designs", "raftlist", "reader", "approvals.diff"]) {
    assert.ok(registered.includes(id), `live.js must register ${id} at install`);
  }
  const diffRow = p.json('SURFACES.find(s => s.id === "approvals.diff")');
  assert.ok(diffRow && diffRow.layout !== "provisional", "approvals.diff must no longer carry layout: provisional");
});

test("AC5.2: Live Flow watershed renders rivers, bands, hulls, glyphs, lenses (null cost -> em-dash), interactive POST /api/raft (drag new, shift+fold, unfold, stop), 409/401 downgrade, and XSS escaping", async () => {
  // Owner session via #/flow#t=<SECRET>
  const posts = [];
  let nextPostStatus = 200;
  let nextPostBody = null;
  const p = H.loadPage({
    dir: appDir,
    protocol: "http:",
    hash: "#/flow#t=" + SECRET,
    live: true,
    facts: baseFacts(),
    after(s, box) {
      if (s.attrs.id === "shell") {
        const origFetch = box.fetch;
        box.fetch = (url, init) => {
          if (init && init.method === "POST") {
            const parsed = JSON.parse(init.body || "{}");
            posts.push({ url, headers: init.headers || {}, body: parsed });
            const st = nextPostStatus;
            const payload = nextPostBody || { ok: true, op: parsed.op, raft: parsed.raft || "R0099", members: parsed.issues || ["f0002", "f0003"], removed: parsed.op === "unfold" ? parsed.issues : [], stopped: parsed.op === "stop", summary: "Done" };
            nextPostStatus = 200;
            nextPostBody = null;
            return Promise.resolve({
              ok: st >= 200 && st < 300,
              status: st,
              headers: { get: () => null },
              json: () => Promise.resolve(payload),
              text: () => Promise.resolve(JSON.stringify(payload)),
            });
          }
          return origFetch(url, init);
        };
      }
    },
  });
  await p.flush();
  const html = p.elOf("#pg-body").innerHTML;
  assert.ok(html.includes("Alpha River") && html.includes("Beta River"), "Flow renders tributary river cards");
  assert.ok(html.includes("Landed") && html.includes("In flight") && html.includes("Workable now") && html.includes("After 1 step"), "Flow renders plan-band columns");
  assert.ok(html.includes("R0010") && html.includes("R0011") && html.includes("f0002") && html.includes("f0005"), "Flow renders raft hulls and bare ticket cards");
  assert.ok(html.includes("◆") && html.includes("⬡") && html.includes("▲"), "Flow renders type glyphs");
  assert.ok(!html.includes("<script>evil()</script>") && !html.includes("onerror=alert(1)"), "Flow escapes hostile strings");
  assert.deepEqual(interactiveNesting(html), [], "Flow must have zero nested interactive elements");

  // Switch lens to Cost: alpha shows $12.50 list, beta (null list_usd) must NOT fabricate $0.00.
  const costBtn = p.all('#pg-body [data-act="lens"][data-v="cost"], #pg-body [data-flow-lens="cost"]')[0];
  assert.ok(costBtn, "Flow must expose Cost stats lens control");
  p.click(costBtn);
  await p.flush();
  const costHtml = p.elOf("#pg-body").innerHTML;
  assert.ok(costHtml.includes("$12.50") && costHtml.includes("list"), "Cost lens renders CLI-reported list price");
  assert.ok(costHtml.includes("—") || costHtml.includes("unmeasured"), "Unmeasured beta river cost renders em-dash/unmeasured, never fabricated");

  // 1. Drag-bundle f0003 onto f0002 -> POST /api/raft op:"new" with X-Zn-Token.
  const dt = { data: {}, setData(k, v) { this.data[k] = v; }, getData(k) { return this.data[k]; }, effectAllowed: "", dropEffect: "" };
  const srcCard = p.all('#pg-body [data-drag="f0003"]')[0];
  const dstCard = p.all('#pg-body [data-drop="f0002"]')[0];
  assert.ok(srcCard && dstCard, "Owner Flow exposes data-drag/data-drop on unrafted prepared tickets");
  p.fire("dragstart", srcCard, { dataTransfer: dt });
  p.fire("dragover", dstCard, { dataTransfer: dt });
  p.fire("drop", dstCard, { dataTransfer: dt });
  p.fire("dragend", srcCard, { dataTransfer: dt });
  await p.flush();
  const newPost = posts.find(x => x.url === "/api/raft" && x.body.op === "new");
  assert.ok(newPost, "Drag-bundle must POST /api/raft op:new");
  assert.equal(newPost.headers["X-Zn-Token"] || newPost.headers["x-zn-token"], SECRET, "POST /api/raft sends X-Zn-Token");
  assert.ok(newPost.body.issues.includes("f0002") && newPost.body.issues.includes("f0003"), "Drag-bundle sends both issue IDs");

  // 2. Shift-click pick f0002 + inspector Fold into R0011 -> POST /api/raft op:"fold".
  const card2 = p.all('#pg-body .ws-card[data-node="f0002"]')[0];
  assert.ok(card2, "Flow renders card for f0002");
  p.click(card2, { shiftKey: true });
  await p.flush();
  const r11Head = p.all('#pg-body .ws-hull[data-node="R0011"] .ws-rhead')[0];
  assert.ok(r11Head, "Flow renders raft header for R0011");
  p.click(r11Head);
  await p.flush();
  const foldPickedBtn = p.all('#pg-body [data-act="foldpicked"][data-raft="R0011"], #pg-body [data-act="fold"][data-raft="R0011"]')[0];
  assert.ok(foldPickedBtn, "Inspector exposes Fold control for backlog raft R0011");
  p.click(foldPickedBtn);
  await p.flush();
  const foldPost = posts.find(x => x.url === "/api/raft" && x.body.op === "fold" && x.body.raft === "R0011");
  assert.ok(foldPost && foldPost.body.issues.includes("f0002"), "Fold posts op:fold raft:R0011 issues:[f0002]");

  // 3. Inspector Unfold f0006 from R0011 -> POST /api/raft op:"unfold".
  const unfoldBtn = p.all('#pg-body [data-act="unfold"][data-raft="R0011"][data-id="f0006"]')[0];
  assert.ok(unfoldBtn, "Raft inspector exposes Unfold button for f0006");
  p.click(unfoldBtn);
  await p.flush();
  const unfoldPost = posts.find(x => x.url === "/api/raft" && x.body.op === "unfold" && x.body.raft === "R0011");
  assert.ok(unfoldPost && unfoldPost.body.issues.includes("f0006"), "Unfold posts op:unfold raft:R0011 issues:[f0006]");

  // 4. Active raft R0010 Stop -> POST /api/raft op:"stop".
  const r10Head = p.all('#pg-body .ws-hull[data-node="R0010"] .ws-rhead')[0];
  assert.ok(r10Head, "Flow renders raft header for active R0010");
  p.click(r10Head);
  await p.flush();
  const stopBtn = p.all('#pg-body [data-act="stop-raft"][data-raft="R0010"]')[0];
  assert.ok(stopBtn, "Active raft inspector exposes Stop raft button in owner mode");
  p.click(stopBtn);
  await p.flush();
  const stopPost = posts.find(x => x.url === "/api/raft" && x.body.op === "stop" && x.body.raft === "R0010");
  assert.ok(stopPost, "Stop raft posts op:stop raft:R0010");

  // 5. HTTP 409 Conflict surfaces server error message without dropping owner session.
  nextPostStatus = 409;
  nextPostBody = { ok: false, error: "not stopped: conflict demo reason" };
  p.click(p.all('#pg-body [data-act="stop-raft"][data-raft="R0010"]')[0]);
  await p.flush();
  const combined409 = p.elOf("#pg-body").innerHTML + " " + p.elOf("#toasts").innerHTML;
  assert.ok(combined409.includes("conflict demo reason"), "409 conflict displays server reason");
  assert.ok(p.all('#pg-body [data-act="stop-raft"]').length > 0, "409 keeps owner controls active");

  // 6. HTTP 401 Unauthorized downgrades to read-only (zero owner buttons) and names ./zn app --owner.
  nextPostStatus = 401;
  nextPostBody = { ok: false, error: "Run ./zn app --owner" };
  p.click(p.all('#pg-body [data-act="stop-raft"][data-raft="R0010"]')[0]);
  await p.flush();
  const combined401 = p.elOf("#pg-body").innerHTML + " " + p.elOf("#toasts").innerHTML;
  assert.ok(combined401.includes("./zn app --owner"), "401 downgrade names ./zn app --owner");
  assert.equal(p.all('#pg-body [data-act="fold"], #pg-body [data-act="foldpicked"], #pg-body [data-act="unfold"], #pg-body [data-act="unbundle"], #pg-body [data-act="bundle"], #pg-body [data-act="stop-raft"]').length, 0, "401 removes all owner rafting buttons");

  // 7. Initial read-only session (no token): zero mutating rafting buttons.
  const ro = H.loadPage({ dir: appDir, protocol: "http:", hash: "#/flow", live: true, facts: baseFacts() });
  await ro.flush();
  assert.equal(ro.all('#pg-body [data-act="fold"], #pg-body [data-act="unfold"], #pg-body [data-act="unbundle"], #pg-body [data-act="bundle"], #pg-body [data-act="stop-raft"], #pg-body [data-owner-act]').length, 0, "Read-only Flow renders zero owner rafting buttons");
});

test("AC5.3: Live Designs, Rafts, Tickets, unclipped Item Reader, and approvals.diff (#/approvals/<id> toggle/unchanged/unknown + #/approvals list summary) work without extra Approvals fetches", async () => {
  // Single-ticket walk #/approvals/f0002 (compatible with active f0588) keeps exact 4-URL fetch list while rendering live approvals.diff!
  const ap = H.loadPage({ dir: appDir, protocol: "http:", hash: "#/approvals/f0002", live: true, facts: baseFacts() });
  await ap.flush();
  const fetched = [...new Set(ap.registry.fetches.map(f => f.url))].sort();
  assert.deepEqual(fetched, ["/api/approvals", "/api/state", "/api/themes", "/api/units"], "Approvals keeps exact 4-URL fetch set");
  const apHtml = ap.elOf("#pg-body").innerHTML;
  assert.ok(apHtml.includes("Changed since approval") && apHtml.includes("Added new line") && apHtml.includes("Removed old line"), "Approvals walk renders live approvals.diff");
  assert.ok(!apHtml.includes("WHOLE_CONTRACT_UNCHANGED_PROBLEM_LINE"), "Default Only what changed hides unchanged contract sections");
  assert.ok(!apHtml.includes("<script>evil()</script>"), "approvals.diff escapes hostile diff lines");

  // Toggle "Whole contract" <-> "Only what changed".
  const wholeBtn = ap.all('#pg-body [data-diff-mode="whole"]')[0];
  assert.ok(wholeBtn, "approvals.diff exposes Whole contract toggle button");
  ap.click(wholeBtn);
  await ap.flush();
  assert.ok(ap.elOf("#pg-body").innerHTML.includes("WHOLE_CONTRACT_UNCHANGED_PROBLEM_LINE"), "Whole contract mode shows unchanged contract sections");
  const changesBtn = ap.all('#pg-body [data-diff-mode="changes"]')[0];
  assert.ok(changesBtn, "approvals.diff exposes Only what changed toggle button");
  ap.click(changesBtn);
  await ap.flush();
  assert.ok(!ap.elOf("#pg-body").innerHTML.includes("WHOLE_CONTRACT_UNCHANGED_PROBLEM_LINE"), "Toggling back to Only what changed hides unchanged sections again");

  // #/approvals list route (no <id>, post-f0588) renders non-empty [data-slot="approvals.diff"] queue summary.
  const apList = H.loadPage({ dir: appDir, protocol: "http:", hash: "#/approvals", live: true, facts: baseFacts() });
  await apList.flush();
  const diffSlot = apList.all('[data-slot="approvals.diff"]')[0];
  assert.ok(diffSlot && diffSlot.textContent.trim().length > 0, "#/approvals list route renders non-empty [data-slot=\"approvals.diff\"]");

  // Unchanged and unknown contract diff states on #/approvals/f0002.
  for (const [st, why, needle] of [
    ["unchanged", "contract unchanged since approval", /unchanged/i],
    ["unknown", "baseline commit for approval hash bbbbbbbbbbbb not found in git history", /baseline|unknown|not found/i],
  ]) {
    const f = baseFacts();
    f["/api/approvals"].facts.themes[0].rafts[0].tickets[0].diff = {
      state: st, approved_hash: "b".repeat(64), current_hash: "a".repeat(64), changed_parts: [], sections: [], why,
    };
    const pg = H.loadPage({ dir: appDir, protocol: "http:", hash: "#/approvals/f0002", live: true, facts: f });
    await pg.flush();
    assert.match(pg.elOf("#pg-body").textContent, needle, `approvals.diff renders explicit notice for state=${st}`);
  }

  // Designs & Rafts & Tickets views render live data (including Talk buttons for shell Talk overlay / app-live.node.js).
  for (const [hash, needle] of [["#/designs", "f0002"], ["#/raftlist", "R0010"], ["#/tickets", "f0002"], ["#/rafts", "R0010"]]) {
    const v = H.loadPage({ dir: appDir, protocol: "http:", hash, live: true, facts: baseFacts() });
    await v.flush();
    assert.ok(v.elOf("#pg-body").innerHTML.includes(needle), `${hash} renders live item ${needle}`);
    assert.equal(v.elOf("#mocktag").hidden, true, `${hash} hides mockup tag`);
    if (hash === "#/tickets" || hash === "#/designs") {
      const talkBtn = v.all('#pg-body [data-act="talk"][data-ref="ticket:f0002"]')[0];
      assert.ok(talkBtn && talkBtn.getAttribute("data-k") === "talk-ticket:f0002", `${hash} renders Talk button with data-ref and data-k`);
    }
  }

  // Unclipped Item Reader on #/designs/f0002 fetches /api/item/f0002 and shows full text, explainer, guesses, reviews, rework, attachments, provenance, diff.
  const rd = H.loadPage({ dir: appDir, protocol: "http:", hash: "#/designs/f0002", live: true, facts: baseFacts() });
  await rd.flush();
  const rdHtml = rd.elOf("#pg-body").innerHTML;
  assert.ok(rdHtml.includes("UNCLIPPED_TAIL_SENTINEL"), "Item Reader renders unclipped full Design section");
  assert.ok(rdHtml.includes("Full design review finding F1") && rdHtml.includes("sketch.png") && rdHtml.includes("Native Go") && rdHtml.includes("Clarify edge"), "Item Reader renders reviews, attachments, guesses, rework");
  assert.ok(rdHtml.includes("Changed since approval") && rdHtml.includes("Added new line"), "Item Reader embeds live approvals.diff");
  assert.ok(!rdHtml.includes("<script>evil()</script>"), "Item Reader escapes hostile text");
  assert.deepEqual(interactiveNesting(rdHtml), [], "Item Reader has zero nested interactive elements");

  // Hostile SVG inside explainer must be stripped/rejected on client too.
  const badRd = H.loadPage({ dir: appDir, protocol: "http:", hash: "#/designs/f0002", live: true, facts: baseFacts({ "/api/item/f0002": itemFixture("f0002", true) }) });
  await badRd.flush();
  assert.ok(!badRd.elOf("#pg-body").innerHTML.includes("<script>alert(1)</script>"), "Item Reader never emits unsanitized SVG script");
});

test("AC5.4: All five APP_NODE gate checks pass on z-nile/app", () => {
  const cmds = [
    ["node", [path.join(testsDir, "tooling", "app-surfaces.node.js"), appDir, repoRoot]],
    ["node", [path.join(testsDir, "tooling", "app-live.node.js"), appDir]],
    ["node", [path.join(testsDir, "tooling", "app-links.node.js"), appDir]],
    ["node", [path.join(testsDir, "tooling", "app-md.node.js"), appDir]],
    ["node", [path.join(testsDir, "acceptance", "f0483", "setup-ui.node.js"), appDir]],
  ];
  for (const [bin, args] of cmds) {
    execFileSync(bin, args, { stdio: "pipe", cwd: repoRoot });
  }
});
