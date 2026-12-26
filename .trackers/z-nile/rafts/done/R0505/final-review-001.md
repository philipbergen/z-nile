# Review 001: R0505 (final mode)
Inputs: `724edc19b79a8a3cd93cda66680c706bcc9aed0b` (layer `c0784`), `1374ccff30df81b23be222c79d0aad48b4ee695f` (HEAD / `trace-001` skeleton), `origin/main` (`bcb0a499c0c447840e817fcaebcc87ae3cca0013`), `git diff origin/main...HEAD`, `.trackers/z-nile/rafts/active/R0505/R0505.md`, `.trackers/z-nile/issues/active/c0784/c0784.md`, `.trackers/z-nile/issues/active/c0784/check.sh`, `.trackers/z-nile/issues/active/c0784/acceptance/drifted_specs_test.go`, `.trackers/z-nile/issues/active/c0784/decisions.md`, `taste.md`, `z-nile/README.md`, and `trace.md`.

No findings.

## Checks summary
- **Correctness**: Inspected all 8 modified promoted Luau acceptance specs against live files on `origin/main`:
  - `c0116/docs.spec.luau:179` matches `z-nile/skills/zz-rules/SKILL.md:65` (`plan show|check` and `decision show|check` in the read-only list).
  - `c0117/docs.spec.luau:159-163` matches `z-nile/skills/zz-execute/SKILL.md:68`.
  - `c0172/narrowed.spec.luau:64` updates only `c0114/layout.spec.luau`'s masked SHA-256 digest (`617009f02cb539b64e75ec55e2f36a7963d934ab4d077b9347d3636460e440f2`); all 12 rows verified live by `TestC0784AC2_OverriddenSpecsRetainPinnedContracts`.
  - `c0458/docs.spec.luau:77-87` narrows `--mode code` acceptance strictly to `z-nile/skills/zz-review/SKILL.md` lines mentioning `layers: reviewed`, while continuing to reject `--mode stream` everywhere (including on `layers: reviewed` lines) and `--mode code` everywhere else.
  - `c0523/ready-stop-start.spec.luau` updates `LUAU_PROMPT` (rule 9 `Handoff (f0627)`, `### Cross-raft waits`, and `parallel: yes`), the four prompt char counts (`6548` / `7081`), and `LUAU_STEPS[8].stdout` (reordered raised/prepared lines and bare `zn ready c0005`).
  - `c0547/stack-checkdesign-lessons-trace.spec.luau` adds `## Steelman\nSimpler: none — demo fixture.\n` to `c0010`, appends the `Steelman:` refusal line to `c0011`, and updates `./zn` to `zn` in `LUAU_RUNS` lines 109, 157, and 175.
  - `c0611/go-and-docs.spec.luau:341` updates `n != 85` to `n != 99`, matching `z-nile/go/internal/cmd/gostatus/gostatus_test.go:392`.
  - `f0464/docs.spec.luau:123-126,153,160-161` preserves the `c0716/narrowed.spec.luau:461` anchor via an `or`-branch (`making its` or `making their`) and updates `./zn ready <id>` to `zn ready <id>` matching `readycheck.go:535`, `done.go:283`, and `work.go:522,524`.
  - Verified live: `go test -count=1 -v -run '^TestC0784AC2_OverriddenSpecsRetainPinnedContracts$' ...` PASS (0.007s), `stylua --check` (0 errors), `selene` (0 errors, 0 warnings, 0 parse errors), `./zn promote-check R0505` (OK), `./zn decision check c0784` (ok), `./zn check-design c0784` (exit 0), `./zn check c0784` (proof-cache hit `026aff76519a`, exit 0), and `bash z-nile/check.sh --affected` (proof-cache hit `8f1f5b802d9c`, `GATE PASSED (affected)`). Live `lune run tests/run` cannot nest `sandbox-exec` inside this sandbox, so `AC1` execution is verified via the un-sandboxed executor's proof-cache hit and line-by-line comparison against live files.
- **Sequestration**: `git diff --find-renames=100% --name-status origin/main...HEAD -- 'tracker/**/check.sh' 'tracker/**/acceptance/**' '*/.tracker/**/check.sh' '*/.tracker/**/acceptance/**' '.trackers/**/check.sh' '.trackers/**/acceptance/**'` is empty.
- **Weak tests**: `AC1` runs all 8 overridden specs plus `c0581/docs.spec.luau` and `c0049/spec-isolation.spec.luau` under `ZN_LUAU_SPECS=run`; `AC2` (`drifted_specs_test.go`) verifies all 12 `c0172` digests against live disk files, dynamically parses `gostatus_test.go`'s live command count for `c0611`, and pins contract and wrapper-spec anchors across all 8 specs.
- **Design adherence & unreviewed design check**: `c0784` (`risk: normal`, `approval: auto`, no `design-review-NNN.md`) matches `./zn capture c0784` with zero scope loss (`c0581/docs.spec.luau` already passes on `origin/main` after `d0785` and is verified in `AC1`), includes concrete Producer / Consumer / Lifecycle Matrix answers, stub-fixture sanity check (E3), `decisions.md` (D1), and `Overrides:`. Risk level `normal` is appropriate (no `Level:` raise needed).
- **Architecture rules (`zz-arch`)**: Only promoted acceptance specs under `z-nile/tests/acceptance/` are edited; `c0784`'s new acceptance test is pure stdlib Go (`acceptance/drifted_specs_test.go`).
- **Performance**: Zero runtime overhead; `AC2` runs in 0.007s.
- **Repository safety**: Read-only `drifted_specs_test.go`, `pickman_signal_jail` around `go test` in `check.sh`, no guard file modified, no writes to the real repository.
- **Lessons**: `./zn lessons drifted luau acceptance override` returned `(none)`.
- **Ruling lines**: None added in the diff.
- **Bounded commands**: No unbounded background processes or bare `lune run` outside `tests/run`.
- **Regressions & Overrides**: All 8 modified promoted specs are listed on `c0784.md`'s `Overrides:` line (and `c0784` is a chore); wrapper specs `c0636`, `c0637`, `c0638`, `c0716` anchors are preserved.
- **Mutants**: Exempt per `zz-review` Code mode item 13 (layer changes only `*.spec.luau` and `.trackers/` bookkeeping).
- **Comprehension goldfish, evidence verification, code simplification**: All edits are minimal and surgical, matching the full capture and design end-to-end with verified evidence.
- **Avoid list & Taste**: Complies with `z-nile/README.md` `## Avoid / Tried & rejected` and `taste.md` (new `z-nile` acceptance test is Go stdlib, zero new `.luau` files).

## Judged criteria (final mode)
None.

Verdict: approve
