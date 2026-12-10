const SURFACES = [
  { id: "themes", title: "Themes", where: "rail; the first view over http", route: "#/themes", owner: "f0437" },
  { id: "approvals", title: "Approvals walkthrough", where: "rail", route: "#/approvals", owner: "f0437" },
  { id: "approvals.actions", title: "Approve, send back and rule guesses", where: "in Approvals, with its two dialogs", route: "#/approvals", owner: "f0482" },
  { id: "approvals.chat", title: "Conversation about the ticket", where: "in Approvals, the right pane", route: "#/approvals", owner: null },
  { id: "approvals.filter", title: "Tributary filter", where: "top bar on Approvals", route: "#/approvals", owner: null, place: "top" },
  { id: "workers", title: "Workers and their claims", where: "rail; the top bar's worker pill", route: "#/workers", owner: "f0437" },
  { id: "workers.queue", title: "Work queue", where: "in Workers", route: "#/workers", owner: "f0566" },
  { id: "worker", title: "Worker page", where: "a worker's link", route: "#/worker/claude-66554@M5-Max", owner: null },
  { id: "queue", title: "Queue entry page", where: "a queue row's link", route: "#/queue/d0328:final-review", owner: null },
  { id: "stats", title: "Stats and the event feed", where: "rail", route: "#/stats", owner: "f0446" },
  { id: "stat", title: "Stat page", where: "a chart's link", route: "#/stat/throughput", owner: null },
  { id: "event", title: "Event page", where: "an event's link", route: "#/event/1", owner: null },
  { id: "tickets", title: "Tickets and Rafts lists", where: "rail; #/rafts too", route: "#/tickets", owner: "f0565" },
  { id: "ticket", title: "Ticket page", where: "an id link", route: "#/ticket/f0578", owner: "f0437" },
  { id: "raft", title: "Raft page", where: "an id link", route: "#/raft/R0001", owner: "f0437" },
  { id: "tributary", title: "Tributary page", where: "a tributary link", route: "#/tributary/board-and-provenance", owner: "f0437" },
  { id: "guess", title: "Guess page", where: "a guess link", route: "#/guess/f0421/1", owner: null },
  { id: "board", title: "Board", where: "rail", route: "#/board", owner: null },
  { id: "setup", title: "Setup", where: "rail", route: "#/setup", owner: "f0483" },
  { id: "talk", title: "Talk popover", where: "the Talk control on any item", route: null, owner: "f0432" },
  { id: "terminal", title: "Terminal", where: "the terminal drawer", route: null, owner: null },
  { id: "coverage", title: "Coverage", where: "rail", route: "#/coverage", owner: "f0578" },
];
SURFACES.forEach(Object.freeze); Object.freeze(SURFACES);
/* the mock kit: holds the block factories, their instances, the mock clock and the shell's settings, nothing else. A block
   sees only its own closure, its own world and the context handed to it, { route, now, owner, paused, speed, narrow }, frozen. */
const MOCK = (() => {
  const F = {}, B = {}, order = [];
  let clock = 0, set = Object.freeze({ paused: false, speed: 1, narrow: Object.freeze({ chat: false, queue: false }) });
  const row = id => SURFACES.find(s => s.id === id) || { id, title: id, owner: null };
  const who = id => row(id).owner || "no ticket yet";
  const label = id => "Mock · " + who(id);
  const attrs = id => ' data-mock-of="' + esc(id) + '" data-owner="' + esc(row(id).owner || "none") + '"', chip = id => '<p class="mock-label">' + esc(label(id)) + "</p>";
  /* a block whose one root element says data-mark="self" (a fixed panel) is marked on that element, so the outline is its own */
  const mark = (id, body) => {
    const self = /^<([a-z]+)([^>]*?) data-mark="self"([^>]*)>/.exec(body);
    if (!self) return '<section class="mock-mark"' + attrs(id) + ">" + chip(id) + body + "</section>";
    const at = self[2] + self[3];
    return "<" + self[1] + (/ class="/.test(at) ? at.replace(/ class="/, ' class="mock-mark ') : at + ' class="mock-mark"') + attrs(id) + ">" + chip(id) + body.slice(self[0].length);
  };
  const notLive = id => '<div class="not-live" data-not-live="' + esc(id) + '" data-owner="' + esc(row(id).owner || "none") + '"><p class="mock-label">Not live yet · ' + esc(who(id)) + "</p><p><strong>" + esc(row(id).title) + "</strong>: " + esc(who(id)) + " not live yet</p></div>";
  const plainRoute = r => { r = r || {}; return Object.freeze({ view: r.view || null, kind: r.kind || null, id: r.id == null ? null : String(r.id), x: r.x == null ? null : String(r.x), tab: r.tab || undefined }); };
  const ctx = (id, route) => Object.freeze({ route: plainRoute(route), now: clock, owner: row(id).owner, paused: set.paused, speed: set.speed, narrow: set.narrow });
  const strings = d => { const o = {}; for (const k of Object.keys(d || {})) o[k] = String(d[k]); return o; };
  return {
    block(id, factory) { if (!F[id]) order.push(id); F[id] = factory; B[id] = factory(); },
    has: id => Object.prototype.hasOwnProperty.call(B, id),
    ids: () => order.slice(),
    ticking: () => order.filter(id => typeof B[id].tick === "function"),
    now: () => clock,
    label,
    mark,
    /* the shell's settings every block reads from its context: the one clock's pause and speed, and the narrow window */
    set(s) { set = Object.freeze({ paused: !!s.paused, speed: +s.speed || 1, narrow: Object.freeze({ chat: !!(s.narrow && s.narrow.chat), queue: !!(s.narrow && s.narrow.queue) }) }); },
    render(id, route) { return B[id] ? mark(id, B[id].render(ctx(id, route))) : notLive(id); },
    inner(id, route) { return B[id] ? B[id].render(ctx(id, route)) : ""; },
    act(id, name, data, route) { const b = B[id]; return b && typeof b.act === "function" ? b.act(String(name), strings(data), ctx(id, route)) || null : null; },
    tell(name, data, route) { return order.filter(id => typeof B[id].hear === "function" && B[id].hear(String(name), strings(data), ctx(id, route))); },
    fill(id, key, width, route) { const b = B[id]; return b && typeof b.fill === "function" ? String(b.fill(String(key), +width || 0, ctx(id, route))) : ""; },
    tick(ms) { clock += ms; return order.filter(id => typeof B[id].tick === "function" && B[id].tick(ms, ctx(id, null))); },
    reset() { clock = 0; for (const id of order) B[id] = F[id](); },
  };
})();
