# decisions

## D1 | design | 2026-12-28 | Read-only git ls-remote for remote drift
- Trigger: choice
- Choice: Run read-only git ls-remote --heads origin once per dry-run and fall back to local tracking refs with a warning if unreachable.
- Alternatives: Run git fetch origin (mutates refs/remotes and FETCH_HEAD) or skip remote checks entirely (misses remote drift).
- Pros: Detects real remote drift without touching .git, refs, or FETCH_HEAD; stays fast offline.
- Cons: Requires the caller to run git fetch when drift is reported.
- Ref: none

## D2 | design | 2026-12-28 | Dedicated dryrun.go reusing shared validators
- Trigger: choice
- Choice: Put dry-run logic in z-nile/go/internal/cmd/approve/dryrun.go calling existing shared helpers (Choose, approvable, who, dirty, rightBranch, CollectContract, CollectAcceptanceSummary, CheckItem, RecordProvenance, RefuseStale).
- Alternatives: Thread a dryRun bool through place, here, approveOriginLayer, approveMainPlumbing, and publishPending.
- Pros: Strictly auditable zero-write path with no risk of accidental mutation, browser launch, or prompt inside mutating functions.
- Cons: Adds one small Go file alongside approve.go.
- Ref: none

## D3 | design | 2026-12-28 | Warn on PICKMAN_PUBLISH=0 instead of failing via Guarded
- Trigger: choice
- Choice: Emit a warning on stderr when PICKMAN_PUBLISH=0 is set and skip stateutil.Publishing/Guarded as a dry-run blocker.
- Alternatives: Call stateutil.Publishing directly inside dry-run.
- Pros: Allows zn approve --dry-run to succeed inside check.sh and jailed test runners where Guarded returns true.
- Cons: Dry-run warns rather than exiting non-zero when PICKMAN_PUBLISH=0 is explicitly set.
- Ref: none

## D4 | design | 2026-12-28 | Raise risk to risky and keep terminalSay unchanged
- Trigger: choice
- Choice: Raise risk: risky (approval: pre-code) because f0836 updates boundcmd and approve agent guards, and leave boundcmd.terminalSay unchanged.
- Alternatives: Keep risk: normal (skip design review) or edit terminalSay text (breaks verdicts.json golden vectors).
- Pros: Matches f0598 precedent with a mandatory clean design review and preserves TestVerdictsMatchTheOriginal byte-for-byte.
- Cons: Adds one design review round before coding.
- Ref: none

## D5 | implementation | 2026-12-29 | Cross-segment marker scrubbing guard for approve
- Trigger: choice
- Choice: In boundcmd.scrubsMarkers, track marker clearing per segment and refuse when any other segment invokes approve.
- Alternatives: Global check across all commands breaks verdicts.json line 1034 (clearing marker before zn list is ok:true); per-segment only allows clearing marker in a prior statement before dry-run approve.
- Pros: Preserves verdicts.json byte-for-byte while blocking cross-statement marker clearing before approve in foreground.
- Cons: Only checks cross-segment marker clearing when approve is mentioned.
- Ref: none

## D6 | implementation | 2026-12-29 | Minimal fixture adaptation for f0836ExplainerHTML
- Trigger: guess
- Choice: Move the changes section between before and after and add a choice block in acceptance/dryrun_test.go:f0836ExplainerHTML.
- Alternatives: Weaken explainer.Check validation rules (breaks production explainer enforcement).
- Pros: Exercises real explainer.Check in AC1-AC4 without altering any AC invariant or Overrides entry.
- Cons: Requires Acceptance audit line from the final reviewer.
- Ref: G1

## D7 | implementation | 2026-12-29 | Seed draft stub c0011 on origin/main in AC1 fixture
- Trigger: guess
- Choice: Seed c0011 as a draft stub on f.main and push to origin/main before branching prep-wt-item in TestF0836AC1_DryRunPassAndZeroMutation.
- Alternatives: Change place.go:load to scan all linked prep worktrees (outside Touched modules and changes real approve semantics), or run AC1 from wt instead of f.main (drops cross-worktree discovery check).
- Pros: Keeps dry-run 1:1 with real approve while still testing cross-worktree discovery from main.
- Cons: Requires Acceptance audit line from the final reviewer.
- Ref: G2

## D8 | implementation | 2026-12-29 | Include expected top layer name on detached active raft dry-run
- Trigger: choice
- Choice: In dryrun.go:dryRunWorktreeRecord, append the expected top layer name when w.rightBranch fails with 'is on no branch' on an active issue.
- Alternatives: Modify real approve.go:rightBranch error message (changes real approve behavior outside non-goals).
- Pros: Keeps real approve untouched while naming the expected top layer for detached active raft worktrees.
- Cons: Small wrapper around rightBranch in dryrun.go.
- Ref: none
