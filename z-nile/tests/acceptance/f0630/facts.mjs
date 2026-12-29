// f0630 acceptance fixtures: deterministic multi-project, multi-tributary, multi-state DAG,
// 10-preset Done Timeline boundary units, Blocking vs Opportunistic approvals, and hostile XSS inputs.
export const NOW_ISO = "2026-11-18T12:00:00Z";
export const NOW_MS = Date.parse(NOW_ISO);
export const NOW_S = NOW_MS / 1000;
const ts = iso => Date.parse(iso) / 1000;

export const HOSTILE = '"><img src=x onerror=1>';

export const LIVE_SURFACES = ["plan", "setup", "coverage"];

export const EXPECTED_OWNERS = {
  plan: "f0630",
  setup: "f0483",
  coverage: "f0578",
  "plan.run-controls": "f0566",
  "plan.bundling": "f0565",
  "plan.outbox-approve": "f0482",
  "plan.outbox-rulings": "f0564",
  "plan.outbox-staged": "f0562",
  "plan.outbox-passkey": "f0567",
  "plan.sidepane-tabs": "f0565",
  "plan.sidepane-openers": "f0438",
  "plan.sidepane-explainer": "f0562",
  "plan.sidepane-triage": "f0564",
  "plan.sidepane-run": "f0566",
  "plan.sidepane-talk": "f0432",
  "plan.stats": "f0446",
  idea: "f0563",
  "idea.attach": "f0438",
};

const u = (id, o) => {
  const isDone = o.state === "done";
  const base = {
    id,
    kind: id[0] === "R" ? "raft" : "ticket",
    title: "Unit " + id,
    project: "z-nile",
    state: "backlog",
    tributary: "ui",
    themes: [o.tributary || "ui"],
    raft: "",
    members: [],
    depends_on: [],
    risk: "normal",
    since: ts("2026-11-17T10:00:00Z"),
  };
  // Match real units.json: only open (backlog/active) units carry problem/solution/design previews.
  if (!isDone) {
    base.problem = "Problem for " + id;
    base.solution = "Solution for " + id;
    base.design = [{ heading: "Design", text: "Design details for " + id, size: 24 }];
  }
  return Object.assign(base, o);
};

