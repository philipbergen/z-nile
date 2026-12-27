# Design checklist: defect

Answer each in the issue's Design before the first review round (z-design step 3).
- **Reproduction**: confirm and refine the ticket's reproduction (from ## Problem), keeping it as the failing spec case the fix must turn green on main today for the reported reason.
- **Expected behaviour**: the done issue or the plain expectation it breaks, quoted, and the feature or raft it reworks (zz-stats counts it as rework).
- **Root cause**: confirm and refine the ticket's root cause (from ## Problem), verifying the line or rule that is wrong, naming the introducing change when known, and explaining why no existing spec caught it.
- **Siblings**: every other caller or place that makes the same mistake, each fixed in this issue or captured as its own.
- **Regression guard**: the new spec case is permanent once promoted; name the existing specs the fix could turn red.
- **Smallest change**: no refactor beyond the fix; anything larger is a chore of its own.
- **Closure** (`No code change` / does not reproduce): conditions of each report (or unknown), build played vs `main`, user words kept apart from the author's reading in `Scope decision`, specs rerun by `check.sh`, and unblocked items. Requires a clean approving `design-review-NNN.md` quoting `./zn design-record <id>` regardless of `risk:`.
- **Producer / Consumer / Lifecycle Matrix** (c0664): before review, answer all four lines in the issue's Design (write `none` with a reason when a line does not apply):
  - **Writers / producers**: every command, hook, script, branch, or commit shape that writes, mutates, or generates the affected state, ref, or file format.
  - **Readers / consumers**: every command, gate, guard, wrapper, daemon, test, or skill that reads, parses, detects, or depends on it.
  - **Runtime path-existence assumptions**: for every deleted, moved, or renamed path, every runtime check, wrapper detector, symlink, config, or fallback that assumes the path exists (or stops failing closed when it disappears).
  - **Concurrent worktree / ticket blast radius**: every active worktree, open branch, prepared/active ticket, or in-flight raft that shares those files, refs, formats, or rules and could conflict or break when this lands.
