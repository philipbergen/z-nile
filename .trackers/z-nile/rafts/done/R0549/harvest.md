# Harvest: R0549

- final-review-001 F1 (erred zz-test, upstream zz-execute): one-off: `cleanConsentEnv()` in `model/consent_test.go` inherited `z-nile/bin` on `PATH` and used bare `git`, failing under dispatched-step `PATH`.
- final-review-001 F2 (erred zz-execute, upstream z-design): z-design/results-land-on-every-path
- final-review-001 F3 (erred zz-execute, upstream z-design): one-off: `idea/cmd.go` appended failed quota attempts to `s.subSpecs` instead of gating the guess write on `a.Outcome == "ok"`.
- final-review-001 F4 (erred zz-execute, upstream z-design): z-design/new-refusals-reach-every-caller
- questions.md Q1 (erred host): one-off: shared-host load contention (`TestShutdownEndsOpenStreamQuickly` / `TestWriteRightAfterShutdown` 1s–2s timeouts under load 40–124) resolved by retrying `./zn finish f0803` when the host was quiet.