// One done unit per timeline slice relative to NOW_ISO = 2026-11-18T12:00:00Z:
// week (Nov 16..22): c0010 (Nov 17), c0011 (Nov 16)
// month (Nov 01..30): + c0012 (Nov 05)
// quarter (Oct 01..Dec 31): + c0013 (Oct 12)
// half (Jul 01..Dec 31): + c0014 (Aug 15)
// 6mo (May 18 12:00..Nov 18 12:00): + c0015 (Jun 01)
// ytd (Jan 01..Nov 18 12:00): + c0016 (Feb 10)
// 12mo (2025-11-18 12:00..2026-11-18 12:00): + c0017 (2025-12-05)
// 2year (2024-11-18 12:00..): + c0018 (2025-03-01)
// 3year (2023-11-18 12:00..): + c0019 (2024-04-01)
// older (excluded from all presets): c0009 (2022-01-10)
// undated done (excluded from bounded presets): c0008 (no since, no when)
export const UNITS_LIST = [
  u("c0010", { title: "Done in current week (ui/z-nile)", project: "z-nile", tributary: "ui", state: "done", since: ts("2026-11-17T09:00:00Z") }),
  u("c0011", { title: "Done in current week (engine/pickman)", project: "pickman", tributary: "engine", state: "done", since: ts("2026-11-16T08:00:00Z") }),
  u("c0012", { title: "Done in current month", project: "z-nile", tributary: "engine", state: "done", since: ts("2026-11-05T09:00:00Z") }),
  u("c0013", { title: "Done in current quarter", project: "arcade", tributary: "gameplay", state: "done", since: ts("2026-10-12T09:00:00Z") }),
  u("c0014", { title: "Done in current half", project: "pickman", tributary: "gameplay", state: "done", since: ts("2026-08-15T09:00:00Z") }),
  u("c0015", { title: "Done in rolling 6mo", project: "snake", tributary: "gameplay", state: "done", since: ts("2026-06-01T09:00:00Z") }),
  u("c0016", { title: "Done in ytd", project: "z-nile", tributary: "ui", state: "done", since: ts("2026-02-10T09:00:00Z") }),
  u("c0017", { title: "Done in rolling 12mo", project: "pickman", tributary: "engine", state: "done", since: ts("2025-12-05T09:00:00Z") }),
  u("c0018", { title: "Done in rolling 2year", project: "arcade", tributary: "engine", state: "done", since: ts("2025-03-01T09:00:00Z") }),
  u("c0019", { title: "Done in rolling 3year", project: "snake", tributary: "gameplay", state: "done", since: ts("2024-04-01T09:00:00Z") }),
  u("c0009", { title: "Done over 3 years ago", project: "z-nile", tributary: "ui", state: "done", since: ts("2022-01-10T09:00:00Z") }),
  u("c0008", { title: "Undated done unit", project: "z-nile", tributary: "ui", state: "done", since: undefined }),

  // Active / Running parallel pair (f0020 and f0021 have no dependency between them)
  u("f0020", {
    title: "Active river canvas",
    project: "z-nile",
    tributary: "ui",
    state: "active",
    risk: "risky",
    depends_on: ["c0010"],
    problem: "See project pickman, project arcade, tributary engine, raft R0020, ticket f0030, missing f0999, and hostile " + HOSTILE,
    solution: "Build unified Grand Plan connecting c0010 to f0030 across engine and ui.",
    design: [{ heading: "Architecture", text: "Links to f0021 and R0020 in pickman and arcade.", size: 46 }],
  }),
  u("f0021", {
    title: "Active parallel engine bridge",
    project: "z-nile",
    tributary: "ui",
    state: "active",
    risk: "normal",
    depends_on: ["c0011"], // cross-project (pickman -> z-nile) & cross-tributary (engine -> ui)
  }),

  // Active raft in pickman/gameplay with 2 member tickets: R0020.depends_on is [] (matching real Go linkRafts);
  // loose-ticket dependency c0014 lives on member c0025 so buildModel must lift member deps onto R0020!
  u("R0020", {
    kind: "raft",
    title: "Gameplay physics raft",
    project: "pickman",
    tributary: "gameplay",
    state: "active",
    risk: "normal",
    members: ["c0025", "c0026"],
    depends_on: [],
  }),
  u("c0025", { title: "Collision pass", project: "pickman", tributary: "gameplay", state: "active", raft: "R0020", depends_on: ["c0014"] }),
  u("c0026", { title: "Input polish", project: "pickman", tributary: "gameplay", state: "active", raft: "R0020", depends_on: ["c0025"] }),

  // Blocked units (depend on unfinished units)
  u("f0030", {
    title: "Blocked UI sidepane follow-up",
    project: "z-nile",
    tributary: "ui",
    state: "backlog",
    risk: "risky",
    depends_on: ["f0020"], // same-trib, same-proj
  }),
  u("f0031", {
    title: "Blocked cross-trib engine sync",
    project: "z-nile",
    tributary: "engine",
    state: "backlog",
    risk: "normal",
    depends_on: ["f0021"], // cross-trib (ui -> engine), same-proj (z-nile)
  }),

  // Chained blocked units + unblocked future roots + future -> blocked edge (f0042 -> f0044)
  u("f0040", {
    title: "Blocked UI export",
    project: "z-nile",
    tributary: "ui",
    state: "backlog",
    risk: "easy",
    depends_on: ["f0030"],
  }),
  u("f0041", {
    title: "Blocked pickman engine adapter",
    project: "pickman",
    tributary: "engine",
    state: "backlog",
    risk: "normal",
    depends_on: ["f0031"], // same-trib (engine), cross-proj (z-nile -> pickman)
  }),
  u("f0042", {
    title: "Unblocked future snake feature",
    project: "snake",
    tributary: "gameplay",
    state: "backlog",
    risk: "easy",
    depends_on: ["c0015"], // depends only on done -> future
  }),
  u("f0044", {
    title: "Blocked snake follow-up after future root",
    project: "snake",
    tributary: "gameplay",
    state: "backlog",
    risk: "normal",
    depends_on: ["f0042"], // future -> blocked must flow downward (y2 >= y1)!
  }),
  u("f0043", {
    title: "Unblocked future arcade engine",
    project: "arcade",
    tributary: "engine",
    state: "backlog",
    risk: "easy",
    depends_on: [],
  }),

  // Opportunistic approval (backlog, unblocks 0 downstream units, depends_on: [] -> future in river, opportunistic in outbox)
  u("c0050", {
    title: "Opportunistic cleanup prep",
    project: "z-nile",
    tributary: "engine",
    state: "backlog",
    risk: "easy",
    depends_on: [],
  }),
];

