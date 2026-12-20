# Review 002: R0370 (final mode)
Inputs: `origin/main` (`13d4f9e781`), layer commit `8d65577b4d2f672078ace7d6293e37ae83c9b808` and `HEAD` `c3aec532ca3c348dd7634938f5d7922ddbf4f1dd` (`R0370/1/d0591`), `git diff df6cc595d2727152cca6287f246b3456c5006d75..HEAD`, `git diff origin/main...HEAD`, `.trackers/z-nile/rafts/active/R0370/{final-review-001.md,final-refute-001.md,harvest.md,trace.md}`, `.trackers/z-nile/issues/active/d0591/{d0591.md,check.sh}`, `z-nile/go/internal/trackerstate/{watchvet.go,watchvet_test.go}`, `z-nile/go/internal/cmd/dispatch/guard_test.go`, `z-nile/go/internal/cmd/watchcmd/{net.go,defect.go}`

No findings remain. Both round 001 findings were genuinely fixed without introducing defects in the touched lines:

- **F1 (closed)**: `vetWatchNetItems` and `VetWatchNetCommit` (`z-nile/go/internal/trackerstate/watchvet.go:21-34,167-297,445-475`) now accept the live `watchcmd/net.go` `cNNNN` `watch-map-miss` chore shape alongside the legacy `dNNNN` `watch-miss-*` defect shape so sequestered AC1/AC2 checks stay untouched and green. Verified `watchNetStubMapMiss` matches `watchcmd/defect.go:50-76,155-163` byte-for-byte after `trimOneNL`; `^c\d{4}$` is strictly coupled to `type: chore`, `slug: watch-map-miss`, `raft: ""`, `design: draft`, `status: backlog`, `cNNNN.md` (`100644`), `check.sh` (`100755`), absence in `baseTree`, no extra files in `resultTree`, max 1 per `watchNetSubjExtend` commit, exclusion from `recordPass`/`suiteRed`/`slowRed`, and inclusion in `vetWatchNetCounters` via `len(items)`. Verified positive and forged cross-pairing unit tests in `watchvet_test.go:265-358` and the live `vetMainResult` accept + `brokerPush` refusal test in `guard_test.go:580-623`.
- **F2 (closed)**: Replaced the vacuous macOS case-collision test in `z-nile/go/internal/trackerstate/watchvet_test.go:83-107,202-209` with `commitCaseCollision`, which builds a genuine two-path case-colliding tree via git plumbing in an isolated `GIT_INDEX_FILE` under `r.t.TempDir()` (`z-nile/tests/tooling/Run-Guard-Relaunch.watch.txt` beside `z-nile/tests/tooling/run-guard-relaunch.watch.txt` under `wnSubjExtend`, where every other guard passes) and asserts refusal containing `"collides"`.

## Code checks (round 2 verification)
- **Trace**: Updated line ranges in `.trackers/z-nile/rafts/active/R0370/trace.md` for `watchvet.go` (`299-476`, `167-476`), `watchvet_test.go` (`178-432`), and `guard_test.go` (`580-623`) to match `8d65577b4d`; `./zn trace R0370 --check` passed (`ok: R0370`).
- **Correctness**: Verified `ZN_TEST_POOL=off ./zn check d0591` (`proof-cache: hit item-check d0591`), `gofmt -l`, `go vet`, `go run ./cmd/sigguard .`, and fresh `go test -count=1` across `./internal/trackerstate`, `./internal/dispatch`, `./internal/publish`, `./internal/cmd/dispatch`, and `./internal/cmd/watchcmd` (all passed).
- **Sequestration**: `git diff --find-renames=100% --name-status origin/main...HEAD -- 'tracker/**/check.sh' 'tracker/**/acceptance/**' '*/.tracker/**/check.sh' '*/.tracker/**/acceptance/**' '.trackers/**/check.sh' '.trackers/**/acceptance/**'` lists only `A .trackers/z-nile/issues/active/d0591/acceptance/watch.txt`. No sequestered `check.sh` or `*.go` acceptance spec was edited.
- **Repository safety**: `commitCaseCollision` and `TestVetMainResultAcceptsLiveWatchMapMissChoreAndBrokerRefuses` operate strictly inside `t.TempDir()` fixtures with `@example.invalid` identities and isolated `GIT_INDEX_FILE`; no guard file modified; `sigguard` clean.
- **Lessons & harvest**: `R0370/harvest.md` records both round 001 findings matching their `Erred:` attributions; `./zn lessons --check` exited 0 (`lessons_harvest = "suspended"` on `origin/main`).
- **Ruling line / Bounded commands / Overrides / Mutants**: None added or altered in the round 2 diff; `mutants = "suspended"` on `origin/main`.
- **Comprehension goldfish / Evidence / Simplification**: Fixes preserve all round 1 guarantees, match `d0591` design and live `watchcmd/net.go` behavior, and add no unnecessary complexity.

## Judged criteria (final mode)
- none (`d0591.md` lists `none` under `### Judged`)

Verdict: approve
