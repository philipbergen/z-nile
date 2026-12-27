## 2026-12-24, c0188, step

### Decided and why
- Built all of `c0188` and verified AC1–AC6, `watch-check`, all 38 explicit AC7 specs, `z-nile/check.sh --affected` (all 8 projects), and `./zn promote-check R0463` before escalating so the owner faces only the single sequestered `check.sh` defect.
- Kept `arcade/src/server/Boards.luau` coverage in `f0026/adapters.spec.luau` (16 cases) and pointed `d0124/adapters.spec.luau`'s `world()` at `arcadeBoards.open("").serve(board)` directly (preserving `c0128/guards.spec.luau` and `c0128/golden.spec.luau`'s `READS`/`COMPANION`/`#w.reads` anchors).
- Changed `SETUP.md:75` phrasing to "the legacy `LobbyPlaceId` on the game place (the start place's id)" because `portal/tests/acceptance/f0209/docs.spec.luau:35` asserts `"until the portal replaces it"` is absent.
- Escalated instead of patching `.trackers/pickman/issues/active/c0188/check.sh:36` (sequestered) or `z-nile/tests/run.luau` (shared test runner outside `c0188`'s `Touched modules`).
- Did not write `mutants.md`: `origin/main:z-nile/settings.toml` sets `[gate] mutants = "suspended"` (and `lessons_harvest = "suspended"`).

### Done and left
- Done: all code/doc/config edits and deletions in `pickman/`, `portal/`, and `z-nile/`; bottom-up SHA-256 chain recomputed; 82 `watch.txt` files auto-rewritten by `./zn commit`; AC1–AC6 PASS; all 38 explicit AC7 specs PASS (260/0); `z-nile/check.sh --affected` PASS (576.1s); `./zn promote-check R0463` OK; sequestration diff empty.
- Left: resolve `c0188/check.sh:36` passing directory `tests/unit/Flow/` to `lune run tests/run --` (see `questions.md` Q1), then run `./zn check c0188`, `./zn finish c0188`, `./zn trace R0463`, final review, and hand off for `./zn done R0463`.

### Key files
- `.trackers/pickman/issues/active/c0188/check.sh` (line 36: `tests/unit/Flow/`)
- `z-nile/tests/run.luau` (lines 236–267: CLI args not expanded when `fs.isDir`)
- `pickman/src/shared/Logic/Flow/init.luau`
- `pickman/tests/acceptance/{c0128/golden,c0164/walls,c0380/narrowed,c0200/narrowed,c0649/narrowed,c0650/pinned,c0198/narrowed,c0737/narrowed}.spec.luau`
- `pickman/tests/acceptance/{d0124/adapters,f0026/adapters}.spec.luau`
- `SETUP.md` (line 75)

### Tried and failed
- `./zn check c0188` AC7 fails on `tests/unit/Flow/`: `FAIL tests/unit/Flow/: could not load spec: no module present at resolved path`.
- `(cd pickman && lune run tests/run -- tests/unit/Flow)` (without trailing slash) fails the same way.

## 2026-12-25, c0188, step

### Decided and why
- Did not commit, revert, or edit `.trackers/pickman/issues/active/c0188/check.sh` (uncommitted local edit at `2026-12-25 16:15:30` replacing `tests/unit/Flow/` with `tests/unit/Flow/flow.spec.luau tests/unit/Flow/rank.spec.luau`).
- Did not run `./zn commit` for this handoff entry because `z-nile/go/internal/cmd/deliveryutil/recording.go:1046` executes `git add -A`, which would commit the uncommitted sequestered `check.sh`.
- Did not bypass the macOS sandbox / spec jail; updated `.cache/dispatch/R0463/questions.md` (Q1 and Q2) and posted a `BLOCKED:` comment on PR #1600.

### Done and left
- Done: confirmed `./zn watch-check` exits `0` with no errors; confirmed local commits `9998af8e07` and `725b599640` sit ahead of `origin/R0463/1/c0188` (`1615820049`); confirmed `./zn approve c0188 --check` reports `check.sh` changed since approval; confirmed `./zn work next R0463` reports `release - questions.md is in R0463`; confirmed `./zn live pool-status` reports `"can_sandbox":false,"cpu_limit":1800` (pid `66331`, uptime `54193s`).
- Left: resolve Q1 (commit + re-approve `c0188/check.sh` or revert + land `z-nile/tests/run.luau` fix, and clear `questions.md`), resolve Q2 (run with `"can_sandbox":true` / outside nested macOS sandbox), push `9998af8e07`/`725b599640`, run `./zn check c0188`, `./zn finish c0188`, `./zn trace R0463`, final review, and `./zn done R0463`.

### Key files
- `.trackers/pickman/issues/active/c0188/check.sh` (uncommitted edit on line 36)
- `.trackers/pickman/issues/active/c0188/approval.md` (stale `check.sh` hash)
- `z-nile/go/internal/cmd/deliveryutil/recording.go` (line 1046: `git add -A`)
- `z-nile/tests/lib/fence.luau` (line 1077: `cannot jail this run`)
- `/Users/philipbergen/code/pickman/.cache/dispatch/R0463/questions.md` (Q1, Q2)

### Tried and failed
- `./zn check c0188`: 0/7 criteria passed — every AC failed in `z-nile/tests/lib/fence.luau:1077` with `cannot jail this run (already inside a sandbox, and macOS can't nest them)`.
- `./zn approve c0188 --check`: `c0188's contract changed since approval: check.sh. Run ./zn approve c0188 again.`
- `./zn work next R0463`: `R0463: release - questions.md is in R0463. From the main checkout run ./zn stop R0463, tell the person, then ask again.`

## 2026-12-27, c0188, step

### Decided and why
- Did not edit or bypass `z-nile/tests/lib/fence.luau` or the nested macOS sandbox; every jailed spec command fails immediately with `cannot jail this run (already inside a sandbox, and macOS can't nest them)`.
- Left the pre-staged revert of `.trackers/pickman/issues/active/c0188/check.sh` (identical to `origin/main`, restoring `tests/unit/Flow/` and contract `e789baad74bb...`) intact, and left untracked `.trackers/pickman/issues/active/c0188/review-001.md` intact (valid `Commit: 5d797b13ea` / `Patch: e2239672...` stamp).
- Did not run `./zn commit`: `recording.go` runs `git add -A` and would sweep in untracked `review-001.md`, whose reviewer model is unknown and which triggers `commit-final-review` model-guard checks in `commit.go:99-101`.
- Did not write `refute-001.md` or update `c0188.md` Verification log with passing results because `c0188` is not yet rebased/merged with `origin/main`'s `c0809` (`fac14025cc`) and jailed checks could not run in this sandbox.
- Escalated in `.cache/dispatch/R0463/questions.md` (Q1) and posted a `BLOCKED:` comment on PR #1600.

### Done and left
- Done: confirmed `origin/main` (`e49c97666a`) now contains `c0809` (`fac14025cc`, directory-arg expansion in `z-nile/tests/run.luau`), resolving the root cause of `review-001.md` F1; confirmed `git merge-tree --write-tree origin/main HEAD` exits `0` (`9f02d1c08d5a...`, clean merge including `SETUP.md`); confirmed `c0188/check.sh` is byte-identical to `origin/main`; confirmed `./zn explain c0188` passes (`contract e789baad74bb3471a137243b8ae3ae3e3ea9a9e614e4defab158d292fe2e9545 ok`); confirmed `./zn watch-check` exits `0`; confirmed AC4/AC5/AC6 non-spec checks pass and `review-001.md` stamp matches `5d797b13ea`.
- Left (in an unsandboxed host/runner): commit the staged `check.sh` revert (and `review-001.md` with its reviewer model, or let the owner settle it), bring in `origin/main`'s `c0809` (merge/restack `R0463/1/c0188`), append the verified post-fix entry to `c0188.md` Verification log (closing F2), run `ZN_PROOF_CACHE=off ./zn check c0188` (7/7), `z-nile/check.sh --affected`, `./zn promote-check R0463`, `./zn approve c0188 --check`, `./zn finish c0188`, settle `review-001` / round 2, then `./zn trace R0463`, final review, and `./zn done R0463`.

### Key files
- `.trackers/pickman/issues/active/c0188/check.sh` (staged revert matching `origin/main`)
- `.trackers/pickman/issues/active/c0188/review-001.md` (untracked; `Verdict: changes`, F1 high / F2 medium; valid stamp for `5d797b13ea`)
- `z-nile/tests/run.luau` (fixed on `origin/main` by `c0809` / `fac14025cc`; not yet in `R0463/1/c0188`)
- `z-nile/tests/lib/fence.luau` (line 1077: nested sandbox refusal)
- `/Users/philipbergen/code/pickman/.cache/dispatch/R0463/questions.md` (Q1)

### Tried and failed
- `./zn run --time 30 -- bash -c 'cd pickman && lune run tests/run -- tests/unit/Flow/flow.spec.luau'`: exit 1, `cannot jail this run (already inside a sandbox, and macOS can't nest them)`.
- `./zn run --time 15 -- ./zn check c0188`: AC1 and AC2 failed with the same `cannot jail this run` error, stopped at wall-clock limit (`RC=124`).
- `./zn live pool-status`: `znlive pool-status: live daemon not running for /Users/philipbergen/code/pickman/.cache/live`.
- `./zn approve c0188 --check` and `./zn work next R0463`: did not complete within 15–45s in this sandbox (killed/timed out).
