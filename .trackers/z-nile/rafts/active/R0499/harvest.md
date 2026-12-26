# Harvest: R0499

- final-review-001 F1 (erred zz-execute, upstream z-design): one-off: `cwdForDecision` in `workrun.go` returned `mainRoot` only for `ready` and omitted `release` (`zn stop <R>`), which requires the main checkout
- final-review-001 F2 (erred z-design, upstream zz-review): z-design/trace-each-outcome-through-its-consumers
- final-review-001 F3 (erred zz-execute): one-off: `next` and `waitCmd` read `raw[0]` without enforcing single non-empty `--cli` like `runLoop`
- final-review-002 F1 (erred zz-execute): one-off: `work next` runs `c.collect` before `parseCLIFlag`, so `TestWorkRunCwdForDecisionAndCLIFlagValidation` on bare `t.TempDir()` failed in `projects.Load` instead of exercising `parseCLIFlag` for `next` (non-blocking low; `wait` and `run` validate before repo I/O and are exercised)
