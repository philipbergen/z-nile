# Harvest: R0550

- design-review-001 F1 (erred z-raft): one-off: raft design caveat allowed Input.luau to sink ButtonA ahead of ReturnView; fixed in R0550.md §4 by requiring Pass on ButtonA
- design-review-001 F2 (erred z-raft): one-off: raft server wiring summary omitted solo enterGameOver, misnamed RunEnd.Snapshot/match.wave, and lacked nil/retire-boolean guards; fixed in R0550.md §3
- design-review-001 F3 (erred z-raft): z-raft/theme-quotes-are-copied
- design-review-001 F4 (erred z-raft): z-raft/rc-pins-the-claims-it-makes
- final-review-001 F1 (erred zz-execute, upstream z-design): zz-arch/spends-recheck-after-the-write
- final-review-001 F2 (erred zz-execute, upstream z-design): one-off: Revives.luau and server/init.luau omitted the sentBack-gated TeleportInitFailed immediate kick handler required by R13
- final-review-001 F3 (erred zz-execute, upstream z-design): one-off: Revives.tell sent raw Wallet.read record instead of PaidPlay.status(record, os.time()) and fired nil on transient read failures
- final-review-001 F4 (erred zz-execute): one-off: client/init.luau updated lastMove before inputRemote resolved
- final-review-001 F5 (erred zz-execute): one-off: f0219/guesses.md G4 text lagged the indexed-loop edit made in acceptance/offer.spec.luau
