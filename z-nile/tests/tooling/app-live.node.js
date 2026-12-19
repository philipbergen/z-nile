"use strict";
// f0630: God View live layer checks (pure R.god engine + mounted app-page-harness integration).
// Usage: node app-live.node.js <app folder>
const fs = require("fs");
const path = require("path");
const vm = require("vm");
const H = require("./app-page-harness.js");

const dir = process.argv[2];
if (!dir) { console.error("usage: node app-live.node.js <app folder>"); process.exit(2); }
const { page, live } = H.readApp(dir);

let failed = 0;
function check(name, ok, detail) {
  if (!ok) { failed++; console.error("FAIL " + name + (detail ? ": " + detail : "")); }
}

const NOW_ISO = "2026-11-18T12:00:00Z";
const NOW_MS = Date.parse(NOW_ISO);
const NOW_S = NOW_MS / 1000;
const ts = iso => Date.parse(iso) / 1000;

function sampleFacts(over) {
  const units = [
    { id: "c0010", kind: "ticket", title: "Done week", project: "z-nile", state: "done", tributary: "ui", themes: ["ui"], raft: "", members: [], depends_on: [], risk: "easy", since: ts("2026-11-17T09:00:00Z") },
    { id: "c0011", kind: "ticket", title: "Done month", project: "pickman", tributary: "engine", themes: ["engine"], raft: "", members: [], depends_on: [], risk: "normal", since: ts("2026-11-05T09:00:00Z") },
    { id: "c0012", kind: "ticket", title: "Done half", project: "pickman", tributary: "gameplay", themes: ["gameplay"], raft: "", members: [], depends_on: [], risk: "normal", since: ts("2026-08-15T09:00:00Z") },
    { id: "c0008", kind: "ticket", title: "Undated done", project: "z-nile", tributary: "ui", state: "done", themes: ["ui"], raft: "", members: [], depends_on: [], risk: "easy" },
    { id: "f0020", kind: "ticket", title: "Active river", project: "z-nile", state: "active", tributary: "ui", themes: ["ui"], raft: "", members: [], depends_on: ["c0010"], risk: "risky", problem: "See project pickman and f0030.", solution: "Ship river." },
    { id: "f0021", kind: "ticket", title: "Active bridge", project: "z-nile", state: "active", tributary: "ui", themes: ["ui"], raft: "", members: [], depends_on: ["c0011"], risk: "normal" },
    { id: "R0020", kind: "raft", title: "Gameplay raft", project: "pickman", state: "active", tributary: "gameplay", themes: ["gameplay"], raft: "", members: ["c0025", "c0026"], depends_on: [], risk: "normal" },
    { id: "c0025", kind: "ticket", title: "Member A", project: "pickman", state: "active", tributary: "gameplay", themes: ["gameplay"], raft: "R0020", members: [], depends_on: ["c0012"], risk: "normal" },
    { id: "c0026", kind: "ticket", title: "Member B", project: "pickman", state: "active", tributary: "gameplay", themes: ["gameplay"], raft: "R0020", members: [], depends_on: ["c0025"], risk: "normal" },
    { id: "f0030", kind: "ticket", title: "Blocked UI", project: "z-nile", state: "backlog", tributary: "ui", themes: ["ui"], raft: "", members: [], depends_on: ["f0020"], risk: "normal" },
    { id: "f0042", kind: "ticket", title: "Future root", project: "snake", state: "backlog", tributary: "gameplay", themes: ["gameplay"], raft: "", members: [], depends_on: ["c0012"], risk: "easy" },
    { id: "f0044", kind: "ticket", title: "Blocked after future", project: "snake", state: "backlog", tributary: "gameplay", themes: ["gameplay"], raft: "", members: [], depends_on: ["f0042"], risk: "normal" },
    { id: "c0050", kind: "ticket", title: "Opportunistic", project: "z-nile", state: "backlog", tributary: "engine", themes: ["engine"], raft: "", members: [], depends_on: [], risk: "easy" },
  ];
  return Object.assign({
    "/api/state": { seq: 1, now: NOW_S, workers: [], claims: [] },
    "/api/units": { state: "ok", facts: { version: 1, at: NOW_S - 10, commit: "abc", sig: "s1", withdrawn_cut: 0, dropped: 0, units } },
    "/api/themes": {
      state: "ok",
      facts: {
        version: 1, at: NOW_S - 10, live: true, approvalsScope: "", commit: "abc", dropped: 0,
        themes: [
          { id: "ui", project: "z-nile", title: "UI", purpose: "UI", counts: {}, workers: [], units: [] },
          { id: "engine", project: "z-nile", title: "Engine", purpose: "Engine", counts: {}, workers: [], units: [] },
          { id: "gameplay", project: "pickman", title: "Gameplay", purpose: "Gameplay", counts: {}, workers: [], units: [] },
          { id: "gameplay", project: "snake", title: "Gameplay", purpose: "Gameplay", counts: {}, workers: [], units: [] },
        ],
      },
    },
    "/api/approvals": {
      state: "ok",
      facts: {
        version: 2, at: NOW_S - 5, run: "r1", scope: "",
        themes: [
          {
            id: "ui", project: "z-nile", title: "UI", purpose: "UI",
            rafts: [{ id: "f0020", title: "Active river", single: true, themes: ["ui"], tickets: [{ id: "f0020", title: "Active river", hash: "h1", why: "active", place: "origin/main", idea: { problem: "P", solution: "S" }, design: [], extra: [], guesses: [], reviews: [], links: {} }] }],
          },
          {
            id: "engine", project: "z-nile", title: "Engine", purpose: "Engine",
            rafts: [{ id: "c0050", title: "Opportunistic", single: true, themes: ["engine"], tickets: [{ id: "c0050", title: "Opportunistic", hash: "h2", why: "no approval", place: "origin/main", idea: { problem: "P", solution: "S" }, design: [], extra: [], guesses: [], reviews: [], links: {} }] }],
          },
        ],
      },
    },
  }, over || {});
}

