# Harvest: R0621

## zz-execute
- final-review-001 F1 (erred zz-execute, upstream z-design): one-off: `gather.go` called `LoadFromOrigin` for `working` tickets and read `t.front` instead of `doc` at `s.place`; specific to `approve/gather.go` wiring.

## zz-test
- final-review-001 F2 (erred zz-test, upstream z-design): one-off: `TestLoadFromOriginMissingAndLocalIsolation` only seeded `issues/done/` before F2; `zz-test` already requires seeding every enumerated case.
- final-review-002 F1 (erred zz-test, upstream zz-execute): zz-test/no-vacuous-pass
- note max final rounds (2), design prompt unclear (erred zz-test): zz-test/no-vacuous-pass

## zz-arch
- final-review-001 F3 (erred zz-arch, upstream z-design): one-off: `approvallessons/history.go` added a local `parseFront` instead of calling `trackerfmt.LenientFront`; `zz-arch` rule 5 already requires one reader per format.

## z-design
- final-review-001 F4 (erred z-design): one-off: `f0767.md` R4 prose was left stale after aligning approval baseline cohorts with `TestAC1`.

## host
- questions.md Q1 (erred host): one-off: expired `GH_TOKEN` on host blocked `git push` until owner rotated `~/.config/zn/agent-token`.
