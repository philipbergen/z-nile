# Trace: R0606

Commit: 14dce0b35d3991cb1a25944d60dff1ad77b9dd4f

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0870:P1: Live paid play publish on portal/scripts (re-homed from pickman/f0169 post-c0210) |  |  |  |
| f0870:AC1: `Live.plan`, `Live.attributes`, and `Live.project` set `PaidPlay = "live"`, Pickman's `PlayProductId` and `ContinueProductId`, and `0` (`closed` mode) for `snake`, `invaders`, and `asteroids` on `Games` and `Portal`, fail closed on missing/invalid/duplicate/Beta-matching IDs without leaking `ROBLOX_LIVE_API_KEY`, and return `nil` when unconfigured. |  |  |  |
| f0870:AC2: `Live.deploy` builds all targets before publishing, removes its temp directory on success and failure, writes `GITHUB_OUTPUT`, and skips when unconfigured; `Live.runtime` runs `tests/runtime/live/*.luau` for `--place Portal` or `--place Games` and skips when unconfigured. |  |  |  |
| f0870:AC3: `portal/tests/runtime/live/paid-play.luau` returns `"PASS"` on a live-wired `Portal` server (including `Receipts.start() == false` and `Wallet.mode("pickman") == "live"`) and on a live-wired `Games` server, and fails on any broken live paid-play condition. |  |  |  |
| f0870:AC4: `.github/workflows/deploy-live.yml` is manual-only (`workflow_dispatch`), runs `scripts/deploy-live` and `scripts/runtime-test-live` from `portal/`, passes `ROBLOX_LIVE_*` variables and `ROBLOX_BETA_UNIVERSE_ID`, and leaves `.github/workflows/deploy.yml` Beta-only. |  |  |  |
| f0870:AC5: Existing Beta publish specs (`c0210/plan`, `c0210/workflow`, `c0829/deploy-if`) pass unchanged. |  |  |  |
| f0870:AC6: None. |  |  |  |
| f0870:AC7: OC1: Operator configures `ROBLOX_LIVE_API_KEY` secret and `ROBLOX_LIVE_UNIVERSE_ID`, `ROBLOX_LIVE_PLACE_ID`, `ROBLOX_LIVE_GAME_PLACE_ID`, `ROBLOX_LIVE_PLAY_PRODUCT_ID`, `ROBLOX_LIVE_CONTINUE_PRODUCT_ID` variables, and manually dispatches `.github/workflows/deploy-live.yml`; `deploy-live` publishes `Games` and `Portal` and `runtime-test-live` passes `paid-play.luau` on both places. |  |  |  |
| f0870:AC8: OC2: On the live production experience, after Pickman's free hourly game is used, PLAY/CONTINUE opens Roblox's real 1 Robux Developer Product purchase dialog and grants on purchase, while `snake`/`invaders`/`asteroids` refuse paid play (`closed` mode) and Beta stays in test mode. |  |  |  |

## Source files

| file | claims |
|---|---|
| .github/workflows/deploy-live.yml |  |
| portal/scripts/deploy-live.luau |  |
| portal/scripts/lib/live.luau |  |
| portal/scripts/runtime-test-live.luau |  |
| portal/tests/runtime/live/paid-play.luau |  |
