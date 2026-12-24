## 2026-12-22, f0730, step

### Decided and why
- Kept the complete `f0730` implementation (`internal/trackerfmt`, `internal/questions`, `internal/cmd/questions`, `cmd/zn` wiring) untouched and committed on `R0420/1/f0730`; it is formatted, vets clean, and passes all unit/command tests.
- Stopped instead of editing the sequestered `.trackers/z-nile/issues/active/f0730/acceptance/questions_test.go` or weakening `z-nile/go/internal/host/front.go`, because both are forbidden/out of scope.

### Done and left
- Done: `OpenSection` export in `z-nile/go/internal/trackerfmt/rounds.go`; pure package `z-nile/go/internal/questions/`; CLI adapter `z-nile/go/internal/cmd/questions/`; command registration in `cmd/zn` and count updates (`92` -> `93`) in `commands_test.go` and `gostatus_test.go`.
- Verified passing: `gofmt -l` (empty), `go vet ./...` (exit 0), `go test -count=1 ./internal/questions ./internal/cmd/questions ./internal/trackerfmt ./internal/cmd/gostatus ./cmd/zn` (all PASS).
- Left: fixing the two fixture bugs in sequestered `acceptance/questions_test.go`, then running `./zn check f0730`, `mutants.md`, `Verification log`, `./zn finish f0730`, trace/final review, and `./zn done R0420`.

### Key files
- `.trackers/z-nile/issues/active/f0730/acceptance/questions_test.go` (sequestered test with two fixture bugs)
- `z-nile/go/internal/host/front.go:158,260-315` (`isInRepoTracker` and `locateWithoutGit` rules)
- `z-nile/go/internal/questions/questions.go`
- `z-nile/go/internal/cmd/questions/questions.go`
- `/Users/philipbergen/code/pickman/.cache/dispatch/R0420/questions.md`

### Tried and failed
- `./zn check f0730` under dispatched env: 0/5 PASS — `host.Locate` calls `git` with `ZN_REAL_GIT` scrubbed, while `acceptance/questions_test.go`'s `cleanEnv()` keeps `z-nile/bin` on `PATH`, so `z-nile/bin/git` fails and `zn` exits 4 (`git cannot say which repository ... is in`).
- `./zn check f0730` with `z-nile/bin` stripped from `PATH`: 0/5 PASS — `initFixtureRepo()` omits `.trackers/next` (and `z-nile/go/cmd/zn/main.go`) and commits `.trackers/` and `.cache/dispatch/*/questions.md`, so `isInRepoTracker()` returns false and `zn` exits 4 (`the host already tracks ".trackers/..."` / `".cache/dispatch/..."`).
