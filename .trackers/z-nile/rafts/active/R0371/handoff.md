## 2026-12-20, f0714, step
### Decided and why
- Implemented the full `f0714` layer on `R0371/1/f0714` matching `f0714.md` without editing any sequestered `check.sh` or `acceptance/` file.
- Kept `EvalApprovalWaiting` pure and exact; in `trackerindex/parse.go`, appended `(changed: <parts>)` when `ReworkSince` outranked `ApprovalChanged` so `TestTrackerIndexFormatAndWebParity` stays green.
- In `checkdesign/checkdesign.go`, set `OriginApproval` only when `origin/main` has `approval:`, `design: ready`, or explicit `risk:` so brand-new draft stubs do not trip downgrade refusal (`TestStatusPreparedCountsUncommittedAndUntrackedPrepLines`).
- In `done/done.go`, kept legacy `"no approval"` wording when `readyRec.Lands && !anyExplicit && !preCodeOff && len(approvalRaised) == 0` so `TestDoneWaitsForApprovalWhenTheClaimSaysLandsApproved` passes.
- In `approve/run.go`, `RulingRefusalWithUnits` returns `is not a ticket id` for raft IDs when `unitOf == nil` so legacy `TestRulingRefusal` passes; raft rulings validate when `unitOf != nil`.
- Fixed a real bug found by repro in `approve/plumbing.go` and `approve/batch.go`: both origin-layer short-circuits now check `!needsPostCode` before saying `already approved on origin/<layer>`.
- Stopped and escalated to `questions.md` (never weakening `dispatch.ParseGrouped` or `approve.refuseAgent` or editing sequestered specs) because 2 sequestered `f0714` acceptance specs contain test-fixture bugs.

### Done and left
- Done: all `f0714` Go code, skills (`z-idea`, `z-design`, `z-raft`, `z-approve`, `zz-review`, `zz-rules`), and `live-cli.watch.txt`; `gofmt`, `go vet`, `sigguard`, `modtest`, and all 17 modified Go packages pass.
- Done: `./zn check f0714` passes 5/7 (`AC1`, `AC3`, `AC4`, `AC6`, `AC7`); throwaway repro tests confirm `stagegate.Raft` coherence raise and `approve` `both` post-code flow both pass once the 2 spec fixture bugs are fixed.
- Left: fix the 2 sequestered `f0714` acceptance specs (requires owner decision; see `questions.md`), re-run `./zn check f0714`, finish `f0714`, then build layer 2 (`f0715`), verify `R0371`, trace, and final review.

### Key files
- `z-nile/go/internal/trackerfmt/approval.go`, `provenance.go`, `approval_test.go`
- `z-nile/go/internal/cmd/query/approval.go`, `guardutil/provenance.go`, `stateutil/stophelper.go`
- `z-nile/go/internal/cmd/newcmd/newcmd.go`, `idea/{idea,cmd}.go`, `audit/audit.go`, `checkdesign/checkdesign.go`, `stagegate/stagegate.go`, `status/status.go`
- `z-nile/go/internal/cmd/deliveryutil/readycheck.go`, `ready/{ready,ready_test}.go`, `work/{work,workread}.go`, `done/done.go`
- `z-nile/go/internal/cmd/approve/{waiting,place,approve,batch,plumbing,gather,run,walk,apply,land}.go`
- `z-nile/go/internal/trackerindex/{types,index,parse}.go`
- `z-nile/skills/{z-idea,z-design,z-raft,z-approve,zz-review,zz-rules}/SKILL.md`
- `z-nile/tests/tooling/live-cli.watch.txt`
- Blocked sequestered specs (untouched): `.trackers/z-nile/issues/active/f0714/acceptance/ac2-guards.spec.luau`, `.trackers/z-nile/issues/active/f0714/acceptance/ac5-approve.spec.luau`

### Tried and failed
- Bare `gofmt -l $pkgs` in zsh failed (no word splitting); passed as zsh array `pkgs=(...)`.
- Initial `TestF0714ReproApproveBoth` returned `c0001 is already approved on origin/R0001/1/c0001` because `approve/plumbing.go:220` and `approve/batch.go:1229` omitted `!needsPostCode` — fixed and re-verified green.
- Sequestered `ac2-guards.spec.luau` line 95 writes `grouped: f0010=<hash>` instead of `grouped: [f0010@<hash>]` (fails `dispatch.ParseGrouped`).
- Sequestered `ac5-approve.spec.luau` (`TestF0714BothCheckpointCheckAndLandFact`) calls `t.Setenv("ZN_DISPATCH", "")` instead of stripping `ZN_DISPATCH=1` and `PICKMAN_FENCE_SPECS=1` from `r.Env`, omits `git push origin deliverytest.Layer`, omits `git config user.name`, and omits `z-nile/lib/fence.sh`.