// 1. Static safety checks on live.js
check("live.js has zero DOM measurement", !/\b(getBoundingClientRect|offsetHeight|offsetTop|clientHeight|ResizeObserver)\b/.test(live));
check("live.js has zero web storage/cookie access", !/\b(localStorage|sessionStorage|cookie)\b/.test(live));

// 2. Pure R.god engine checks
(async () => {
  const escLine = /const esc = (s => String\(s == null[^\n]*);\n/.exec(page);
  check("index.html keeps single-line esc", !!escLine);
  const f = sampleFacts();
  const h = H.loadPage({ dir, protocol: "http:", hash: "#/god", live: true, now: NOW_MS, facts: f });
  await h.flush();

  const res = h.json(`(() => {
    const R = LiveApp.make({ esc, mono, ic, WSTATE, fmtDur, ptTime, pl, now: () => ${NOW_MS} });
    const g = R.god;
    const twMonth = g.timelineWindow("month", ${NOW_MS});
    const twWeekSun = g.timelineWindow("week", Date.parse("2026-12-20T15:00:00Z"));
    const twClamp = g.timelineWindow("6mo", Date.parse("2026-08-31T12:00:00Z"));
    const twOpen = g.timelineWindow("custom", ${NOW_MS}, "2026-05-01", "");
    const twBad = g.timelineWindow("custom", ${NOW_MS}, "2026-02-31", "2026-03-01");
    const twInv = g.timelineWindow("custom", ${NOW_MS}, "2026-11-10", "2026-11-01");
    const model = g.buildModel({
      unitsResp: LIVE.un.resp,
      themesResp: LIVE.th.resp,
      approvalsResp: LIVE.ap.resp,
      stateResp: LIVE.state,
      filter: { projects: [], tributaries: [], states: ["done", "active", "blocked", "future"] },
      timeline: { preset: "6mo", from: "", to: "" },
      selectedId: "f0020",
      nowMs: ${NOW_MS},
    });
    const noUnitsModel = g.buildModel({
      unitsResp: { state: "absent", why: "Run ./zn board", facts: null },
      themesResp: LIVE.th.resp,
      approvalsResp: LIVE.ap.resp,
      stateResp: LIVE.state,
      filter: { projects: [], tributaries: [], states: ["done", "active", "blocked", "future"] },
      timeline: { preset: "month", from: "", to: "" },
      selectedId: "",
      nowMs: ${NOW_MS},
    });
    const shell = g.renderShell(model, { sidepaneOpen: true, units: LIVE.un, approvals: LIVE.ap.resp, themes: LIVE.th.resp, nowMs: ${NOW_MS} });
    const river = g.renderRiver(model);
    const outbox = g.renderOutbox(model);
    const top = g.renderTopFilters(model);
    const sp = g.renderSidepane(model, { open: true, units: LIVE.un, approvals: LIVE.ap.resp, themes: LIVE.th.resp, nowMs: ${NOW_MS} });
    return {
      presetsLen: g.PRESETS.length,
      monthOk: !twMonth.error && twMonth.start < ${NOW_MS} && twMonth.end > ${NOW_MS},
      sunOk: new Date(twWeekSun.start).toISOString() === "2026-12-14T00:00:00.000Z",
      clampOk: new Date(twClamp.start).toISOString() === "2026-02-28T12:00:00.000Z",
      openOk: !twOpen.error && twOpen.end === Infinity,
      badErr: !!twBad.error,
      invErr: !!twInv.error,
      undatedDone: model.undatedDone,
      parallelCount: model.parallelCount,
      colNames: model.columns.map(c => c.tributary),
      hasRaftDepEdge: model.edges.some(e => e.from === "c0012" && e.to === "R0020"),
      hasFutBlkEdge: model.edges.some(e => e.from === "f0042" && e.to === "f0044" && e.fromState === "future" && e.toState === "blocked"),
      blockingIds: model.outbox.blocking.map(x => x.id),
      oppIds: model.outbox.opportunistic.map(x => x.id),
      noUnitsOppLen: noUnitsModel.outbox.opportunistic.length,
      noUnitsUnknown: noUnitsModel.outbox.unknownUnblocks,
      shellOk: shell.includes("gv-shell") && shell.includes("gv-river") && shell.includes("gv-outbox"),
      riverOk: river.includes("gv-edges") && river.includes('id="gv-arrow"') && river.includes('data-node-id="R0020"'),
      outboxOk: outbox.includes('data-outbox-group="blocking"') && outbox.includes('data-outbox-group="opportunistic"'),
      topOk: top.includes('id="gv-timeline"') && top.includes('data-gv-preset="6mo"'),
      spOk: sp.includes("gv-sidepane") && sp.includes('data-selected="f0020"'),
    };
  })()`);

  check("R.god.PRESETS has 10 presets", res.presetsLen === 10, String(res.presetsLen));
  check("timelineWindow month bounds valid", res.monthOk);
  check("timelineWindow ISO Sunday rolls back to Monday", res.sunOk);
  check("timelineWindow rolling 6mo clamps Aug 31 to Feb 28", res.clampOk);
  check("timelineWindow single custom bound is open-ended", res.openOk);
  check("timelineWindow rejects invalid date 2026-02-31", res.badErr);
  check("timelineWindow rejects inverted range", res.invErr);
  check("buildModel counts undated done units", res.undatedDone === 1, String(res.undatedDone));
  check("buildModel aligns parallel active items", res.parallelCount >= 2, String(res.parallelCount));
  check("buildModel merges cross-project tributary columns", res.colNames.filter(x => x === "gameplay").length === 1, JSON.stringify(res.colNames));
  check("buildModel lifts member dependency c0012 onto R0020", res.hasRaftDepEdge);
  check("buildModel emits future->blocked edge f0042->f0044", res.hasFutBlkEdge);
  check("buildModel routes active f0020 to Blocking and c0050 to Opportunistic", res.blockingIds.includes("f0020") && res.oppIds.includes("c0050"), JSON.stringify(res.blockingIds) + " / " + JSON.stringify(res.oppIds));
  check("buildModel fails safe to Blocking when units absent", res.noUnitsUnknown === true && res.noUnitsOppLen === 0);
  check("renderShell/River/Outbox/TopFilters/Sidepane emit expected markup", res.shellOk && res.riverOk && res.outboxOk && res.topOk && res.spOk, JSON.stringify(res));

  // 3. Mounted page checks (ensures installed "god" live surface works)
  const nodes = h.all(".gv-river [data-node-id]");
  check("mounted God View renders river nodes", nodes.length >= 6, String(nodes.length));
  check("mounted God View renders SVG edges", h.all("svg.gv-edges path[data-from][data-to]").length >= 4);
  check("mounted God View renders Outbox", h.all(".gv-outbox [data-outbox-id]").length === 2);
  check("mounted God View loads with zero errors", h.registry.errors.length === 0, h.registry.errors.join("; "));
  check("mounted God View hides #mocktag", h.elOf("#mocktag").hidden === true);

  // 4. Filter & Stats reactivity
  h.click('[data-gv-filter="project"][data-value="snake"]');
  const snakeNodes = h.all(".gv-river [data-node-id]");
  check("project filter narrows to snake", snakeNodes.length >= 1 && snakeNodes.every(n => n.getAttribute("data-node-proj") === "snake"));
  check("stats slot updates synchronously", h.elOf('[data-slot="god.stats"] [data-stats-scope]').getAttribute("data-stats-scope") === "filtered:" + snakeNodes.length);

  process.exit(failed ? 1 : 0);
})().catch(e => { console.error("app-live crashed: " + (e && e.stack || e)); process.exit(1); });
