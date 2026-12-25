# Trace: R0419

Commit: 13287e96effd181f363a22ec317c3257bdbd6c99

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0729:P1: Reorganize open idle tickets into a fixed number of meaningful tributaries per project so rafts and backlog views stay cleanly structured | .trackers/z-nile/issues/active/f0729/f0729.md:23 (Problem, as idea-review-001 F1 revised it: "meaningful" removed as subjective); .trackers/z-nile/issues/active/f0729/f0729.md:79 (R5 Pass 2, the keyword match) | .trackers/z-nile/issues/active/f0729/check.sh:69 (AC3, TestF0729AC3_DeterministicPrecedenceAndFailClosedConfig: fixture only; nothing judges the fit on real tickets, see final review F1) | z-nile/go/internal/cmd/rebalance/plan.go:131 (PlanProject); z-nile/go/internal/cmd/rebalance/plan.go:306 (Pass 2 keyword scoring) |
| f0729:AC1: preview selects only unassigned or absent open idle backlog tickets, prints assignments, makes no writes, and prints nothing to rebalance when none qualify | .trackers/z-nile/issues/active/f0729/f0729.md:73 (R1); .trackers/z-nile/issues/active/f0729/f0729.md:82 (R6) | .trackers/z-nile/issues/active/f0729/check.sh:67 (TestF0729AC1_PreviewSelectsOnlyUnassignedOrAbsent) | z-nile/go/internal/cmd/rebalance/plan.go:110 (isEligible); z-nile/go/internal/cmd/rebalance/rebalance.go:136-147 (preview, no writes) |
| f0729:AC2: selection skips active, done, retired, closed, preparing, live-raft member, already-valid, and tributary_pinned tickets | .trackers/z-nile/issues/active/f0729/f0729.md:73 (R1); .trackers/z-nile/issues/active/f0729/f0729.md:74 (R2) | .trackers/z-nile/issues/active/f0729/check.sh:68 (TestF0729AC2_SkipsNonIdleClosedPreparingRaftedAndPinned) | z-nile/go/internal/cmd/rebalance/plan.go:110-128 (isEligible); z-nile/go/internal/cmd/rebalance/rebalance.go:277-301 (status, overlay, wont_do, live raft; see final review F2 and F3) |
| f0729:AC3: deterministic matching reads tributaries.toml read-only, fails closed on malformed/empty/missing config, and applies cohort > upstream depends_on > keyword > reverse depends_on > fallback precedence | .trackers/z-nile/issues/active/f0729/f0729.md:75 (R3); .trackers/z-nile/issues/active/f0729/f0729.md:76 (R4); .trackers/z-nile/issues/active/f0729/f0729.md:77-81 (R5) | .trackers/z-nile/issues/active/f0729/check.sh:69 (TestF0729AC3_DeterministicPrecedenceAndFailClosedConfig) | z-nile/go/internal/cmd/rebalance/rebalance.go:183-202 (planOneProject config reads); z-nile/go/internal/cmd/rebalance/plan.go:154 (empty config); z-nile/go/internal/cmd/rebalance/plan.go:272-369 (four passes) |
| f0729:AC4: --apply refuses in main checkout, writes in linked worktree after previewing, edits only tributary: losslessly, is idempotent, and fails closed on malformed frontmatter before writing | .trackers/z-nile/issues/active/f0729/f0729.md:83 (R7) | .trackers/z-nile/issues/active/f0729/check.sh:70 (TestF0729AC4_ApplyRefusesMainWritesInWorktreePreservesBytesAndIdempotent) | z-nile/go/internal/cmd/rebalance/rebalance.go:75-80 (RefuseInMainCheckout); z-nile/go/internal/cmd/rebalance/rebalance.go:149-178 (validate every edit, then fsx.ReplaceFile) |
| f0729:AC5: --project scopes to one project and invalid flags/arguments exit non-zero while --help prints usage and exits 0 | .trackers/z-nile/issues/active/f0729/f0729.md:85 (R9) | .trackers/z-nile/issues/active/f0729/check.sh:71 (TestF0729AC5_ProjectScopingAndCLIUsage) | z-nile/go/internal/cmd/rebalance/rebalance.go:33-61 (parseArgs); z-nile/go/internal/cmd/rebalance/rebalance.go:87-106 (ListedRoot scoping) |
| f0729:AC6: nativeGoCommands registers rebalance-tributaries sorted and duplicate-free, wave_d1/main/render wire and document it, and TestNativeGoCommands and TestAfterTheCutoverEveryCommandIsGo pass | .trackers/z-nile/issues/active/f0729/f0729.md:40 (Command name); .trackers/z-nile/issues/active/f0729/f0729.md:117 (Exhaustive lists joined) | .trackers/z-nile/issues/active/f0729/check.sh:72 (TestF0729AC6_RegistrationAndWiring, plus the two suite tests) | z-nile/go/cmd/zn/commands.go:57; z-nile/go/cmd/zn/wave_d1.go:53; z-nile/go/cmd/zn/main.go:64; z-nile/go/internal/cmd/stateutil/render.go:40 |
| f0729:AC7: none | .trackers/z-nile/issues/active/f0729/f0729.md:170 (### Judged holds the word none; the skeleton read it as a claim) | .trackers/z-nile/issues/active/f0729/check.sh:74 (finish: the ticket's check, which holds no Judged criterion) | z-nile/go/internal/cmd/rebalance/rebalance.go:64 (the command as a whole; no criterion to implement) |
| f0729:AC8: none | .trackers/z-nile/issues/active/f0729/f0729.md:173 (### Observed holds the word none; the skeleton read it as a claim) | .trackers/z-nile/issues/active/f0729/check.sh:74 (finish: the ticket's check, which holds no Observed criterion) | z-nile/go/internal/cmd/rebalance/rebalance.go:64 (the command as a whole; no criterion to implement) |

## Source files

| file | claims |
|---|---|
| z-nile/go/cmd/zn/commands.go | f0729:AC6 |
| z-nile/go/cmd/zn/commands_test.go | f0729:AC6 |
| z-nile/go/cmd/zn/main.go | f0729:AC6 |
| z-nile/go/cmd/zn/wave_d1.go | f0729:AC6 |
| z-nile/go/internal/cmd/gostatus/gostatus_test.go | f0729:AC6 |
| z-nile/go/internal/cmd/rebalance/plan.go | f0729:P1, f0729:AC1, f0729:AC2, f0729:AC3 |
| z-nile/go/internal/cmd/rebalance/rebalance.go | f0729:AC1, f0729:AC2, f0729:AC3, f0729:AC4, f0729:AC5 |
| z-nile/go/internal/cmd/rebalance/rebalance_test.go | f0729:AC1, f0729:AC2, f0729:AC3, f0729:AC4, f0729:AC5 |
| z-nile/go/internal/cmd/stateutil/render.go | f0729:AC6 |
