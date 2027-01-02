"use strict";
// f0630: Grand Plan live layer checks (pure R.plan engine + mounted app-page-harness integration).
// Usage: node app-live.node.js [app folder]
const fs = require("fs");
const path = require("path");
const vm = require("vm");
const H = require("./app-page-harness.js");

const dir = process.argv[2] || path.resolve(__dirname, "..", "..", "app");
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
function stripSvgOverlayHelper(src) {
  const allHits = src.match(/\bfunction\s+measureSvgOverlayLines\s*\(/g) || [];
  if (allHits.length !== 1) return src;
  const lineHits = Array.from(src.matchAll(/^[ \t]*function\s+measureSvgOverlayLines\s*\(/gm));
  if (lineHits.length !== 1) return src;
  const start = lineHits[0].index;
  const installAt = src.search(/^[ \t]*function\s+install\s*\(/m);
  if (installAt >= 0 && start < installAt) return src;
  const brace = src.indexOf("{", start + lineHits[0][0].length);
  if (brace < 0) return src;
  let depth = 0, i = brace;
  while (i < src.length) {
    const ch = src[i], nx = src[i + 1];
    if (ch === "/" && nx === "/") { i += 2; while (i < src.length && src[i] !== "\n") i++; continue; }
    if (ch === "/" && nx === "*") { const end = src.indexOf("*/", i + 2); if (end < 0) return src; i = end + 2; continue; }
    if (ch === "\x27" || ch === "\x22" || ch === "\x60") { i++; while (i < src.length) { if (src[i] === "\\") { i += 2; continue; } if (src[i] === ch) { i++; break; } i++; } continue; }
    if (ch === "{") depth++;
    else if (ch === "}") { depth--; if (depth === 0) return src.slice(0, brace) + src.slice(i + 1); }
    i++;
  }
  return src;
}
check("live.js has zero DOM measurement outside measureSvgOverlayLines", !/\b(offsetHeight|offsetTop|clientHeight|ResizeObserver)\b/.test(live) && !/\bgetBoundingClientRect\b/.test(stripSvgOverlayHelper(live)));
check("live.js has zero web storage/cookie access", !/\b(localStorage|sessionStorage|cookie)\b/.test(live));

// 2. Pure R.plan engine checks
(async () => {
  const escLine = /const esc = (s => String\(s == null[^\n]*);\n/.exec(page);
  check("index.html keeps single-line esc", !!escLine);
  const f = sampleFacts();
  const pinNow = (p, ms = NOW_MS) => { p.box.Date = class extends Date { constructor(...a) { super(...(a.length ? a : [ms])); } static now() { return ms; } }; return p; };
  const h = pinNow(H.loadPage({ dir, protocol: "http:", hash: "#/plan", live: true, now: NOW_MS, facts: f }));
  await h.flush();
  h.run("renderView();");
  await h.flush();

  const res = h.json(`(() => {
    const R = LiveApp.make({ esc, mono, ic, WSTATE, fmtDur, ptTime, pl, now: () => ${NOW_MS} });
    const g = R.plan;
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

  check("R.plan.PRESETS has 10 presets", res.presetsLen === 10, String(res.presetsLen));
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

  // 3. Mounted page checks (ensures installed "plan" live surface works)
  const nodes = h.all(".gv-river [data-node-id]");
  check("mounted Grand Plan renders river nodes", nodes.length >= 6, String(nodes.length));
  check("mounted Grand Plan defaults to grand-plan layout", h.elOf("[data-layout-mode]").getAttribute("data-layout-mode") === "grand-plan");
  check("mounted Grand Plan renders Outbox", h.all(".gv-outbox [data-outbox-id]").length === 2);
  check("mounted Grand Plan loads with zero errors", h.registry.errors.length === 0, h.registry.errors.join("; "));
  check("mounted Grand Plan hides #mocktag", h.elOf("#mocktag").hidden === true);

  // 4. Filter & Stats reactivity
  h.click('[data-gv-filter="project"][data-value="snake"]');
  const snakeNodes = h.all(".gv-river [data-node-id]");
  check("project filter narrows to snake", snakeNodes.length >= 1 && snakeNodes.every(n => n.getAttribute("data-node-proj") === "snake"));
  check("stats slot updates synchronously", h.elOf('[data-slot="plan.stats"] [data-stats-scope]').getAttribute("data-stats-scope") === "filtered:" + snakeNodes.length);
  h.click('[data-gv-filter="project"][data-value="snake"]');
  await h.flush();

  // 5. F5: Healthy approvals clears absent-approvals warning; absent approvals shows why
  check("F5: healthy Outbox clears absent-approvals warning", !h.elOf(".gv-outbox").innerHTML.includes("Run ./zn approve --queue"));
  const hAbs = pinNow(H.loadPage({
    dir, protocol: "http:", hash: "#/plan", live: true, now: NOW_MS,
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

  // 10. F3: saveSetup() repaints Setup drawer on #/plan (success + error)
  const suData = { mode: "in-repo", recommended_mode: "in-repo", project: "z-nile", default_project: "z-nile", tracker_address: "", gitignore: false, test_command: "true", webhook_url: "", preset: "default", bindings: [] };
  const hSu = pinNow(H.loadPage({
    dir, protocol: "http:", hash: "#/plan#t=deadbeef", live: true, now: NOW_MS,
    facts: Object.assign({}, f, { "/api/setup": suData }),
  }));
  await hSu.flush();
  hSu.click('[data-gv-act="open-setup"]');
  await hSu.flush();
  hSu.click("#su-save");
  await hSu.flush();
  const suBtn = hSu.elOf("#su-save");
  const suHtml = hSu.elOf('[data-drawer="setup"]').innerHTML;
  check("F3: saveSetup re-enables #su-save and shows saved confirmation on #/plan", !!suBtn && suBtn.getAttribute("disabled") == null && suHtml.includes("Configuration saved."), suHtml.slice(0, 200));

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

  // 13. f0482 review-002 F3 & F4 regressions: bare #t= -> #/plan, Escape closes owner modal,
  // multi-question hash/source match, optionless data-q-text DOM read, all-answered hides question-open,
  // dispatch-only waitingItems, initial-paint Sidepane, OWN.busy suppression, post-POST re-fetch.
  const tok64 = "a1".repeat(32);
  const fOwn = sampleFacts();
  const hBare = pinNow(H.loadPage({
    dir, protocol: "http:", hash: "#t=" + tok64, live: true, now: NOW_MS, facts: fOwn,
  }));
  await hBare.flush();
  check("f0482 F4: bare #t= redirects to #/plan and keeps Setup closed",
    hBare.box.location.hash === "#/plan" &&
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
    hMulti.elOf('[data-slot="plan.outbox-approve"]').innerHTML.includes('data-owner-act="question-open"'));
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
    dir, protocol: "http:", hash: "#/plan#t=" + tok64, live: true, now: NOW_MS, facts: fDoneQ,
  }));
  await hDoneQ.flush();
  check("f0482 F3: all-answered questions hide question-open button in Outbox",
    !hDoneQ.elOf('[data-slot="plan.outbox-approve"]').innerHTML.includes('data-owner-act="question-open"'));

  // d0426: #kzone-badge appears on http: when available, uses thousands commas, survives renderTop(), and is absent on file: or unavailable.
  const hKzFile = H.loadPage({ dir, protocol: "file:", live: true });
  check("d0426: file:// mounts no #kzone-badge", hKzFile.all("#kzone-badge").length === 0);
  const fKz = sampleFacts();
  fKz["/api/state"].kzone = { zone: "data.kalloc.1024", available: true, count: 5200000, warn: 5000000, refuse: 10000000, state: "warn" };
  const hKz = pinNow(H.loadPage({ dir, protocol: "http:", hash: "#/god", live: true, now: NOW_MS, facts: fKz }));
  await hKz.flush();
  const kzEl = hKz.elOf("#kzone-badge");
  check("d0426: http: mounts #kzone-badge with formatted warn counts",
    kzEl.className.includes("warn") &&
    kzEl.textContent.includes("5,200,000") &&
    kzEl.textContent.includes("5,000,000") &&
    kzEl.textContent.includes("10,000,000") &&
    kzEl.textContent.includes("reboot due"),
    kzEl.textContent);
  hKz.run("renderTop()");
  const kzAfter = hKz.elOf("#kzone-badge");
  check("d0426: #kzone-badge survives renderTop()",
    kzAfter.textContent.includes("5,200,000"),
    kzAfter.textContent);
  const fKzOff = sampleFacts();
  delete fKzOff["/api/state"].kzone;
  const hKzOff = pinNow(H.loadPage({ dir, protocol: "http:", hash: "#/god", live: true, now: NOW_MS, facts: fKzOff }));
  await hKzOff.flush();
  check("d0426: http: omits #kzone-badge when kzone unavailable", hKzOff.all("#kzone-badge").length === 0);

  // d0426 F4: omitted count (JSON omitempty when Count == 0) renders 0, not undefined.
  const fKzZero = sampleFacts();
  fKzZero["/api/state"].kzone = { zone: "data.kalloc.1024", available: true, warn: 5000000, refuse: 10000000, state: "ok" };
  const hKzZero = pinNow(H.loadPage({ dir, protocol: "http:", hash: "#/god", live: true, now: NOW_MS, facts: fKzZero }));
  await hKzZero.flush();
  const kzZeroEl = hKzZero.elOf("#kzone-badge");
  check("d0426: omitted count renders 0 rather than undefined",
    kzZeroEl.textContent.includes("0 / 5,000,000 / 10,000,000") &&
    !kzZeroEl.textContent.includes("undefined") &&
    !(kzZeroEl.getAttribute("title") || "").includes("undefined"),
    kzZeroEl.textContent + " | " + kzZeroEl.getAttribute("title"));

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
    dir, protocol: "http:", hash: "#/plan", live: true, now: NOW_MS, facts: fGp,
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

  // 15. f0745: 6-band vertical axis, deadline drift/urgency cues, ownership + 5 fast filters, and Approval Walkthrough.
  {
    const F_NOW = Date.parse("2026-06-15T12:00:00Z");
    const F_S = F_NOW / 1000;
    const DAY = 86400;
    const f745 = {
      "/api/state": { seq: 1, now: F_S, workers: [], claims: [] },
      "/api/units": {
        state: "ok",
        facts: {
          version: 1, at: F_S, commit: "abc", sig: "f0745-live", withdrawn_cut: 0, dropped: 0,
          units: [
            { id: "f0701", kind: "ticket", title: "Active work", project: "z-nile", state: "active", tributary: "alpha", themes: ["alpha"], raft: "", members: [], depends_on: [], risk: "risky", assignees: ["alice"], worked_by: ["bot-a"], decisions_count: 2, since: F_S - DAY },
            { id: "f0702", kind: "ticket", title: "Ready work", project: "z-nile", state: "backlog", tributary: "beta", themes: ["beta"], raft: "", members: [], depends_on: [], risk: "easy", assignees: ["bob"], worked_by: ["bot-b"], decisions_none: true, since: F_S - 2 * DAY },
            { id: "c0703", kind: "ticket", title: "Recent done", project: "z-nile", state: "done", tributary: "gamma", themes: ["gamma"], raft: "", members: [], depends_on: [], risk: "normal", since: F_S - 3 * DAY },
            { id: "c0704", kind: "ticket", title: "Old done", project: "z-nile", state: "done", tributary: "delta", themes: ["delta"], raft: "", members: [], depends_on: [], risk: "normal", since: F_S - 10 * DAY },
          ],
        },
      },
      "/api/themes": {
        state: "ok",
        facts: {
          version: 1, at: F_S, live: true, approvalsScope: "", commit: "abc", dropped: 0,
          themes: [
            { id: "alpha", project: "z-nile", title: "Alpha", purpose: "A", deadline: "2026-06-15", poc: "philip", assignees: ["alice"], counts: {}, units: [], workers: [] },
            { id: "beta", project: "z-nile", title: "Beta", purpose: "B", deadline: "2026-06-19", poc: "maya", assignees: ["bob"], counts: {}, units: [], workers: [] },
            { id: "gamma", project: "z-nile", title: "Gamma", purpose: "G", deadline: "2026-06-10", poc: "philip", assignees: [], counts: {}, units: [], workers: [] },
            { id: "delta", project: "z-nile", title: "Delta", purpose: "D", deadline: "2026-06-01", poc: "philip", assignees: [], counts: {}, units: [], workers: [] },
          ],
        },
      },
      "/api/approvals": { state: "ok", facts: { version: 2, at: F_S, run: "", scope: "", questions: [], projects: ["z-nile"], themes: [] } },
      "/api/item/f0701": {
        state: "ok",
        item: {
          id: "f0701", kind: "ticket", title: "Active work", project: "z-nile", state: "active", tributary: "alpha", raft: "", members: [], depends_on: [], risk: "risky",
          assignees: ["alice"], worked_by: ["bot-a"], design: [{ heading: "Design", text: "Unclipped f0701 design", size: 22 }], extra: [], specs: [], guesses: [], reviews: [], refutes: [], open_human: [], rework: [], links: {},
          decisions: { none: false, entries: [
            { id: "D1", stage: "design", date: "2026-06-14", title: "Choice one", trigger: "choice", choice: "A", alternatives: "B", pros: "P", cons: "C", ref: "none" },
            { id: "D2", stage: "implementation", date: "2026-06-15", title: "Choice two", trigger: "assumption", choice: "C", alternatives: "D", pros: "P2", cons: "C2", ref: "none" },
          ] },
        },
      },
    };
    const h745 = pinNow(H.loadPage({ dir, protocol: "http:", hash: "#/plan", live: true, now: F_NOW, facts: f745 }), F_NOW);
    for (let i = 0; i < 6; i++) await h745.flush();
    const axis = h745.elOf('[data-gp-axis="vertical"]');
    check("f0745: vertical axis and 6-band order rendered", !!axis &&
      h745.all("[data-gp-section]").map(el => el.getAttribute("data-gp-section")).join(",") === "running,ready,recent,done");
    check("f0745: data-axis-state attributes match bands",
      h745.elOf('[data-gp-section="running"]').getAttribute("data-axis-state") === "active" &&
      h745.elOf('[data-gp-section="ready"]').getAttribute("data-axis-state") === "upcoming" &&
      h745.elOf('[data-gp-section="recent"]').getAttribute("data-axis-state") === "completed" &&
      h745.elOf('[data-gp-section="done"]').getAttribute("data-axis-state") === "completed");
    check("f0745: deadline urgency due today vs soon vs done",
      h745.elOf('[data-col-trib="alpha"]').getAttribute("data-deadline-urgency") === "urgent" &&
      h745.elOf('[data-col-trib="beta"]').getAttribute("data-deadline-urgency") === "soon" &&
      h745.elOf('[data-col-trib="gamma"]').getAttribute("data-deadline-urgency") === "done");
    // Open walkthrough, advance, open design, verify Back preserves step
    h745.click('[data-gp-open-walk="f0701"]');
    for (let i = 0; i < 4; i++) await h745.flush();
    const sp745 = () => h745.elOf(".gv-sidepane");
    check("f0745: walkthrough opens with step 1",
      sp745().getAttribute("data-sp-view") === "walkthrough" &&
      sp745().innerHTML.includes("Choice one"));
    h745.click('[data-gp-walk="next"]'); await h745.flush();
    check("f0745: walkthrough advances to step 2", sp745().innerHTML.includes("Choice two"));
    h745.click('[data-gp-walk-open="design"]'); await h745.flush();
    check("f0745: Open full design switches to item view design tab",
      sp745().getAttribute("data-sp-view") === "item" &&
      sp745().querySelectorAll("[data-gv-sp-tab]").map(e => e.getAttribute("data-gv-sp-tab")).join(",") === "summary,design,tests,reviews,diff" &&
      sp745().innerHTML.includes("Unclipped f0701 design"));
    h745.click('[data-gp-act="back-to-walkthrough"]'); await h745.flush();
    check("f0745: Back to walkthrough restores step 2",
      sp745().getAttribute("data-sp-view") === "walkthrough" &&
      sp745().innerHTML.includes("Choice two"));
    // Undated done unit visibility check under preset=all (pure buildModel) vs default month
    const fUndated = JSON.parse(JSON.stringify(f745));
    fUndated["/api/units"].facts.units.push({ id: "c0705", kind: "ticket", title: "Undated done", project: "z-nile", state: "done", tributary: "epsilon", themes: ["epsilon"], raft: "", members: [], depends_on: [], risk: "normal" });
    const hUn = pinNow(H.loadPage({ dir, protocol: "http:", hash: "#/plan", live: true, now: F_NOW, facts: fUndated }), F_NOW);
    for (let i = 0; i < 6; i++) await hUn.flush();
    check("f0745: undated done excluded in month preset", hUn.doc.querySelector('[data-col-trib="epsilon"]') === null);
    const mAll = hUn.box.LiveApp.make({ esc: s => String(s), mono: s => s, ic: () => "", WSTATE: {}, fmtDur: () => "", ptTime: () => "", pl: () => "", now: () => F_NOW }).plan.buildModel({
      unitsResp: fUndated["/api/units"], themesResp: fUndated["/api/themes"], approvalsResp: fUndated["/api/approvals"], stateResp: fUndated["/api/state"],
      layout: "grand-plan", timeline: { preset: "all", from: "", to: "" }, doneScope: "all", nowMs: F_NOW,
    });
    check("f0745: undated done visible in grand-plan preset=all", mAll.grandPlan.done.some(c => c.tributary === "epsilon"));
  }

  // 16. f0745 review-001 regressions (F1 raft decisions aggregation, F3 outbox walkthrough reset, F5 claim dedup & sidepane parity).
  {
    const R_NOW = Date.parse("2026-06-15T12:00:00Z");
    const R_S = R_NOW / 1000;
    const fRev = {
      "/api/state": { seq: 1, now: R_S, workers: [], claims: [{ unit: "f0801", activity: "build", worker: "bot@host", since: R_S - 60 }] },
      "/api/units": {
        state: "ok",
        facts: {
          version: 1, at: R_S, commit: "abc", sig: "f0745-rev1", withdrawn_cut: 0, dropped: 0,
          units: [
            // Realistic trackerindex-shaped raft: no decisions_count/decisions_none on raft itself.
            { id: "R0800", kind: "raft", title: "Real raft", project: "z-nile", state: "active", tributary: "ui", themes: ["ui"], raft: "", members: ["f0801"], depends_on: [], risk: "risky", since: R_S - 100 },
            { id: "f0801", kind: "ticket", title: "Raft member", project: "z-nile", state: "active", tributary: "ui", themes: ["ui"], raft: "R0800", members: [], depends_on: [], risk: "risky", assignees: ["alice"], worked_by: ["bot@host"], decisions_count: 2, since: R_S - 100 },
            { id: "f0802", kind: "ticket", title: "Outbox target", project: "z-nile", state: "backlog", tributary: "ui", themes: ["ui"], raft: "", members: [], depends_on: [], risk: "normal", has_questions: true, decisions_count: 1, since: R_S - 200 },
            { id: "c0803", kind: "ticket", title: "Closed with dec", project: "z-nile", state: "closed", tributary: "ui", themes: ["ui"], raft: "", members: [], depends_on: [], risk: "easy", decisions_count: 1 },
          ],
        },
      },
      "/api/themes": { state: "ok", facts: { version: 1, at: R_S, live: true, approvalsScope: "", commit: "abc", dropped: 0, themes: [] } },
      "/api/approvals": { state: "ok", facts: { version: 2, at: R_S, run: "", scope: "", questions: [], projects: ["z-nile"], themes: [] } },
      "/api/item/R0800": {
        state: "ok",
        item: {
          id: "R0800", kind: "raft", title: "Real raft", project: "z-nile", state: "active", tributary: "ui", raft: "", members: ["f0801"], depends_on: [], risk: "risky",
          design: [], extra: [], specs: [], guesses: [], reviews: [], refutes: [], open_human: [], rework: [], links: {},
          member_items: [{
            id: "f0801", title: "Raft member", state: "active", assignees: ["alice"], worked_by: ["bot@host"], design: [], extra: [],
            decisions: { none: false, entries: [
              { id: "D1", stage: "design", date: "2026-06-14", title: "Raft step 1", trigger: "choice", choice: "A", alternatives: "B", pros: "P", cons: "C", ref: "none" },
              { id: "D2", stage: "implementation", date: "2026-06-15", title: "Raft step 2", trigger: "assumption", choice: "C", alternatives: "D", pros: "P2", cons: "C2", ref: "none" },
            ] },
          }],
        },
      },
      "/api/item/f0802": {
        state: "ok",
        item: {
          id: "f0802", kind: "ticket", title: "Outbox target", project: "z-nile", state: "backlog", tributary: "ui", raft: "", members: [], depends_on: [], risk: "normal",
          design: [], extra: [], specs: [], guesses: [], reviews: [], refutes: [], open_human: [], rework: [], links: {},
          decisions: { none: false, entries: [{ id: "D1", stage: "design", date: "2026-06-14", title: "F0802 step 1", trigger: "choice", choice: "X", alternatives: "Y", pros: "P", cons: "C", ref: "none" }] },
        },
      },
    };
    const hRev = pinNow(H.loadPage({ dir, protocol: "http:", hash: "#/plan", live: true, now: R_NOW, facts: fRev }), R_NOW);
    for (let i = 0; i < 6; i++) await hRev.flush();
    const spRev = () => hRev.elOf(".gv-sidepane");

    // F1: raft card shows Walk (2), walkthroughQueue contains R0800 (not f0801 or closed c0803)
    const rWalkBtn = hRev.doc.querySelector('[data-gp-open-walk="R0800"]');
    check("f0745 F1: trackerindex-shaped raft card renders Walk (2)", !!rWalkBtn && rWalkBtn.textContent.includes("2"));
    const planApi = hRev.box.LiveApp.make({ esc: s => String(s), mono: s => s, ic: () => "", WSTATE: {}, fmtDur: () => "", ptTime: () => "", pl: () => "", now: () => R_NOW }).plan;
    const mRev = planApi.buildModel({ unitsResp: fRev["/api/units"], themesResp: fRev["/api/themes"], approvalsResp: fRev["/api/approvals"], stateResp: fRev["/api/state"], layout: "grand-plan", nowMs: R_NOW });
    const qRev = planApi.walkthroughQueue(mRev);
    check("f0745 F1: walkthroughQueue maps members to parent raft and skips closed",
      qRev.includes("R0800") && !qRev.includes("f0801") && !qRev.includes("c0803"));

    // F5: active bus claim bot@host deduplicates with worked_by: ["bot@host"] (exactly 1 worked-by filter chip and 1 chip on f0801)
    const wbOpts = hRev.all('[data-gv-filter="worked-by"]').map(el => el.getAttribute("data-value"));
    check("f0745 F5: bot@host claim deduplicates in worked-by filter options",
      wbOpts.length === 1 && wbOpts[0] === "bot@host", JSON.stringify(wbOpts));

    // F1 + F5: raft sidepane shows aggregated assignees, worked-by, and Walkthrough button
    hRev.click('[data-node-id="R0800"]');
    for (let i = 0; i < 4; i++) await hRev.flush();
    check("f0745 F1+F5: raft item sidepane shows Walkthrough, assignees, and worked-by",
      !!spRev().querySelector('[data-gp-open-walk="R0800"]') &&
      spRev().innerHTML.includes("alice") &&
      spRev().innerHTML.includes("bot@host"));

    // F3: clicking outbox row from walkthrough mode resets to item view with no Back to walkthrough
    hRev.click('[data-gp-open-walk="R0800"]');
    for (let i = 0; i < 4; i++) await hRev.flush();
    hRev.click('[data-gp-walk="next"]'); await hRev.flush();
    hRev.click('.gv-outbox-row[data-outbox-id="f0802"]');
    for (let i = 0; i < 4; i++) await hRev.flush();
    check("f0745 F3: outbox click from walkthrough resets to item view cleanly",
      spRev().getAttribute("data-sp-view") === "item" &&
      spRev().getAttribute("data-selected") === "f0802" &&
      !spRev().querySelector('[data-gp-act="back-to-walkthrough"]'));

    // F3: clicking outbox row from walkReturn=true item view clears stale Back to walkthrough
    hRev.click('[data-gp-open-walk="R0800"]');
    for (let i = 0; i < 4; i++) await hRev.flush();
    hRev.click('[data-gp-walk-open="design"]'); await hRev.flush();
    check("f0745 F3 setup: walkReturn Back button visible", !!spRev().querySelector('[data-gp-act="back-to-walkthrough"]'));
    hRev.click('.gv-outbox-row[data-outbox-id="f0802"]');
    for (let i = 0; i < 4; i++) await hRev.flush();
    check("f0745 F3: outbox click from walkReturn item view clears Back to walkthrough",
      spRev().getAttribute("data-sp-view") === "item" &&
      spRev().getAttribute("data-selected") === "f0802" &&
      !spRev().querySelector('[data-gp-act="back-to-walkthrough"]'));
  }

  // 17. f0757: Actions drawer pure helpers (buildActions, corner45Path, renderActionsDrawer), child mouseleave, and drawer scroll redraw.
  {
    const gApi = h.box.LiveApp.make({ esc: s => String(s), mono: s => s, ic: () => "", WSTATE: {}, fmtDur: () => "", ptTime: () => "", pl: () => "", now: () => NOW_MS }).plan;
    const mAct = gApi.buildModel({
      unitsResp: sampleFacts()["/api/units"],
      themesResp: sampleFacts()["/api/themes"],
      approvalsResp: sampleFacts()["/api/approvals"],
      stateResp: sampleFacts()["/api/state"],
      layout: "grand-plan",
      nowMs: NOW_MS,
    });
    const apWithStaged = {
      themes: [{
        id: "ui", project: "z-nile",
        rafts: [
          { id: "R0991", title: "Staged ready", staged: { state: "staged", ready: true, why: "ok" }, tickets: [{ id: "f0020", hash: "hh1" }] },
          { id: "R0992", title: "Unstaged skip", staged: { state: "unstaged", ready: false, why: "no" }, tickets: [] },
        ],
      }],
    };
    const acts = gApi.buildActions(mAct, apWithStaged);
    check("f0757: buildActions emits staged landing and omits unstaged",
      acts.items.some(x => x.kind === "landing" && x.item === "R0991" && x.approveTicket && x.approveTicket.id === "f0020") &&
      !acts.items.some(x => x.item === "R0992"));
    check("f0757: corner45Path returns fixed 18px 45-degree stub",
      gApi.corner45Path(240, 170, 340, 160) === "M240,170 L322,142 L340,160");
    const emptyDrawer = gApi.renderActionsDrawer(acts, { open: true, filter: "question", owner: false });
    check("f0757: renderActionsDrawer shows explicit empty filter state and zero owner buttons in read-only",
      emptyDrawer.includes("No matching actions waiting.") && !emptyDrawer.includes("data-owner-act"));

    // F1 & F2 regressions on mounted Grand Plan
    const hOv = pinNow(H.loadPage({ dir, protocol: "http:", hash: "#/plan", live: true, now: NOW_MS, facts: sampleFacts() }));
    await hOv.flush();
    const riverEl = hOv.elOf(".gv-river");
    const drawerEl = hOv.elOf('[data-region="actions-drawer"]');
    const actCard = hOv.elOf('.gp-act-card[data-trib="ui"]');
    const actTitle = actCard.querySelector(".gp-act-title");
    const tribUi = hOv.elOf('.gp-trib-card[data-col-trib="ui"]');
    let cardTop = 140;
    riverEl.getBoundingClientRect = () => ({ left: 280, top: 60, right: 1100, bottom: 800, width: 820, height: 740, x: 280, y: 60 });
    drawerEl.getBoundingClientRect = () => ({ left: 10, top: 80, right: 260, bottom: 400, width: 250, height: 320, x: 10, y: 80 });
    actCard.getBoundingClientRect = () => ({ left: 10, top: cardTop, right: 240, bottom: cardTop + 60, width: 230, height: 60, x: 10, y: cardTop });
    tribUi.getBoundingClientRect = () => ({ left: 340, top: 160, right: 620, bottom: 320, width: 280, height: 160, x: 340, y: 160 });

    // F1: leaving a child inside .gp-act-card keeps data-active="true" and connector path
    hOv.fire("mouseenter", actCard);
    await hOv.flush();
    check("f0757 F1: mouseenter activates card and draws connector",
      actCard.getAttribute("data-active") === "true" &&
      hOv.all("svg.gp-overlay-svg path.gp-ov-line").length === 1);
    hOv.fire("mouseleave", actTitle);
    await hOv.flush();
    check("f0757 F1: mouseleave on child keeps card active and connector rendered",
      actCard.getAttribute("data-active") === "true" &&
      hOv.all("svg.gp-overlay-svg path.gp-ov-line").length === 1);

    // F2: scrolling .gp-actions-drawer redraws connector path coordinates and skips off-screen cards
    cardTop = 200;
    hOv.fire("scroll", drawerEl);
    await hOv.flush();
    const scrolledPath = hOv.all("svg.gp-overlay-svg path.gp-ov-line")[0];
    check("f0757 F2: scrolling actions drawer updates connector origin coordinates",
      !!scrolledPath && scrolledPath.getAttribute("d") === "M240,230 L322,142 L340,160",
      scrolledPath ? scrolledPath.getAttribute("d") : "none");
    cardTop = 500;
    hOv.fire("scroll", drawerEl);
    await hOv.flush();
    check("f0757 F2: scrolling card outside drawer viewport omits connector path",
      hOv.all("svg.gp-overlay-svg path.gp-ov-line").length === 0);

    // F1: leaving .gp-act-card itself clears active state and connector
    hOv.fire("mouseleave", actCard);
    await hOv.flush();
    check("f0757 F1: mouseleave on card itself clears active state and connector",
      actCard.getAttribute("data-active") === "false" &&
      hOv.all("svg.gp-overlay-svg path.gp-ov-line").length === 0);
  }

  {
    // f0563 review-001 F4: worker badge, project->tributary dropdown, edit draft survival, post-edit Sidepane summary.
    const hIdea = "a".repeat(64);
    const fIdea = {
      "/api/themes": { state: "ok", facts: { version: 1, at: 1000, projects: ["z-nile", "pickman"], themes: [
        { id: "ui", title: "UI", purpose: "", project: "z-nile", counts: {}, workers: [], units: [] },
        { id: "pipeline", title: "Pipeline", purpose: "", project: "z-nile", counts: {}, workers: [], units: [] },
        { id: "maze", title: "Maze", purpose: "", project: "pickman", counts: {}, workers: [], units: [] },
      ] } },
      "/api/units": { state: "ok", facts: { version: 1, at: 1000, commit: "abc1234", sig: "s1", dropped: 0, withdrawn_cut: 0, units: [
        { id: "f0101", kind: "ticket", title: "Old idea title", project: "z-nile", state: "backlog", tributary: "ui", themes: ["ui"], raft: "", members: [], depends_on: [], design_stage: "draft", idea: "queued", idea_stage: "queued", problem: "Old problem", solution: "Old sol", design: [] },
      ] } },
      "/api/approvals": { state: "ok", facts: { version: 2, at: 1000, run: "", scope: "", projects: ["z-nile", "pickman"], themes: [], questions: [] } },
      "/api/state": { seq: 1, now: 1000, workers: [{ id: "w-1@host", cli: "agy", state: "working", mode: "auto", started: 900, heard: 999, can: ["idea/normal"], holds: { unit: "f0101", activity: "idea", since: 950 } }], claims: [{ unit: "f0101", worker: "w-1@host", activity: "idea", since: 950 }] },
      "/api/item/f0101": { state: "ok", item: { id: "f0101", kind: "ticket", title: "Old idea title", project: "z-nile", state: "backlog", status: "new", tributary: "ui", raft: "", members: [], design_stage: "draft", idea: "queued", idea_stage: "queued", captured: true, doc_hash: hIdea, problem: "Old problem", solution: "Old sol", non_goals: "None", depends_on: [], design: [], extra: [], specs: [], guesses: [], reviews: [], refutes: [], open_human: [], rework: [], links: {} } },
    };
    const hF4 = pinNow(H.loadPage({
      dir, protocol: "http:", hash: "#/plan#t=" + tok64, live: true, now: NOW_MS, facts: fIdea,
      fetch: async (url, init) => {
        if (init && init.method === "POST" && url === "/api/ideas/edit") {
          return { ok: true, status: 200, text: async () => JSON.stringify({ ok: true, id: "f0101", hash: "b".repeat(64), scopeChanged: true, scopeLine: 'Scope decision (user, 2026-12-27): "New scope"' }) };
        }
        const key = String(url).split("?")[0];
        if (Object.prototype.hasOwnProperty.call(fIdea, key)) {
          const body = JSON.stringify(fIdea[key]);
          return { ok: true, status: 200, headers: { get: () => "" }, text: async () => body, json: async () => JSON.parse(body) };
        }
        return { ok: false, status: 404, headers: { get: () => "" }, text: async () => "{}" };
      },
    }));
    const fireDoc = (type, target) => {
      for (const l of hF4.box.document._reg.listeners) {
        if (l.on === "document" && l.type === type) l.fn({ type, target, preventDefault() {}, stopPropagation() {} });
      }
    };
    await hF4.flush();
    const riverHtml = hF4.elOf(".gv-river").innerHTML;
    check("f0563 F4: worker badge says Maturing now · w-1 without trailing · idea",
      riverHtml.includes("Maturing now · w-1</span>") && !riverHtml.includes("Maturing now · w-1 · idea"),
      riverHtml.slice(0, 400));
    // Open + Idea modal, type Title, switch Project to pickman -> Tributary options become pickman's.
    hF4.click('[data-gv-act="open-idea"]');
    await hF4.flush();
    const titleEl = hF4.elOf('[data-owner-idea-title]');
    titleEl.value = "Keep my title";
    fireDoc("input", titleEl);
    const projEl = hF4.elOf('[data-owner-idea-project]');
    projEl.value = "pickman";
    fireDoc("change", projEl);
    const tribHtml = hF4.elOf('[data-owner-idea-tributary]').innerHTML;
    check("f0563 F4: + Idea project change repopulates tributary selector without wiping title",
      tribHtml.includes('value="maze"') && !tribHtml.includes('value="pipeline"') && hF4.elOf('[data-owner-idea-title]').value === "Keep my title",
      tribHtml);
    hF4.click('[data-owner-act="idea-cancel"]');
    await hF4.flush();
    // Select f0101, open Sidepane Edit idea, type draft, save, confirm Sidepane header and Summary update.
    hF4.click('.gv-river [data-node-id="f0101"] a[data-gv-link="ticket"]');
    await hF4.flush();
    hF4.click('[data-owner-act="idea-edit-open"]');
    await hF4.flush();
    const edTitle = hF4.elOf('[data-owner-idea-edit-title]');
    const edScope = hF4.elOf('[data-owner-idea-edit-scope]');
    edTitle.value = "Edited idea title";
    fireDoc("input", edTitle);
    edScope.value = "New scope";
    fireDoc("input", edScope);
    hF4.click('[data-owner-act="idea-edit-submit"]');
    await hF4.flush();
    const spAfter = hF4.elOf("#view").innerHTML;
    check("f0563 F4: post-edit 200 OK repaints Sidepane header and Summary immediately",
      spAfter.includes("Edited idea title"),
      "Edited idea title missing after Save");

    // f0563 final-review-001 F2: synthetic "unsorted" never appears in + Idea or Edit idea pickers, and saving an unsorted idea posts tributary "".
    const fUns = {
      "/api/themes": { state: "ok", facts: { version: 1, at: 1000, projects: ["z-nile"], themes: [
        { id: "ui", title: "UI", purpose: "", project: "z-nile", counts: {}, workers: [], units: [] },
        { id: "unsorted", title: "Unsorted", purpose: "", project: "z-nile", counts: {}, workers: [], units: [] },
      ] } },
      "/api/units": { state: "ok", facts: { version: 1, at: 1000, commit: "abc1234", sig: "s1", dropped: 0, withdrawn_cut: 0, units: [
        { id: "f0102", kind: "ticket", title: "Unsorted idea", project: "z-nile", state: "backlog", tributary: "unsorted", themes: ["unsorted"], raft: "", members: [], depends_on: [], design_stage: "draft", idea: "queued", idea_stage: "queued", problem: "P", solution: "S", design: [] },
      ] } },
      "/api/approvals": { state: "ok", facts: { version: 2, at: 1000, run: "", scope: "", projects: ["z-nile"], themes: [], questions: [] } },
      "/api/state": { seq: 1, now: 1000, workers: [], claims: [] },
      "/api/item/f0102": { state: "ok", item: { id: "f0102", kind: "ticket", title: "Unsorted idea", project: "z-nile", state: "backlog", status: "new", tributary: "unsorted", raft: "", members: [], design_stage: "draft", idea: "queued", idea_stage: "queued", captured: false, doc_hash: hIdea, problem: "P", solution: "S", non_goals: "None", depends_on: [], design: [], extra: [], specs: [], guesses: [], reviews: [], refutes: [], open_human: [], rework: [], links: {} } },
    };
    const editPostsF2 = [];
    const hF2 = pinNow(H.loadPage({
      dir, protocol: "http:", hash: "#/plan#t=" + tok64, live: true, now: NOW_MS, facts: fUns,
      fetch: async (url, init) => {
        if (init && init.method === "POST" && url === "/api/ideas/edit") {
          editPostsF2.push(JSON.parse(init.body));
          return { ok: true, status: 200, text: async () => JSON.stringify({ ok: true, id: "f0102", hash: "c".repeat(64), scopeChanged: false, scopeLine: "" }) };
        }
        const key = String(url).split("?")[0];
        if (Object.prototype.hasOwnProperty.call(fUns, key)) {
          const body = JSON.stringify(fUns[key]);
          return { ok: true, status: 200, headers: { get: () => "" }, text: async () => body, json: async () => JSON.parse(body) };
        }
        return { ok: false, status: 404, headers: { get: () => "" }, text: async () => "{}" };
      },
    }));
    await hF2.flush();
    hF2.click('[data-gv-act="open-idea"]');
    await hF2.flush();
    const newTribHtml = hF2.elOf('[data-owner-idea-tributary]').innerHTML;
    check("f0563 final-review F2: + Idea picker omits synthetic unsorted",
      newTribHtml.includes('value="ui"') && !newTribHtml.includes('value="unsorted"'),
      newTribHtml);
    hF2.click('[data-owner-act="idea-cancel"]');
    await hF2.flush();
    hF2.click('.gv-river [data-node-id="f0102"] a[data-gv-link="ticket"]');
    await hF2.flush();
    hF2.click('[data-owner-act="idea-edit-open"]');
    await hF2.flush();
    const edTribEl = hF2.elOf('[data-owner-idea-edit-tributary]');
    const edTribHtml = edTribEl.innerHTML;
    check("f0563 final-review F2: Edit idea picker omits synthetic unsorted and defaults to empty",
      edTribHtml.includes('value="ui"') && !edTribHtml.includes('value="unsorted"') && edTribEl.value === "",
      `${edTribHtml} value=${edTribEl.value}`);
    hF2.click('[data-owner-act="idea-edit-submit"]');
    await hF2.flush();
    check("f0563 final-review F2: saving unsorted idea posts tributary empty string",
      editPostsF2.length === 1 && editPostsF2[0].tributary === "",
      JSON.stringify(editPostsF2));
  }

  // f0850 final-review-001 F4: repeated mismatched hello events invoke location.reload() at most once and close EventSource.
  {
    let reloads = 0;
    let closes = 0;
    const sources = [];
    const hReload = pinNow(H.loadPage({
      dir, protocol: "http:", hash: "#/plan", live: true, now: NOW_MS, facts: f,
      after: (_s, box) => {
        if (!box.__f0850Hooked) {
          box.__f0850Hooked = true;
          box.location.reload = () => { reloads++; };
          box.EventSource = function () {
            this.readyState = 1;
            this.close = () => { closes++; };
            this.addEventListener = () => {};
            sources.push(this);
          };
        }
      },
    }));
    await hReload.flush();
    check("f0850 final-review F4: live.js opened EventSource", sources.length === 1, String(sources.length));
    const es = sources[0];
    es.onmessage({ data: JSON.stringify({ kind: "hello", seq: 1, build: "build-v1" }) });
    check("f0850 final-review F4: first hello does not reload", reloads === 0 && closes === 0, `reloads=${reloads} closes=${closes}`);
    es.onmessage({ data: JSON.stringify({ kind: "hello", seq: 2, build: "build-v2" }) });
    es.onmessage({ data: JSON.stringify({ kind: "hello", seq: 3, build: "build-v2" }) });
    es.onmessage({ data: JSON.stringify({ kind: "hello", seq: 4, build: "build-v3" }) });
    check("f0850 final-review F4: repeated mismatched hello reloads once and closes EventSource",
      reloads === 1 && closes === 1,
      `reloads=${reloads} closes=${closes}`);
  }

  // 17. f0853: .gv-trail-panel in plan.sidepane-run collapses by default as <details> without open.
  {
    const runTrailCheck = async (label, running) => {
      const fTr = sampleFacts({
        "/api/trail/f0020": {
          state: "ok",
          id: "f0020",
          running,
          lines: ["read_file a.js", "run_command ls", "<img src=x onerror=alert(1)>"],
          at: NOW_S - 2,
        },
        "/api/trail/f0021": {
          state: "ok",
          id: "f0021",
          running: false,
          lines: ["read_file b.js"],
          at: NOW_S - 2,
        },
      });
      const hTr = pinNow(H.loadPage({
        dir, protocol: "http:", hash: "#/plan", live: true, now: NOW_MS, facts: fTr,
      }));
      for (let i = 0; i < 4; i++) await hTr.flush();
      hTr.click('.gv-river [data-node-id="f0020"] a[data-gv-link="ticket"]');
      for (let i = 0; i < 6; i++) await hTr.flush();
      const spSlot = hTr.elOf('[data-slot="plan.sidepane-run"]');
      const panel = spSlot.querySelector(".gv-trail-panel");
      const summary = panel && panel.querySelector("summary");
      const pre = panel && panel.querySelector("pre.gv-trail-pre");
      const wantSummary = running ? "Trail log (running)" : "Trail log";
      check("f0853 (" + label + "): .gv-trail-panel renders as collapsed <details> without open",
        !!panel && panel.tagName === "DETAILS" && !panel.hasAttribute("open"),
        panel ? "tag=" + panel.tagName + " open=" + panel.hasAttribute("open") : "missing .gv-trail-panel");
      check("f0853 (" + label + "): summary reads '" + wantSummary + "'",
        !!summary && summary.textContent.trim() === wantSummary,
        summary ? JSON.stringify(summary.textContent) : "missing summary");
      check("f0853 (" + label + "): pre.gv-trail-pre keeps escaped trail lines",
        !!pre && pre.innerHTML.includes("read_file a.js") && pre.innerHTML.includes("run_command ls") && !spSlot.innerHTML.includes("<img src=x"),
        pre ? pre.innerHTML : "missing pre.gv-trail-pre");
      if (running) {
        // Verify capture-phase toggle alone survives full renderView() sidepane repaint.
        panel.setAttribute("open", "");
        hTr.fire("toggle", panel);
        hTr.run("renderView()");
        for (let i = 0; i < 4; i++) await hTr.flush();
        const afterFull = hTr.elOf('[data-slot="plan.sidepane-run"]').querySelector(".gv-trail-panel");
        check("f0853 (running): expanded .gv-trail-panel stays open across full renderView repaint",
          !!afterFull && afterFull.hasAttribute("open") && afterFull.getAttribute("data-trail-id") === "f0020",
          afterFull ? "open=" + afterFull.hasAttribute("open") + " id=" + afterFull.getAttribute("data-trail-id") : "missing after renderView");
        // Verify collapsing syncs from DOM and stays collapsed across 2s poll repaint.
        afterFull.removeAttribute("open");
        hTr.tick(1);
        for (let i = 0; i < 6; i++) await hTr.flush();
        const afterClose = hTr.elOf('[data-slot="plan.sidepane-run"]').querySelector(".gv-trail-panel");
        check("f0853 (running): collapsed .gv-trail-panel stays collapsed across 2s poll repaint",
          !!afterClose && !afterClose.hasAttribute("open") && afterClose.getAttribute("data-trail-id") === "f0020",
          afterClose ? "open=" + afterClose.hasAttribute("open") + " id=" + afterClose.getAttribute("data-trail-id") : "missing after close poll");
        // Verify expanding in DOM without firing toggle survives 2s poll repaint.
        afterClose.setAttribute("open", "");
        hTr.tick(1);
        for (let i = 0; i < 6; i++) await hTr.flush();
        const afterPoll = hTr.elOf('[data-slot="plan.sidepane-run"]').querySelector(".gv-trail-panel");
        check("f0853 (running): expanded .gv-trail-panel stays open across 2s poll repaint",
          !!afterPoll && afterPoll.tagName === "DETAILS" && afterPoll.hasAttribute("open") && afterPoll.getAttribute("data-trail-id") === "f0020",
          afterPoll ? "open=" + afterPoll.hasAttribute("open") + " id=" + afterPoll.getAttribute("data-trail-id") : "missing after poll");
        // Verify switching items resets expanded state to collapsed by default.
        hTr.click('.gv-river [data-node-id="f0021"] a[data-gv-link="ticket"]');
        for (let i = 0; i < 6; i++) await hTr.flush();
        const switched = hTr.elOf('[data-slot="plan.sidepane-run"]').querySelector(".gv-trail-panel");
        check("f0853 (running): switching to f0021 resets .gv-trail-panel to collapsed",
          !!switched && !switched.hasAttribute("open") && switched.getAttribute("data-trail-id") === "f0021",
          switched ? "open=" + switched.hasAttribute("open") + " id=" + switched.getAttribute("data-trail-id") : "missing f0021 panel");
      }
    };
    await runTrailCheck("running", true);
    await runTrailCheck("stopped", false);
  }

  // 18. d0862: #gp-overlay-svg river clipPath, vertical target bounds omission (no ty clamping), and sidepane-selection hover suppression.
  {
    const fOv = sampleFacts();
    fOv["/api/units"].facts.units = [
      { id: "f0301", kind: "ticket", title: "UI item", project: "z-nile", state: "backlog", tributary: "ui", themes: ["ui"], raft: "", members: [], depends_on: [], risk: "normal", since: NOW_S - 100 },
      { id: "f0302", kind: "ticket", title: "Gate item", project: "z-nile", state: "active", tributary: "gate", themes: ["gate"], raft: "", members: [], depends_on: [], risk: "normal", since: NOW_S - 50 },
    ];
    fOv["/api/themes"].facts.themes = [];
    fOv["/api/approvals"].facts = {
      version: 2, at: NOW_S, run: "", scope: "", projects: ["z-nile"],
      questions: [
        { id: "f0302", title: "Gate question", project: "z-nile", tributary: "gate", source: "questions.md", sha256: "qsha-ov", answered: false, sections: [] },
      ],
      themes: [{
        id: "ui", project: "z-nile", title: "UI", purpose: "UI",
        rafts: [{ id: "f0301", title: "UI approval", single: true, themes: ["ui"], tickets: [{ id: "f0301", title: "UI approval", hash: "h301", why: "waiting", place: "origin/main", idea: { problem: "P", solution: "S" }, design: [], extra: [], guesses: [], reviews: [], links: {} }] }],
      }],
    };
    const hOv = pinNow(H.loadPage({ dir, protocol: "http:", hash: "#/plan", live: true, now: NOW_MS, facts: fOv }));
    await hOv.flush();

    let t1Top = 180;
    const elProto = Object.getPrototypeOf(hOv.elOf(".gv-river"));
    const origGetBCR = elProto.getBoundingClientRect;
    elProto.getBoundingClientRect = function () {
      if (this.classList && this.classList.contains("gv-river")) {
        return { left: 280, top: 120, right: 1080, bottom: 760, width: 800, height: 640, x: 280, y: 120 };
      }
      if (this.getAttribute && this.getAttribute("data-region") === "actions-drawer") {
        return { left: 10, top: 80, right: 260, bottom: 760, width: 250, height: 680, x: 10, y: 80 };
      }
      if (this.getAttribute && this.getAttribute("data-act-item") === "f0301") {
        return { left: 16, top: 140, right: 240, bottom: 200, width: 224, height: 60, x: 16, y: 140 };
      }
      if (this.getAttribute && this.getAttribute("data-act-item") === "f0302") {
        return { left: 16, top: 220, right: 240, bottom: 280, width: 224, height: 60, x: 16, y: 220 };
      }
      if (this.getAttribute && this.getAttribute("data-col-trib") === "ui") {
        return { left: 340, top: t1Top, right: 620, bottom: t1Top + 160, width: 280, height: 160, x: 340, y: t1Top };
      }
      if (this.getAttribute && this.getAttribute("data-col-trib") === "gate") {
        return { left: 650, top: 260, right: 930, bottom: 420, width: 280, height: 160, x: 650, y: 260 };
      }
      return origGetBCR ? origGetBCR.call(this) : { left: 0, top: 0, right: 0, bottom: 0, width: 0, height: 0, x: 0, y: 0 };
    };
    try {
      const river = hOv.elOf(".gv-river");
      const c1 = hOv.elOf('.gp-act-card[data-act-item="f0301"]');

      // River clipPath wraps emitted paths
      hOv.fire("mouseenter", c1);
      await hOv.flush();
      const svgOv = hOv.elOf("#gp-overlay-svg");
      const clipRect = svgOv && svgOv.querySelector("clipPath#gp-river-clip rect");
      const clipG = svgOv && svgOv.querySelector('g[clip-path="url(#gp-river-clip)"]');
      check("d0862: #gp-overlay-svg emits clipPath#gp-river-clip matching .gv-river",
        !!clipRect &&
        clipRect.getAttribute("x") === "280" &&
        clipRect.getAttribute("y") === "120" &&
        clipRect.getAttribute("width") === "800" &&
        clipRect.getAttribute("height") === "640" &&
        !!clipG && clipG.querySelectorAll("path.gp-ov-line").length === 1);

      // Vertically out-of-bounds target omitted (above and below), in-bounds near top and bottom edges unclamped
      t1Top = 100; // < vr.top + 4 (124)
      hOv.fire("scroll", river);
      await hOv.flush();
      check("d0862: target scrolled above .gv-river is omitted", hOv.all("#gp-overlay-svg path.gp-ov-line").length === 0);
      t1Top = 758; // > vr.bottom - 4 (756)
      hOv.fire("scroll", river);
      await hOv.flush();
      check("d0862: target scrolled below .gv-river is omitted", hOv.all("#gp-overlay-svg path.gp-ov-line").length === 0);
      t1Top = 126; // vr.top + 6 (inside bounds, would have been clamped to 132)
      hOv.fire("scroll", river);
      await hOv.flush();
      const unclampedTop = hOv.all("#gp-overlay-svg path.gp-ov-line");
      check("d0862: in-bounds near-top target uses unclamped ty",
        unclampedTop.length === 1 && unclampedTop[0].getAttribute("d") === "M240,170 L322,108 L340,126",
        unclampedTop[0] ? unclampedTop[0].getAttribute("d") : "no path");
      t1Top = 754; // vr.bottom - 6 (inside bounds, would have been clamped to 748)
      hOv.fire("scroll", river);
      await hOv.flush();
      const unclampedBot = hOv.all("#gp-overlay-svg path.gp-ov-line");
      check("d0862: in-bounds near-bottom target uses unclamped ty",
        unclampedBot.length === 1 && unclampedBot[0].getAttribute("d") === "M240,170 L322,736 L340,754",
        unclampedBot[0] ? unclampedBot[0].getAttribute("d") : "no path");

      // Immediate sidepane-change redraws (no mouseleave/scroll/mouseenter needed):
      // While hovering f0301 (1 path active), clicking f0302 in river immediately suppresses the hover connector
      hOv.click('.gv-river [data-node-id="f0302"] a[data-gv-link="ticket"]');
      await hOv.flush();
      check("d0862: opening different item in sidepane immediately suppresses active hover connector",
        hOv.all("#gp-overlay-svg path.gp-ov-line").length === 0);
      // Hovering matching item f0302 draws connector
      hOv.fire("mouseenter", hOv.elOf('.gp-act-card[data-act-item="f0302"]'));
      await hOv.flush();
      check("d0862: hovering matching sidepane item draws connector",
        hOv.all("#gp-overlay-svg path.gp-ov-line").length === 1);
      // Re-hovering f0301 while f0302 is open stays suppressed
      hOv.fire("mouseenter", hOv.elOf('.gp-act-card[data-act-item="f0301"]'));
      await hOv.flush();
      check("d0862: re-hovering f0301 while f0302 open stays suppressed",
        hOv.all("#gp-overlay-svg path.gp-ov-line").length === 0);
      // Switching sidepane to trib view (openTribDetail -> paintPlan(true)) immediately restores hover connector without scroll/mouseenter
      hOv.click('[data-gp-open-trib="ui"]');
      await hOv.flush();
      check("d0862: switching sidepane to trib view immediately restores hover connector",
        hOv.all("#gp-overlay-svg path.gp-ov-line").length === 1);

      // Lines: Bus mode renders all visible connectors even when an item sidepane is open
      hOv.click('.gv-river [data-node-id="f0302"] a[data-gv-link="ticket"]');
      await hOv.flush();
      check("d0862: sidepane open on f0302 before switching to bus mode",
        hOv.elOf(".gv-sidepane").getAttribute("data-selected") === "f0302");
      hOv.click('[data-gv-act="gp-lines-toggle"]');
      await hOv.flush();
      check("d0862: Lines: Bus renders both connectors while item sidepane is open",
        hOv.all("#gp-overlay-svg path.gp-ov-line").length === 2,
        String(hOv.all("#gp-overlay-svg path.gp-ov-line").length));
    } finally {
      elProto.getBoundingClientRect = origGetBCR;
    }
  }

  // f0872: pure R.shell edge cases (g-chord expiry/cancellation, contenteditable="false", whitespace-only ids)
  {
    const shell = h.box.LiveApp.make({ esc: h.box.esc, mono: h.box.mono, ic: h.box.ic, WSTATE: h.box.WSTATE, fmtDur: h.box.fmtDur, ptTime: h.box.ptTime, pl: h.box.pl, now: () => NOW_MS }).shell;
    const gStart = shell.handleKey({ pendingGAt: 0 }, { key: "g" }, 1000);
    check("f0872: g sets pendingGAt", gStart.consumed === true && gStart.navigateTo === null && gStart.state.pendingGAt === 1000);
    const atBoundary = shell.handleKey(gStart.state, { key: "i" }, 2000);
    check("f0872: g+i at exactly 1000ms navigates to inbox", atBoundary.consumed === true && atBoundary.navigateTo === "inbox" && atBoundary.state.pendingGAt === 0);
    const expired = shell.handleKey(gStart.state, { key: "i" }, 2001);
    check("f0872: g+i at 1001ms expires without navigating", expired.consumed === false && expired.navigateTo === null && expired.state.pendingGAt === 0);
    const cancelled = shell.handleKey(gStart.state, { key: "x" }, 1200);
    check("f0872: g+x cancels pending chord", cancelled.consumed === false && cancelled.navigateTo === null && cancelled.state.pendingGAt === 0);
    const afterCancel = shell.handleKey(cancelled.state, { key: "i" }, 1300);
    check("f0872: i after cancelled g does not navigate", afterCancel.consumed === false && afterCancel.navigateTo === null);
    const ceFalse = { tagName: "DIV", isContentEditable: false, getAttribute: k => (k === "contenteditable" ? "false" : null), closest: () => ({ getAttribute: () => "false" }) };
    check("f0872: isEditableTarget false for contenteditable=false", shell.isEditableTarget(ceFalse) === false);
    const ceTrue = { tagName: "DIV", isContentEditable: false, getAttribute: () => null, closest: () => ({ getAttribute: () => "true" }) };
    check("f0872: isEditableTarget true for ancestor contenteditable=true", shell.isEditableTarget(ceTrue) === true);
    check("f0872: inboxBadgeCount ignores whitespace-only ids", shell.inboxBadgeCount({
      state: "ok",
      facts: {
        themes: [{ rafts: [{ tickets: [{ id: "   " }, { id: "" }] }] }],
        questions: [{ id: "\t\n" }],
      },
    }) === 0);
  }

  // f0872: top-bar plan-scoped actions from non-plan views switch cleanly to plan, and Escape does not clobber #/inbox
  {
    const hSh = pinNow(H.loadPage({ dir, protocol: "http:", hash: "#/inbox", live: true, now: NOW_MS, facts: sampleFacts() }));
    await hSh.flush();
    hSh.run("renderView();");
    await hSh.flush();
    const stateSnap = () => ({
      hash: hSh.box.location.hash,
      activeView: hSh.elOf("#pg-body .shell-views").getAttribute("data-active-view"),
      currentTab: (hSh.elOf('#top nav.shell-nav [aria-current="page"]') || { getAttribute: () => "" }).getAttribute("data-shell-view"),
      planHidden: hSh.elOf('[data-shell-panel="plan"]').hidden,
    });
    const s0 = stateSnap();
    check("f0872: starts on inbox", s0.hash === "#/inbox" && s0.activeView === "inbox" && s0.currentTab === "inbox" && s0.planHidden === true, JSON.stringify(s0));

    hSh.click('#top [data-gv-act="open-setup"]');
    await hSh.flush();
    const sSetup = stateSnap();
    check("f0872: open-setup from inbox switches to plan with consistent hash/tab/panel",
      sSetup.hash === "#/plan" && sSetup.activeView === "plan" && sSetup.currentTab === "plan" && sSetup.planHidden === false, JSON.stringify(sSetup));
    check("f0872: open-setup from inbox opens setup drawer",
      !!(hSh.elOf('[data-drawer="setup"]') && hSh.elOf('[data-drawer="setup"]').getAttribute("data-open") === "true"));

    // Go back to inbox while stats pane is open, then press Escape: must stay on #/inbox
    hSh.click('#top [data-gv-act="toggle-stats"]');
    await hSh.flush();
    hSh.go("#/inbox");
    await hSh.flush();
    hSh.fire("keydown", hSh.doc, { key: "Escape" });
    await hSh.flush();
    const sEsc = stateSnap();
    check("f0872: Escape on inbox keeps hash/tab/panel on inbox",
      sEsc.hash === "#/inbox" && sEsc.activeView === "inbox" && sEsc.currentTab === "inbox" && sEsc.planHidden === true, JSON.stringify(sEsc));

    // Clicking toggle-stats from inbox switches to plan and opens stats pane; clicking again toggles it closed on plan
    hSh.click('#top [data-gv-act="toggle-stats"]');
    await hSh.flush();
    const sSt1 = stateSnap();
    check("f0872: toggle-stats from inbox switches to plan",
      sSt1.hash === "#/plan" && sSt1.activeView === "plan" && sSt1.currentTab === "plan" && sSt1.planHidden === false, JSON.stringify(sSt1));
    hSh.click('#top [data-gv-act="toggle-stats"]');
    await hSh.flush();
    const sSt2 = stateSnap();
    check("f0872: second toggle-stats stays consistently on plan",
      sSt2.hash === "#/plan" && sSt2.activeView === "plan" && sSt2.currentTab === "plan" && sSt2.planHidden === false, JSON.stringify(sSt2));

    // Clicking focus-running from inbox switches to plan
    hSh.go("#/inbox");
    await hSh.flush();
    hSh.click('#top [data-gv-act="focus-running"]');
    await hSh.flush();
    const sRun = stateSnap();
    check("f0872: focus-running from inbox switches to plan",
      sRun.hash === "#/plan" && sRun.activeView === "plan" && sRun.currentTab === "plan" && sRun.planHidden === false, JSON.stringify(sRun));
  }

  process.exit(failed ? 1 : 0);
})().catch(e => { console.error("app-live crashed: " + (e && e.stack || e)); process.exit(1); });
