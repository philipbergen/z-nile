# Review 001: R0507 (final mode)
Inputs: `174ab2ac1a8c3d93add499c0d3e61674d03b809c` (top finish layer `3fe0fff0efcbe78bdba9dfa213c8af9f6df1f35b`; `origin/main` `d18fb03348`; `git diff origin/main...HEAD`; `.trackers/z-nile/rafts/active/R0507/{R0507.md,check.sh,trace-001.md}`; `.trackers/z-nile/issues/active/c0782/{c0782.md,check.sh,decisions.md,harvest.md,approval.md,design-review-003.md,review-001.md,refute-001.md,results.txt,acceptance/done_check_digest_test.go,acceptance/done_cmd_digest_test.go}`; `z-nile/go/internal/trackerfmt/{overrides.go,done_check_digest.go,done_check_digest_test.go,acceptance_audit.go}`; `z-nile/go/internal/cmd/query/{acceptance.go,acceptance_test.go}`; `z-nile/tests/tooling/live-cli.watch.txt`; `taste.md`; `z-nile/README.md`)

## Checks performed

- **Correctness**:
  - Audited `Overrides.Effective`/`Overrides.HasPathToken` (`overrides.go:173-190`), `MaskedSHA256`, `DiffDoneCheckDigests`, `extractShellHelpers`, `validateDigestHelper`/`validateSameHelper`/`validateGotestHelper`/`validatePinnedHelper`, `ResolveDigestTargets`, and `ValidateDoneCheckDigest` (`done_check_digest.go:1-628`), the guarded `done/<id>/check.sh` branch in `CheckAcceptanceAdaptations` (`acceptance_audit.go:287-366`), and edge reads/diffing in `AcceptanceDiff`, `collectOverridesFor`, and `CheckRaftAcceptance` (`query/acceptance.go:34-61,175-225,316-346,445-573`).
  - Verified `review-001.md` F1 fix in `3fe0fff0ef`: `'{'`/`'}'` removed from `isShellCommentStart`, and `extractShellHelpers` uses a 4-state stack (`shellBrace`, `shellSingle`, `shellDouble`, `shellCmdSubst`) handling `${#p[@]}`, nested `"$(...)"`, escaped `\$(`, and failing closed on unclosed quotes/braces/command substitutions. Every loop (`extractShellHelpers`, `containsPathToken`) strictly advances on every pass.
  - Verified callers (`done/done.go:326`, `approve/land.go:114,215`, `work/workread.go:1166`, `query.CollectAcceptanceSummary`): `done/<id>/check.sh` reports carry the finished item's ID (not in `TargetIDs` / `fact.Issues`) and zero `ApprovalProblems`, leaving approval and work-read logic intact.
  - Ran `ZN_PROOF_CACHE=off ./zn check c0782`: PASS (`5/5 criteria passed`, AC1–AC5).
  - Ran `GOFLAGS="-p=4" z-nile/check.sh --affected`: PASS (`GATE PASSED (affected)`, 485.0s; all affected Go packages including `znile/internal/trackerfmt`, `znile/internal/cmd/query`, `znile/internal/cmd/done`, `znile/internal/cmd/approve`, `znile/internal/cmd/work`, `znile/internal/modtest`, `znile/internal/znguards/repoguards`, and `znile/cmd/znlive` passed; 184 unchanged Luau specs skipped per `origin/main:z-nile/settings.toml`).
  - Ran `cd z-nile/go && go run ./cmd/sigguard . && gofmt -l internal/trackerfmt internal/cmd/query && go vet ./internal/trackerfmt ./internal/cmd/query`: clean (exit 0).
- **Sequestration**:
  - `git diff --find-renames=100% --name-status origin/main...HEAD -- 'tracker/**/check.sh' 'tracker/**/acceptance/**' '*/.tracker/**/check.sh' '*/.tracker/**/acceptance/**' '.trackers/**/check.sh' '.trackers/**/acceptance/**'` lists only `A .trackers/z-nile/issues/active/c0782/acceptance/watch.txt` (written by `./zn finish`, ignored by `CheckAcceptanceAdaptations`). Zero edits to `check.sh` or sequestered acceptance files (`0` adapted files).
- **Weak tests**:
  - Both sequestered acceptance tests (`done_check_digest_test.go`, `done_cmd_digest_test.go`) and editable unit tests (`done_check_digest_test.go`, `query/acceptance_test.go`) are deterministic (`t.Parallel()`, `t.TempDir()`, no wall-clock/randomness), test public APIs and end-to-end `zn done --stage`, and include negative/boundary cases on both sides of each rule (prose-only, non-chore, `feature->chore` self-promotion, undeclared hashed file, changed `Overrides:`, outside `bindIssues`, isolated `active/`/backlog/moved `check.sh`, `Status: "T"`/`"A"`/`"D"`/`"M"` non-regular modes, unchanged target with valid matching digest, renamed var, duplicate var, CRLF, trailing comment, `${#p[@]}`, `"$(...)"`, unclosed constructs).
