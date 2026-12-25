## 2026-12-24, f0706, step
### Decided and why
- Implemented the full `f0706` outcome loop (`internal/outcomes`, `internal/cmd/outcomefacts`, `internal/cmd/outcome`, `metrics`, `audit`, `watchcmd`, `trackerstate/watchvet.go`, `cmd/zn` wiring, `stateutil/render.go`, `live-cli.watch.txt`, `zz-stats`, `zz-rules`).
- In `outcomefacts.go`, `metaCache` prefers `done/` > `active/` > `backlog/` (`findPreferringDone`) because `f0706/acceptance/outcomefacts_test.go` leaves a backlog copy and a `done/` copy of `f0101` in the same fixture, causing `store.Tracker.Find` to error on duplicate id.
- Updated `z-nile/go/cmd/zn/commands_test.go` and `z-nile/go/internal/cmd/gostatus/gostatus_test.go` from 95 to 96 commands (main added `questions`, `explain`, etc. after design prep wrote `92 -> 93`).
- Refused to bypass `cmd/zn/front.go` (`wantsFrontDoor`) or loosen `internal/host/front.go` (`isInRepoTracker`) to paper over the missing `.trackers/next` in sequestered `acceptance/outcome_cmd_test.go`, and refused to edit sequestered `check.sh` or `acceptance/` or out-of-scope `z-nile/lib/fence.sh`.

### Done and left
- Done: all production code, unit tests, `live-cli.watch.txt`, `zz-stats` / `zz-rules` docs. All 97+ Go packages pass (`go test` via `z-nile/check.sh --project z-nile --affected` passed everything except `gostatus` count 95->96 now fixed & green, and transient `cmd/znlive` timeouts which passed on immediate re-run in 6.5s). `promote-check f0706` OK. `AC6 tidy OK`.
- Done (via shared main `znlive pool-exec --dir /Users/philipbergen/code/pickman/.cache/live`): AC1, AC2, AC4, AC5, AC6 all PASS verbatim; scratch copy of AC3 with `.trackers/next` added PASSES 100%.
- Left (blocked on human decision, see `questions.md`):
  1. Fix sequestered `.trackers/z-nile/issues/active/f0706/acceptance/outcome_cmd_test.go` to add `.trackers/next` (or `z-nile/go/cmd/zn/main.go`) and update digest `T3` in `f0706/check.sh`.
  2. File/fix `z-nile/lib/fence.sh:646` so `znlive pool-exec` receives `--dir` for the main checkout's state dir when `cwd` is under `.cache/` (so `./zn check f0706` works inside a dispatched macOS outer sandbox).
  3. After those land/apply, run `./zn check f0706`, `./zn finish f0706`, `./zn trace R0450`, and the final adversarial review (note `[gate] mutants` and `[gate] lessons_harvest` are `suspended` on `origin/main`).

### Key files
- `z-nile/go/internal/outcomes/outcomes.go` (and `outcomes_test.go`)
- `z-nile/go/internal/cmd/outcomefacts/outcomefacts.go` (and `outcomefacts_test.go`)
- `z-nile/go/internal/cmd/outcome/outcome.go` (and `outcome_test.go`)
- `z-nile/go/internal/cmd/metrics/outcomes.go`, `sections.go`, `metrics_test.go`
- `z-nile/go/internal/cmd/audit/audit.go`, `source.go`, `audit_test.go`
- `z-nile/go/internal/cmd/watchcmd/defect.go`, `budget.go`, `net.go`
- `z-nile/go/internal/trackerstate/watchvet.go`, `watchvet_test.go`
- `z-nile/go/cmd/zn/commands.go`, `commands_test.go`, `main.go`, `wave_b2.go`
- `z-nile/go/internal/cmd/gostatus/gostatus_test.go`
- `z-nile/go/internal/cmd/stateutil/render.go`
- `z-nile/tests/tooling/live-cli.watch.txt`
- `z-nile/skills/zz-stats/SKILL.md`, `z-nile/skills/zz-rules/SKILL.md`

### Tried and failed
- `./zn check f0706` failed 0/6 under this dispatched macOS outer sandbox with `signal-jail: signal confinement could not be enforced on macOS`: `z-nile/lib/fence.sh:646` runs `znlive pool-exec` from `z-nile/.cache/f0706-go-...` without `--dir`, so `ac.sh`'s `.cache/.git` sentinel blocks state-dir discovery (exit 3), and fallback `/usr/bin/sandbox-exec` cannot nest inside the outer sandbox.
- Verbatim `TestF0706AC3_OutcomeCommand` run via main `znlive pool-exec` failed at `f0706_outcome_cmd_test.go:100` with exit 4 (`zn: tracker: the host already tracks ".trackers/z-nile/issues/c0201/c0201.md"`) because the fixture lacks `.trackers/next` and `z-nile/go/cmd/zn/main.go`; line 96 only matched `worktree` inside `".worktree"` by accident.
- Running `znlive pool-exec --dir "$PWD"` spawned a short-lived daemon in the worktree root (which exited on binary mismatch); stray files were removed and not committed.

