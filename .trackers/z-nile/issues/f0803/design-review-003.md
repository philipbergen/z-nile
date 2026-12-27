# Review 003: f0803 (design mode)
Inputs: main 5aca2828776906ca71d4dabe17a47aa67058bf7a, refs/zn/stage/f0803 3de4f49563f7e5f911d417d14966a49aeca2e57c, .cache/plumbing/f0803/.trackers/z-nile/issues/f0803/{design-review-002.md,design-refute-002.md,f0803.md,check.sh,explainer.html,harvest.md,acceptance/consent_test.go,acceptance/work_gap_test.go}

Round 2 disposition (delta check):
- F1: accepted. Verified all four fixes in the staged files:
  1. `acceptance/consent_test.go` strips `HOME`, `GIT_CONFIG_GLOBAL`, `GIT_CONFIG_NOSYSTEM`, `GIT_AUTHOR_NAME`, `GIT_COMMITTER_NAME`, `ZN_WORKER`, `ZN_WORKER_PID`, `ZN_LIVE_BIN`, and `ZN_ACCOUNT` in `f0803CleanEnv()`, and the empty `user.name` test passes fresh `HOME`, `GIT_CONFIG_GLOBAL=/dev/null`, and `GIT_CONFIG_NOSYSTEM=1`.
  2. `TestF0803AC3_SubstitutionRecording` verifies `zn spend` output by scanning `refs/zn/state/spend` via `git ls-tree -r --name-only` + `git show` (matching `spendutil.WriteBusSpend`), and `f0803SetupRepo` seeds `z-nile/lib/fence.sh` so `Guarded()` succeeds in the temp fixture.
  3. Both `acceptance/consent_test.go:566` and `acceptance/work_gap_test.go:177` write `"grok-4.7\n"` (`spec.Model`) into `grok-session-model`, matching `model.Guard`, and `f0803.md` Design §11 specifies matching non-empty `modelName`/`modelID` against either `spec.Model` or `guardutil.SpecID(*spec)`.
  4. `acceptance/work_gap_test.go` strips `HOME`, `GIT_CONFIG_GLOBAL`, `GIT_CONFIG_NOSYSTEM`, `ZN_WORKER`, `ZN_WORKER_PID`, `ZN_LIVE_BIN`, and `ZN_ACCOUNT` in `f0803WorkCleanEnv()`, so `guardutil.EnvMap` resolves `HOME` to `home`/`agentHome`, and the `agent` registration check asserts `gemini-4-neon` without `(declared)`.
  5. `gofmt -l` on staged `acceptance/` is clean, `./zn check-design f0803` exits 0, and `zn explain f0803` passes (`ok`) against the staged contract `713f4c3909a6161ce55eb5e350ec957f3d90953edbffd3b994f65ce40765108c`.
- F2: accepted. `f0803.md` `Unknowns & experiments` E6 records the bounded (`./zn run --time 120 --`) stub-fixture sanity check in a `./zn tmp new` / `./zn tmp rm` scratch tree exercising AC1–AC5 runtime invariants (empty `user.name` isolation, `refs/zn/state/spend` bus write, `grok-4.7` session model read, isolated-`HOME` `agent` `fakeLive` registration, and `TestF0803AC5_ApprovalModeBoth`), with no leftover temp tree under `.cache/.tmp/`. `harvest.md` accurately records Round 2 F1 (`erred zz-test, upstream z-design`) and F2 (`erred z-design`).
- Acceptance diff check: `origin/main` has no pre-existing `acceptance/` files for `f0803` (checked `.trackers/z-nile/issues/f0803` and `z-nile/tests/acceptance/f0803`), so no build-time adapted `acceptance/` files exist to audit.

No findings remain.

Verdict: approve
