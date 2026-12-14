// f0578 acceptance: the facts the stub daemon answers with, and f0578's own surface rows (f0578.md, Design, "The initial
// surfaces"). The tests check these rows by membership only: every count and list of surfaces (how many, which are live,
// which have a block, whose owners the fake tracker holds) is read from the page's SURFACES registry and live.js's table, so a
// ticket that adds a surface changes no count here (c0596). Shared by the f0578 tests; nothing here reads or writes a file.

/** f0578's own surfaces: id, owner (null is none) and whether f0578 leaves it live or mock. */
export const SURFACES = [
  ["themes", "f0437", "live"],
  ["approvals", "f0437", "live"],
  ["approvals.actions", "f0482", "mock"],
  ["approvals.chat", null, "mock"],
  ["approvals.filter", null, "mock"],
  ["workers", "f0437", "live"],
  ["workers.queue", "f0566", "mock"],
  ["worker", null, "mock"],
  ["queue", null, "mock"],
  ["stats", "f0446", "mock"],
  ["stat", null, "mock"],
  ["event", null, "mock"],
  ["tickets", "f0565", "mock"],
  ["ticket", "f0437", "live"],
  ["raft", "f0437", "live"],
  ["tributary", "f0437", "live"],
  ["guess", null, "mock"],
  ["board", null, "mock"],
  ["setup", "f0483", "live"],
  ["talk", "f0432", "mock"],
  ["terminal", null, "mock"],
  ["coverage", "f0578", "live"],
];
export const LIVE_IDS = SURFACES.filter(s => s[2] === "live").map(s => s[0]).sort();
export const MOCK_IDS = SURFACES.filter(s => s[2] === "mock").map(s => s[0]).sort();
export const OWNER = Object.fromEntries(SURFACES.map(s => [s[0], s[1]]));
/** The only top-level names the kit may declare (f0578.md, Design, "The page"). */
export const KIT_NAMES = ["esc", "pl", "I", "ic", "mono", "fmtDur", "ptTime", "money", "WSTATE", "prng", "KIT", "world", "SURFACES", "MOCK"];

/** What each mock block keeps of today's page (f0578.md, Design, "The mock blocks"): read off z-nile/app/index.html as it was
 *  before f0578 by experiments/E14-keeps.mjs through this harness, from file://, after 40 ticks of the page's own interval,
 *  in the region of today's page the block takes over. `measure` (page-harness.mjs) gives the heading texts, the column
 *  headers, the button labels, the data-act names, the fields by kind, the table rows and the visible text's length, digits
 *  folded to "#"; `moves` says whether that region changed in those 40 ticks. A block keeps every heading, column, button,
 *  act and field kind, at least as many rows and at least nine tenths of the text. "tickets@rafts" is the tickets block on
 *  #/rafts; a key with `steps` is the state those clicks in the region reach ("approvals.actions@approve": every guess ruled
 *  "Looks right", then Approve), and a dialog key's region is the dialog. `links` are the route kinds the region links to
 *  (`linksOf`), and `effects` what each of its controls does, one click from that state on a fresh page (`effectOf`:
 *  [act, its data-v or data-i, the kinds of change], from a page `effectTicks` ticks after load): a block's control does at
 *  least those kinds ("other", a change elsewhere on the screen, only when it was all the control did), its links reach those
 *  kinds; "approvals.actions@fine" is one guess ruled, where Undo shows; "tickets@search" is "c02" typed in the search. approvals.actions is the ruling only (the count and dots, the ruling controls and their summary, the change form,
 *  the ruling bar) and its dialogs, never the walkthrough around them. */
