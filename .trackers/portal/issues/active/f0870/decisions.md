# decisions

## D1 | idea | 2026-12-31 | Re-home live paid play publish onto portal/scripts with approval: both
- Trigger: choice
- Choice: Target portal/scripts/ (one shared Games place, Pickman product IDs mapped, other 3 games set to 0) and escalate approval to both
- Alternatives: Keep f0169 in pickman/scripts/ or configure all four games' live product IDs now
- Pros: Respects c0210/c0557 module boundaries, preserves f0169's approved G1-G3 without inventing uncreated product IDs, and gates live money publishing with both design and code review
- Cons: Follow-up config needed once Snake/Invaders/Asteroids live product IDs exist; requires owner approval before landing
- Ref: none

## D2 | design | 2026-12-31 | Default runtime-test-live to tests/runtime/live only
- Trigger: choice
- Choice: Run only tests/runtime/live/*.luau by default (accepting explicit script paths on CLI)
- Alternatives: Also run tests/runtime/games/structure.luau and tests/runtime/portal/structure.luau by default
- Pros: Avoids failing on tests/runtime/games/structure.luau's Beta-only PaidPlay == 'test' assertion without modifying Beta tests
- Cons: Does not re-run structure.luau on live unless passed explicitly
- Ref: none

## D3 | design | 2026-12-31 | Branch paid-play.luau checks on Portal vs Games Host
- Trigger: choice
- Choice: Verify PaidPlay=='live', product IDs, and Wallet.mode on both places; assert Remotes + ArcadePaidPlay.TestPurchase + Receipts.start()==false on Portal and Pickman.Remotes + ServerStorage.Games.pickman on Games
- Alternatives: Assert Receipts.start()==false unconditionally on both places or run paid-play.luau on Portal only
- Pros: Matches Portal (Plays boots Receipts) and Games (Host defers game launch on non-reserved Open Cloud servers) without false failures
- Cons: Adds a Host branch inside paid-play.luau
- Ref: none

## D4 | design | 2026-12-31 | Name Live.deploy temp-dir deps newTmp/removeTmp
- Trigger: choice
- Choice: Use newTmp/removeTmp in DeployDeps backed by zn tmp new deploy-live / zn tmp rm
- Alternatives: Keep f0169's mktemp dep name
- Pros: Satisfies c0194/callers.spec.luau static scan of portal/scripts/ with zero overrides
- Cons: Slightly different field name than f0169
- Ref: none

## D5 | implementation | 2026-12-31 | Forward VERSION and live env vars to runtime-test-live steps
- Trigger: choice
- Choice: Pass VERSION via step env and forward all 7 ROBLOX_LIVE_*/ROBLOX_BETA_UNIVERSE_ID vars to both runtime-test-live steps in deploy-live.yml
- Alternatives: Interpolate steps.deploy.outputs into run shell line directly, or pass env vars only to the deploy step
- Pros: Avoids GitHub Actions shell injection and gives runtime-test-live the credentials and IDs needed for OC1
- Cons: Repeats the 7 env entries across 3 steps in deploy-live.yml
- Ref: none

## D6 | implementation | 2026-12-31 | Leave pre-existing c0485 zz-rules typo untouched in portal raft R0606
- Trigger: choice
- Choice: Do not edit z-nile/skills/zz-rules/SKILL.md inside portal raft R0606 for the pre-existing c0210/layout.spec.luau:156 failure from 6065b8f549 (c0485)
- Alternatives: Fix .zn back to ../zn in z-nile/skills/zz-rules/SKILL.md in this PR, or add a waiting z-nile chore to R0606
- Pros: Keeps R0606 strictly within portal scope and touched modules; does not mix z-nile and portal in one raft
- Cons: Leaves the pre-existing c0210/layout line 156 failure on main until a separate z-nile chore fixes c0485's typo
- Ref: none
