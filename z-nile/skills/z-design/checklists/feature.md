# Design checklist: feature

Answer each in the issue's Design before the first review round (z-design step 3).
- **Behaviour**: every player-facing or developer-facing outcome the capture names, each with a Design paragraph and a Checked criterion (Judged or Observed only where the zz-test skill allows it).
- **Interfaces**: the public types and signatures each new or changed module exports, and who calls them.
- **The split**: what is pure and unit-tested, and what is a thin adapter; for a game, what the server decides and what a client may only ask for (the project's own architecture rules: `pickman-arch` for pickman).
- **Scalability, Maintainability, Usability**: answered for this feature, from the design checklist of the project's architecture rules (`pickman-arch` for pickman, `zz-arch` for the tooling).
- **Edge cases**: empty input, bounds, simultaneous events, a player who leaves or respawns, frame-rate independence.
- **Measurable proxies**: every "feels right" turned into a number a spec can check, with what is left for Observed kept to the minimum.
- **Overrides**: a promoted spec the feature turns red is changed by its own chore, named in `depends_on` (z-design step 3, Override check).
- **Spec–Design correspondence**: every behaviour, message shape, stream and edge case the Design states has a failing spec case, every sequestered assertion traces back to a Design sentence (with exact pinned strings quoted), and every `check.sh` label states only what its command verifies.
- **Prototype check**: run sequestered specs against a scratch prototype (for risky or intricate changes) to confirm they pass and type-check cleanly; final verification is the local full gate on the machine that merges, never GitHub Actions.
- **Captured scope**: compare the draft against `./zn capture <id>` before review and before `design: ready`; keep the captured title, Problem and Solution outcomes intact, and never narrow, defer or drop a captured outcome without a recorded `Scope decision (user, YYYY-MM-DD)` line.
- **Testable mutant reasons**: before marking a verification or mutant row `reasoned` (or claiming a behaviour is unobservable), try to observe it through public outputs, events or seeds and write a concrete, checkable reason a reviewer can test.
- **Required steps on every path**: do not bury a required step inside an optional branch or behind a shortcut (such as "approve with no findings" or a skipped merge); trigger it where every execution path passes, including early exits and blocked paths.
- **Named artifacts**: for every file, table, config or data source the Design names, write its exact schema or content (with an example), where it comes from, and what happens when it is missing.
- **Producer / Consumer / Lifecycle Matrix** (c0664): before review, answer all four lines in the issue's Design (write `none` with a reason when a line does not apply):
  - **Writers / producers**: every command, hook, script, branch, or commit shape that writes, mutates, or generates the affected state, ref, or file format.
  - **Readers / consumers**: every command, gate, guard, wrapper, daemon, test, or skill that reads, parses, detects, or depends on it.
  - **Runtime path-existence assumptions**: for every deleted, moved, or renamed path, every runtime check, wrapper detector, symlink, config, or fallback that assumes the path exists (or stops failing closed when it disappears).
  - **Concurrent worktree / ticket blast radius**: every active worktree, open branch, prepared/active ticket, or in-flight raft that shares those files, refs, formats, or rules and could conflict or break when this lands.
