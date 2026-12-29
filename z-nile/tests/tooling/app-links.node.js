"use strict";
// f0630: universal project/tributary/raft/ticket linkification, MD.safe cache isolation, and XSS escaping checks.
// Usage: node app-links.node.js <app folder>
const H = require("./app-page-harness.js");

const dir = process.argv[2];
if (!dir) { console.error("usage: node app-links.node.js <app folder>"); process.exit(2); }

let failed = 0;
function check(name, ok, detail) {
  if (!ok) { failed++; console.error("FAIL " + name + (detail ? ": " + detail : "")); }
}

const NOW_MS = Date.parse("2026-11-18T12:00:00Z");
const NOW_S = NOW_MS / 1000;
const HOSTILE = '"><img src=x onerror=1>';

const UNITS = [
  { id: "c0010", kind: "ticket", title: "Done one", project: "z-nile", state: "done", tributary: "ui", themes: ["ui"], raft: "", members: [], depends_on: [], risk: "easy", since: NOW_S - 86400 },
  {
    id: "f0020", kind: "ticket", title: "Active card", project: "z-nile", state: "active", tributary: "ui", themes: ["ui"], raft: "", members: [], depends_on: ["c0010"], risk: "risky",
    problem: "Check project pickman, project arcade, tributary engine, raft R0020, ticket f0030, missing f0999, hostile " + HOSTILE,
    solution: "Link safely.",
    design: [{ heading: "Design", text: "Links to f0030 and pickman.", size: 30 }],
  },
  { id: "R0020", kind: "raft", title: "Pickman raft", project: "pickman", state: "active", tributary: "gameplay", themes: ["gameplay"], raft: "", members: ["c0026", "c0025"], depends_on: [], risk: "normal" },
  { id: "c0025", kind: "ticket", title: "Member A", project: "pickman", state: "active", tributary: "gameplay", themes: ["gameplay"], raft: "R0020", members: [], depends_on: [], risk: "normal" },
  { id: "c0026", kind: "ticket", title: "Member B", project: "pickman", state: "active", tributary: "gameplay", themes: ["gameplay"], raft: "R0020", members: [], depends_on: ["c0025"], risk: "normal" },
  { id: "f0030", kind: "ticket", title: "Blocked", project: "z-nile", state: "backlog", tributary: "engine", themes: ["engine"], raft: "", members: [], depends_on: ["f0020"], risk: "normal" },
  { id: "f0043", kind: "ticket", title: "Arcade only", project: "arcade", state: "backlog", tributary: "engine", themes: ["engine"], raft: "", members: [], depends_on: [], risk: "easy" },
];

const FACTS = {
  "/api/state": { seq: 1, now: NOW_S, workers: [], claims: [] },
  "/api/units": { state: "ok", facts: { version: 1, at: NOW_S - 10, commit: "abc", sig: "sig-links", withdrawn_cut: 0, dropped: 0, units: UNITS } },
  "/api/themes": {
    state: "ok",
    facts: {
      version: 1, at: NOW_S - 10, live: true, approvalsScope: "", commit: "abc", dropped: 0,
      themes: [
        { id: "ui", project: "z-nile", title: "UI", purpose: "UI", counts: {}, workers: [], units: [] },
        { id: "engine", project: "z-nile", title: "Engine", purpose: "Engine", counts: {}, workers: [], units: [] },
        { id: "gameplay", project: "pickman", title: "Gameplay", purpose: "Gameplay", counts: {}, workers: [], units: [] },
      ],
    },
  },
  "/api/approvals": {
    state: "ok",
    facts: {
      version: 2, at: NOW_S - 5, run: "r1", scope: "",
      themes: [{
        id: "engine", project: "z-nile", title: "Engine", purpose: "Engine",
        rafts: [{ id: "f0030", title: "Blocked", single: true, themes: ["engine"], tickets: [{ id: "f0030", title: "Blocked", hash: "h1", why: "waiting", place: "origin/main", idea: { problem: "P", solution: "S" }, design: [], extra: [], guesses: [], reviews: [], links: {} }] }],
      }],
    },
  },
};

