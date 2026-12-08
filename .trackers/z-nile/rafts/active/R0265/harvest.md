# Harvest: R0265

- final-review-001 F1 (erred zz-execute, upstream z-design): one-off: direct-exec PATH lookup in Go cmd/run and cmd/gatequeue ignored childEnv PATH and Dir on the first Go port; fixed with environment-aware resolveCommand and unit tests
- final-review-001 F2 (erred zz-execute): one-off: gatequeue signal goroutine exited before cmd.Start without synchronizing childPID and signalled; fixed with sigMu and pre-start check
