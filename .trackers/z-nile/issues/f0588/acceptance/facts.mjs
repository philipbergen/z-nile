// f0588 acceptance: the facts the stub daemon answers with, one small tracker made to hold every case the Design names
// (f0588.md, Design, "The scenario the tests use"). Shared by the f0588 tests; nothing here reads or writes a file.
//
// Tributaries, in the theme facts' order: beta, alpha, gamma, delta (delta has no row: it is quiet). c0019 belongs to the themes beta and
// alpha, and the theme facts list it under beta first; its tributary is alpha.
// alpha waits: c0010 <- c0011 <- c0012 <- c0013 (not started), c0017 (c0019 in flight depends on it), c0018, c0050 (in raft R0050)
// alpha on its way: R0020 in code (members c0020, c0021); c0015 waits but depends on c0020; c0016 waits but depends on c0022
//   (not started), which depends on R0020; c0019 in flight, depends on c0017
// beta waits: c0040 (three not-started tickets of delta depend on it; alpha's c0010 unblocks more, so alpha comes first), c0014 (depends on c0010, in alpha)
// gamma on its way: c0030 waits on the owner for a question; c0031 is only claimed (no worker): not on its way, no row
// done c0002 depends on c0010 and is not counted.

export const DAY = 86400;
/** The time the cases render at, in seconds (the page's clock is milliseconds). */
export const NOW = Math.floor(Date.now() / 1000);

const unit = o => Object.assign({ kind: "ticket", title: "", project: "z-nile", state: "backlog", tributary: "alpha", themes: ["alpha"], raft: "", members: [], depends_on: [], problem: "P", solution: "S", design: [] }, o);

export const UNITS = {
  version: 1, at: NOW - 60, commit: "abc1234", sig: "s-f0588", dropped: 0, withdrawn_cut: 0,
  units: [
    unit({ id: "c0002", title: "Done one", state: "done", depends_on: ["c0010"] }),
    unit({ id: "c0010", title: "Root of alpha", risk: "risky", since: NOW - 3 * DAY - 3600 }),
    unit({ id: "c0011", title: "Second of alpha", depends_on: ["c0010"], risk: "easy", since: NOW - DAY - 7200 }),
    unit({ id: "c0012", title: "Third of alpha", depends_on: ["c0011"], risk: "normal", since: NOW - 5 * 3600 }),
    unit({ id: "c0013", title: "Not started in alpha", depends_on: ["c0012"], risk: "normal" }),
    unit({ id: "c0014", title: "Beta after alpha", tributary: "beta", themes: ["beta"], depends_on: ["c0010"], risk: "normal", since: NOW - 2 * DAY }),
    unit({ id: "c0015", title: "Waits on the raft", depends_on: ["c0020"], risk: "normal", since: NOW - 4 * DAY }),
    unit({ id: "c0016", title: "Waits through a ticket", depends_on: ["c0022"], risk: "easy", since: NOW - DAY }),
    unit({ id: "c0017", title: "Alone in alpha", since: null }),
    unit({ id: "c0018", title: "Also alone", risk: "normal", since: NOW - 7 * DAY }),
    unit({ id: "c0019", title: "In flight after c0017", state: "active", themes: ["beta", "alpha"], depends_on: ["c0017"], risk: "normal", since: NOW - 10 * DAY }),
    unit({ id: "R0020", kind: "raft", title: "Raft in code", state: "active", members: ["c0020", "c0021"], risk: "risky", since: NOW - 9 * DAY }),
    unit({ id: "c0020", title: "Raft member one", state: "active", raft: "R0020", risk: "risky" }),
    unit({ id: "c0021", title: "Raft member two", state: "active", raft: "R0020", depends_on: ["c0020"], risk: "easy" }),
    unit({ id: "c0022", title: "Not started after the raft", depends_on: ["R0020"], risk: "normal" }),
    unit({ id: "c0030", title: "Asks a question", tributary: "gamma", themes: ["gamma"], risk: "normal", since: NOW - 6 * DAY }),
    unit({ id: "c0031", title: "Claimed, no worker", tributary: "gamma", themes: ["gamma"], risk: "normal" }),
    unit({ id: "c0040", title: "Root of beta", tributary: "beta", themes: ["beta"], risk: "risky", since: NOW - 2 * DAY - 60 }),
    ...[41, 42, 43].map(n => unit({ id: "c00" + n, title: "Delta " + n, tributary: "delta", themes: ["delta"], depends_on: ["c0040"], risk: "normal" })),
    unit({ id: "R0050", kind: "raft", title: "Raft in design", members: ["c0050", "c0051"], risk: "normal" }),
    unit({ id: "c0050", title: "Raft member waits", raft: "R0050", risk: "normal", since: NOW - 3600 }),
    unit({ id: "c0051", title: "Raft member two", raft: "R0050", depends_on: ["c0050"], risk: "normal" }),
  ],
};

const guess = n => Array.from({ length: n }, (_, i) => ({ id: "G" + (i + 1), step: "design", when: "2026-12-09", open: "which way " + i, chose: "the first", why: "simpler" }));
const ticket = (id, title, n, why) => ({ id, title, why: why || "no approval (" + n + " guesses)", place: "origin/main", idea: { problem: "P " + id, solution: "S " + id }, design: [{ heading: "Design", text: "D " + id }], extra: [],
  comments: 0, fenced: [], guesses: guess(n), reviews: [], hash: "0123456789abcdef0123456789abcdef", cost: { tokens: 1, minutes: 1 }, links: {} });
const single = (id, title, n, why) => ({ id, title, single: true, themes: [], tickets: [ticket(id, title, n, why)] });

