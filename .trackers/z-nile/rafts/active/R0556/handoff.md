## 2026-12-27, f0819, step
### Decided and why
- Implemented `ParseSince` in `z-nile/go/internal/dream/dream.go` using unit multipliers (`d=1`, `w=7`, `m=30`, `q=90`, `y=365`), strict ASCII digit validation (no sign/whitespace), and overflow clamping to `min(math.MaxInt, math.MaxInt64/int64(24*time.Hour))` (`106751` days).
- Updated `zn dream` usage string in `z-nile/go/internal/cmd/dream/dream.go` to `[--since <N><d|w|m|q|y>]`.
- Escalated instead of editing sequestered `.trackers/z-nile/issues/active/f0819/check.sh` or adding a file under `acceptance/`.

### Done and left
- Done: tests-first `TestParseSince` in `z-nile/go/internal/dream/dream_test.go`, implementation in `z-nile/go/internal/dream/dream.go`, usage text in `z-nile/go/internal/cmd/dream/dream.go`.
- Verified green: `go test -count=1 -v ./internal/dream` (PASS, 0.009s), `go test -count=1 ./internal/cmd/dream` (PASS, 76.984s), and direct file run `go test -count=1 -v .trackers/z-nile/issues/active/f0819/acceptance/dream_since_test.go` (PASS, 0.685s).
- Left: fix sequestered `check.sh` (owner decision in `questions.md`), then run `./zn check f0819`, `./zn finish f0819`, final review, confirm harvest, and `./zn done R0556`.

### Key files
- `z-nile/go/internal/dream/dream.go`
- `z-nile/go/internal/dream/dream_test.go`
- `z-nile/go/internal/cmd/dream/dream.go`
- `.trackers/z-nile/issues/active/f0819/check.sh` (sequestered; invokes `go test -count=1 -v ./...` with no `go.mod`)
- `.trackers/z-nile/issues/active/f0819/acceptance/dream_since_test.go` (passes when invoked directly by file path)

### Tried and failed
- `./zn check f0819` failed with exit 1: `pattern ./...: directory prefix . does not contain main module or its selected dependencies` because `check.sh` runs `cd "$A" && ... go test -count=1 -v ./...` where `$A` has no `go.mod`.
