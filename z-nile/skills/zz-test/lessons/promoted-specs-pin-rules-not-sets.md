---
title: A promoted spec pins the rule, not today's set
when: both
tags: [specs, regression, promotion]
check: Does any promoted case assert the exact current set of something later work is expected to extend (skills, folders, links, registry entries, lessons), instead of the rule each member must meet? And for structure (a module's requires, a feature's edges, a key map), does it pin the rule (requires stay inside Logic, the needed one is among them, the edge is declared) rather than an exact count, and where an exact set is meant, does the Design call it a contract?
---
A spec that says "these are exactly the ten skills" or "pickman's skills hold no lesson" is true on the day it is promoted and turns red the day a planned issue adds the eleventh skill or the first lesson. That issue must then override it, or worse, an unrelated raft's `done` gate goes red.

**Why:** c0115 prep: `layout.spec` first pinned `z-nile/skills` as exactly the ten skills and `.claude/skills` as exactly their links, and said pickman's skills hold no lesson. c0116 adds `z-raft`, and any lesson-writing raft adds a pickman lesson. Rewritten to pin presence of the ten, links equal to whatever folders exist, and no state claim. f0158 design review 003 F3: clear.spec's "every accepted overlap still happens" case, once promoted, would have made d0149's circles or a smaller FIRE an override of f0158; its exactness now runs only at f0158's check and done (an env variable only AC2's check.sh line sets).

**How to apply:** for each set a promoted case reads, ask whether a planned or ordinary change adds to it. If so, assert membership (the named ones are there) and the rule (every member is well formed, the links equal the folders found), never equality with a literal list. Put "this change doesn't make X" claims in `check.sh`, which is not rerun after `done`.

c0264 design review 009 F9: a promoted case required a label naming one capture of the day (c0305); it now asserts that the section carries a state label naming an issue, and the exact ids stay in the sequestered check.

**Also:** d0297 design review 001 F3: a wiring case asserted that exactly `z-nile/engine/main.luau` holds the flag and located `function cmd.finish(` by name, while c0180 plans to split `main.luau` into one module per command. Pin where the use may be by its content (inside a selector call's argv, in the file that writes `results.txt`), and keep a correct variant that moves the function to its own module.

c0230 design review 001 F5: a promoted docs spec pinned a lesson's `check` and body word for word, and c0181 is prepared to rewrite every lesson's check and cap its body, so either landing order turned one of them red. Lesson text is meant to change: pin its wording only in check.sh before `done`, and in the suite only that the lesson a tool names exists.

f0208 design review 001 F8: a place spec pinned "Play requires only Card", "Modes requires only Play" and the exact edge list, though portal's meta spec already enforces declared edges and Logic-only requires; it now pins that the requires stay inside Logic (or Shared) and include the needed module, and that the edge is among the declared ones. The card's exact seven keys stay pinned on purpose: the Design calls them a contract the user rules on.

**Note** (R0117 design review 001 F2): the same holds for a raft's RCn over a file main keeps writing. RC1 first pinned the portal map's deps block as exactly two lines, but every later prep writes its new edges on main at prep time (z-design step 2). It now pins rules: the comment line is exact, `Play -> Card` occurs once, every other line is an edge, every edge origin/main has is kept, and the two headings occur once each, in order. Ask: will a prep that lands on main during this raft's execution window add a line to the set this check compares?

**Note** (R0161 final-review-001 F6, 2026-11-28): f0459's `lineup.spec` compares every answer of four other CLIs with a copy frozen in the spec, and `delegation-docs.spec` pins whole sentences of AGENTS.md and the skills; once promoted, a model bump of any CLI or a reworded sentence turns them red. "This change moves no other CLI" is a claim about the change: put the frozen comparison in `check.sh`, and keep the rule in the spec.
