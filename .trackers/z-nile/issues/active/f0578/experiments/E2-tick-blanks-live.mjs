// E2: does the simulation tick blank a live ticket page today (the captured bug)? Over http, the reader follows a link to
// #/ticket/c0001 (a hashchange runs the page's applyRoute), the live layer paints the detail, then the simulation ticks.
import vm from "node:vm";
import { loadPage } from "../acceptance/page-harness.mjs";
const unit = o => Object.assign({ kind: "ticket", title: "", project: "p", state: "backlog", tributary: "alpha", themes: ["alpha"], raft: "", members: [], depends_on: [] }, o);
const UNITS = { version: 1, at: 1000, commit: "abc1234", sig: "s", dropped: 0, withdrawn_cut: 0, units: [unit({ id: "c0001", title: "Open one LIVE-TITLE", problem: "P", solution: "S", design: [] })] };
const p = loadPage({ protocol: "http:", hash: "#/themes", live: true, facts: { "/api/units": { state: "ok", facts: UNITS }, "/api/state": { seq: 1, now: 1, workers: [], claims: [] } } });
await p.flush();
p.box.location.hash = "#/ticket/c0001";
vm.runInContext("applyRoute()", p.box);
await p.flush();
const body = () => p.elOf("#pg-body").innerHTML;
console.log("after the route, the live title is shown:", body().includes("LIVE-TITLE"));
let lost = -1;
for (let i = 1; i <= 40; i++) { p.tick(1); if (!body().includes("LIVE-TITLE")) { lost = i; break; } }
console.log("ticks until the live page was replaced:", lost, "| body now:", JSON.stringify(body().slice(0, 100)));
