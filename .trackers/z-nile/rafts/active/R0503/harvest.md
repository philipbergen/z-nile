# Harvest: R0503

- questions.md Q1 (erred zz-test, upstream z-design): one-off: `acceptance/c0433_test.go` omitted `.gitignore` (`.cache/`), `tributaries.toml` (`stewardship`), and a backlog issue for `zn spend --phase prep`, adapted via G5 under `zz-execute` Phase 2 step 2.
- review-001 F1 (erred z-design, upstream zz-review): one-off: `dispatch/finish.go` returned early on `review_rounds == 0` before running member approval and open-rework checks.
- review-001 F2 (erred zz-execute, upstream z-design): one-off: `work/workread.go:stagedOf` ignored `profile.Gate.Done`; unified onto `deliveryutil.EffectiveDoneGate`.
- review-001 F3 (erred zz-execute, upstream z-design): one-off: `finish/finish.go` read/wrote `proofcache` without gating on `finishGateMode` (`full`/`static`).
- review-001 F4 (erred z-design, upstream zz-review): one-off: missed `internal/cmd/run` `.cache/measure.tsv` writer when enumerating spend writers for `work_profile`.
- review-001 F5 (erred zz-execute): one-off: `merge = { who = "human", when = "never" }` checked `r.Dispatched` only and omitted interactive agents in `work/work.go`.
- review-001 F6 (erred zz-execute, upstream z-design): one-off: `unapproved_guesses = true` missed `blockFor`/`done.go` and used fragile `"does not parse"` matching instead of validating syntax directly.
- review-001 F7 (erred zz-execute, upstream z-design): one-off: `review_rounds = 0` remained blocked in `work/hot.go`, `layerFacts`, multi-landing `FinalMax`, and `ReadyCheckRecord`.
- review-001 F8 (erred zz-arch): one-off: `originRemoteExists` and edge callers swallowed errors, and `RawFromEnv(nil)` fell back to `os.Environ()`.
- final-review-001 F1 (erred zz-execute, upstream zz-review): one-off: `done/done.go` skipped layer position, `isAncestor`, and `FinishStamp` checks under `review_rounds == 0`.
- final-review-001 F2 (erred z-design, upstream zz-review): one-off: `finish/finish.go` omitted `WorkProfile` on its `finish` build spend row.
- final-review-001 F3 (erred z-design, upstream zz-review): one-off: `work/workread.go` still required `trace.md` under `review_rounds == 0`.
- final-review-001 F4 (erred z-design, upstream zz-review): one-off: `finish/finish.go` under `gate.finish == "full"` skipped `OwnAcceptanceSpecs` and left `results.txt` empty.
- final-review-001 F5 (erred zz-test, upstream zz-execute): one-off: `workprofile_cache_test.go` used raw `os.Getenv("PATH")` instead of `gittest.CleanPath()`, leaking host `z-nile/bin/git`.
