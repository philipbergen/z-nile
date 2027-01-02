## 2026-12-31, c0516, step

### Decided and why
- Implemented pure Okapi BM25 ranker (`bm25.go`, stdlib only, zero I/O) and wired `--limit <K>` + `RankAndCap` into `lessons.go` and `relevance.go` (reusing already-read docs).
- Added `z-nile/go/internal/cmd/lessons/bm25.go` to `z-nile/tests/tooling/live-cli.watch.txt` so `internal/modtest`'s `TestLiveSpecsWatchEveryGoSource` passes.
- Recorded `G3` / `D3` for a minimal fixture tag adaptation in `acceptance/bm25_test.go` (`"lessons"` -> `"area-match"` in seeded area/tags): `c0010.md`'s `## Design` path `z-nile/go/internal/cmd/lessons/lessons.go` collided with tag `"lessons"`, giving shorter `nongoal-trap` (15 tokens) a positive BM25 score above `filler-01` (19 tokens) instead of zero-score tie-breaking. Final reviewer must audit with an unfenced `Acceptance audit:` line.

### Done and left
- Done: `bm25.go`, `bm25_test.go`, `relevance.go`, `lessons.go`, `main.go`, `zz-rules/SKILL.md`, `live-cli.watch.txt`, `G3`, `D3`, and `c0516.md` Verification log are all committed and pushed on `R0622/1/c0516` (PR #1832).
- Verified green: `gofmt -l`, `go vet ./...`, `go test -count=1 ./internal/cmd/lessons ./internal/modtest`, `go test ./cmd/zn ./internal/cmd/dispatch ./internal/cmd/work`, `zn check c0516` (`2/2 criteria passed`), `zn promote-check R0622` (`promote-check OK`). Mutants suspended (`zn settings --gate mutants` = `suspended`).
- Left: run `zn finish c0516` when host load is low, then `zn trace R0622`, final adversarial review (`zn dispatch zz-review R0622 --mode final`, including `Acceptance audit:` for `G3`), and stop at `Ready to merge` (awaits human `zn approve c0516` due to `G3`).

### Key files
- `z-nile/go/internal/cmd/lessons/bm25.go`
- `z-nile/go/internal/cmd/lessons/bm25_test.go`
- `z-nile/go/internal/cmd/lessons/lessons.go`
- `z-nile/go/internal/cmd/lessons/relevance.go`
- `z-nile/go/cmd/zn/main.go`
- `z-nile/skills/zz-rules/SKILL.md`
- `z-nile/tests/tooling/live-cli.watch.txt`
- `.trackers/z-nile/issues/active/c0516/acceptance/bm25_test.go`
- `.trackers/z-nile/issues/active/c0516/guesses.md`
- `.trackers/z-nile/issues/active/c0516/decisions.md`

### Tried and failed
- `zn finish c0516` (5 attempts under host load 25–107): `zn check c0516` hits proof-cache and passes, and every affected package has passed individually across runs, but `z-nile/check.sh --static` selects 103 Go packages (`internal/cmd/lessons` is imported via `deliveryutil`) and random unrelated packages (`cmd/zn`, `cmd/znlive`, `internal/cmd/approve`, `internal/cmd/ready`, `internal/cmd/restack`, `internal/cmd/salvage`, `internal/cmd/work`, `internal/eval`) hit the 300s timeout or `signal: killed` under concurrent host load.
- `ZN_TEST_POOL=off zn finish c0516`: fails immediately with `signal-jail: signal confinement could not be enforced on macOS` inside the outer sandbox; `znlive` pool is required.
- `GOFLAGS=-p=2 zn finish c0516`: still timed out on `cmd/zn` and `internal/cmd/approve` under sustained host load.

## 2027-01-01, c0516, step

### Decided and why
- Blocked on `zn finish c0516` preflight static gate rather than rerunning again when nothing changed, because macOS kernel zone `data.kalloc.1024` is at 6,520,451 elements (warning 5M, refuse 10M; `d0426`) and host load jumped from 5.89 to 63.95 during the 19-minute run.
- Verified all 6 failing packages out of 103 are unrelated timeout / `signal: killed` host-load failures while `internal/cmd/lessons` (1.06s), `internal/modtest` (0.97s), `internal/porttest` (87.75s), `internal/cmd/deliveryutil` (124.38s), `zn check c0516` (2/2 ACs PASS), `gofmt`, `go vet`, and both `go build` targets all passed.
- Wrote `.cache/dispatch/R0622/questions.md` and posted `BLOCKED:` on PR #1832 so the owner can run `zn finish c0516` on an idle/rebooted host or temporarily enable Go test caching.

### Done and left
- Done: all `c0516` implementation, unit tests, docs, `G3`/`D3`, and `Verification log` remain committed and green in isolation; 97/103 affected Go packages passed in the full `zn finish c0516` preflight run.
- Left: get a clean `zn finish c0516` pass on an unloaded host (or with Go test cache enabled), then run `zn trace R0622`, `zn dispatch zz-review R0622 --mode final` (including `Acceptance audit:` for `G3`), confirm harvest, and stop at `Ready to merge` for human `zn approve c0516`.

### Key files
- `.trackers/z-nile/rafts/active/R0622/handoff.md`
- `/Users/philipbergen/code/pickman/.cache/dispatch/R0622/questions.md`
- `z-nile/go/internal/cmd/lessons/bm25.go`
- `z-nile/go/internal/cmd/lessons/bm25_test.go`
- `z-nile/go/internal/cmd/lessons/lessons.go`
- `z-nile/go/internal/cmd/lessons/relevance.go`

### Tried and failed
- `zn finish c0516` (6th total attempt, started at host load 5.89, ended at load 63.95 after 19m12s): 97/103 packages passed (`internal/cmd/lessons` 1.057s, `internal/modtest` 0.968s, `zn check c0516` proof-cache hit), but 6 unrelated packages failed under load: `cmd/zn` (5m timeout), `cmd/znlive` (`TestAppServesAndIsIdempotent` HTTP client timeout), `internal/cmd/approve` (5m timeout), `internal/cmd/dispatch` (`TestRunGateLandingLimit` 10s stop + 5m timeout), `internal/cmd/restack` (`TestRestackAbortKeepsItsMarkerWhenAStepFails` 105.58s), and `internal/cmd/work` (`git clone` `signal: killed`).
