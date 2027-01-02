# Trace: R0628

Commit: 5a5dd969f3ea5e98e7c46ffb6c4ffc09bdf412f9

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0888:P1: Add single-flight lease wait and PID+start-id crash takeover to internal/proofcache | .trackers/z-nile/issues/active/f0888/f0888.md:45-105 | .trackers/z-nile/issues/active/f0888/check.sh:67-69 | z-nile/go/internal/proofcache/lease.go:196-463, z-nile/go/internal/cmd/deliveryutil/checks.go:97-130, z-nile/go/internal/cmd/check/promotecheck.go:164-196 |
| f0888:AC1: Concurrent waiters on the same `proofcache` key block on an atomic file-based in-flight lease without duplicating the proof run, reuse the winner's passing receipt when the winner finishes, recover cleanly when the winner fails and releases without writing a receipt, and fast-path hit an existing receipt without creating a lock file. | .trackers/z-nile/issues/active/f0888/f0888.md:92-96 | .trackers/z-nile/issues/active/f0888/check.sh:67 | z-nile/go/internal/proofcache/lease.go:211-338, z-nile/go/internal/proofcache/lease.go:360-389, z-nile/go/internal/proofcache/lease_test.go:228-403 |
| f0888:AC2: A waiter detects a dead lease owner on its sub-second liveness poll when the owner PID has exited (`proc.ErrNoSuchProcess`) or its kernel process start id no longer matches, atomically takes over the lease without waiting for a lease TTL or wait timeout, elects exactly one new owner when multiple waiters race on takeover, and fails closed (does not steal) when the liveness probe returns a non-ESRCH error or empty start id. | .trackers/z-nile/issues/active/f0888/f0888.md:97-98 | .trackers/z-nile/issues/active/f0888/check.sh:68 | z-nile/go/internal/proofcache/lease.go:182-194, z-nile/go/internal/proofcache/lease.go:319-463, z-nile/go/internal/proofcache/lease_test.go:88-123 |
| f0888:AC3: Lease I/O enforces symlink/directory safety (`O_NOFOLLOW`, `DirSafe`, `MaxLeaseBytes`), owner-token-checked idempotent `Release()`, context cancellation and bounded wait timeout (`ErrLeaseTimeout`), and `internal/cmd/deliveryutil/checks.go` and `internal/cmd/check/promotecheck.go` wire `proofcache.AcquireOrWait` and `Release`. | .trackers/z-nile/issues/active/f0888/f0888.md:91-105 | .trackers/z-nile/issues/active/f0888/check.sh:69 | z-nile/go/internal/proofcache/lease.go:80-107, z-nile/go/internal/proofcache/lease.go:340-357, z-nile/go/internal/cmd/deliveryutil/checks.go:97-130, z-nile/go/internal/cmd/check/promotecheck.go:164-196, z-nile/go/internal/cmd/check/proof_test.go:177-465 |
| f0888:AC4: Go formatting (`gofmt -l`), `go vet ./...`, `cmd/sigguard`, and affected Go package tests (`./internal/modtest ./internal/proofcache ./internal/cmd/deliveryutil ./internal/cmd/check ./internal/cmd/proofcache`) pass with zero `.luau` files in `acceptance/`. | .trackers/z-nile/issues/active/f0888/f0888.md:160 | .trackers/z-nile/issues/active/f0888/check.sh:70 | z-nile/go/internal/proofcache/lease.go:1-463, z-nile/go/internal/proofcache/lease_test.go:1-403, z-nile/go/internal/cmd/deliveryutil/checks.go:97-130, z-nile/go/internal/cmd/check/promotecheck.go:164-196, z-nile/go/internal/cmd/check/proof_test.go:177-465 |
| f0888:AC5: none | .trackers/z-nile/issues/active/f0888/f0888.md:162-163 (placeholder `none` under Judged) | .trackers/z-nile/issues/active/f0888/check.sh:70 (no Judged criteria) | z-nile/go/internal/proofcache/lease.go:1 (no Judged criteria) |
| f0888:AC6: none | .trackers/z-nile/issues/active/f0888/f0888.md:165-166 (placeholder `none` under Observed) | .trackers/z-nile/issues/active/f0888/check.sh:70 (no Observed criteria) | z-nile/go/internal/proofcache/lease.go:1 (no Judged criteria) |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/check/promotecheck.go | f0888:P1, f0888:AC3, f0888:AC4 |
| z-nile/go/internal/cmd/check/proof_test.go | f0888:AC3, f0888:AC4 |
| z-nile/go/internal/cmd/deliveryutil/checks.go | f0888:P1, f0888:AC3, f0888:AC4 |
| z-nile/go/internal/proofcache/lease.go | f0888:P1, f0888:AC1, f0888:AC2, f0888:AC3, f0888:AC4 |
| z-nile/go/internal/proofcache/lease_test.go | f0888:AC1, f0888:AC2, f0888:AC3, f0888:AC4 |