(async () => {
  const h = H.loadPage({ dir, protocol: "http:", hash: "#/plan", live: true, now: NOW_MS, facts: FACTS });
  await h.flush();

  // 1. MD.safe cache isolation between linkProjects: false and true
  const cache = h.json(`(() => {
    const R = LiveApp.make({ esc, mono, ic, WSTATE, fmtDur, ptTime, pl, now: () => ${NOW_MS} });
    const sample = "See project pickman and arcade plus f0020.";
    const base = { units: LIVE.un, approvals: LIVE.ap.resp, themes: LIVE.th.resp, now: ${NOW_MS} };
    const off1 = R.md.safe(sample, R.links.ctx(Object.assign({}, base, { linkProjects: false })).opt);
    const on1 = R.md.safe(sample, R.links.ctx(Object.assign({}, base, { linkProjects: true })).opt);
    const off2 = R.md.safe(sample, R.links.ctx(Object.assign({}, base, { linkProjects: false })).opt);
    const hrefOk = R.md.hrefOf("#/project/pickman", R.links.ctx(Object.assign({}, base, { linkProjects: true })).known) === "#/project/pickman";
    return {
      off1: off1.includes("#/project/"),
      onPick: on1.includes('href="#/project/pickman"'),
      onArc: on1.includes('href="#/project/arcade"'),
      off2: off2.includes("#/project/"),
      hrefOk,
    };
  })()`);
  check("linkProjects: false emits no #/project/ link", cache.off1 === false);
  check("linkProjects: true emits #/project/pickman", cache.onPick === true);
  check("linkProjects: true resolves units-only #/project/arcade", cache.onArc === true);
  check("subsequent linkProjects: false stays unpoisoned", cache.off2 === false);
  check("md.hrefOf validates #/project/pickman", cache.hrefOk === true);

  // 2. River card project links and column header tributary links toggle filters
  const projLink = h.elOf('.gv-river a[href="#/project/pickman"]');
  check("river card links #/project/pickman", !!projLink && projLink.getAttribute("href") === "#/project/pickman");
  h.click(projLink);
  await h.flush();
  check("clicking #/project/pickman activates filter", h.elOf('[data-gv-filter="project"][data-value="pickman"]').getAttribute("aria-pressed") === "true");
  h.click('.gv-river a[href="#/project/pickman"]');
  await h.flush();
  check("clicking #/project/pickman again clears filter", h.elOf('[data-gv-filter="project"][data-value="pickman"]').getAttribute("aria-pressed") === "false");

  const tribLink = h.elOf('.gv-river a[href="#/tributary/engine"]');
  check("river column links #/tributary/engine", !!tribLink && tribLink.getAttribute("href") === "#/tributary/engine");
  h.click(tribLink);
  await h.flush();
  check("clicking #/tributary/engine activates filter", h.elOf('[data-gv-filter="tributary"][data-value="engine"]').getAttribute("aria-pressed") === "true");
  h.click('[data-gv-filter="tributary"][data-value="engine"]');
  await h.flush();

  // 3. Clicking ticket opens Sidepane with linkified project, tributary, raft, ticket, md-miss, and escaped XSS
  h.click('.gv-river [data-node-id="f0020"] a[data-gv-link="ticket"]');
  await h.flush();
  const spHtml = h.elOf(".gv-sidepane").innerHTML;
  check("Sidepane linkifies #/project/pickman", spHtml.includes('href="#/project/pickman"'));
  check("Sidepane linkifies #/project/arcade", spHtml.includes('href="#/project/arcade"'));
  check("Sidepane linkifies #/tributary/engine", spHtml.includes('href="#/tributary/engine"'));
  check("Sidepane linkifies #/raft/R0020", spHtml.includes('href="#/raft/R0020"'));
  check("Sidepane linkifies f0030", spHtml.includes('href="#/approvals/f0030"') || spHtml.includes('href="#/ticket/f0030"'));
  check("Sidepane marks unknown f0999 as md-miss", spHtml.includes('class="md-miss"') && spHtml.includes("f0999"));
  check("Sidepane escapes hostile XSS payload", !spHtml.includes("<img src=x") && spHtml.includes("&lt;img src=x onerror=1&gt;"));

  // 4. F7: Raft Sidepane lists members in topological order (c0025 before c0026)
  h.click('.gv-river [data-node-id="R0020"] a[data-gv-link="raft"]');
  await h.flush();
  const r20Sp = h.elOf(".gv-sidepane .gv-sp-body").innerHTML;
  check("Sidepane lists R0020 members topologically (c0025 before c0026)", r20Sp.indexOf("c0025") >= 0 && r20Sp.indexOf("c0025") < r20Sp.indexOf("c0026"), r20Sp);

  // 5. Zero nested interactive elements
  const bad = [];
  const scan = (n, anc) => {
    if (n.tag === "a" || n.tag === "button") {
      if (anc) bad.push(n.tag + " inside " + anc);
      anc = n.tag;
    }
    for (const k of n.kids || []) scan(k, anc);
  };
  scan(H.parse(h.elOf("#pg-body").innerHTML), null);
  check("zero nested interactive elements in Grand Plan", bad.length === 0, bad.join(", "));

  process.exit(failed ? 1 : 0);
})().catch(e => { console.error("app-links crashed: " + (e && e.stack || e)); process.exit(1); });
