# Review 002: f0706 (design mode)
Inputs: main HEAD 0af92014c68ee4d1022713c935805c4d8423f71d, stage base 24eec30637772a6a9946b4d8e34134b608ebea19, `.cache/plumbing/f0706/.trackers/z-nile/issues/f0706/{design-review-001.md,design-refute-001.md,harvest.md,f0706.md,check.sh,acceptance/*.go}`

Round 1 fixes verified and accepted: F1 (`watchvet.go` Rule 13, `budget.go`, `vetHead` in AC6), F2 Design Rule 7 vs AC1 reconciliation, F3 AC2 (`origin/main` `settings.toml` + `normal` feature) and AC6 (black-box `RunNet`) and `cmd/zn` wiring + `tidy()`, F4 (`prevPassed..head` walk and trailing-tracker test), F5 (member `review-NNN.md`, item-qualified tokens, `%B` with `-z`, partial-bind linkage), F6 (`watch.txt`/`*.watch.txt`, `watch-net:`, `tracker: compact` exclusions), F7 (`z-nile/tests/tooling/live-cli.watch.txt`), F8 (`noFindSHA` on `origin/main`, refusal anchors in AC1, `outcomes.md` immutability in AC3), and F9 (exact Go declarations and serialization/CLI defaults).

Three defects remain in the round 2 revisions (two high in the rewritten sequestered `acceptance/outcome_cmd_test.go`, and one medium from leaving round 1 F2's runtime stub-fixture check unexecuted):

### F1 [high] Rewritten `acceptance/outcome_cmd_test.go` commits `qualSHA` as a root commit (0 parents), contradicting Design's non-root qualifying commit rule
Where: `.cache/plumbing/f0706/.trackers/z-nile/issues/f0706/acceptance/outcome_cmd_test.go:53-70`; `f0706.md` (`### Qualifying merged changes & linkage`, `### Edge cases`)
Evidence:
- `acceptance/outcome_cmd_test.go:55-67` initializes `main` (`git init -q -b main`), writes `z-nile/projects.toml`, `f0101.md`, `R0101.md`, `final-review-001.md`, and `z-nile/go/internal/sample/sample.go`, and commits `"R0101: bind f0101"` as the repository's **first** commit (`qualSHA`, 0 parents), with no prior `"init"` commit (unlike `acceptance/outcomefacts_test.go:42-46` and `acceptance/metrics_outcomes_test.go:44-49`).
- `f0706.md` (`### Qualifying merged changes & linkage`) defines a qualifying commit as "a non-root commit on the first-parent line of `origin/main` (falling back to `HEAD` when no `origin/main` exists) whose diff against its first parent ... alters at least one path accepted by `outcomes.QualifyingPath`", and `### Edge cases` states: "**Root commit (no parent)**: skipped so repo initialization is never counted as a PR merge."
- Any implementation obeying Design's non-root rule in `ResolveChange` (checking `len(parents) == 0` or diffing `<sha>^1..<sha>`) rejects `qualSHA` as non-qualifying and fails sequestered AC3 at `outcome_cmd_test.go:109` (`record revert failed`).
Critique: Because `acceptance/outcome_cmd_test.go` is sequestered during execution, an executor implementing Design's non-root rule hits an unresolvable AC3 failure and must escalate. The author (or executor) would be tempted to weaken `ResolveChange` to accept root commits, breaking parity with `CollectChanges` and violating `### Edge cases`.
Consequences: Adding a separate initial `"init"` commit carrying `z-nile/projects.toml` before `"R0101: bind f0101"` gives `qualSHA` a first parent so `ResolveChange` and `CollectChanges` share one consistent non-root rule. Updating `acceptance/outcome_cmd_test.go` requires recomputing `T3` in `check.sh`.
Recommendation: In `acceptance/outcome_cmd_test.go`, commit `z-nile/projects.toml` in an initial `"init"` commit before committing `"R0101: bind f0101"` (`qualSHA`) so `qualSHA` is a non-root commit, and update `T3` in `check.sh`.
Erred: z-design
Upstream: zz-review

### F2 [high] Rewritten `acceptance/outcome_cmd_test.go:91` pins `"main checkout"` error prose that fails against `cli.RefuseInMainCheckout`
Where: `.cache/plumbing/f0706/.trackers/z-nile/issues/f0706/acceptance/outcome_cmd_test.go:90-93`; `f0706.md` (`### Usability`, `### Public interfaces & pure/adapter split` -> `outcome`); `z-nile/go/internal/cmd/cli/env.go:273-292`
Evidence:
- `f0706.md` (`### Usability`) specifies that `./zn outcome record` "refuses in main checkout with an origin, matching `close` and `provenance record`".
- Both `close` (`z-nile/go/internal/cmd/closecmd/closecmd.go:75`) and `provenance record` (`z-nile/go/internal/cmd/provenance/provenance.go:40`) enforce this via the shared helper `cli.RefuseInMainCheckout` (`z-nile/go/internal/cmd/cli/env.go:273-292`), which returns `fmt.Errorf("%s must run inside a worktree: %s", what, there)` (e.g., `outcome: outcome record must run inside a worktree: cd "$(./zn worktree <target>)"`).
- That message never contains `"main checkout"`, yet sequestered `acceptance/outcome_cmd_test.go:91` asserts `code == 0 || !strings.Contains(errS, "main checkout")`.
Critique: An executor following Design and reusing `cli.RefuseInMainCheckout` fails sequestered AC3 at line 91 with no warning in `f0706.md` that custom `"main checkout"` prose was required. Leaving line 91 as-is forces the executor to duplicate or wrap `cli.RefuseInMainCheckout` with ad-hoc wording rather than reusing the shared helper (and over-pins incidental prose against `c0665`).
Consequences: Updating line 91 to accept `cli.RefuseInMainCheckout`'s canonical `"worktree"` anchor (or either `"worktree"` or `"main checkout"`) and naming `cli.RefuseInMainCheckout` in `f0706.md` aligns Design, AC3, and all sibling commands. `T3` in `check.sh` must be updated accordingly.
Recommendation: Change `acceptance/outcome_cmd_test.go:91` to assert `strings.Contains(strings.ToLower(errS), "worktree")` (matching `cli.RefuseInMainCheckout`, or accept either `"worktree"` or `"main checkout"`), cite `cli.RefuseInMainCheckout` in `f0706.md` under `internal/cmd/outcome/outcome.go`, and update `T3` in `check.sh`.
Erred: z-design
Upstream: zz-review

### F3 [medium] Round 1 F2's E4 runtime stub-fixture sanity check (`c0665`) was still not executed at runtime
Where: `f0706.md` (`## Unknowns & experiments` E4); `design-refute-001.md` (`F2`)
Evidence:
- Round 1 F2 flagged that E4 ran only `go test -c -o /dev/null` and `go vet` against empty stubs instead of executing sequestered assertions at runtime against a minimal synthetic output stub/fixture as `z-design` step 4 (`c0665`) and `zz-review` item 16 require.
- `design-refute-001.md` marked F2 `fixed`, yet E4 in `f0706.md` still ran only `go test -c -o /dev/null` and `go vet` against empty-body stubs and skipped runtime execution.
- Because runtime assertion execution was skipped again, the shared-helper mismatch in `acceptance/outcome_cmd_test.go:91` (`F2` above) and the root-commit fixture bug in `acceptance/outcome_cmd_test.go:53-70` (`F1` above) both escaped undetected; a minimal stub wiring `cmd/zn` and calling the already-existing `cli.RefuseInMainCheckout` would have caught `F2` immediately without implementing `internal/outcomes`.
Critique: Compile-and-vet alone only verifies Go types and imports, not fixture topology or interaction with existing repository helpers (`cli.RefuseInMainCheckout`, `cmd/zn` dispatch, `git` history setup, `trackerfmt.ParseFindings`, `query.ParseApproval`, `host.ReadOriginSettings`, `watchcmd.RunNet`, `trackerstate.VetWatchNetCommit`).
Consequences: Executing the sequestered tests in a `./zn tmp new` tree under `./zn run --time 60 --` against minimal canned synthetic stubs (returning fixed fixture data rather than implementing the ticket's real logic) verifies at runtime that fixture creation, existing repo helpers, and assertion reachability all hold before prep lands.
Recommendation: Re-run E4 under `./zn run --time 60 --` in a `./zn tmp new` tree using minimal canned synthetic stubs (never a throwaway implementation of `outcomes` logic) so `go test -run '^TestF0706'` executes fixture setup and existing shared-helper boundaries at runtime (including `cmd/zn` dispatch + `cli.RefuseInMainCheckout` + non-root `qualSHA` in AC3), and record the passing runtime result in E4.
Erred: z-design
Upstream: none

Verdict: changes
