# decisions

## D1 | design | 2026-12-27 | Exact two-slice check for optional offers key
- Trigger: choice
- Choice: Allow the exact 5-key or 6-key (+offers) sorted slice on line 512
- Alternatives: Subset/superset check allowing arbitrary extra keys
- Pros: Matches line 518 agy.review idiom; zero new helpers; keeps unknown-key and missing-key rejection strict
- Cons: Needs a one-line edit if another optional key is later added to [clis.agy]
- Ref: none

## D2 | design | 2026-12-27 | Compile real embedded DRIVER_GO in Go acceptance test
- Trigger: choice
- Choice: Extract DRIVER_GO from lineup-invariants.spec.luau and compile via go build -overlay against ./cmd/c0494driver
- Alternatives: Run only lune run tests/run inside check.sh; or duplicate agyConfig logic inside the Go test
- Pros: Exercises the real agyConfig code under pickman_signal_jail -- go test in ~0.3s and stays red-before-fix even where nested sandbox-exec blocks lune
- Cons: Relies on the DRIVER_GO delimiter in lineup-invariants.spec.luau
- Ref: none
