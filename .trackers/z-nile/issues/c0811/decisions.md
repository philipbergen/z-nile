# decisions

## D1 | design | 2026-12-27 | Place shared draft PR closer in deliveryutil
- Trigger: choice
- Choice: Add deliveryutil/prclose.go beside prbody.go and call it from done.go and closecmd.go
- Alternatives: Put it in stateutil, put it in a new package, or duplicate it in done and closecmd
- Pros: Reuses OnGitHub, CaptureCommand, and ParseLayerBranch with zero import cycles and minimal edits to busy files done.go and closecmd.go
- Cons: closecmd gains a dependency on deliveryutil
- Ref: none

## D2 | design | 2026-12-27 | Skip draft PR closing on zn close --carry and zn done --stage
- Trigger: choice
- Choice: Close draft PRs only after origin/main is updated (published zn close and post-push zn done)
- Alternatives: Also close draft PRs on --carry or --stage
- Pros: Prevents premature closing of PRs before work lands or closes on main, and preserves c0278 offline --carry contract
- Cons: Local-only closes wait until the branch lands to close draft PRs
- Ref: none

## D3 | design | 2026-12-27 | Use gh pr list --limit 500 and fail-closed openRafts
- Trigger: assumption
- Choice: List open PRs with --limit 500 via REST JSON and skip RNNNN/ PRs if origin/main cannot be read
- Alternatives: Use default gh limit (30), or assume no open members on read error
- Pros: Avoids silently missing PRs past 30 (45 open PRs in repo inventory) and avoids closing PRs for rafts that still have open members
- Cons: Slightly larger single JSON payload; read errors leave stale PRs open with a warning
- Ref: none
