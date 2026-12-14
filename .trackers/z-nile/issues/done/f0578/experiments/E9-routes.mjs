// E9: does the page, with live.js, load with no console error for every route of the registry from file:// and over http, in
// light and dark? Each route is loaded through the acceptance harness, ticked 3 times, and registry.errors read. The routes are
// the page's own SURFACES (a registry row's route) when the page has a registry, else the Design's table (today's page).
// Usage: ZN_APP_DIR=<z-nile/app> node E9-routes.mjs   (exit 1 when any route logs an error)
import { loadPage } from "../acceptance/page-harness.mjs";
const DESIGN = ["#/themes", "#/approvals", "#/workers", "#/worker/claude-66554@M5-Max", "#/queue/d0328:final-review", "#/stats", "#/stat/throughput", "#/event/1", "#/tickets", "#/rafts", "#/ticket/f0578", "#/raft/R0001", "#/tributary/board-and-provenance", "#/guess/f0421/1", "#/board", "#/setup", "#/coverage", ""];
const facts = {
  "/api/state": { workers: [], claims: [], banners: { off: true } },
  "/api/units": { ok: true, units: [{ id: "f0578", kind: "issue", type: "feature", title: "One", state: "active", path: "x" }, { id: "R0001", kind: "raft", type: "chore", title: "Raft", state: "backlog", path: "y" }] },
  "/api/themes": { ok: true, themes: [{ name: "board-and-provenance", purpose: "p", units: [] }] },
  "/api/approvals": { ok: true, waiting: [] },
};
const probe = loadPage({ protocol: "file:", hash: "#/approvals" });
let routes = DESIGN;
try { const rows = probe.json("typeof SURFACES === 'undefined' ? null : SURFACES"); if (rows) routes = Array.from(new Set(rows.map(r => r.route).filter(Boolean).concat(["#/rafts", ""]))); } catch (e) { /* today's page */ }
let bad = 0, n = 0;
for (const protocol of ["file:", "http:"]) for (const theme of ["light", "dark"]) for (const hash of routes) {
  const p = loadPage({ protocol, hash, live: true, facts });
  p.doc.documentElement.setAttribute("data-theme", theme);
  await p.flush(); p.tick(3); await p.flush();
  n++;
  if (p.registry.errors.length) { bad++; console.log("ERR", protocol, theme, hash || "(empty)", p.registry.errors.slice(0, 3).join(" | ")); }
}
console.log(n + " loads, " + bad + " with errors");
process.exit(bad ? 1 : 0);
