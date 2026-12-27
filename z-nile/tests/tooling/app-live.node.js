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
    { id: "c0011", kind: "ticket", title: "Done month", project: "pickman", state: "done", tributary: "engine", themes: ["engine"], raft: "", members: [], depends_on: [], risk: "normal", since: ts("2026-11-05T09:00:00Z") },
    { id: "c0012", kind: "ticket", title: "Done half", project: "pickman", state: "done", tributary: "gameplay", themes: ["gameplay"], raft: "", members: [], depends_on: [], risk: "normal", since: ts("2026-08-15T09:00:00Z") },
    { id: "c0008", kind: "ticket", title: "Undated done", project: "z-nile", tributary: "ui", state: "done", themes: ["ui"], raft: "", members: [], depends_on: [], risk: "easy" },
    { id: "f0020", kind: "ticket", title: "Active river", project: "z-nile", state: "active", tributary: "ui", themes: ["ui"], raft: "", members: [], depends_on: ["c0010"], risk: "risky", problem: "See project pickman and f0030.", solution: "Ship river." },
    { id: "f0021", kind: "ticket", title: "Active bridge", project: "z-nile", state: "active", tributary: "ui", themes: ["ui"], raft: "", members: [], depends_on: ["c0011"], risk: "normal" },
    { id: "R0020", kind: "raft", title: "Gameplay raft", project: "pickman", state: "active", tributary: "gameplay", themes: ["gameplay"], raft: "", members: ["c0026", "c0025"], depends_on: [], risk: "normal" },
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
  const pinNow = p => { p.box.Date = class extends Date { constructor(...a) { super(...(a.length ? a : [NOW_MS])); } static now() { return NOW_MS; } }; return p; };
  const h = pinNow(H.loadPage({ dir, protocol: "http:", hash: "#/god", live: true, now: NOW_MS, facts: f }));
  await h.flush();
  h.run("renderView();");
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
    const riverCols = g.renderRiver(model, { layout: "columns" });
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
      riverOk: river.includes('data-layout-mode="grand-plan"') && river.includes('data-grid-cols=') && river.includes('data-node-id="R0020"') && riverCols.includes("gv-edges") && riverCols.includes('id="gv-arrow"') && riverCols.includes('data-node-id="R0020"'),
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
  check("mounted God View defaults to grand-plan layout", h.elOf("[data-layout-mode]").getAttribute("data-layout-mode") === "grand-plan");
  check("mounted God View renders Outbox", h.all(".gv-outbox [data-outbox-id]").length === 2);
  check("mounted God View loads with zero errors", h.registry.errors.length === 0, h.registry.errors.join("; "));
  check("mounted God View hides #mocktag", h.elOf("#mocktag").hidden === true);

  // 4. Filter & Stats reactivity
  h.click('[data-gv-filter="project"][data-value="snake"]');
  const snakeNodes = h.all(".gv-river [data-node-id]");
  check("project filter narrows to snake", snakeNodes.length >= 1 && snakeNodes.every(n => n.getAttribute("data-node-proj") === "snake"));
  check("stats slot updates synchronously", h.elOf('[data-slot="god.stats"] [data-stats-scope]').getAttribute("data-stats-scope") === "filtered:" + snakeNodes.length);
  h.click('[data-gv-filter="project"][data-value="snake"]');
  await h.flush();

  // 5. F5: Healthy approvals clears absent-approvals warning; absent approvals shows why
  check("F5: healthy Outbox clears absent-approvals warning", !h.elOf(".gv-outbox").innerHTML.includes("Run ./zn approve --queue"));
  const hAbs = pinNow(H.loadPage({
    dir, protocol: "http:", hash: "#/god", live: true, now: NOW_MS,
    facts: sampleFacts({ "/api/approvals": { state: "absent", why: "Missing approvals queue test", facts: null } }),
  }));
  await hAbs.flush();
  check("F5: absent Outbox displays approvals.why", hAbs.elOf('[data-region="outbox-note"]').innerHTML.includes("Missing approvals queue test"));

  // 6. F6: Switch to columns mode to verify fixed-width (288px) tributary column tracks, vertical stacking, SVG viewBox, and cross-toggle sync
  h.run("window.ELK = class { layout(g) { return Promise.resolve(g); } };");
  check("F2: grand-plan toolbar omits cross-toggle", h.all('[data-gv-act="cross-toggle"]').length === 0);
  h.click('[data-gv-act="layout-columns"]');
  await h.flush();
  check("F2: switching grand-plan -> columns mounts cross-toggle", h.all('[data-gv-act="cross-toggle"]').length === 1);
  const f6Cols = h.all("[data-col-trib]");
  let colBoundsOk = f6Cols.length >= 2;
  let fixedWidthOk = f6Cols.length >= 2;
  for (const c of f6Cols) {
    const cx = Number(c.getAttribute("data-col-x"));
    const cw = Number(c.getAttribute("data-col-w"));
    if (cw !== 288) fixedWidthOk = false;
    for (const n of c.querySelectorAll("[data-node-id]")) {
      const nx = Number(n.getAttribute("data-x"));
      if (!(nx >= cx && nx + 240 <= cx + cw)) colBoundsOk = false;
    }
  }
  const n20 = h.elOf('.gv-river [data-node-id="f0020"]');
  const n21 = h.elOf('.gv-river [data-node-id="f0021"]');
  const svgEl = h.elOf("svg.gv-edges");
  check("F6: all nodes lie inside their tributary column bounds", colBoundsOk);
  check("F6: all tributary columns keep fixed width 288px", fixedWidthOk);
  check("F6: same-tributary active items stack vertically with shared x and distinct y", n20.getAttribute("data-x") === n21.getAttribute("data-x") && n20.getAttribute("data-y") !== n21.getAttribute("data-y"));
  check("F6: SVG width/height match viewBox", svgEl.getAttribute("viewBox") === "0 0 " + svgEl.getAttribute("width") + " " + svgEl.getAttribute("height"));

  // 7. F7: Focused edge highlighting (up/down) and topological raft member order
  h.click('.gv-river [data-node-id="f0020"] a[data-gv-link="ticket"]');
  await h.flush();
  const upEdge = h.elOf('svg.gv-edges path[data-from="c0010"][data-to="f0020"]');
  const downEdge = h.elOf('svg.gv-edges path[data-from="f0020"][data-to="f0030"]');
  check("F7: upstream edge highlighted with gv-edge-up", !!upEdge && upEdge.getAttribute("data-highlight") === "up" && upEdge.getAttribute("class").includes("gv-edge-up"));
  check("F7: downstream edge highlighted with gv-edge-down", !!downEdge && downEdge.getAttribute("data-highlight") === "down" && downEdge.getAttribute("class").includes("gv-edge-down"));
  const r20Html = h.elOf('.gv-river [data-node-id="R0020"] .gv-members').innerHTML;
  check("F7: raft R0020 members sorted topologically (c0025 before c0026)", r20Html.indexOf("c0025") >= 0 && r20Html.indexOf("c0025") < r20Html.indexOf("c0026"), r20Html);
  h.click('[data-gv-act="layout-grand-plan"]');
  await h.flush();
  check("F2: switching columns -> grand-plan removes cross-toggle", h.all('[data-gv-act="cross-toggle"]').length === 0);
  h.run("delete window.ELK;");

  // 8. F8: date input data-k, focus-running toggle, and Escape closing topmost pane
  check("F8: date inputs carry data-k", h.elOf("#gv-tl-from").getAttribute("data-k") === "gvt-from" && h.elOf("#gv-tl-to").getAttribute("data-k") === "gvt-to");
  h.click('[data-gv-act="open-coverage"]');
  await h.flush();
  h.press("Escape");
  check("F8: Escape closes coverage before sidepane", h.elOf('[data-drawer="coverage"]').getAttribute("data-open") === "false" && h.elOf(".gv-sidepane").getAttribute("data-open") === "true");
  h.press("Escape");
  check("F8: second Escape closes sidepane", h.elOf(".gv-sidepane").getAttribute("data-open") === "false");
  h.click('[data-gv-act="focus-running"]');
  const runOnly = h.all(".gv-river [data-node-id]");
  check("F8: focus-running filters to active only", runOnly.length > 0 && runOnly.every(n => n.getAttribute("data-node-state") === "active"));
  h.click('[data-gv-act="focus-running"]');
  check("F8: second focus-running restores all states", h.all(".gv-river [data-node-id]").length >= 6);

  // 9. F4: direct drawer & ticket routes stay closed after user closes them
  const hCov = pinNow(H.loadPage({ dir, protocol: "http:", hash: "#/coverage", live: true, now: NOW_MS, facts: f }));
  await hCov.flush();
  check("F4: #/coverage opens coverage drawer on load", hCov.elOf('[data-drawer="coverage"]').getAttribute("data-open") === "true");
  hCov.click('[data-gv-act="close-coverage"]');
  hCov.click('[data-gv-filter="project"][data-value="z-nile"]');
  await hCov.flush();
  check("F4: closed coverage drawer stays closed after filter click", hCov.elOf('[data-drawer="coverage"]').getAttribute("data-open") === "false");

  const hTk = pinNow(H.loadPage({ dir, protocol: "http:", hash: "#/ticket/f0020", live: true, now: NOW_MS, facts: f }));
  await hTk.flush();
  check("F4: #/ticket/f0020 opens sidepane on load", hTk.elOf(".gv-sidepane").getAttribute("data-open") === "true");
  hTk.click('[data-gv-act="close-sidepane"]');
  hTk.run("renderView();");
  await hTk.flush();
  check("F4: closed sidepane stays closed after renderView()", hTk.elOf(".gv-sidepane").getAttribute("data-open") === "false");

  // 10. F3: saveSetup() repaints Setup drawer on #/god (success + error)
  const suData = { mode: "in-repo", recommended_mode: "in-repo", project: "z-nile", default_project: "z-nile", tracker_address: "", gitignore: false, test_command: "true", webhook_url: "", preset: "default", bindings: [] };
  const hSu = pinNow(H.loadPage({
    dir, protocol: "http:", hash: "#/god#t=deadbeef", live: true, now: NOW_MS,
    facts: Object.assign({}, f, { "/api/setup": suData }),
  }));
  await hSu.flush();
  hSu.click('[data-gv-act="open-setup"]');
  await hSu.flush();
  hSu.click("#su-save");
  await hSu.flush();
  const suBtn = hSu.elOf("#su-save");
  const suHtml = hSu.elOf('[data-drawer="setup"]').innerHTML;
  check("F3: saveSetup re-enables #su-save and shows saved confirmation on #/god", !!suBtn && suBtn.getAttribute("disabled") == null && suHtml.includes("Configuration saved."), suHtml.slice(0, 200));

  // 11. Round-2 F2: River CSS stacking order keeps gv-cols untrapped and gv-band < gv-edges < gv-node < gv-col-h
  const zOf = sel => {
    const re = new RegExp(sel.replace(/\./g, "\\.") + "\\{[^}]*\\}");
    const m = re.exec(page);
    if (!m) return null;
    const zm = /z-index:(\d+)/.exec(m[0]);
    return zm ? Number(zm[1]) : 0;
  };
  check("R2-F2: .gv-cols has no trapping z-index", zOf(".gv-cols") === 0 && zOf(".gv-col") === 0, "cols=" + zOf(".gv-cols") + " col=" + zOf(".gv-col"));
  check("R2-F2: stacking order gv-band < gv-edges < gv-node < gv-col-h", zOf(".gv-band") < zOf(".gv-edges") && zOf(".gv-edges") < zOf(".gv-node") && zOf(".gv-node") < zOf(".gv-col-h"), [zOf(".gv-band"), zOf(".gv-edges"), zOf(".gv-node"), zOf(".gv-col-h")].join("<"));

  // 12. Round-2 F3: Switching drawers from direct #/coverage route to Setup clears st.view so refresh does not re-open Coverage
  const hSwitch = pinNow(H.loadPage({
    dir, protocol: "http:", hash: "#/coverage#t=deadbeef", live: true, now: NOW_MS,
    facts: Object.assign({}, f, { "/api/setup": suData }),
  }));
  await hSwitch.flush();
  hSwitch.click('[data-gv-act="open-setup"]');
  await hSwitch.flush();
  hSwitch.run("renderView();");
  await hSwitch.flush();
  check("R2-F3: switching #/coverage -> Setup keeps Coverage closed after renderView()",
    hSwitch.elOf('[data-drawer="coverage"]').getAttribute("data-open") === "false" &&
    hSwitch.elOf('[data-drawer="setup"]').getAttribute("data-open") === "true");

  // 13. f0482 review-002 F3 & F4 regressions: bare #t= -> #/god, Escape closes owner modal,
  // multi-question hash/source match, optionless data-q-text DOM read, all-answered hides question-open,
  // dispatch-only waitingItems, initial-paint Sidepane, OWN.busy suppression, post-POST re-fetch.
  const tok64 = "a1".repeat(32);
  const fOwn = sampleFacts();
  const hBare = pinNow(H.loadPage({
    dir, protocol: "http:", hash: "#t=" + tok64, live: true, now: NOW_MS, facts: fOwn,
  }));
  await hBare.flush();
  check("f0482 F4: bare #t= redirects to #/god and keeps Setup closed",
    hBare.box.location.hash === "#/god" &&
    hBare.elOf('[data-drawer="setup"]').getAttribute("data-open") === "false",
    "hash=" + hBare.box.location.hash + " setup=" + hBare.elOf('[data-drawer="setup"]').getAttribute("data-open"));

  // Key i opens owner New Idea modal; a/r/q/i stay suppressed while open; Escape closes it.
  let modalPosts = 0;
  const origBareFetch = hBare.box.fetch;
  hBare.box.fetch = (u, o) => {
    if (o && o.method === "POST") { modalPosts++; return Promise.resolve({ ok: true, status: 200, headers: { get: () => null }, text: () => Promise.resolve(JSON.stringify({ ok: true })) }); }
    return origBareFetch(u, o);
  };
  hBare.press("i");
  await hBare.flush();
  const ideaModal = hBare.elOf("#modal");
  check("f0482 F3: key i opens owner New Idea modal", !!ideaModal && ideaModal.hidden === false && ideaModal.innerHTML.includes("owner-idea-form"));
  hBare.press("a");
  await hBare.flush();
  check("f0482 F3: key a is ignored while owner modal is open", modalPosts === 0, "posts=" + modalPosts);
  hBare.press("Escape");
  await hBare.flush();
  check("f0482 F3: Escape closes owner New Idea modal", !!ideaModal && ideaModal.hidden === true);

  // Multi-question item (answered dispatch before unanswered tracker) + optionless data-q-text DOM read.
  const h1 = "1".repeat(64);
  const h2 = "2".repeat(64);
  const fMulti = sampleFacts();
  fMulti["/api/approvals"].facts.projects = ["z-nile"];
  fMulti["/api/approvals"].facts.questions = [
    { id: "c0010", title: "Old Q", source: "dispatch", path: ".cache/dispatch/c0010/old/questions.md", sha256: h1, raw: "## Q1\n**Answer:** Done\n", sections: [{ key: "Q1", heading: "Old", prompt: "", options: [], answer: "Done" }], answered: true },
    { id: "c0010", title: "New Q", source: "tracker", path: ".trackers/z-nile/issues/c0010/questions.md", sha256: h2, raw: "## Q1\nExplain.\n", sections: [{ key: "Q1", heading: "Explain", prompt: "Why?", options: [] }], answered: false },
  ];
  const answerPosts = [];
  let apFetches = 0, thFetches = 0;
  const hMulti = pinNow(H.loadPage({
    dir, protocol: "http:", hash: "#/approvals/c0010#t=" + tok64, live: true, now: NOW_MS, facts: fMulti,
  }));
  const origMultiFetch = hMulti.box.fetch;
  hMulti.box.fetch = (u, o) => {
    const s = String(u);
    if (o && o.method === "POST") {
      answerPosts.push({ url: s, body: JSON.parse(String(o.body || "{}")) });
      return Promise.resolve({ ok: true, status: 200, headers: { get: () => null }, text: () => Promise.resolve(JSON.stringify({ ok: true })) });
    }
    if (s.includes("/api/approvals")) apFetches++;
    if (s.includes("/api/themes")) thFetches++;
    return origMultiFetch(u, o);
  };
  await hMulti.flush();
  check("f0482 F3: initial-paint #/approvals/c0010 renders owner Sidepane question form",
    hMulti.elOf('[data-region="owner-sidepane"]').innerHTML.includes('data-q-text="Q1"'));
  check("f0482 F3: dispatch/unanswered question appears in Outbox",
    hMulti.elOf('[data-slot="god.outbox-approve"]').innerHTML.includes('data-owner-act="question-open"'));
  const ta = hMulti.elOf('textarea[data-q-text="Q1"]');
  ta.value = "My free-text answer";
  const apBefore = apFetches, thBefore = thFetches;
  hMulti.click('[data-owner-act="answer-submit"]');
  hMulti.click('[data-owner-act="answer-submit"]'); // double-submit suppressed by OWN.busy
  await hMulti.flush();
  check("f0482 F3: answer-submit sends matching hash/source/DOM textarea and suppresses duplicate click",
    answerPosts.length === 1 &&
    answerPosts[0].url === "/api/answer" &&
    answerPosts[0].body.hash === h2 &&
    answerPosts[0].body.source === "tracker" &&
    answerPosts[0].body.answers[0].choice === "My free-text answer",
    JSON.stringify(answerPosts));
  check("f0482 F3: post-POST re-fetches /api/approvals and /api/themes",
    apFetches > apBefore && thFetches > thBefore,
    `ap ${apBefore}->${apFetches} th ${thBefore}->${thFetches}`);

  // All-answered questions hide question-open button in Outbox.
  const fDoneQ = sampleFacts();
  fDoneQ["/api/approvals"].facts.questions = [
    { id: "c0010", title: "Done Q", source: "dispatch", path: ".cache/dispatch/c0010/questions.md", sha256: h1, raw: "## Q1\n**Answer:** Done\n", sections: [{ key: "Q1", heading: "Done", prompt: "", options: [], answer: "Done" }], answered: true },
  ];
  const hDoneQ = pinNow(H.loadPage({
    dir, protocol: "http:", hash: "#/god#t=" + tok64, live: true, now: NOW_MS, facts: fDoneQ,
  }));
  await hDoneQ.flush();
  check("f0482 F3: all-answered questions hide question-open button in Outbox",
    !hDoneQ.elOf('[data-slot="god.outbox-approve"]').innerHTML.includes('data-owner-act="question-open"'));

  // 14. f0758: Grand Plan right-sidebar drill-down (buildTribDetail, reverseUnblocks, Back scroll restore).
  const fGp = sampleFacts();
  fGp["/api/item/R0020"] = {
    state: "ok",
    item: {
      id: "R0020", kind: "raft", title: "Gameplay raft", project: "pickman", state: "active",
      tributary: "gameplay", members: ["c0026", "c0025"], depends_on: [], risk: "normal",
      theme: "Raft theme text for R0020.", design: [], extra: [], guesses: [], reviews: [], refutes: [], open_human: [], rework: [], links: {},
    },
  };
  const hGp = pinNow(H.loadPage({
    dir, protocol: "http:", hash: "#/god", live: true, now: NOW_MS, facts: fGp,
  }));
  await hGp.flush();
  hGp.click('[data-gp-open-trib="gameplay"]');
  await hGp.flush();
  const gpSp = () => hGp.elOf(".gv-sidepane");
  check("f0758: Details button opens gameplay trib view",
    gpSp().getAttribute("data-open") === "true" &&
    gpSp().getAttribute("data-sp-view") === "trib" &&
    gpSp().getAttribute("data-selected-trib") === "gameplay" &&
    gpSp().getAttribute("data-selected") === "");
  gpSp().scrollTop = 183;
  hGp.click('.gp-raft-head[data-gp-open-id="R0020"]');
  for (let i = 0; i < 6; i++) await hGp.flush();
  check("f0758: raft click opens item view with theme and Back button at top",
    gpSp().getAttribute("data-sp-view") === "item" &&
    gpSp().getAttribute("data-selected") === "R0020" &&
    gpSp().scrollTop === 0 &&
    !!gpSp().querySelector('[data-gp-act="back-to-trib"]') &&
    H.textOf(H.parse(gpSp().innerHTML)).includes("Raft theme text for R0020."));
  hGp.click('[data-gp-act="back-to-trib"]');
  await hGp.flush();
  check("f0758: Back restores tributary view and exact scrollTop",
    gpSp().getAttribute("data-sp-view") === "trib" &&
    gpSp().getAttribute("data-selected-trib") === "gameplay" &&
    gpSp().scrollTop === 183);
  check("f0758 F1: .gp-id-link uses var(--accent) not var(--accent-strong)",
    /\.gp-id-link\{[^}]*color:var\(--accent\)/.test(page) &&
    !/\.gp-id-link\{[^}]*color:var\(--accent-strong\)/.test(page));
  check("f0758 F2: .gv-sp-body uses flex column layout",
    /\.gv-sp-body\{[^}]*display:flex[^}]*flex-direction:column/.test(page));
  {
    const fakeBtn = hGp.elOf(".gv-sidepane").querySelector('.gp-id-link[data-gp-open-id]');
    if (fakeBtn) {
      fakeBtn.setAttribute("data-gp-open-id", "f9999");
      fakeBtn.click();
    }
  }
  for (let i = 0; i < 4; i++) await hGp.flush();
  check("f0758 F3: missing unit drilled from trib keeps Back button",
    gpSp().getAttribute("data-sp-view") === "item" &&
    gpSp().getAttribute("data-selected") === "f9999" &&
    !!gpSp().querySelector('[data-gp-act="back-to-trib"]') &&
    H.textOf(H.parse(gpSp().innerHTML)).includes("No unit f9999 in the tracker."));

  process.exit(failed ? 1 : 0);
})().catch(e => { console.error("app-live crashed: " + (e && e.stack || e)); process.exit(1); });
