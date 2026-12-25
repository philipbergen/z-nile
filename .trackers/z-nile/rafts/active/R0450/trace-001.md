# Trace: R0450

Commit: db325e044235f7d7ba85cbd028037c4855fb6601

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0706:P1: z-nile's `fixes:` frontmatter and `shipped: no` rulings record some later rework, but no record links a revert, incident or failed post-merge check on a merged change to that change's review findings and approval path, so the reviewer cannot be scored against what later went wrong. | .trackers/z-nile/issues/active/f0706/f0706.md:34-71 | .trackers/z-nile/issues/active/f0706/check.sh:63-74 (runs Go acceptance suites TestF0706AC1_OutcomesCore through TestF0706AC6_WatchNetOutcomes) | z-nile/go/internal/outcomes/outcomes.go:324-558, z-nile/go/internal/cmd/outcomefacts/outcomefacts.go:404-589, z-nile/go/internal/cmd/outcome/outcome.go:24-196, z-nile/go/internal/cmd/metrics/outcomes.go:12-57, z-nile/go/internal/cmd/watchcmd/net.go:373-456 |
| f0706:S1: For each merged change (a PR to main that alters a project's `src/` or `tests/`, with tracker-only merges excluded), write an outcome record only when a revert, fix-forward, incident or failed post-merge check is filed against it within 30 days, linking it to the change's review findings and risk tier, and have `./zn metrics` report the share of those outcomes the review had not flagged and the outcome rate per risk tier, so Philip gets a recommendation to tighten or loosen each tier. | .trackers/z-nile/issues/active/f0706/f0706.md:34-90 | .trackers/z-nile/issues/active/f0706/check.sh:63-74 (runs Go acceptance suites TestF0706AC1_OutcomesCore through TestF0706AC6_WatchNetOutcomes) | z-nile/go/internal/outcomes/outcomes.go:128-558, z-nile/go/internal/cmd/outcomefacts/outcomefacts.go:404-589, z-nile/go/internal/cmd/outcome/outcome.go:78-196, z-nile/go/internal/cmd/metrics/outcomes.go:12-57, z-nile/go/internal/cmd/watchcmd/net.go:373-456 |
| f0706:AC1: `internal/outcomes` owns the ledger format, 30-day window, qualifying path filter (excluding watch files), strict parser/appender, shared `Score`/`ByTier` inclusion rule with per-record counting, reviewer miss share, per-tier rates, and tighten/loosen recommendations with stdlib-only imports and documented exports | .trackers/z-nile/issues/active/f0706/f0706.md:72-84, .trackers/z-nile/issues/active/f0706/f0706.md:93-143 | .trackers/z-nile/issues/active/f0706/check.sh:63 (gotest acceptance/outcomes_test.go TestF0706AC1_OutcomesCore) | z-nile/go/internal/outcomes/outcomes.go:1-558 |
| f0706:AC2: `internal/cmd/outcomefacts` collects qualifying merged changes from first-parent git history (excluding tracker-only, `watch-net`, and `compact` commits), resolves risk tier, approval path via `origin/main` `pre_code_approval`, and item-qualified review findings (including member `review-NNN.md`) via shared readers, parses commit bodies, and loads/appends `outcomes.md` returning repo-relative path | .trackers/z-nile/issues/active/f0706/f0706.md:60-70, .trackers/z-nile/issues/active/f0706/f0706.md:144-148 | .trackers/z-nile/issues/active/f0706/check.sh:65 (gotest acceptance/outcomefacts_test.go TestF0706AC2_OutcomeFacts) | z-nile/go/internal/cmd/outcomefacts/outcomefacts.go:404-589 |
| f0706:AC3: `./zn outcome` is wired through `cmd/zn` (sorted in `nativeGoCommands`, dispatched by `run`), records and lists outcome rows, refuses recording in the main checkout with an origin, enforces all record invariants with rule-identifying errors while leaving `outcomes.md` unchanged, and exits 0 on `--help` | .trackers/z-nile/issues/active/f0706/f0706.md:85-86, .trackers/z-nile/issues/active/f0706/f0706.md:149-154 | .trackers/z-nile/issues/active/f0706/check.sh:67 (gotest acceptance/outcome_cmd_test.go TestF0706AC3_OutcomeCommand) | z-nile/go/internal/cmd/outcome/outcome.go:24-246, z-nile/go/cmd/zn/commands.go:48, z-nile/go/cmd/zn/wave_b2.go:23-42, z-nile/go/cmd/zn/main.go:184, z-nile/go/internal/cmd/stateutil/render.go:142 |
| f0706:AC4: `./zn metrics` prints the `Post-merge outcomes` section after `Trust streaks` with reviewer miss share, per-tier rates and recommendations, clean checkout, `.git`-less fallback, and loud error on malformed `outcomes.md` | .trackers/z-nile/issues/active/f0706/f0706.md:87, .trackers/z-nile/issues/active/f0706/f0706.md:155-166 | .trackers/z-nile/issues/active/f0706/check.sh:69 (gotest acceptance/metrics_outcomes_test.go TestF0706AC4_MetricsOutcomes) | z-nile/go/internal/cmd/metrics/outcomes.go:12-57, z-nile/go/internal/cmd/metrics/sections.go:41 |
| f0706:AC5: `./zn audit` validates every registered project's `outcomes.md` through `outcomes.Parse` in both `RunAudit` and `GitTree.RunAudit` | .trackers/z-nile/issues/active/f0706/f0706.md:88, .trackers/z-nile/issues/active/f0706/f0706.md:167-169 | .trackers/z-nile/issues/active/f0706/check.sh:71 (gotest acceptance/audit_outcomes_test.go TestF0706AC5_AuditOutcomes) | z-nile/go/internal/cmd/audit/audit.go:708-717, z-nile/go/internal/cmd/audit/source.go:329-331 |
| f0706:AC6: `watch-net` records `post-merge-check` outcomes for the newest qualifying commit in `prevPassed..head` (including after trailing tracker commits) on `suite-red` and `slow-tier-red`, skips `watch-map-miss`-only and non-qualifying ranges, passes `VetWatchNetCommit`, touched Go packages are gofmt/vet clean, skills document the section and command, and acceptance holds no Luau | .trackers/z-nile/issues/active/f0706/f0706.md:89-90, .trackers/z-nile/issues/active/f0706/f0706.md:170-175 | .trackers/z-nile/issues/active/f0706/check.sh:73 (runs ac6: gotest acceptance/watch_outcomes_test.go TestF0706AC6_WatchNetOutcomes and tidy) | z-nile/go/internal/cmd/watchcmd/net.go:373-480, z-nile/go/internal/cmd/watchcmd/net.go:626, z-nile/go/internal/cmd/watchcmd/defect.go:204-272, z-nile/go/internal/cmd/watchcmd/budget.go:147, z-nile/go/internal/trackerstate/watchvet.go:284-348 |
| f0706:AC7: none | .trackers/z-nile/issues/active/f0706/f0706.md:285-286 (vacuous: Judged section is "none"; not a criterion, the tool derives a claim from it) | .trackers/z-nile/issues/active/f0706/check.sh:76 (vacuous: no Judged criterion to test; finish tallies AC1-AC6) | z-nile/go/internal/outcomes/outcomes.go:1 (vacuous: no Judged criterion to implement) |
| f0706:AC8: none | .trackers/z-nile/issues/active/f0706/f0706.md:288-289 (vacuous: Observed section is "none"; not a criterion, the tool derives a claim from it) | .trackers/z-nile/issues/active/f0706/check.sh:76 (vacuous: no Observed criterion to test; finish tallies AC1-AC6) | z-nile/go/internal/outcomes/outcomes.go:1 (vacuous: no Observed criterion to implement) |

## Source files

| file | claims |
|---|---|
| z-nile/go/cmd/zn/commands.go | f0706:AC3 |
| z-nile/go/cmd/zn/commands_test.go | f0706:AC3 |
| z-nile/go/cmd/zn/main.go | f0706:AC3 |
| z-nile/go/cmd/zn/wave_b2.go | f0706:AC3 |
| z-nile/go/internal/cmd/audit/audit.go | f0706:AC5 |
| z-nile/go/internal/cmd/audit/audit_test.go | f0706:AC5 |
| z-nile/go/internal/cmd/audit/source.go | f0706:AC5 |
| z-nile/go/internal/cmd/gostatus/gostatus_test.go | f0706:AC3 |
| z-nile/go/internal/cmd/metrics/metrics_test.go | f0706:AC4 |
| z-nile/go/internal/cmd/metrics/outcomes.go | f0706:P1, f0706:S1, f0706:AC4 |
| z-nile/go/internal/cmd/metrics/sections.go | f0706:AC4 |
| z-nile/go/internal/cmd/outcome/outcome.go | f0706:P1, f0706:S1, f0706:AC3 |
| z-nile/go/internal/cmd/outcome/outcome_test.go | f0706:AC3 |
| z-nile/go/internal/cmd/outcomefacts/outcomefacts.go | f0706:P1, f0706:S1, f0706:AC2 |
| z-nile/go/internal/cmd/outcomefacts/outcomefacts_test.go | f0706:AC2 |
| z-nile/go/internal/cmd/stateutil/render.go | f0706:AC3 |
| z-nile/go/internal/cmd/watchcmd/budget.go | f0706:AC6 |
| z-nile/go/internal/cmd/watchcmd/defect.go | f0706:AC6 |
| z-nile/go/internal/cmd/watchcmd/net.go | f0706:P1, f0706:S1, f0706:AC6 |
| z-nile/go/internal/cmd/watchcmd/watchcmd_test.go | f0706:AC6 |
| z-nile/go/internal/outcomes/outcomes.go | f0706:P1, f0706:S1, f0706:AC1 |
| z-nile/go/internal/outcomes/outcomes_test.go | f0706:AC1 |
| z-nile/go/internal/trackerstate/watchvet.go | f0706:AC6 |
| z-nile/go/internal/trackerstate/watchvet_test.go | f0706:AC6 |