export const DONE_PRESET_EXPECTED = {
  week: ["c0010", "c0011"],
  month: ["c0010", "c0011", "c0012"],
  quarter: ["c0010", "c0011", "c0012", "c0013"],
  half: ["c0010", "c0011", "c0012", "c0013", "c0014"],
  "6mo": ["c0010", "c0011", "c0012", "c0013", "c0014", "c0015"],
  ytd: ["c0010", "c0011", "c0012", "c0013", "c0014", "c0015", "c0016"],
  year: ["c0010", "c0011", "c0012", "c0013", "c0014", "c0015", "c0016"],
  "12mo": ["c0010", "c0011", "c0012", "c0013", "c0014", "c0015", "c0016", "c0017"],
  "2year": ["c0010", "c0011", "c0012", "c0013", "c0014", "c0015", "c0016", "c0017", "c0018"],
  "3year": ["c0010", "c0011", "c0012", "c0013", "c0014", "c0015", "c0016", "c0017", "c0018", "c0019"],
};

export function daemon(over = {}) {
  const base = {
    "/api/state": {
      seq: 7,
      now: NOW_S,
      workers: [
        { id: "agy-1", cli: "agy", state: "working", mode: "dispatch", started: NOW_S - 120, heard: NOW_S - 5, can: ["design/risky"], holds: { unit: "f0020", activity: "code", step: "f0020", since: NOW_S - 60 } },
        { id: "claude-2", cli: "claude", state: "working", mode: "dispatch", started: NOW_S - 90, heard: NOW_S - 3, can: ["code/normal"], holds: { unit: "f0021", activity: "code", step: "f0021", since: NOW_S - 45 } },
      ],
      claims: [
        { unit: "f0020", activity: "code", step: "f0020", worker: "agy-1", since: NOW_S - 60 },
        { unit: "f0021", activity: "code", step: "f0021", worker: "claude-2", since: NOW_S - 45 },
      ],
    },
    "/api/units": {
      state: "ok",
      facts: { version: 1, at: NOW_S - 30, commit: "abc1234", sig: "sig-gv-1", withdrawn_cut: 0, dropped: 0, units: UNITS_LIST },
    },
    "/api/themes": {
      state: "ok",
      facts: {
        version: 1,
        at: NOW_S - 30,
        live: true,
        approvalsScope: "",
        commit: "abc1234",
        dropped: 0,
        themes: [
          {
            id: "ui",
            project: "z-nile",
            title: "UI",
            purpose: "Grand Plan Control Center and live panes",
            counts: { done: 4, flight: 2, approval: 2, owner: 0, open: 4 },
            workers: ["agy-1", "claude-2"],
            units: [
              { id: "f0020", title: "Active river canvas", stage: "code", phase: "flight", holder: "agy-1", since: NOW_S - 60, ids: ["f0020"] },
              { id: "f0021", title: "Active parallel engine bridge", stage: "code", phase: "flight", holder: "claude-2", since: NOW_S - 45, ids: ["f0021"] },
            ],
          },
          {
            id: "engine",
            project: "z-nile",
            title: "Engine",
            purpose: "Tracker engine",
            counts: { done: 1, flight: 0, approval: 1, owner: 0, open: 2 },
            workers: [],
            units: [],
          },
          {
            id: "engine",
            project: "pickman",
            title: "Engine",
            purpose: "Pickman engine bridge",
            counts: { done: 2, flight: 0, approval: 0, owner: 0, open: 1 },
            workers: [],
            units: [],
          },
          {
            id: "gameplay",
            project: "pickman",
            title: "Gameplay",
            purpose: "Core arcade gameplay",
            counts: { done: 2, flight: 1, approval: 0, owner: 0, open: 2 },
            workers: [],
            units: [
              { id: "R0020", title: "Gameplay physics raft", stage: "code", phase: "flight", holder: "agy-1", since: NOW_S - 30, ids: ["R0020", "c0025", "c0026"] },
            ],
          },
          {
            id: "gameplay",
            project: "snake",
            title: "Gameplay",
            purpose: "Snake gameplay",
            counts: { done: 2, flight: 0, approval: 0, owner: 0, open: 2 },
            workers: [],
            units: [],
          },
        ],
      },
    },
    "/api/approvals": {
      state: "ok",
      facts: {
        version: 2,
        at: NOW_S - 20,
        run: "20261118T115900Z-a1b2",
        scope: "",
        themes: [
          {
            id: "ui",
            project: "z-nile",
            title: "UI",
            purpose: "Grand Plan",
            rafts: [
              {
                id: "f0020",
                title: "Active river canvas",
                single: true,
                themes: ["ui"],
                tickets: [
                  {
                    id: "f0020",
                    title: "Active river canvas",
                    hash: "0123456789abcdef0123456789abcdef",
                    why: "active raft waiting on approval",
                    place: "origin/main",
                    idea: {
                      problem: "See project pickman, project arcade, tributary engine, raft R0020, ticket f0030, missing f0999, and hostile " + HOSTILE,
                      solution: "Build unified Grand Plan connecting c0010 to f0030 across engine and ui.",
                    },
                    design: [{ heading: "Architecture", text: "Links to f0021 and R0020 in pickman and arcade." }],
                    extra: [
                      { heading: "Acceptance criteria", text: "- AC1: renders Grand Plan for f0020" },
                      { heading: "Test plan", text: "- godview.test.mjs :: AC1" },
                    ],
                    comments: 0,
                    fenced: [],
                    guesses: [{ id: "G1", step: "design", when: "2026-11-18", open: "Layout", chose: "Single screen", why: "Owner decision" }],
                    reviews: [{ name: "design-review-001", verdict: "approve" }],
                    cost: { tokens: 1200, minutes: 4 },
                    links: { pr: "https://example.invalid/pr/1", branch: "R0020/1/f0020" },
                  },
                ],
              },
              {
                id: "f0030",
                title: "Blocked UI sidepane follow-up",
                single: true,
                themes: ["ui"],
                tickets: [
                  {
                    id: "f0030",
                    title: "Blocked UI sidepane follow-up",
                    hash: "abcdef0123456789abcdef0123456789",
                    why: "unblocks f0040",
                    place: "origin/main",
                    idea: { problem: "Blocks f0040", solution: "Complete sidepane follow-up" },
                    design: [{ heading: "Design", text: "Depends on f0020." }],
                    extra: [],
                    comments: 0,
                    fenced: [],
                    guesses: [],
                    reviews: [],
                    links: {},
                  },
                ],
              },
            ],
          },
          {
            id: "engine",
            project: "z-nile",
            title: "Engine",
            purpose: "Engine",
            rafts: [
              {
                id: "c0050",
                title: "Opportunistic cleanup prep",
                single: true,
                themes: ["engine"],
                tickets: [
                  {
                    id: "c0050",
                    title: "Opportunistic cleanup prep",
                    hash: "fedcba9876543210fedcba9876543210",
                    why: "no approval",
                    place: "origin/main",
                    idea: { problem: "Small cleanup", solution: "Tidy helper" },
                    design: [],
                    extra: [],
                    comments: 0,
                    fenced: [],
                    guesses: [],
                    reviews: [],
                    links: {},
                  },
                ],
              },
            ],
          },
        ],
      },
    },
    "/api/setup": {
      mode: "in-repo",
      recommended_mode: "in-repo",
      project: HOSTILE,
      test_command: HOSTILE,
      webhook_url: "",
      clis: [{ name: "agy", installed: true, models: [{ id: "gemini-4-neon-high", label: "Gemini 4 Neon", family: "gemini-4-neon", effort: "high", is_new: true }] }],
      warnings: {
        xhigh: [{ activity: "code", level: "risky", cli: "agy", model: "gemini-4-hydrogen-xhigh" }],
        same_family: [{ writer: "code", reviewer: "final-review", level: "normal", family: "gemini-4-hydrogen" }],
      },
    },
  };
  return Object.assign(base, over);
}
