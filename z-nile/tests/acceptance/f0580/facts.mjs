// f0580 acceptance: what the design pins (f0580.md, Design): the fourteen new parts, where each shows, their owners, which are
// provisional, the three enriched blocks, the surfaces f0578 and f0579 registered (whose rows f0580 keeps), and the stats
// explorer's choices. Shared by the f0580 tests; nothing here reads or writes a file.

/** The new registry rows: id, owner, the route it shows on, provisional layout. */
export const NEW = [
  ["approvals.guesses", "f0482", "#/approvals", false],
  ["approvals.questions", "f0482", "#/approvals", false],
  ["approvals.rework", "f0482", "#/approvals", false],
  ["approvals.idea", "f0482", "#/approvals", false],
  ["approvals.explainer", "f0562", "#/approvals", false],
  ["approvals.staged", "f0562", "#/approvals", false],
  ["approvals.diff", "f0565", "#/approvals", true],
  ["approvals.rulings", "f0564", "#/approvals", true],
  ["approvals.passkey", "f0567", "#/approvals", true],
  ["ticket.triage", "f0564", "#/ticket/f0578", true],
  ["workers.claims", "f0566", "#/workers", false],
  ["workers.spawn", "f0566", "#/workers", false],
  ["stats.explorer", "f0446", "#/stats", false],
  ["ideas.attach", "f0438", "#/ideas", true],
];
/** Other routes a new part shows on: the item reader shows approvals.diff (its row's `also`). */
export const ALSO = [["approvals.diff", "#/designs/c0553"], ["approvals.diff", "#/raftlist/R0281"], ["ideas.attach", "#/ideas/d0593"], ["ticket.triage", "#/ticket/d0331"]];
/** The enriched blocks, their owners, and what each keeps of today's (f0578's KEEPS: headings, buttons, acts). */
export const ENRICHED = {
  "approvals.actions": { owner: "f0482", route: "#/approvals", buttons: ["Approve ticket", "Ask about this", "Back", "Change this", "Looks right", "Next", "Send back"], acts: ["approve", "ask", "change", "fine", "g", "next", "prev", "sendback"] },
  "workers.queue": { owner: "f0566", route: "#/workers", headings: ["Waiting for a worker", "Waiting for your approval"], buttons: ["Open in Approvals", "Talk"], acts: ["goappr", "talk"] },
  talk: { owner: "f0432", route: "#/tickets", headings: ["Talk it through"], buttons: ["Copy", "Open in terminal"], acts: ["copy", "pop-close", "term-open"] },
};
/** The rows f0578 and f0579 registered, with their owners and routes: f0580 changes none of them. */
export const KEPT = [
  ["themes", "f0437", "#/themes"], ["approvals", "f0437", "#/approvals"], ["approvals.actions", "f0482", "#/approvals"], ["approvals.chat", null, "#/approvals"],
  ["approvals.filter", null, "#/approvals"], ["workers", "f0437", "#/workers"], ["workers.queue", "f0566", "#/workers"], ["worker", null, "#/worker/claude-66554@M5-Max"],
  ["queue", null, "#/queue/d0328:final-review"], ["stats", "f0446", "#/stats"], ["stat", null, "#/stat/throughput"], ["event", null, "#/event/1"],
  ["tickets", "f0565", "#/tickets"], ["ticket", "f0437", "#/ticket/f0578"], ["raft", "f0437", "#/raft/R0001"], ["tributary", "f0437", "#/tributary/board-and-provenance"],
  ["guess", null, "#/guess/f0421/1"], ["board", null, "#/board"], ["setup", "f0483", "#/setup"], ["talk", "f0432", null], ["terminal", null, null],
  ["coverage", "f0578", "#/coverage"], ["ideas", "f0563", "#/ideas"], ["flow", "f0565", "#/flow"], ["designs", "f0565", "#/designs"], ["raftlist", "f0565", "#/raftlist"],
  ["reader", "f0565", "#/designs/c0553"],
];
/** The rail's entries before f0580 (NAV ids): f0580 adds none and removes none. */
export const NAV_IDS = ["themes", "ideas", "approvals", "workers", "stats", "flow", "designs", "raftlist", "tickets", "board", "setup", "coverage"];
/** The one-key shortcuts (f0482): key, the surface that holds the control, and the control's act. */
export const KEYS = [["a", "approvals.actions", "approve"], ["r", "approvals.rework", "rw-open"], ["q", "approvals.questions", "qanswer"], ["i", "approvals.idea", "idea-open"]];
/** The stats explorer's selectors (f0446): id, how many choices, a choice that must be there, one that must not. */
export const EXPLORER = [
  ["st-measure", 29, "list_usd", "raft"],
  ["st-divide", 11, "landed_line", "raft"],
  ["st-slice", 13, "tributary", "raft"],
  ["st-range", 6, "90d", "raft"],
];
export const BUCKETS = ["hour", "day", "week", "month", "year"];
export const TABLE = ["Slice", "Value", "First pass", "Review finding", "Send-back", "Defect", "Rework total", "Rework %", "Cache hit %"];
/** The attachment types f0438 accepts, by sample file name, and one it refuses. */
export const ATTACH = { ok: [["sketch.png", "image/png", "image"], ["notes.md", "text/markdown", "md"], ["mockup.html", "text/html", "html"]], refused: ["report.pdf", "application/pdf"] };
