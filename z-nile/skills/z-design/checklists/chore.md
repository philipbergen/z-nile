# Design checklist: chore

Answer each in the issue's Design before the first review round (z-design step 3). A fix of a wrong spec is a chore even when it fixes a bug; a z-nile command, gate or guard that does the wrong thing is a defect (z-idea, Classify the work).
- **No behaviour change** for players: say which behaviour stays exactly as it is, and which spec shows it.
- **Overrides**: every promoted spec the chore changes, named on its `Overrides:` line with what it still pins (a chore may change promoted specs in its own raft).
- **Existing work**: which prepared, active or mid-prep items, open branches and sequestered `check.sh` files fail the new rule or layout on the day it lands, and what each does then (lesson z-design/new-rules-migrate-existing-work).
- **Shared state**: any file `main` keeps writing during the raft (a counter, a map, a registry) stays untouched by the branch, and the tooling picks the live copy from the base it fetched.
- **Restated rules**: every skill, AGENTS.md line and comment that restates a changed rule changes with it, and the new wording is pinned.
- **Moves**: a move is its own renames-only commit, so the review can read it with rename detection.
- **Guards**: any change near the repository guards, the publisher or the gate fails closed (zz-arch skill).
- **Other preps**: before relying on or promising anything about another open or in-flight issue, inspect its current document and sequestered specs (`git worktree list`), quote what they say, and settle any disagreement or landing order (`depends_on`) before writing the promise.
- **Runnable instructions**: every instruction added to skills or docs must be runnable in every role and directory that reads it (main checkout, worktree, capture, subagent, reviewer); route actions a role cannot run to something that can land.
- **Confirmed overrides**: confirm an `Overrides:` list by running the affected or full suite on a prototype rather than relying on grep alone, because specs pinning rendered templates, digests or counts can fail without naming the changed string.
- **Skipped checks**: list every check the everyday test loop skips for the edited files (such as `promote-check` type-checking, stylua/selene on sequestered specs, or slow-tier sweeps) and rerun each after every edit it guards.
