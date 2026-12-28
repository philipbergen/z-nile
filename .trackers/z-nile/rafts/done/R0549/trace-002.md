# Trace: R0549

Commit: 4e826424a52066d7e960b9c00ef58fbf983862de

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0803:P1: Allow consented one-level-down single-CLI model substitutes via zn model --consent | .trackers/z-nile/issues/active/f0803/f0803.md:42 | .trackers/z-nile/issues/active/f0803/check.sh:78 | z-nile/go/internal/cmd/model/consent.go:58, z-nile/go/internal/cmd/guardutil/models.go:2013 |
| f0803:AC1: `zn model --consent <cli>` enforces human-terminal guards (`ZN_DISPATCH`, `ZN_APPROVE_SESSION`, `agentenv.Markers`, non-TTY stdin, empty `git config user.name`), records only one-step-down (`gapRank - standInRank == 1`, rejecting `xlight` and multi-tier jumps) `yes`/`no` rows in `.trackers/z-nile/model-consent.md` in deterministic order (`writing` then `review`, `xlight..ultra`), and `publish.ValidateChanges` + `trackerstate.VetModelConsentCommit` enforce root-scoped, append-only, single-file, non-empty, mode-`100644`, no-CR, matching-CLI ledger invariants while `configNames` blocks unvetted pushes. | .trackers/z-nile/issues/active/f0803/f0803.md:53 | .trackers/z-nile/issues/active/f0803/check.sh:78 | z-nile/go/internal/cmd/model/consent.go:58, z-nile/go/internal/cmd/guardutil/humanterm.go:11, z-nile/go/internal/trackerfmt/modelconsent.go:177, z-nile/go/internal/publish/guard.go:836, z-nile/go/internal/trackerstate/consentvet.go:16, z-nile/go/internal/boundcmd/boundcmd.go:275 |
| f0803:AC2: Substitution never replaces `final-review` on any path, CLIs in `guardutil.SessionReadCLIs` (`claude`, `grok`, `agy`, `agent`) may run their configured tiers (with `work/workerlive.go` reusing `SessionReadCLIs`), unverified CLIs (`kimi`) are blocked from direct and substituted `ultra` (including bare alias `zn model ultra --cli kimi`) and `final-review`, malformed `model-consent.md` fails closed, stale `stand-in` and `"yes"`→`"no"` revoked rows are rejected, and `FallbackSpecsAt` never downgrades via consent. | .trackers/z-nile/issues/active/f0803/f0803.md:76 | .trackers/z-nile/issues/active/f0803/check.sh:79 | z-nile/go/internal/cmd/guardutil/models.go:2013, z-nile/go/internal/cmd/guardutil/models.go:2021, z-nile/go/internal/cmd/guardutil/models.go:2113, z-nile/go/internal/cmd/guardutil/models.go:2238, z-nile/go/internal/cmd/guardutil/models.go:2542, z-nile/go/internal/cmd/work/workcan.go:34, z-nile/go/internal/cmd/work/workerlive.go:133 |
| f0803:AC3: Every substituted run records the substitution in `zn model` output (`substituted=yes substituted-from=<needed> stand-in=<alias>`), on spend/commit rows (`(substituted: <SpecID> for <needed> via <stand-in>)` exercised end-to-end through `zn commit` and `zn spend`), and as a deduplicated guess in `guesses.md` (read-only `zn model` queries never mutate `guesses.md`). | .trackers/z-nile/issues/active/f0803/f0803.md:119 | .trackers/z-nile/issues/active/f0803/check.sh:80 | z-nile/go/internal/cmd/model/model.go:84, z-nile/go/internal/cmd/commit/commit.go:384, z-nile/go/internal/cmd/spend/spend.go:403, z-nile/go/internal/cmd/dispatch/step.go:1471, z-nile/go/internal/cmd/dispatch/step.go:1546, z-nile/go/internal/cmd/dispatch/brokerland.go:114, z-nile/go/internal/cmd/stagegate/stagegate.go:719, z-nile/go/internal/trackerstate/raft.go:403, z-nile/go/internal/trackerfmt/modelconsent.go:251, z-nile/go/internal/cmd/idea/cmd.go:355, z-nile/go/internal/cmd/model/autospend.go:464 |
| f0803:AC4: Interactive `zn work next` sessions (TTY stdin or interactive CLI session var without `ZN_DISPATCH`/`ZN_HEADLESS`) prompt on a CLI gap with the missing tier, eligible one-step-down stand-in, and exact `./zn model --consent <cli>` command (and `agent` worker registration is not tagged `(declared)`); headless/non-TTY `zn work next` sessions (`ZN_DISPATCH`, `ZN_HEADLESS`, or non-TTY with no session var) exit `1` reporting the gap on stderr without prompting or substituting. | .trackers/z-nile/issues/active/f0803/f0803.md:136 | .trackers/z-nile/issues/active/f0803/check.sh:81 | z-nile/go/internal/cmd/work/cmd.go:537, z-nile/go/internal/cmd/work/workwalk.go:1172, z-nile/go/internal/cmd/work/workcan.go:34, z-nile/go/internal/cmd/work/workerlive.go:73, z-nile/go/internal/cmd/work/workerlive.go:133, z-nile/go/internal/cmd/work/workrun.go:82, z-nile/go/internal/cmd/work/workrun.go:172, z-nile/go/internal/cmd/work/workwait.go:155 |
| f0803:AC5: `f0803` carries `approval: both` in both the working-tree copy and `origin/main`'s independently resolved `f0803.md` path, and `trackerfmt.ApprovalRank("both") == 3` with `EvalApprovalWaiting` requiring both pre-code and post-code approval. | .trackers/z-nile/issues/active/f0803/f0803.md:43 | .trackers/z-nile/issues/active/f0803/check.sh:82 | z-nile/go/internal/trackerfmt/modelconsent.go:1 |
| f0803:AC6: Go hygiene (`gofmt -l`, `go vet ./...`, `cmd/sigguard`), touched package unit tests (including `boundcmd`, `idea`, and main-checkout-safe `cmd/zn`), and `c0488/treehash.spec.luau` pass. | .trackers/z-nile/issues/active/f0803/f0803.md:249 | .trackers/z-nile/issues/active/f0803/check.sh:83 | z-nile/go/cmd/zn/main_test.go:427, z-nile/go/internal/boundcmd/boundcmd_test.go:557 |
| f0803:AC7: none | .trackers/z-nile/issues/active/f0803/f0803.md:275 | .trackers/z-nile/issues/active/f0803/check.sh:83 | z-nile/go/internal/cmd/model/consent.go:1 |
| f0803:AC8: none | .trackers/z-nile/issues/active/f0803/f0803.md:278 | .trackers/z-nile/issues/active/f0803/check.sh:83 | z-nile/go/internal/cmd/model/consent.go:1 |

