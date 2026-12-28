# Review 002: c0485 (design mode)
Inputs: stage `refs/zn/stage/c0485` (`base_sha` `24eec30637772a6a9946b4d8e34134b608ebea19`, main `HEAD` `13e09898d0456ab03bb24400933c265bce4342a7`); `.cache/plumbing/c0485/.trackers/z-nile/issues/c0485/{c0485.md,check.sh,acceptance/path_zn_test.go,guesses.md,harvest.md,design-review-001.md,design-refute-001.md}`; `z-nile/go/internal/cmd/checkdesign/checkdesign.go`; `z-nile/go/internal/handoff/{handoff.go,handoff_test.go}`; `z-nile/tests/acceptance/f0627/{docs_test.go,handoff_test.go}`; `.trackers/z-nile/issues/active/c0732/acceptance/raft_plan_docs_test.go`; `z-nile/projects.toml`; `.claude/settings.json`.

Round 1 check summary:
- Round 1 F1: closed (all 5 promoted wrapper/narrowing specs are in `Overrides:`, Design step 7 specifies how `c0172/narrowed.spec.luau` and the 4 narrowed specs preserve their invariants, and E3 is narrowed to a drift check).
- Round 1 F2: incomplete — see F1 below (`allowProseRe` still masks 6 real live `./zn` command invocations).
- Round 1 F3: introduced an unnamed override — see F2 below (moving `handoff.go` into `c0485` breaks promoted `f0627/handoff_test.go`).
- Round 1 F4: incomplete — see F3 below (`c0732/raft_plan_docs_test.go` was left off `Overrides:` on a false `check-design` premise).
- Round 1 F5: closed (`acceptance/path_zn_test.go` now reads `z-nile/projects.toml`, walks `z-nile/templates/`, and asserts all 8 core `Bash(./zn <sub>:*)`/`Bash(zn <sub>:*)` allow entries alongside universal pairing).

### F1 [high] `allowProseRe` still silently masks six real live `./zn` command invocations via `from \`./zn`
Where: `.trackers/z-nile/issues/c0485/acceptance/path_zn_test.go:45`
Evidence: Round 1 F2 switched `TestC0485AC2_BareZnInvocationsAndMirror` to per-occurrence masking (`allowProseRe.ReplaceAllString(line, " ")`), but line 45 retains `(?:migrated from|says|said|names|instead of|from) ` + `` `? `` + `\./zn` + `` `? `` + `(?: to\b)?`. Because `from ` + `` `? `` + `\./zn` + `` `? `` matches ``from `./zn`` even inside a backticked invocation with a subcommand (and matches ``from `./zn` ``), running `allowProseRe.ReplaceAllString(line, " ")` against `origin/main` today silently strips six real live `./zn` command invocations so `dotZnTokenRe` no longer matches them:
1. `z-nile/skills/z-design/SKILL.md:114` (``A `draft` from `./zn work next`, or the user's say-so...`` → stripped to ``A `draft`  work next`, ...``)
2. `z-nile/skills/z-ready/SKILL.md:20` (``from `./zn workstreams <R-id>` ``)
3. `z-nile/skills/z-work/SKILL.md:10` (``Run from `./zn` with no name at all``)
4. `z-nile/skills/z-work/SKILL.md:28` (``takes its actions from `./zn work next` ``)
5. `z-nile/skills/zz-rules/SKILL.md:78` (``Another agent gets the same text from `./zn work` ``)
6. `z-nile/skills/zz-rules/SKILL.md:121` (``from `./zn capture <id>` ``)
The same unanchored optional backtick pattern on `says|said|names|instead of` would also strip any `` `./zn <subcmd>` `` preceded by one of those words.
Critique: An incomplete sweep that leaves those six real invocations on `./zn` passes `check.sh` AC2 green, leaving Round 1 F2 unclosed. The author will be tempted to drop only `from` while keeping `says|said|names|instead of` with optional backticks, which still strips ``instead of `./zn work` `` or ``says `./zn check` `` when a subcommand follows `./zn`.
Consequences: Dropping `says|said|names|from` from `allowProseRe` and tightening the comparison branch in RE2 to match only a bare `./zn` literal—``(?:migrated from|instead of) (?:`\./zn`|\./zn(?:\s+to\b|[.,;)]|$))``—preserves legitimate prose like ``instead of `./zn` `` or `migrated from ./zn to zn` while ensuring every `./zn <subcmd>` and ``Run from `./zn` `` invocation fails AC2 until swept. E2 must add negative stub cases for ``A `draft` from `./zn work next` `` and ``Run from `./zn` with no name at all`` to prove both fail AC2.
Recommendation: In `acceptance/path_zn_test.go:45`, remove `says|said|names|from` from `allowProseRe` and restrict the comparison alternative to bare `./zn` only (`(?:migrated from|instead of) (?:` + "`" + `\./zn` + "`" + `|\./zn(?:\s+to\b|[.,;)]|$))`); add negative mutants to E2 covering ``A `draft` from `./zn work next` `` and ``Run from `./zn` with no name at all`` and re-run E2 to confirm both fail `TestC0485AC2_BareZnInvocationsAndMirror`.
Erred: zz-test
Upstream: z-design

