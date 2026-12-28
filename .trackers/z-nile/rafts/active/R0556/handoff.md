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

## 2026-12-28, f0819, step
### Decided and why
- Merged `origin/main` (`bec9ec8678`, which carries landed `c0845`, re-prepped `f0819`, and re-readied `R0556`) into `R0556/1/f0819`, aligned `ParseSince` error format and `TestParseSince` boundary cases, and updated `z-nile/skills/zz-rules/SKILL.md:133`.
- Finished `f0819`, generated `trace-001.md`, and ran clean final review (`final-review-001.md`, `gemini-4-neon-medium`).
- Did not edit promoted `z-nile/tests/acceptance/c0845/narrow_test.go` inside this feature raft; escalated `final-review-001` F1 to `## Open to the human` in `R0556.md` and `questions.md`.

### Done and left
- Done: `f0819` layer finished (`ecbf9e7f70`), `zn check f0819` 3/3 PASS, `z-nile/check.sh --affected` PASS (107.0s), `R0556/check.sh` 3/3 PASS, `promote-check` OK, `f0533/{report_test,docs_test}.go` PASS (2.410s), `trace-001.md` and `final-review-001.md` committed.
- Left: owner decision on `final-review-001` F1 (`c0845/narrow_test.go:263` pin on old `1d|7d` text in `zz-rules/SKILL.md`), then final review round 2 (or `zn done R0556` once unblocked and approved).

### Key files
- `z-nile/go/internal/dream/dream.go`
- `z-nile/go/internal/dream/dream_test.go`
- `z-nile/go/internal/cmd/dream/dream.go`
- `z-nile/skills/zz-rules/SKILL.md`
- `.trackers/z-nile/rafts/active/R0556/final-review-001.md`
- `.trackers/z-nile/rafts/active/R0556/final-refute-001.md`
- `z-nile/tests/acceptance/c0845/narrow_test.go` (promoted spec broken by AC3's `SKILL.md` edit)

### Tried and failed
- `go test -count=1 -v ../tests/acceptance/c0845/narrow_test.go` (with `TMPDIR` under `z-nile/.cache`) failed: `narrow_test.go:263: expected current zz-rules/SKILL.md to contain zn dream [--since 1d\|7d] [--cli <name>]`.
- `go test -count=1 -v ../tests/acceptance/c0735/narrow_test.go` (with `TMPDIR` under `z-nile/.cache`) failed (pre-existing on `origin/main`): `narrow_test.go:310` expects `(f0533)` instead of `(f0533, f0725)`.