export const KEEPS = { "approvals.actions": { "route": "#/approvals", "headings": [], "columns": [], "buttons": [ "#", "Approve ticket", "Ask about this", "Back", "Change this", "Looks right", "Next", "Send back" ], "acts": [ "approve", "ask", "change", "fine", "g", "next", "prev", "sendback" ], "fields": [], "rows": 0, "text": 199, "moves": false, "links": [], "effectTicks": 0, "effects": [ [ "g", "0", "none" ], [ "g", "1", "other+region" ], [ "g", "2", "other+region" ], [ "prev", "", "none" ], [ "next", "", "other+region" ], [ "fine", "", "other+region" ], [ "change", "", "other+region" ], [ "ask", "", "other" ], [ "sendback", "", "dialog" ], [ "approve", "", "dialog" ] ] }, "approvals.actions@change": { "route": "#/approvals", "headings": [], "columns": [], "buttons": [ "#", "Approve ticket", "Ask about this", "Back", "Cancel", "Change this", "Looks right", "Next", "Save change", "Send back" ], "acts": [ "approve", "ask", "cancel", "change", "fine", "g", "next", "prev", "sendback" ], "fields": [ "input:radio", "textarea" ], "rows": 0, "text": 589, "moves": false, "steps": [ "[data-act=\"change\"]" ], "links": [], "effectTicks": 0, "effects": [ [ "g", "0", "other+region" ], [ "g", "1", "other+region" ], [ "g", "2", "other+region" ], [ "prev", "", "other+region" ], [ "next", "", "other+region" ], [ "fine", "", "other+region" ], [ "change", "", "none" ], [ "ask", "", "other" ], [ "cancel", "", "other+region" ], [ "sendback", "", "dialog" ], [ "approve", "", "dialog" ] ] }, "approvals.actions@fine": { "route": "#/approvals", "headings": [], "columns": [], "buttons": [ "#", "Approve ticket", "Ask about this", "Back", "Change this", "Looks right", "Next", "Send back", "Undo" ], "acts": [ "approve", "ask", "change", "fine", "g", "next", "prev", "sendback", "undo" ], "fields": [], "rows": 0, "text": 229, "moves": false, "steps": [ "[data-act=\"fine\"]" ], "links": [], "effectTicks": 0, "effects": [ [ "g", "0", "none" ], [ "g", "1", "other+region" ], [ "g", "2", "other+region" ], [ "prev", "", "none" ], [ "next", "", "other+region" ], [ "undo", "", "other+region" ], [ "fine", "", "none" ], [ "change", "", "other+region" ], [ "ask", "", "other" ], [ "sendback", "", "dialog" ], [ "approve", "", "dialog" ] ] }, "approvals.actions@approve": { "route": "#/approvals", "headings": [ "Approve d####?" ], "columns": [], "buttons": [ "Not yet", "Yes, approve" ], "acts": [ "close", "yes-approve" ], "fields": [], "rows": 0, "text": 467, "moves": false, "steps": [ "[data-act=\"g\"][data-i=\"0\"]", "[data-act=\"fine\"]", "[data-act=\"g\"][data-i=\"1\"]", "[data-act=\"fine\"]", "[data-act=\"g\"][data-i=\"2\"]", "[data-act=\"fine\"]", "[data-act=\"approve\"]" ], "region": "dialog", "links": [], "effectTicks": 0, "effects": [ [ "close", "", "close+region" ], [ "yes-approve", "", "close+other+region+toast" ] ] }, "approvals.actions@sendback": { "route": "#/approvals", "headings": [ "Send d#### back" ], "columns": [], "buttons": [ "Not yet", "Send back to design", "Talk it through first" ], "acts": [ "close", "sb-talk" ], "fields": [ "input:checkbox", "input:radio", "textarea" ], "rows": 0, "text": 1198, "moves": false, "steps": [ "[data-act=\"sendback\"]" ], "region": "dialog", "links": [], "effectTicks": 0, "effects": [ [ "sb-talk", "", "overlay:pop" ], [ "close", "", "close+region" ] ] }, "approvals.chat": { "route": "#/approvals", "headings": [ "Conversation" ], "columns": [], "buttons": [ "Send" ], "acts": [ "chat" ], "fields": [ "textarea" ], "rows": 0, "text": 695, "moves": false, "links": [], "effectTicks": 0, "effects": [ [ "chat", "", "other+region" ] ] }, "approvals.filter": { "route": "#/approvals", "headings": [], "columns": [], "buttons": [ "All tributaries ##", "approval-and-escalation #", "board-and-provenance #", "delivery-and-landing #", "fast-gate #", "reviews-and-models #", "worker #" ], "acts": [ "trib" ], "fields": [], "rows": 0, "text": 132, "moves": false, "links": [], "effectTicks": 0, "effects": [ [ "trib", "all", "none" ], [ "trib", "worker", "other+region" ], [ "trib", "board-and-provenance", "other+region" ], [ "trib", "delivery-and-landing", "other+region" ], [ "trib", "reviews-and-models", "other+region" ], [ "trib", "approval-and-escalation", "other+region" ], [ "trib", "fast-gate", "other+region" ] ] }, "workers.queue": { "route": "#/workers", "headings": [ "Queue #", "Waiting for a worker", "Waiting for your approval" ], "columns": [], "buttons": [ "Open in Approvals", "Talk" ], "acts": [ "goappr", "talk" ], "fields": [], "rows": 0, "text": 2608, "moves": true, "links": [ "queue" ], "effectTicks": 0, "effects": [ [ "talk", "", "overlay:pop" ], [ "goappr", "", "route:approvals" ] ] }, "worker": { "route": "#/worker/claude-66554@M5-Max", "headings": [ "Can deliver", "Models behind the aliases", "Recent steps", "claude-#####@M#-Max" ], "columns": [ "Activity", "heavy", "light", "ultra", "xlight" ], "buttons": [ "Talk" ], "acts": [ "talk", "wclose" ], "fields": [], "rows": 7, "text": 958, "moves": true, "links": [], "effectTicks": 0, "effects": [ [ "talk", "", "overlay:pop" ], [ "wclose", "", "route:workers" ] ] }, "queue": { "route": "#/queue/d0328%3Afinal-review", "headings": [ "final-review R####" ], "columns": [], "buttons": [ "Talk" ], "acts": [ "talk" ], "fields": [], "rows": 0, "text": 166, "moves": true, "links": [ "ticket", "workers" ], "effectTicks": 0, "effects": [ [ "talk", "", "overlay:pop" ] ] }, "stats": { "route": "#/stats", "headings": [ "Cost by model alias", "Cost by stage", "Live events", "Review rounds by risk", "Rework rate", "Stats", "Throughput", "Tributaries" ], "columns": [], "buttons": [ "#×", "Pause", "Talk" ], "acts": [ "sim-speed", "sim-toggle", "talk" ], "fields": [], "rows": 0, "text": 3598, "moves": true, "links": [ "event", "stat", "tributary" ], "effectTicks": 0, "effects": [ [ "sim-toggle", "", "other+region" ], [ "sim-speed", "1", "none" ], [ "sim-speed", "2", "region" ], [ "sim-speed", "4", "region" ], [ "talk", "", "overlay:pop" ] ] }, "stat": { "route": "#/stat/throughput", "headings": [ "The numbers behind it", "Throughput" ], "columns": [ "Day", "Landed", "Tokens" ], "buttons": [ "##d", "#d", "Talk" ], "acts": [ "stat-range", "talk" ], "fields": [], "rows": 15, "text": 835, "moves": true, "links": [ "stats" ], "effectTicks": 0, "effects": [ [ "talk", "", "overlay:pop" ], [ "stat-range", "7d", "region" ], [ "stat-range", "14d", "none" ] ] }, "event": { "route": "#/event/1", "headings": [ "## claimed" ], "columns": [], "buttons": [ "Talk" ], "acts": [ "talk" ], "fields": [], "rows": 0, "text": 215, "moves": true, "links": [ "event", "stats", "ticket" ], "effectTicks": 40, "effects": [ [ "talk", "", "overlay:pop" ] ] }, "tickets": { "route": "#/tickets", "headings": [ "Tickets" ], "columns": [ "Cost", "Held by", "Raft", "Risk", "Rounds", "Stage", "Talk", "Ticket", "Title and tributary", "Waiting on" ], "buttons": [ "Clear filters", "Rafts", "Talk", "Tickets" ], "acts": [ "talk", "tk-clear", "tk-tab" ], "fields": [ "input:search", "select" ], "rows": 43, "text": 5883, "moves": true, "links": [ "raft", "ticket", "tributary", "worker" ], "effectTicks": 0, "effects": [ [ "tk-tab", "tickets", "none" ], [ "tk-tab", "rafts", "route:tickets" ], [ "tk-clear", "", "none" ], [ "talk", "", "overlay:pop" ] ] }, "tickets@rafts": { "route": "#/rafts", "headings": [ "Tickets" ], "columns": [ "Branch and pull request", "Built on", "Layers", "Raft", "State", "Talk", "Title and tributary" ], "buttons": [ "Clear filters", "Rafts", "Talk", "Tickets" ], "acts": [ "talk", "tk-clear", "tk-tab" ], "fields": [ "input:search", "select" ], "rows": 25, "text": 4582, "moves": true, "links": [ "raft", "tributary" ], "effectTicks": 0, "effects": [ [ "tk-tab", "tickets", "route:tickets" ], [ "tk-tab", "rafts", "route:tickets" ], [ "tk-clear", "", "none" ], [ "talk", "", "overlay:pop" ] ] }, "tickets@search": { "route": "#/tickets", "headings": [ "Tickets" ], "columns": [ "Cost", "Held by", "Raft", "Risk", "Rounds", "Stage", "Talk", "Ticket", "Title and tributary", "Waiting on" ], "buttons": [ "Clear filters", "Rafts", "Talk", "Tickets" ], "acts": [ "talk", "tk-clear", "tk-tab" ], "fields": [ "input:search", "select" ], "rows": 18, "text": 2791, "moves": true, "steps": [ "type [data-tkf=\"q\"] c02" ], "links": [ "raft", "ticket", "tributary", "worker" ], "effectTicks": 0, "effects": [ [ "tk-tab", "tickets", "none" ], [ "tk-tab", "rafts", "route:tickets" ], [ "tk-clear", "", "region" ], [ "talk", "", "overlay:pop" ] ] }, "guess": { "route": "#/guess/f0421/1", "headings": [ "#. Approval", "#. Bundle", "#. Code", "#. Cost counted in minutes and tokens", "#. Design", "#. Idea", "#. Landed", "#. One ticket or two", "#. Retry a failing check once", "#. Review", "#. Slow tests run only in the full check", "#. Small review notes are fixed in place", "#. Switch to the new way at once", "#. Warn you when a guess carries three rafts", "#. When a branch that fell behind catches up", "#. Who gets a ticket two workers want", "Activity", "Cost", "Dependencies", "Design summary", "Guesses", "Idea", "Raft membership", "Review rounds and models per risk f####", "Reviews", "Stages" ], "columns": [], "buttons": [ "Send back", "Talk" ], "acts": [ "sb-ticket", "talk" ], "fields": [], "rows": 0, "text": 4533, "moves": false, "links": [ "approvals", "guess", "raft", "ticket", "tickets", "tributary" ], "effectTicks": 0, "effects": [ [ "talk", "", "overlay:pop" ], [ "sb-ticket", "", "dialog" ] ] }, "talk": { "route": "#/tickets", "headings": [ "Talk it through" ], "columns": [], "buttons": [ "Copy", "Open in terminal" ], "acts": [ "copy", "pop-close", "term-open" ], "fields": [ "select" ], "rows": 0, "text": 338, "moves": false, "steps": [ "talk" ], "links": [], "effectTicks": 0, "effects": [ [ "pop-close", "", "region" ], [ "copy", "", "other+region" ], [ "term-open", "", "region" ] ] }, "terminal": { "route": "#/tickets", "headings": [], "columns": [], "buttons": [], "acts": [ "term-close" ], "fields": [], "rows": 0, "text": 983, "moves": false, "steps": [ "talk", "[data-act=\"term-open\"]" ], "links": [], "effectTicks": 0, "effects": [ [ "term-close", "", "region" ] ] }, "board": { "route": "#/board", "headings": [ "Board" ], "columns": [], "buttons": [], "acts": [], "fields": [], "rows": 0, "text": 287, "moves": false } };
/** One act per block that has one, as the shell hands it (f0578.md, Design, "The mock blocks", acts and their data keys). */
export const ACTS = {
  "approvals.actions": ["g", { i: "1" }],
  "approvals.chat": ["input", { id: "chat-in", name: "chat-in", value: "TYPED-CHAT-7", checked: "false" }],
  "approvals.filter": ["trib", { v: "worker" }],
  worker: ["wclose", {}],
  stat: ["stat-range", { key: "throughput", v: "14d" }],
  tickets: ["input", { tkf: "q", name: "", id: "", value: "c02", checked: "false" }],
  guess: ["sb-ticket", { id: "f0421" }],
  talk: ["open", { ref: "ticket:c0083" }],
  terminal: ["open", { ref: "ticket:c0083", cli: "claude" }],
};
/** Routes with an id a block's made-up data does not hold, and what today's page says for them. */
export const UNKNOWN = {
  worker: ["#/worker/nobody-x", "There is no worker"],
  queue: ["#/queue/nobody-x", "This entry is no longer in the queue"],
  stat: ["#/stat/nobody-x", "There is no statistic"],
  event: ["#/event/999999", "There is no event"],
  guess: ["#/guess/nobody-x/1", "There is no ticket"],
};