### F2 [high] Moving `z-nile/go/internal/handoff/handoff.go` into `c0485` breaks promoted `z-nile/tests/acceptance/f0627/handoff_test.go`, which is absent from `Overrides:`
Where: `.trackers/z-nile/issues/c0485/c0485.md` (`## Design` steps 3 and 7, `## Regression guard` `Overrides:`, `## Implementation steps` step 7); `z-nile/tests/acceptance/f0627/handoff_test.go:195-210`
Evidence: Answering Round 1 F3 added `z-nile/go/internal/handoff/handoff.go` to `c0485` (changing `ReadFirst` and `WriteAtStop` from `` `./zn stop` `` / `` `./zn commit` `` to `` `zn stop` `` / `` `zn commit` ``). However, promoted acceptance test `z-nile/tests/acceptance/f0627/handoff_test.go:195-205` (`TestF0627TheTwoSentences`) directly asserts:
- `strings.Contains(ReadFirst, "`./zn stop`")` (lines 196–198)
- `strings.Contains(WriteAtStop, "`./zn stop`")` and `strings.Contains(WriteAtStop, "`./zn commit`")` (lines 201–205)
`c0485.md`'s `Overrides:` line (line 153) lists `z-nile/tests/acceptance/f0627/docs_test.go` but omits `z-nile/tests/acceptance/f0627/handoff_test.go`, and Design step 7 and Implementation step 7 mention only `f0627/docs_test.go`. Round 1 could not have seen this override because `handoff.go` was added to `c0485` in the Round 1 revision.
Critique: Implementing Design step 3 immediately turns `z-nile/tests/acceptance/f0627/handoff_test.go` red, and editing an unnamed promoted acceptance spec is a high finding under `zz-review` Design mode item 4 and Code mode item 12. The author will be tempted to add the path to `Overrides:` without stating that only the three command-name needles change.
Consequences: Inspecting every other file in `z-nile/tests/acceptance/f0627/` confirms `prompt_handoff_test.go` imports `handoff.ReadFirst`/`WriteAtStop` directly and no other `f0627` test asserts `./zn` on those constants, so `f0627/handoff_test.go` is the sole additional promoted test affected by `handoff.go`. Updating only its three needles (``"`./zn stop`"`` → ``"`zn stop`"`` on lines 196 and 201, ``"`./zn commit`"`` → ``"`zn commit`"`` on line 202) preserves all structural assertions in `TestF0627TheTwoSentences`.
Recommendation: Add `z-nile/tests/acceptance/f0627/handoff_test.go` to `c0485.md`'s `Overrides:` line, and update Design step 7, Chore checklist **Overrides**, E3, and Implementation step 7 to specify updating only the three `./zn stop`/`./zn commit` needles in `TestF0627TheTwoSentences` alongside `handoff.go`.
Erred: z-design
Upstream: none

### F3 [high] `z-nile/tests/acceptance/c0732/raft_plan_docs_test.go` was left off `Overrides:` on a false `check-design` premise, creating a guaranteed execution-time override failure
Where: `.trackers/z-nile/issues/c0485/c0485.md` (`## Regression guard` `Overrides:`, `## Design` step 7, `## Implementation steps` step 7); `.trackers/z-nile/issues/c0485/design-refute-001.md` (F4); `.trackers/z-nile/issues/c0485/guesses.md` (G2); `z-nile/go/internal/cmd/checkdesign/checkdesign.go:518-555,832-842`
Evidence: `design-refute-001.md` F4 leaves `z-nile/tests/acceptance/c0732/raft_plan_docs_test.go` off `Overrides:` with the claim `(cannot be placed on Overrides: yet because check-design rejects paths absent at origin/main)`, and `c0485.md` line 152 instead tells the executor to `add to Overrides: / update in this chore once c0732 lands`. That claim is contradicted by `z-nile/go/internal/cmd/checkdesign/checkdesign.go:832-842`, which collects `sc.pending` via `reg.PromotedDir(other.Root, other.ID) + "/" + rel` for every non-`done` issue's `acceptance/` directory—already including `z-nile/tests/acceptance/c0732/raft_plan_docs_test.go` from `.trackers/z-nile/issues/active/c0732/acceptance/raft_plan_docs_test.go`—and `pathExists(p, input.Home, input.BasePaths, input.Pending)` (lines 518–536, 554), which accepts every path in `sc.pending`.
Critique: Leaving `z-nile/tests/acceptance/c0732/raft_plan_docs_test.go` off `Overrides:` while instructing Implementation step 7 to modify it guarantees a final-review failure under `zz-review` Code mode item 12 (modifying a promoted acceptance spec not named on the prepared ticket's `Overrides:` line is high, and an executor cannot silently expand `Overrides:` during execution). The author will be tempted to keep the prose note assuming `check-design` forbids pending paths.
Consequences: Listing `z-nile/tests/acceptance/c0732/raft_plan_docs_test.go` directly on `Overrides:` passes `./zn check-design c0485` today via `sc.pending` while `c0732` is active, continues passing via `sc.basePaths` once `c0732` lands and promotes it, and removes the contradictory "add to `Overrides:` once `c0732` lands" instruction from `c0485.md` and `guesses.md` G2.
Recommendation: Add `z-nile/tests/acceptance/c0732/raft_plan_docs_test.go` directly to `c0485.md`'s `Overrides:` line (bringing declared overrides to 77 together with `f0627/handoff_test.go` from F2), remove the "cannot be placed on `Overrides:` yet" / "add to `Overrides:` once `c0732` lands" prose from `c0485.md` and `guesses.md` G2, and verify `./zn check-design c0485` exits 0.
Lesson: z-design/run-the-other-rafts-specs
Erred: z-design
Upstream: none

Verdict: changes
