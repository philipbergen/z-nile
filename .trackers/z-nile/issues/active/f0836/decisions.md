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
