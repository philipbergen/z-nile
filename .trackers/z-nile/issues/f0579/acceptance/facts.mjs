// f0579 acceptance: what the design pins (f0579.md, Design): the five new surfaces, the four rail entries, the made-up ideas and
// plan the mock blocks hold, and the colour tokens. Shared by the f0579 tests; nothing here reads or writes a file.

/** The new registry rows: id, route (the reader's is a prefix of its sample route), owner. */
export const NEW = [
  ["ideas", "#/ideas", "f0563"],
  ["flow", "#/flow", "f0565"],
  ["designs", "#/designs", "f0565"],
  ["raftlist", "#/raftlist", "f0565"],
  ["reader", "#/designs/", "f0565"],
];
export const OWNER = Object.fromEntries(NEW.map(r => [r[0], r[2]]));
/** The rail entries the views add: NAV id (the route's first part) and label. */
export const RAIL = [["ideas", "Ideas"], ["flow", "Flow"], ["designs", "Designs"], ["raftlist", "Rafts"]];
/** Every route of the new views, each with the surface it shows. */
export const ROUTES = [["#/ideas", "ideas"], ["#/ideas/d0593", "ideas"], ["#/flow", "flow"], ["#/designs", "designs"], ["#/raftlist", "raftlist"], ["#/designs/c0553", "reader"], ["#/raftlist/R0281", "reader"]];

/** The Ideas block's made-up ideas (f0579.md, Design, "Ideas"). */
export const IDEAS = {
  total: 9,
  ids: ["f0590", "f0591", "c0592", "d0593", "f0594", "f0595", "c0596", "f0597", "f0598"],
  worker: { f0590: "claude-66554@M5-Max", c0592: "grok-4·4410@M5-Max" },
  filters: [
    [{ project: "pickman" }, ["f0591"]],
    [{ type: "defect" }, ["d0593"]],
    [{ state: "challenged" }, ["c0596", "f0595", "f0597"]],
    [{ tributary: "game-feel" }, ["d0593", "f0591", "f0597"]],
    [{ project: "z-nile", state: "needs-ruling" }, ["f0594"]],
  ],
  options: { project: ["asteroids", "pickman", "snake", "z-nile"], type: ["chore", "defect", "feature"], state: ["challenged", "in-design", "needs-ruling", "queued", "unchallenged"] },
  open: "d0593", captured: "f0595", inDesign: "f0598", next: "f0599",
};

/** The made-up plan Flow, Designs, Rafts and the reader share (f0579.md, Design, "The plan"). */
export const PLAN = {
  tributaries: ["omarchy", "approval-and-escalation", "delivery-and-landing", "board-and-provenance", "worker", "game-feel"],
  tickets: 31,
  rafts: ["R0254", "R0272", "R0273", "R0281"],
  layered: ["R0281", ["f0339", "f0562"]],
  active: "R0272",
  pick: "c0556",
  pair: ["c0553", "c0554"],
  refused: [[["f0446", "d0451"], "one type"], [["f0641", "f0642"], "one project"], [["f0566", "f0446"], "one tributary"]],
  drag: ["f0438", "f0564"],
  fold: ["f0567", "R0281"],
  dragRefused: ["c0643", "f0640"],
  next: "R0290",
};

/** The colour tokens the views add to both theme blocks (f0579.md, Design, "Colours"). */
export const TOKENS = ["--feat", "--chore", "--defect", "--tm-active", "--tm-owner", "--tm-queue", "--edge-up", "--edge-down"];
export const SURFACE_COLOURS = ["--bg", "--surface", "--surface-2", "--tint"];
/** The CSS rule that gives each mark its token: [selector, property, token]. */
export const MARKS = [
  [".ws-card.feature", "border-left-color", "--feat"],
  [".ws-card.chore", "border-left-color", "--chore"],
  [".ws-card.defect", "border-left-color", "--defect"],
  [".ws-seg.a", "background", "--tm-active"],
  [".ws-seg.o", "background", "--tm-owner"],
  [".ws-seg.q", "background", "--tm-queue"],
  [".ws-edge", "stroke", "--line-ui"],
  [".ws-edge.hi-up", "stroke", "--edge-up"],
  [".ws-edge.hi-down", "stroke", "--edge-down"],
  [".ws-edge.dim", "stroke", "--line-ui"],
  [".ws-card.lit-up", "border-color", "--edge-up"],
  [".ws-card.lit-down", "border-color", "--edge-down"],
  [".ws-card.dim", "border-color", "--line-ui"],
];
/** The selectors of the views' own CSS rules: a rule whose selector holds one of these belongs to the new views. */
export const VIEW_CSS = /\.(ws|dl|rd|ideas|idea)-/;