/** Main surfaces with a rail entry; their route is #/<id>. */
export const VIEWS = ["themes", "approvals", "workers", "stats", "tickets", "board", "setup", "coverage"];
/** Main surfaces reached by a detail route #/<id>/...; talk and terminal are overlays with no route. */
export const DETAILS = ["worker", "queue", "stat", "event", "ticket", "raft", "tributary", "guess"];

const unit = o => Object.assign({ kind: "ticket", title: "", project: "z-nile", state: "backlog", tributary: "alpha", themes: ["alpha"], raft: "", members: [], depends_on: [], problem: "P", solution: "S", design: [] }, o);

/** Units: f0482 and f0446 in the backlog, f0483 done, f0578 in code, f0437, f0565 and f0432 in the backlog; f0566 is missing. */
export const UNITS = {
  version: 1, at: 1000, commit: "abc1234", sig: "s1", dropped: 0, withdrawn_cut: 0,
  units: [
    unit({ id: "c0001", title: "Open one LIVE-TITLE" }),
    unit({ id: "R0001", kind: "raft", title: "Raft LIVE-RAFT", members: ["c0001"] }),
    unit({ id: "f0437", title: "The app on the live daemon" }),
    unit({ id: "f0482", title: "Owner actions" }),
    unit({ id: "f0446", title: "Stats explorer" }),
    unit({ id: "f0483", title: "Setup", state: "done" }),
    unit({ id: "f0578", title: "Surfaces", state: "active" }),
    unit({ id: "f0565", title: "Designs and Flow" }),
    unit({ id: "f0432", title: "Talk" }),
  ],
};

