// E1: does today's index.html (and live.js) load and render in the acceptance harness's stub DOM, from file: and over http:?
import { loadPage } from "../acceptance/page-harness.mjs";
for (const [protocol, hash, live] of [["file:", "#/approvals", false], ["file:", "#/workers", false], ["file:", "#/stats", false], ["file:", "#/tickets", false], ["file:", "#/ticket/f0421", false], ["http:", "#/ticket/c0001", true], ["http:", "#/workers", true]]) {
  try {
    const p = loadPage({ protocol, hash, live });
    p.tick(3);
    const h = p.html();
    console.log(protocol, hash, live ? "+live" : "", "ok, chars:", h.length, "errors:", p.registry.errors.length, "intervals:", p.registry.intervals.length, "badge:", (p.registry.els["#srcbadge"] || {}).innerHTML || "-");
  } catch (e) { console.log(protocol, hash, "THREW", e && e.stack ? e.stack.split("\n").slice(0, 3).join(" | ") : e); }
}
