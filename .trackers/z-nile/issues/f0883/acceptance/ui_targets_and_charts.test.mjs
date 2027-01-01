import test from "node:test";
import assert from "node:assert/strict";
import path from "node:path";
import fs from "node:fs";
import { createRequire } from "node:module";

const require = createRequire(import.meta.url);

function findHarness() {
  const candidates = [
    path.resolve(process.cwd(), "tests/tooling/app-page-harness.js"),
    path.resolve(process.cwd(), "z-nile/tests/tooling/app-page-harness.js"),
  ];
  for (const p of candidates) {
    if (fs.existsSync(p)) return require(p);
  }
  throw new Error("cannot locate app-page-harness.js");
}

function sampleFacts() {
  const targets = {
    ai_wait_max_pct: 10,
    blocked_wait_max_pct: 10,
    human_wait_max_pct: 10,
    stage_idea_design_pct: 33,
    stage_code_pct: 33,
    stage_review_pct: 33,
    rework_max_pct: 20,
    escapes_max: 0,
  };
  const wait_targets = {
    active_seconds: 3600,
    lead_seconds: 4860,
    human_wait_seconds: 216,
    blocked_wait_seconds: 432,
    quota_wait_seconds: 180,
    ai_fanout_wait_seconds: 432,
    ai_wait_seconds: 612,
    unknown_wait_seconds: 0,
    unavailable_tickets: 0,
    groups: [
      { group: "ai_wait", label: "AI wait", seconds: 612, pct_of_active: 17.0, target_max_pct: 10, pass: false },
      { group: "blocked_wait", label: "Blocked wait", seconds: 432, pct_of_active: 12.0, target_max_pct: 10, pass: false },
      { group: "human_wait", label: "Human wait", seconds: 216, pct_of_active: 6.0, target_max_pct: 10, pass: true },
    ],
  };
  const stage_mix = {
    total_active_seconds: 3600,
    other_seconds: 0,
    buckets: [
      { stage: "idea_design", label: "Idea + Design", seconds: 1080, actual_pct: 30.0, target_pct: 33, delta_pct: -3.0 },
      { stage: "code", label: "Code", seconds: 1620, actual_pct: 45.0, target_pct: 33, delta_pct: 12.0 },
      { stage: "review", label: "Review", seconds: 900, actual_pct: 25.0, target_pct: 33, delta_pct: -8.0 },
    ],
  };
  return {
    "/api/stats": {
      state: "ok",
      facts: {
        version: 1,
        at: 1765000000,
        commit: "abc1234",
        targets,
        wait_targets,
        stage_mix,
        steps: [
          { when: "2026-12-30", epoch: 1764990000, ticket_id: "f0101", ticket_type: "feature", stage: "code", ai_seconds: 1620, gate_seconds: 420, gate_runs: 1, landings: 1, landed: true },
        ],
        tickets: [
          { ticket_id: "f0101", ticket_type: "feature", project: "z-nile", landed: true, idea_to_landed_seconds: 4860 },
        ],
        bottlenecks: [
          { category: "gate_slowness", title: "Gate slowness", summary: "f0101 420s", tickets: [{ ticket_id: "f0101", route: "#/ticket/f0101", value: 420, unit: "seconds" }] },
          { category: "blocked_wait", title: "Blocked wait", summary: "12.0% of active", tickets: [{ ticket_id: "f0101", route: "#/ticket/f0101", value: 432, unit: "seconds" }] },
          { category: "ai_fanout_wait", title: "AI fan-out wait", summary: "17.0% AI wait", tickets: [{ ticket_id: "f0101", route: "#/ticket/f0101", value: 432, unit: "seconds" }] },
        ],
      },
      views: [],
    },
    "/api/reports": {
      schema_version: 1,
      generated_at: "2026-12-31T00:00:00Z",
      reports: [{ key: "rolling-14d", kind: "rolling-14d", window_start: "2026-12-17", window_end: "2026-12-31", closed: false, prose_status: "ok", landings: 2, blocker_count: 3 }],
    },
    "/api/reports/rolling-14d": {
      schema_version: 1,
      key: "rolling-14d",
      kind: "rolling-14d",
      window_start: "2026-12-17",
      window_end: "2026-12-31",
      generated_at: "2026-12-31T00:00:00Z",
      targets,
      wait_targets,
      stage_mix,
      metrics: { landings: 2, type_split: { feature: 2, defect: 0, chore: 0 }, lines_changed: 300, rework_rate_pct: 12, rework_target_pct: 20, median_lead_hours: 1.5, ai_spend_tokens: 10000, ai_spend_minutes: 60, gate_seconds: 420 },
      baseline: { landings: 1, type_split: { feature: 1, defect: 0, chore: 0 }, lines_changed: 150, rework_rate_pct: 15, rework_target_pct: 20, median_lead_hours: 2.0, ai_spend_tokens: 8000, ai_spend_minutes: 45, gate_seconds: 200 },
      deltas: { landings: 1, lines_changed: 150, rework_rate_pct: -3, median_lead_hours: -0.5, ai_spend_tokens: 2000, ai_spend_minutes: 15 },
      series: [
        { bucket_label: "2026-12-29", start: "2026-12-29", end: "2026-12-30", landings: 1, rework_rate_pct: 10, median_lead_hours: 1.2 },
        { bucket_label: "2026-12-30", start: "2026-12-30", end: "2026-12-31", landings: 2, rework_rate_pct: 14, median_lead_hours: 1.8 },
      ],
      deliveries: [{ id: "f0101", kind: "feature", title: "Sample", project: "z-nile", landed_at: "2026-12-30", lines_changed: 300 }],
      blockers: [
        { id: "f0101", kind: "feature", title: "Slow gate", bottleneck_bucket: "gate_slowness", unblock_impact: 2, recommended_action: "Split test suite", target_route: "#/plan" },
        { id: "f0102", kind: "feature", title: "Blocked item", bottleneck_bucket: "blocked_wait", unblock_impact: 1, recommended_action: "Land dependency", target_route: "#/plan" },
        { id: "f0103", kind: "feature", title: "Ready idle", bottleneck_bucket: "ai_fanout_wait", unblock_impact: 1, recommended_action: "Increase AI fan-out", target_route: "#/plan" },
      ],
      prose: "Delivered f0101 cleanly.",
      prose_status: "ok",
    },
  };
}