## 2026-12-20, f0714, step
### Decided and why
- Kept `R0371/1/f0714` blocked without editing sequestered `acceptance/` files or weakening `dispatch.ParseGrouped` / `approve.refuseAgent`, because `origin/main` still has no update to `f0714` since `tracker: ready R0371` (`e6f1799286`) and `questions.md` `## Q1` remains unanswered (same PR #1528 `BLOCKED:` state).
- Independently verified both claims in `handoff.md` and `questions.md` against the actual source files (`dispatch/filing.go`, `stateutil/raftplan.go`, `stagegate/stagegate.go`, `approve/walk.go`, `approve/plumbing.go`, `deliverytest/deliverytest.go`) and by re-running `./zn check f0714`.

### Done and left
- Done: confirmed `ac2-guards.spec.luau` fails on `grouped: f0010=<hash>` (`dispatch.ParseGrouped` requires `[f0010@<hash>]`) and `ac5-approve.spec.luau` fails on `ZN_DISPATCH` inside `deliverytest.Repo.Env` (plus missing `user.name`/`user.email`, `z-nile/lib/fence.sh`, and push of `deliverytest.Layer`).
- Done: confirmed `go test -count=1 ./internal/trackerfmt ./internal/cmd/query` passes (`0.012s` / `1.672s`).
- Done: observed that in this dispatch run (`ulimit -t 1800`), `./zn check f0714` printed `0/7 criteria passed` with `ac1`, `ac3`, `ac4`, `ac6`, `ac7` printing only `bounded: the caller's CPU limit of 1800 s is lower than --cpu 3600: it stays` and exiting `1` silently. A direct `--cache-child --stage-results` run of `ac7-docs.spec.luau` wrote `"ok":true` (`0.04s`) yet still exited `1` (note: `./zn run --time 10 --cpu 3600 -- true` exited `0`).
- Left: owner decision on `questions.md` `## Q1` (fix the two sequestered `f0714` acceptance specs), verify `./zn check f0714` passes 7/7 (and inspect the silent exit-1 runner behavior under `ulimit -t 1800` if it recurs), finish `f0714`, then build layer 2 (`f0715`), verify `R0371`, trace, and run final review.

### Key files
- `.trackers/z-nile/issues/active/f0714/acceptance/ac2-guards.spec.luau` (untouched; line 95 malformed `grouped:`)
- `.trackers/z-nile/issues/active/f0714/acceptance/ac5-approve.spec.luau` (untouched; `deliverytest.New` env/push/fence setup)
- `z-nile/go/internal/dispatch/filing.go`, `z-nile/go/internal/cmd/stagegate/stagegate.go`, `z-nile/go/internal/cmd/approve/walk.go`, `z-nile/go/internal/cmd/deliverytest/deliverytest.go`

### Tried and failed
- Re-ran `./zn check f0714`: exited 1 (`0/7 criteria passed`); `AC2` and `AC5` reproduced the exact two sequestered spec fixture bugs, and `AC1`/`AC3`/`AC4`/`AC6`/`AC7` exited `1` silently after the `bounded:` CPU-limit line.
- Ran `ac7-docs.spec.luau` with `ZN_MEASURED=1` and with `--cache-child --stage-results`: stage JSON recorded `"ok":true` (`0.041s`), yet the runner still exited `1` with empty stderr.
- Did not retry modifying `dispatch.ParseGrouped`, `approve.refuseAgent`, or sequestered specs (same invariants as earlier entry).

## 2026-12-20, f0714, step
### Decided and why
- After user ruling commit `c774f572ed` fixed the initial `grouped:` and `r.Env` bugs, re-ran `./zn check f0714` (5/7 PASS: `AC1`, `AC3`, `AC4`, `AC6`, `AC7`).
- Did not edit sequestered `acceptance/` files or weaken `checkdesign` Steelman / `stateutil.Guarded`; instead isolated and end-to-end verified all 4 remaining fixture bugs in throwaway copies under `z-nile/.cache/`, then escalated to `questions.md`.

### Done and left
- Done: confirmed `f0714` production code passes every check in both `ac2-guards.spec.luau` and `ac5-approve.spec.luau` when the 4 fixture lines are fixed (`ac2-guards` 1/1 pass; `TestF0714*` 2/2 pass in `3.647s`; `ac5-approve` Lua half 1/1 pass).
- Done: wrote `/Users/philipbergen/code/pickman/.cache/dispatch/R0371/questions.md` with the exact 4 fixes, 3 alternatives, and recommendation; cleaned all scratch dirs under `z-nile/.cache/`.
- Left: apply the 4 owner-authorized fixture fixes in `ac2-guards.spec.luau` and `ac5-approve.spec.luau`, re-run `./zn check f0714` (expect 7/7), `./zn finish f0714`, then build layer 2 (`f0715`), verify `R0371`, trace, and run final review.

### Key files
- `.trackers/z-nile/issues/active/f0714/acceptance/ac2-guards.spec.luau` (untouched; `issueDoc` missing `## Steelman` / `Simpler:` for `check-design f0010` at line 315)
- `.trackers/z-nile/issues/active/f0714/acceptance/ac5-approve.spec.luau` (untouched; line 136 `fence.sh` stub exits 0 without defining `pickman_guarded`; before line 145 needs `merge --ff-only origin/<layer>`; lines 354/382 `yes y | script` triggers PTY `Input/output error`)
- `/Users/philipbergen/code/pickman/.cache/dispatch/R0371/questions.md`

### Tried and failed
- `./zn check f0714` after `c774f572ed`: `AC2` failed on missing `## Steelman` `Simpler:` line in `issueDoc`; `AC5` failed on `cannot ask z-nile/lib/fence.sh ... (exit 0)`.
- Throwaway `ac5` Go run with `pickman_guarded() { echo unguarded; }` alone: `approve c0001` exited 0 and pushed `stage=post-code` to `origin/R0001/1/c0001`, but local `r.Main` `provenance.md` lacked it until `merge --ff-only origin/<layer>`.
- Throwaway `ac5` Lua run with `yes y | script`: `approve --apply` printed `zn-exit=0` and published both approvals, then `script` failed `write master: Input/output error`; plain `printf 'y\n' | script` closed stdin too early; `(printf "y\n"; sleep 2) | script` passed 1/1.

## 2026-12-20, f0715, step
### Decided and why
- After owner commit `b8f772b0f6` fixed the 4 remaining `f0714` acceptance spec fixture bugs, verified `./zn check f0714` (7/7 PASS) and finished layer 1 (`R0371/1/f0714`, PR #1528). Note: `f0714` will need `./zn approve f0714` before `done` because `c774f572ed`/`b8f772b0f6` modified its sequestered acceptance specs.
- Built and finished all of layer 2 (`R0371/2/f0715`, PR #1530) matching `f0715.md` and preserving all `f0714` edits.
- Did NOT edit sequestered `R0371/check.sh` or `R0371/acceptance/rc1-cluster-approval.spec.luau` and did NOT weaken `PartitionCoupledGroups` fold-matching; escalated both verified bugs to `questions.md` `## Q1`.

### Done and left
- Done: `./zn finish f0714` exited 0 (`7/7` ACs, all Go packages green); `./zn finish f0715` exited 0 (`10/10` ACs, `GATE PASSED (static)`, all 90+ Go packages green, `28/28` executed Luau specs passed, `TestPortGolden/idea/draft-and-challenge` green with `note:` hint prefix, `live-cli.watch.txt` sorted).
- Done: verified `R0371/acceptance/rc1-cluster-approval.spec.luau` passes `1 passed, 0 failed, 1 spec files` in a throwaway copy when `f0020`/`f0021` use `cohort: velocity-rafted` instead of sharing `cohort: velocity-pair` with `f0010`/`f0011`.
- Left: owner fixes the 2 sequestered `R0371` files (see `questions.md` `## Q1`), then run `bash .trackers/z-nile/rafts/active/R0371/check.sh`, `z-nile/check.sh --affected`, `./zn promote-check R0371`, commit `trace.md`, run final adversarial review, and wait for `./zn approve f0714` + `./zn done R0371`.

### Key files
- `z-nile/go/internal/store/tracker.go` (`CanRaftContain`), `z-nile/go/internal/trackerfmt/sections.go` (`TouchedModules`)
- `z-nile/go/internal/cmd/query/{cluster,cluster_test,options,raftplan,workstreams,query_test}.go`
- `z-nile/go/internal/trackerindex/{types,index,query}.go`
- `z-nile/go/internal/cmd/work/{work,workread,hot,workpick,workwalk,z-work.md,hot_parity_test.go,testdata/decisions.jsonl}`
- `z-nile/go/internal/cmd/{newcmd/newcmd.go,recombine/recombine.go,salvage/plan.go,idea/{cmd,idea_test}.go}`
- `z-nile/go/internal/cmd/stateutil/{raftplan,stophelper,publish,render}.go`, `z-nile/go/cmd/zn/{main,wave_a2_test}.go`
- `z-nile/templates/issue/doc.md`, `z-nile/tests/tooling/{live-cli.watch.txt,raft-plan-deps.spec.luau}`
- `z-nile/skills/{z-design,z-raft,z-idea,z-work,z-ready,zz-rules,zz-review}/SKILL.md`, `z-nile/README.md`, `AGENTS.md`
- Blocked sequestered files (untouched): `.trackers/z-nile/rafts/active/R0371/check.sh` (line 17 `$ZN_ROOT/$dir/acceptance`), `.trackers/z-nile/rafts/active/R0371/acceptance/rc1-cluster-approval.spec.luau` (shared `cohort: velocity-pair`)
- `/Users/philipbergen/code/pickman/.cache/dispatch/R0371/questions.md`

### Tried and failed
- Initial `f0715` `go test`: `TestPartitionMixedComponentAndCycles` expected `feature` over `d0011 < f0010` (fixed expectation + added chore-only tie test), `live-cli.watch.txt` missed `cluster.go` (added & sorted), and 6 `decisions.jsonl` rows reflected the new cluster/salvage behavior (updated).
- Initial `f0715` `docs.spec.luau`: `z-raft/SKILL.md` had `"Supporting chore"` capitalized instead of `"supporting chore"` (fixed).
- Initial `f0715` `TestPortGolden/idea/draft-and-challenge`: `idea:` prefix rejected by `c0716`'s `portIdeaHint` (changed to `note:`).
- `./zn promote-check R0371`: failed `zn-find-prefix` on `.trackers/z-nile/rafts/active/R0371/check.sh` line 17 (`$ZN_ROOT/$dir/acceptance`).
- `rc1-cluster-approval.spec.luau`: failed line 75 because `f0010`/`f0011` and `R0020`'s `f0020`/`f0021` share `cohort: velocity-pair`, emitting `fold R0020 f0010 f0011` instead of `new raft feature coupled-f0010 f0010 f0011`.

## 2026-12-20, f0715, step
### Decided and why
- Restacked `R0371` onto `origin/main` (`9acac5349e`) to clear merge conflicts and `c0194` `repo-fence.spec.luau` mismatch; resolved 7 layer-1 conflicts keeping `f0598`, `c0194`, and `f0714` intents (layer 2 restacked with 0 conflicts).
- Ran final review round 1 (`gemini-4-neon-high`, `Verdict: changes`, 10 findings) and fixed all 9 code/guard/test findings (F1, F2, F4–F10) with new editable Go regression tests, squashing into top-layer finish commit `049a5828b4` and updating `trace.md`.
- Ran final review round 2 (`gemini-4-neon-high`): verified all 9 Round 1 fixes with zero new defects; only `final-review-002 F1 [high]` (re-raised from round 1 F3) remains because 4 sequestered files are modified vs `origin/main`.
- Stopped without self-ruling or running a redundant round 3: wrote `final-refute-002.md`, `harvest.md`, and `## Open to the human` in `R0371.md` for explicit owner ruling alongside `./zn approve f0714`.

### Done and left
- Done: `f0714` 7/7 PASS, `f0715` 10/10 PASS, `R0371/check.sh` 5/5 PASS, `repo-fence.spec.luau` 10/10 PASS, all Go packages green, `trace.md` `ok: R0371`.
- Left: owner rules on `R0371.md` `## Open to the human` (`final-review-002 F1`), runs `./zn approve f0714` (and re-runs round 3 / `./zn done R0371` once ruled).

### Key files
- `.trackers/z-nile/rafts/active/R0371/{R0371.md,trace.md,final-review-001.md,final-refute-001.md,final-review-002.md,final-refute-002.md,harvest.md}`
- `z-nile/tests/lib/fencerules.luau` (narrow `ALLOWED` entry for `f0714/ac5-approve.spec.luau`)
- `z-nile/go/internal/cmd/{approve,done,work,trackerindex}/` + `z-nile/go/internal/trackerfmt/approval.go` + `z-nile/go/internal/cmd/query/cluster.go`

### Tried and failed
- Pre-restack `finish f0715` failed `repo-fence.spec.luau:268` against the live `c0194` `znlive` daemon; resolved permanently by restacking onto `origin/main`.
- Did not revert or self-authorize the 4 owner-authorized sequestered edits (`c774f572ed`, `b8f772b0f6`, `9671be8aa4`).
