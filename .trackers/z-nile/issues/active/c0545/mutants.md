| rule | spec :: case | mutant | result |
|---|---|---|---|
| R1 (check.sh takes no lock) | acceptance/concurrency.spec.luau :: z-nile/check.sh keeps kzone.sh refusal at 10,000,000 before bounded.pl and skips it for --plan | a `: wait` line between `set +e` and the bounded call in z-nile/check.sh | killed |
| R1 (tests/run takes no lock) | acceptance/concurrency.spec.luau :: two outermost tests/run invocations in separate checkouts overlap without taking a lock | tests/run.luau runs its wrapper under `lockf -k` on one machine-wide file | killed |
| R2 (kzone refuses before the bounded run) | acceptance/concurrency.spec.luau :: z-nile/check.sh keeps kzone.sh refusal ...; tooling/kzone.spec.luau :: is run by the gate before anything starts | `kzone_guard \|\| exit 1` replaced with `:` | killed |
| R3 (ac.sh: 75 is red) | acceptance/removal.spec.luau :: z-nile/lib/ac.sh treats an exit-75 check command as a normal failure | `[[ $rc -eq 75 ]] && exit 75` after the FAIL line in ac.sh | killed |
| R3 (restack: 75 is red) | tooling/restack-guard.spec.luau :: --abort after a plain restack keeps a commit the worker made (code review 001 F1) | ac.sh passes 75 through and restackcmd exits 75 on it (restack alone cannot see a raw 75, because ac.sh turns it into 1) | killed |
| R3 (watch net: 75 is red) | acceptance/watchnet.spec.luau :: a fast suite that exits 75 is a red suite that named no spec | watchcmd returns early on `ran.code == 75` | killed |
| R4 (`./zn gate-queue` is unknown) | acceptance/removal.spec.luau :: ./zn --help omits gate-queue and ./zn gate-queue is refused as unknown | a `gate-queue` entry back in main.luau's command table | killed |
| R5 (preflight has seven steps) | acceptance/c0466/preflight.spec.luau :: AC5: the order is static, then watch-check, zn --help and the four guard specs | the `gatequeue` step back in preflight.luau | killed |
| R6 (overrides differ by the reviewed hunks only) | acceptance/narrow.py (AC4) | an added comment line in c0466/preflight.spec.luau | killed |