## 2026-12-24, f0706, step
### Decided and why
- Both earlier blockers were resolved on `origin/main` and merged (`2eac48b755`). Verified `f0706` approval (`1587fbce7c1b` by Phil Bergen) and passed `./zn check f0706` 6/6.
- Ran `GOFLAGS=-p=4 ./zn finish f0706` (no `ZN_*` env vars changed, `-count=1` and `-timeout 300s` preserved) because host load average was 49–84 on 18 cores and `ZN_GO_TEST_CACHE=off` caused default parallelism to hit 300s timeouts and `cmd/znlive` 2s startup flakes.
- Completed per-layer code review `review-001.md` (`gemini-4-neon-high`, `Verdict: changes`, 2 high / 4 medium / 1 low) and fixed all 7 findings F1–F7 at `0922bcf37` (including catching a newline-trimming bug in `watchvet.go`'s `vetWatchNetOutcomes` on header-only `outcomes.md`).
- Refused to kill or restart the shared main-checkout `znlive` daemon (`pid 12551`, `"can_sandbox":false`) from inside this outer sandbox.

### Done and left
- Done: first finish (`e84e28fe8e`, 97/97 Go packages green in 3m33s), `review-001.md` committed and summarized on PR #1596, all F1–F7 fixed and committed (`0922bcf37`), `harvest.md` and `f0706.md` updated and committed, `Review 001 addressed` posted on PR #1596 (comment 8053573332).
- Done on `0922bcf37`: `./zn check f0706` passed 6/6 and `GATE PASSED (static)` passed 97/97 Go packages (338.2s) before `znlive` exited on binary replacement during `preflight c0193-tree`.
- Left:
  1. Restart the shared host `znlive` daemon outside the sandbox so `pool-status --dir /Users/philipbergen/code/pickman/.cache/live` reports `"can_sandbox":true`.
  2. Run `GOFLAGS=-p=4 ./zn finish f0706` (wait for `f0706 check.sh` + static + `c0193-tree`).
  3. Write and commit `.trackers/z-nile/issues/active/f0706/refute-001.md` with `--phase code-review` (full text already posted on PR #1596 comment 8053573332; draft copy saved in `.cache/refute-001.md.tmp`).
  4. Run `./zn dispatch zz-review f0706 --mode code` (round 2) and, once approved, `./zn trace R0450`, `./zn dispatch zz-review R0450 --mode final`, and finish Phase 5 (`Ready to merge`).

### Key files
- `.trackers/z-nile/issues/active/f0706/review-001.md`, `harvest.md`, `f0706.md`
- `z-nile/go/internal/cmd/outcomefacts/outcomefacts.go`, `outcomefacts_test.go` (F1, F4, F7)
- `z-nile/go/internal/cmd/watchcmd/net.go`, `watchcmd_test.go` (F2)
- `z-nile/go/internal/cmd/outcome/outcome.go`, `outcome_test.go` (F3, F5)
- `z-nile/go/internal/outcomes/outcomes.go`, `outcomes_test.go` (F5)
- `z-nile/go/internal/cmd/metrics/outcomes.go`, `metrics_test.go` (F5)
- `z-nile/go/internal/trackerstate/watchvet.go`, `watchvet_test.go` (F6)

### Tried and failed
- Bare `./zn finish f0706` (without `GOFLAGS=-p=4`) failed 3 times under host load 49–84 (`cmd/zn`, `internal/cmd/dispatch`, `approve`, `done` hit 300s timeout; `cmd/znlive` hit 2s startup timeouts; `deliveryutil` hit `signal: killed` on `git commit`). `GOFLAGS=-p=4` eliminated the thrashing cleanly.
- `GOFLAGS=-p=4 ./zn finish f0706` after `0922bcf37` passed 6/6 AC and 97/97 Go packages, then failed at `preflight c0193-tree` with `znlive pool-exec: refused error: context canceled` because another process replaced `/Users/philipbergen/code/pickman/.cache/bin/znlive` and the daemon restarted inside a sandbox (`pid 12551`, `"can_sandbox":false`, `GIT_CONFIG_*` in env).
- Subsequent `./zn finish f0706` failed 0/6 with `signal-jail: signal confinement could not be enforced on macOS`.
- `./zn commit` refused `refute-001.md` before re-finishing (`f0706 is not finished: ./zn finish f0706`).