- **Design adherence**:
  - Implementation matches `c0782.md` Design sections 1–4 and Behavioral Rules R1–R8. The one local deviation (registering `done_check_digest.go` and `done_check_digest_test.go` in `z-nile/tests/tooling/live-cli.watch.txt` to satisfy `internal/modtest`'s `TestLiveSpecsWatchEveryGoSource`) is recorded in `decisions.md` (`D4`) and `c0782.md` Verification log.
  - `c0782` passed `design-review-003.md`; no unreviewed ticket design in R0507 and no `Level:` raise needed.
  - Capture comparison (`./zn capture c0782`): Problem ("Allow declared digest-only edits to done/<id>/check.sh in CheckAcceptanceAdaptations") is fully delivered without scope cuts.
- **Architecture rules (`zz-arch`)**:
  - `internal/trackerfmt` remains pure stdlib-only (`crypto/sha256`, `encoding/hex`, `fmt`, `regexp`, `slices`, `strings`); all git reads stay at the edge in `internal/cmd/query/acceptance.go` via `gitx.Reader` / `cli.GitRun`.
  - One `Overrides` reader (`overrides.go`), all exported types/functions documented in one line, `gofmt` and `go vet` clean, fail-closed guards with rule-naming refusals.
- **Performance**:
  - Hot path adds zero extra git calls or reads when no `done/<id>/check.sh` file is in `AcceptanceDiff`. When present, uses one `diff-tree --name-only` call plus session/pool `gitx.Reader` reads.
- **Repository safety**:
  - No guard files touched; `cmd/sigguard` clean; no `syscall.Kill` or shell group-kills; all fixture tests run under `t.TempDir()` with `gittest.Env`, `gittest.Email` (`@example.invalid`), and `ZN_LIVE=off`.
- **Everything in the first round**:
  - Full `origin/main...HEAD` diff, tests, trace, and callers reviewed end to end.
- **Lessons**:
  - Checked via `./zn lessons`; `lessons_harvest` is suspended in `origin/main:z-nile/settings.toml` (`./zn lessons --check` reports `SKIP harvest`). `harvest.md` records `design-review-001`, `design-review-002`, and `review-001` F1.
- **Ruling line**:
  - Verified no `shipped:` or `Ruled (user, ...)` line was added in `git diff origin/main...HEAD`.
- **Bounded commands**:
  - No unbounded commands or background processes introduced in diff or scripts; experiments/probes recorded in `c0782.md` ran bounded via `./zn run` / `./zn tmp`.
- **Regressions and Overrides**:
  - `Overrides: none` verified via `./zn affected` and `grep -rlF` across `z-nile/tests/acceptance/`; no promoted spec modified or broken.
- **Mutants**:
  - `mutants = "suspended"` in `origin/main:z-nile/settings.toml`; `c0782.md` names behavioural rules R1–R8 and unit/acceptance tests cover each rule.
- **Comprehension goldfish**:
  - Checked commit `3fe0fff0ef` (which incorporates `review-001` F1 fixes) against full `c0782.md` requirements; no earlier invariants or design rules were weakened.
- **Evidence verification**:
  - All Verification log, `refute-001.md`, and `trace.md` claims verified directly against observed command outputs and exact `file:line` citations.
- **Code simplification**:
  - Clean, minimal split across `overrides.go`, `done_check_digest.go`, `acceptance_audit.go`, and `query/acceptance.go` with no dead code or unnecessary indirection.
- **Avoid list**:
  - Checked `z-nile/README.md` `## Avoid / Tried & rejected` (`f0437 G40`); no conflict.
- **Taste**:
  - Checked `taste.md`; pure Go tooling, zero extra overhead on hot path, no UI/scope invention.
- **Trace (`trace.md`)**:
  - Filled from `zn trace R0507` at commit `3fe0fff0efcbe78bdba9dfa213c8af9f6df1f35b` and verified with `./zn trace R0507 --check --file .../trace.md` (`ok: R0507`). Non-claim rows `c0782:AC6: none` and `c0782:AC7: none` (derived by `zn trace` from `### Judged` / `### Observed` `none` placeholders) cite their doc lines (`c0782.md:184`, `c0782.md:187`) with notes per `zz-review/lessons/trace-cells-cite-their-own-proof.md`. All 6 changed source files are accounted for.

## Judged criteria (final mode)
- none (`c0782` has no Judged criteria)

Verdict: approve
