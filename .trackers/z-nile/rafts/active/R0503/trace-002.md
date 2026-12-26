# Trace: R0503

Commit: eca55ce0d1d78eb11a4b72b78d5fc30d2fc18564

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0433:P1: A work profile, chosen by an environment variable, sets how much checking a session does | .trackers/z-nile/issues/active/c0433/c0433.md:54 | .trackers/z-nile/issues/active/c0433/check.sh:55 | z-nile/go/internal/workprofile/workprofile.go:534 |
| c0433:AC1: Unknown or whitespace-only `ZN_WORK_PROFILE` makes every `zn` command (including zero-arg `zn`, `version`, `list`, `work`, `board`) exit non-zero listing known profiles. | .trackers/z-nile/issues/active/c0433/c0433.md:130 | .trackers/z-nile/issues/active/c0433/check.sh:55 | z-nile/go/cmd/zn/main.go:322 |
| c0433:AC2: Unset `ZN_WORK_PROFILE` preserves existing behavior and writes no profile name. | .trackers/z-nile/issues/active/c0433/c0433.md:131 | .trackers/z-nile/issues/active/c0433/check.sh:56 | z-nile/go/internal/workprofile/workprofile.go:296 |
| c0433:AC3: Real `z-nile/work-profiles.toml` validates, is read from `origin/main`, and malformed configs (incl. reserved `none`, unknown/missing keys, invalid `merge`, `gate="none"`) are refused for schema errors. | .trackers/z-nile/issues/active/c0433/c0433.md:132 | .trackers/z-nile/issues/active/c0433/check.sh:57 | z-nile/go/internal/workprofile/workprofile.go:88 |
| c0433:AC4: `zn work` prints `Work profile: <name>`, enforces `review_rounds` (incl. `0`), `raft_required = false` skips `z-raft` in `zn work next`, `merge` distinguishes `human`/`dispatch`/`agent`, `gate` selects mode, and `zn approve` stays refused to agents even with `unapproved_guesses = true`. | .trackers/z-nile/issues/active/c0433/c0433.md:134 | .trackers/z-nile/issues/active/c0433/check.sh:58 | z-nile/go/internal/cmd/work/cmd.go:524 |
| c0433:AC5: Provenance rows, `refs/zn/state/spend` (`zn spend`), and `spend.d/*.tsv` (`zn commit`) carry the active profile name while commit messages carry none. | .trackers/z-nile/issues/active/c0433/c0433.md:145 | .trackers/z-nile/issues/active/c0433/check.sh:59 | z-nile/go/internal/cmd/stateutil/provenance.go:271 |
| c0433:AC6: Review skills document `Profile:` stamping, filed reviews carry `Profile: <name>`, and `gh pr create`/`gh pr edit` refresh bodies preserve `Profile: <name>` (and omit it when unset). | .trackers/z-nile/issues/active/c0433/c0433.md:151 | .trackers/z-nile/issues/active/c0433/check.sh:60 | z-nile/go/internal/cmd/dispatch/step.go:1241 |
| c0433:AC7: `zn metrics` counts profiled and unprofiled spend and rework rows separately with exact rework percentages and excludes profiled/mixed issues from unprofiled headline totals. | .trackers/z-nile/issues/active/c0433/c0433.md:152 | .trackers/z-nile/issues/active/c0433/check.sh:61 | z-nile/go/internal/cmd/metrics/metrics.go:643 |
| c0433:AC8: `zn board` output is invariant across profiles and strips `profile=` from provenance details. | .trackers/z-nile/issues/active/c0433/c0433.md:155 | .trackers/z-nile/issues/active/c0433/check.sh:62 | z-nile/go/internal/cmd/board/boardprov.go:166 |
| c0433:AC9: none | .trackers/z-nile/issues/active/c0433/c0433.md:326 | .trackers/z-nile/issues/active/c0433/check.sh:64 | z-nile/work-profiles.toml:1 |
| c0433:AC10: none | .trackers/z-nile/issues/active/c0433/c0433.md:329 | .trackers/z-nile/issues/active/c0433/check.sh:64 | z-nile/work-profiles.toml:1 |

## Source files