/** The approval facts: the engine's queue order (a theme, a raft, a ticket), which is not the list's order. */
export const APPROVALS = {
  version: 2, at: NOW - 120, run: "20261210T010203Z-a1b2", scope: "",
  themes: [
    { id: "alpha", project: "z-nile", title: "alpha", purpose: "first", rafts: [
      single("c0018", "Also alone", 0), single("c0017", "Alone in alpha", 1), single("c0012", "Third of alpha", 0, "changed: design"), single("c0011", "Second of alpha", 0),
      single("c0010", "Root of alpha", 2), single("c0015", "Waits on the raft", 1), single("c0016", "Waits through a ticket", 0),
      { id: "R0050", title: "Raft in design", single: false, themes: ["alpha"], tickets: [ticket("c0050", "Raft member waits", 3)] },
    ] },
    { id: "beta", project: "z-nile", title: "beta", purpose: "second", rafts: [single("c0014", "Beta after alpha", 1), single("c0040", "Root of beta", 0)] },
  ],
};

const tu = (id, title, stage, phase, holder, since, ids) => Object.assign({ id, title, stage, phase, holder, ids: ids || [id] }, since == null ? {} : { since });
export const THEMES = {
  version: 1, at: NOW - 90, live: true, approvalsAt: NOW - 120, approvalsScope: "", commit: "abc1234", dropped: 0,
  themes: [
    { id: "beta", project: "z-nile", title: "beta", purpose: "second", counts: { done: 0, flight: 0, approval: 2, owner: 0, open: 0 }, workers: [], units: [tu("c0019", "In flight after c0017", "code", "flight", "", null)] },
    { id: "alpha", project: "z-nile", title: "alpha", purpose: "first", counts: { done: 1, flight: 2, approval: 8, owner: 0, open: 3 }, workers: ["claude w1"],
      units: [tu("R0020", "Raft in code", "code", "flight", "claude w1", NOW - 2 * DAY, ["R0020", "c0020", "c0021"]), tu("c0019", "In flight after c0017", "code", "flight", "", null)] },
    { id: "gamma", project: "z-nile", title: "gamma", purpose: "third", counts: { done: 0, flight: 0, approval: 0, owner: 1, open: 1 }, workers: [],
      units: [tu("c0030", "Asks a question", "design", "owner", "grok g9", null), Object.assign(tu("c0031", "Claimed, no worker", "design", "claimed", "", null), { claimedAt: "2026-12-01" })] },
    { id: "delta", project: "z-nile", title: "delta", purpose: "fourth", counts: { done: 0, flight: 0, approval: 0, owner: 0, open: 5 }, workers: [], units: [] },
  ],
};

export const STATE = {
  seq: 1, now: NOW, workers: [{ id: "w1", cli: "claude", state: "working", mode: "session", started: NOW - 3600, heard: NOW - 5, can: [] }, { id: "w2", cli: "grok", state: "working", mode: "session", started: NOW - 3600, heard: NOW - 5, can: [] }],
  claims: [{ unit: "R0020", activity: "code", worker: "w1", since: NOW - 1800 }, { unit: "c0050", raft: "R0050", activity: "review", worker: "w2", since: NOW - 600 }],
};

/** The stub daemon's answers, keyed by URL as live.js asks; `over` replaces any of them. */
export function daemon(over) {
  return Object.assign({
    "/api/units": { state: "ok", facts: UNITS },
    "/api/approvals": { state: "ok", facts: APPROVALS },
    "/api/themes": { state: "ok", facts: THEMES },
    "/api/state": STATE,
  }, over || {});
}

/** What the Design says the list holds for this scenario: each section's rows in order, the break, and each row's facts. */
export const EXPECT = {
  sections: ["alpha", "beta", "gamma"],
  quiet: ["delta"],
  rows: {
    beta: { above: ["c0040", "c0014"], below: [] },
    alpha: { above: ["c0010", "c0011", "c0012", "c0017", "c0050", "c0018"], below: ["R0020", "c0015", "c0016", "c0019"] },
    gamma: { above: [], below: ["c0030"] },
  },
  // open tickets outside the row that depend on it, through any tickets, in every tributary (done c0002 is not counted)
  unblocks: { c0040: 3, c0014: 0, c0010: 4, c0011: 2, c0012: 1, c0017: 1, c0018: 0, c0050: 1, R0020: 3, c0015: 0, c0016: 0, c0019: 0, c0030: 0 },
  // the rows of the same section each row waits on (directly, or through tickets that are no row)
  deps: { c0011: ["c0010"], c0012: ["c0011"], c0015: ["R0020"], c0016: ["R0020"], c0019: ["c0017"] },
  cross: { c0014: [["c0010", "alpha"]] },
  waited: { c0010: "3 days", c0011: "1 day", c0012: "under a day", c0017: null, c0018: "7 days", c0050: "under a day", R0020: "2 days", c0015: "4 days", c0016: "1 day", c0019: "10 days", c0040: "2 days", c0014: "2 days", c0030: "6 days" },
  risk: { c0010: "risky", c0011: "easy", c0012: "normal", c0017: null, c0018: "normal", c0050: "normal", R0020: "risky", c0015: "normal", c0016: "easy", c0019: "normal", c0040: "risky", c0014: "normal", c0030: "normal" },
  guesses: { c0010: 2, c0011: 0, c0012: 0, c0017: 1, c0018: 0, c0050: 3, R0020: 0, c0015: 1, c0016: 0, c0019: 0, c0040: 0, c0014: 1, c0030: 0 },
  holder: { R0020: ["claude w1 (code)", "live"], c0050: ["grok w2 (review)", "live"], c0030: ["grok g9", "facts"], c0010: [null, ""] },
};