## Source files

| file | claims |
|---|---|
| z-nile/go/cmd/zn/main.go | f0803:AC1 |
| z-nile/go/cmd/zn/main_test.go | f0803:AC6 |
| z-nile/go/cmd/zn/wave_a3.go | f0803:AC1 |
| z-nile/go/internal/boundcmd/boundcmd.go | f0803:AC1 |
| z-nile/go/internal/boundcmd/boundcmd_test.go | f0803:AC1, f0803:AC6 |
| z-nile/go/internal/cmd/commit/commit.go | f0803:AC3 |
| z-nile/go/internal/cmd/dispatch/brokerland.go | f0803:AC3 |
| z-nile/go/internal/cmd/dispatch/cmd.go | f0803:AC2 |
| z-nile/go/internal/cmd/dispatch/consent_test.go | f0803:AC2, f0803:AC3, f0803:AC6 |
| z-nile/go/internal/cmd/dispatch/gitguard.go | f0803:AC1, f0803:AC2, f0803:AC3 |
| z-nile/go/internal/cmd/dispatch/step.go | f0803:AC2, f0803:AC3 |
| z-nile/go/internal/cmd/guardutil/env.go | f0803:AC1 |
| z-nile/go/internal/cmd/guardutil/humanterm.go | f0803:AC1 |
| z-nile/go/internal/cmd/guardutil/modelconsent.go | f0803:AC1, f0803:AC2, f0803:AC3, f0803:AC4 |
| z-nile/go/internal/cmd/guardutil/modelconsent_test.go | f0803:AC2, f0803:AC6 |
| z-nile/go/internal/cmd/guardutil/models.go | f0803:AC1, f0803:AC2 |
| z-nile/go/internal/cmd/idea/cmd.go | f0803:AC2, f0803:AC3 |
| z-nile/go/internal/cmd/idea/idea_test.go | f0803:AC3, f0803:AC6 |
| z-nile/go/internal/cmd/model/autospend.go | f0803:AC3 |
| z-nile/go/internal/cmd/model/consent.go | f0803:AC1 |
| z-nile/go/internal/cmd/model/consent_test.go | f0803:AC1, f0803:AC6 |
| z-nile/go/internal/cmd/model/model.go | f0803:AC1, f0803:AC2, f0803:AC3 |
| z-nile/go/internal/cmd/model/modelguard.go | f0803:AC2 |
| z-nile/go/internal/cmd/query/guesses.go | f0803:AC3 |
| z-nile/go/internal/cmd/query/options.go | f0803:AC1 |
| z-nile/go/internal/cmd/rework/rework.go | f0803:AC1 |
| z-nile/go/internal/cmd/spend/spend.go | f0803:AC2, f0803:AC3 |
| z-nile/go/internal/cmd/spend/substitution_test.go | f0803:AC2, f0803:AC3, f0803:AC6 |
| z-nile/go/internal/cmd/stagegate/stagegate.go | f0803:AC3 |
| z-nile/go/internal/cmd/stagegate/stagegate_test.go | f0803:AC3, f0803:AC6 |
| z-nile/go/internal/cmd/stateutil/render.go | f0803:AC1 |
| z-nile/go/internal/cmd/work/cmd.go | f0803:AC2, f0803:AC4 |
| z-nile/go/internal/cmd/work/consent_test.go | f0803:AC2, f0803:AC4, f0803:AC6 |
| z-nile/go/internal/cmd/work/work.go | f0803:AC4 |
| z-nile/go/internal/cmd/work/work_test.go | f0803:AC4, f0803:AC6 |
| z-nile/go/internal/cmd/work/workcan.go | f0803:AC2, f0803:AC4 |
| z-nile/go/internal/cmd/work/workerlive.go | f0803:AC2, f0803:AC4 |
| z-nile/go/internal/cmd/work/workrun.go | f0803:AC2, f0803:AC4 |
| z-nile/go/internal/cmd/work/workwait.go | f0803:AC2, f0803:AC4 |
| z-nile/go/internal/cmd/work/workwalk.go | f0803:AC4 |
| z-nile/go/internal/publish/guard.go | f0803:AC1 |
| z-nile/go/internal/trackerfmt/modelconsent.go | f0803:AC1, f0803:AC3 |
| z-nile/go/internal/trackerfmt/modelconsent_test.go | f0803:AC1, f0803:AC3, f0803:AC6 |
| z-nile/go/internal/trackerstate/consentvet.go | f0803:AC1 |
| z-nile/go/internal/trackerstate/raft.go | f0803:AC3 |
| z-nile/go/internal/trackerstate/raft_test.go | f0803:AC3, f0803:AC6 |
| z-nile/go/internal/trackerstate/trackerstate.go | f0803:AC1 |
