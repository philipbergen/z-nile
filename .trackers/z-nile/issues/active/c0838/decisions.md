# decisions

## D1 | design | 2026-12-28 | Keep cmd/goaffected as thin standalone CLI
- Trigger: choice
- Choice: Keep z-nile/go/cmd/goaffected/main.go intact sharing internal/goaffected with zn affected --go
- Alternatives: Delete cmd/goaffected and migrate all callers and docs
- Pros: Preserves f0615/ac1, f0615/ac4, c0720, and c0837 unchanged with minimal blast radius while removing go run from check.sh
- Cons: Keeps a small standalone CLI wrapper alongside zn affected --go
- Ref: none

## D2 | design | 2026-12-28 | Defer go list graph caching
- Trigger: choice
- Choice: Ship only prebuilt zn affected --go without an on-disk go list -deps graph cache
- Alternatives: Add an on-disk cached dependency graph keyed by Go file hashes
- Pros: Eliminates 318 ms warm go run overhead (721 ms -> 403 ms) with zero invalidation bugs and preserves d0724 --plan zero-write invariant
- Cons: Retains the ~403 ms go list -deps cost on each gate run
- Ref: none

## D3 | design | 2026-12-28 | Override three promoted gate specs in this chore
- Trigger: choice
- Choice: Declare Overrides and update f0615/ac2_gate_test.go, d0724/d0724_test.go, and d0785/d0785_test.go to match ./zn affected --go
- Alternatives: Keep -d z-nile/go/cmd/goaffected in check.sh (misleading check flagged by R0579 final-review-001 F1)
- Pros: Makes the gate condition honest and keeps every promoted acceptance test green
- Cons: Requires modifying three promoted specs in this chore raft
- Ref: none