/** Approvals: f0482 waits for the owner. */
export const APPROVALS = {
  version: 2, at: 1000, run: "", scope: "", questions: [], projects: ["z-nile"],
  themes: [{ id: "alpha", title: "Alpha", purpose: "first", rafts: [{ id: "R0001", title: "Raft", single: false, tickets: [{
    id: "f0482", title: "Owner actions", why: "no approval (1 guesses)", place: "origin/main", idea: { problem: "P", solution: "S" }, design: [{ heading: "Design", text: "D" }],
    guesses: [{ id: "G1", step: "design", when: "2026-12-09", open: "which way", chose: "the first", why: "simpler" }], reviews: [], hash: "0123456789abcdef0123456789abcdef",
    cost: { tokens: 1, minutes: 1 }, links: { pr: "", branch: "" },
  }] }] }],
};

export const THEMES = { version: 1, at: 1000, themes: [{ id: "alpha", title: "Alpha", purpose: "LIVE-THEME", units: [] }] };

export const STATE = { seq: 1, now: 1000, workers: [{ id: "LIVE-WORKER-1", cli: "claude", state: "working", aliases: ["heavy"], since: 900, heard: 990 }], claims: [] };

/** The stub daemon's answers, keyed by URL as live.js asks; `units` replaces the units facts. */
export function daemon(units) {
  return {
    "/api/units": { state: "ok", facts: units || UNITS },
    "/api/approvals": { state: "ok", facts: APPROVALS },
    "/api/themes": { state: "ok", facts: THEMES },
    "/api/state": STATE,
  };
}