test("AC4: #/stats and #/reports render wait ratios, stage mix, test/blocked/AI blockers, and report SVG Y-axis scales", async () => {
  const { loadPage } = findHarness();
  const facts = sampleFacts();

  // 1. #/stats view
  const statsPage = loadPage({ protocol: "http:", hash: "#/stats", live: true, facts });
  await statsPage.flush();
  const statsSlot = statsPage.doc.querySelector('[data-view-slot="stats"]');
  assert.ok(statsSlot, "#/stats must mount inside data-view-slot=stats");
  const statsHtml = statsSlot.innerHTML;
  assert.ok(statsHtml.includes('data-stv-kpi="wait-ratios"'), "#/stats must render wait-ratios KPI card");
  assert.ok(statsHtml.includes('data-stv-kpi="stage-mix"'), "#/stats must render stage-mix KPI card");
  assert.match(statsHtml, /AI wait/i, "#/stats must show AI wait ratio");
  assert.match(statsHtml, /Blocked wait/i, "#/stats must show Blocked wait ratio");
  assert.match(statsHtml, /Human wait/i, "#/stats must show Human wait ratio");
  assert.match(statsHtml, /Idea \+ Design/i, "#/stats must show Idea + Design stage mix");
  assert.ok(statsHtml.includes("blocked_wait"), "#/stats must surface blocked_wait bottleneck card");
  assert.ok(statsHtml.includes("ai_fanout_wait"), "#/stats must surface ai_fanout_wait bottleneck card");
  assert.ok(statsHtml.includes("gate_slowness"), "#/stats must surface gate_slowness bottleneck card");
  assert.ok(statsHtml.includes("<ul") && statsHtml.includes("<li"), "#/stats KPI cards must use compact bullet lists");

  // 2. #/reports view
  const repPage = loadPage({ protocol: "http:", hash: "#/reports", live: true, facts });
  await repPage.flush();
  const repSlot = repPage.doc.querySelector('[data-view-slot="reports"]');
  assert.ok(repSlot, "#/reports must mount inside data-view-slot=reports");
  const repHtml = repSlot.innerHTML;
  assert.ok(repHtml.includes('data-rpt-section="wait-targets"'), "#/reports must render wait-targets section");
  assert.ok(repHtml.includes('data-rpt-section="stage-mix"'), "#/reports must render stage-mix section");
  assert.ok(repHtml.includes("gate_slowness") && repHtml.includes("blocked_wait") && repHtml.includes("ai_fanout_wait"),
    "#/reports must surface gate_slowness, blocked_wait, and ai_fanout_wait blockers");
  const svgs = repSlot.querySelectorAll("svg");
  assert.ok(svgs.length >= 3, "#/reports must render all 3 inline SVG charts");
  for (const svg of svgs) {
    assert.ok(svg.querySelector(".rpt-yaxis"), "every report SVG chart must have a Y-axis line (.rpt-yaxis)");
    assert.ok(svg.querySelectorAll(".rpt-ytick").length >= 2, "every report SVG chart must have Y-axis scale tick labels (.rpt-ytick)");
    assert.ok(svg.querySelector(".rpt-ylabel"), "every report SVG chart must have a Y-axis unit label (.rpt-ylabel)");
  }
});