| file | claims |
|---|---|
| z-nile/go/cmd/zn/main.go | c0433:P1, c0433:AC1, c0433:AC2, c0433:AC3 |
| z-nile/go/internal/cmd/approve/approve.go | c0433:AC2, c0433:AC5 |
| z-nile/go/internal/cmd/approve/batch.go | c0433:AC2, c0433:AC5 |
| z-nile/go/internal/cmd/approve/plumbing.go | c0433:AC2, c0433:AC5 |
| z-nile/go/internal/cmd/board/boardprov.go | c0433:AC8 |
| z-nile/go/internal/cmd/deliveryutil/derivedspend.go | c0433:AC2, c0433:AC5 |
| z-nile/go/internal/cmd/deliveryutil/guesscheck.go | c0433:AC4 |
| z-nile/go/internal/cmd/deliveryutil/prbody.go | c0433:AC2, c0433:AC6 |
| z-nile/go/internal/cmd/deliveryutil/readycheck.go | c0433:AC3, c0433:AC4 |
| z-nile/go/internal/cmd/deliveryutil/recording.go | c0433:AC2, c0433:AC5, c0433:AC6 |
| z-nile/go/internal/cmd/deliveryutil/workprofile_ready_test.go | c0433:AC4 |
| z-nile/go/internal/cmd/dispatch/brokerland.go | c0433:AC4 |
| z-nile/go/internal/cmd/dispatch/chain.go | c0433:AC4 |
| z-nile/go/internal/cmd/dispatch/finish.go | c0433:AC4 |
| z-nile/go/internal/cmd/dispatch/spend.go | c0433:AC2, c0433:AC5 |
| z-nile/go/internal/cmd/dispatch/step.go | c0433:AC4, c0433:AC6 |
| z-nile/go/internal/cmd/dispatch/workprofile_finish_test.go | c0433:AC4 |
| z-nile/go/internal/cmd/done/done.go | c0433:AC4 |
| z-nile/go/internal/cmd/done/workprofile_done_test.go | c0433:AC4 |
| z-nile/go/internal/cmd/finish/finish.go | c0433:AC4, c0433:AC5 |
| z-nile/go/internal/cmd/finish/workprofile_cache_test.go | c0433:AC4, c0433:AC5 |
| z-nile/go/internal/cmd/guardutil/layergit.go | c0433:AC4 |
| z-nile/go/internal/cmd/idea/cmd.go | c0433:AC4, c0433:AC5, c0433:AC6 |
| z-nile/go/internal/cmd/land/land.go | c0433:AC4 |
| z-nile/go/internal/cmd/land/staged.go | c0433:AC4 |
| z-nile/go/internal/cmd/metrics/metrics.go | c0433:AC7 |
| z-nile/go/internal/cmd/metrics/workprofile_test.go | c0433:AC7 |
| z-nile/go/internal/cmd/model/autospend.go | c0433:AC2, c0433:AC5 |
| z-nile/go/internal/cmd/proofcache/cmd.go | c0433:AC4 |
| z-nile/go/internal/cmd/provenance/provenance.go | c0433:AC2, c0433:AC5 |
| z-nile/go/internal/cmd/query/rounds.go | c0433:AC4 |
| z-nile/go/internal/cmd/ready/ready.go | c0433:AC4 |
| z-nile/go/internal/cmd/record/record.go | c0433:AC2, c0433:AC5 |
| z-nile/go/internal/cmd/run/measure.go | c0433:AC2, c0433:AC5 |
| z-nile/go/internal/cmd/run/run.go | c0433:AC2, c0433:AC5 |
| z-nile/go/internal/cmd/run/run_test.go | c0433:AC2, c0433:AC5 |
| z-nile/go/internal/cmd/spend/spend.go | c0433:AC2, c0433:AC5 |
| z-nile/go/internal/cmd/spendutil/buffer.go | c0433:AC2, c0433:AC5 |
| z-nile/go/internal/cmd/spendutil/ledger.go | c0433:AC2, c0433:AC5 |
| z-nile/go/internal/cmd/spendutil/workprofile_spend_test.go | c0433:AC2, c0433:AC5 |
| z-nile/go/internal/cmd/stagegate/stagegate.go | c0433:AC4 |
| z-nile/go/internal/cmd/stateutil/provenance.go | c0433:AC2, c0433:AC5 |
| z-nile/go/internal/cmd/stateutil/stage.go | c0433:AC5 |
| z-nile/go/internal/cmd/stateutil/workprofile_prov_test.go | c0433:AC5 |
| z-nile/go/internal/cmd/status/status.go | c0433:AC4 |
| z-nile/go/internal/cmd/work/cmd.go | c0433:AC2, c0433:AC4 |
| z-nile/go/internal/cmd/work/hot.go | c0433:AC4 |
| z-nile/go/internal/cmd/work/work.go | c0433:AC4 |
| z-nile/go/internal/cmd/work/workpick.go | c0433:AC4 |
| z-nile/go/internal/cmd/work/workprofile_test.go | c0433:AC4 |
| z-nile/go/internal/cmd/work/workread.go | c0433:AC4 |
| z-nile/go/internal/gittest/gittest.go | c0433:AC2 |
| z-nile/go/internal/gittest/gittest_test.go | c0433:AC2 |
| z-nile/go/internal/stageproof/stageproof.go | c0433:AC4 |
| z-nile/go/internal/stageproof/stageproof_test.go | c0433:AC4 |
| z-nile/go/internal/statebus/bus.go | c0433:AC2, c0433:AC5 |
| z-nile/go/internal/statebus/codec.go | c0433:AC2, c0433:AC5 |
| z-nile/go/internal/statebus/types.go | c0433:AC5 |
| z-nile/go/internal/statebus/workprofile_spend_test.go | c0433:AC2, c0433:AC5 |
| z-nile/go/internal/testpool/types.go | c0433:AC2 |
| z-nile/go/internal/trackerfmt/provenance.go | c0433:AC5 |
| z-nile/go/internal/trackerfmt/rounds.go | c0433:AC4 |
| z-nile/go/internal/trackerfmt/spend.go | c0433:AC2, c0433:AC5 |
| z-nile/go/internal/trackerfmt/workprofile_rules_test.go | c0433:AC4, c0433:AC5 |
| z-nile/go/internal/workprofile/workprofile.go | c0433:P1, c0433:AC1, c0433:AC2, c0433:AC3, c0433:AC4, c0433:AC5, c0433:AC6, c0433:AC8 |
| z-nile/go/internal/workprofile/workprofile_test.go | c0433:P1, c0433:AC1, c0433:AC2, c0433:AC3, c0433:AC4, c0433:AC5, c0433:AC6, c0433:AC8 |
| z-nile/lib/ac.sh | c0433:AC2 |
| z-nile/lib/fence.sh | c0433:AC2 |
| z-nile/tests/lib/fence.luau | c0433:AC2 |
| z-nile/work-profiles.toml | c0433:P1, c0433:AC3 |
