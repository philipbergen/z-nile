# Review 002: R0411 (final mode)
Inputs: 5e56144abf (HEAD), origin/main...HEAD, `.trackers/z-nile/rafts/active/R0411/final-review-001.md`, `.trackers/z-nile/rafts/active/R0411/final-refute-001.md`, `.trackers/z-nile/issues/active/d0328/explainer.html`, `z-nile/go/internal/cmd/guardutil/sessionread.go`, `z-nile/go/internal/cmd/guardutil/guardutil_test.go`

## Round 1 findings verification
- **F1 [high] (missing `explainer.html`)**: Closed. `.trackers/z-nile/issues/active/d0328/explainer.html` exists with `meta name="zn-contract" content="0ea18c2e058e8fb4625f7a949d16f7d61df75c9dcf4de8285c88e4ffe6da72ca"`, plain-word summary, distinct Before/After inline SVG diagrams, both touched modules listed, pros/cons for key choices, and no `class="zn-fill"` markers left in the body. `./zn explain d0328` exits 0 (`ok`). `d0328.md` contract sections were untouched.
- **F2 [low] (`claudeProjectDir` on `""`/`"/"`)**: Closed. `claudeProjectDir` (`z-nile/go/internal/cmd/guardutil/sessionread.go:686-692`) returns `""` when `strings.TrimRight(cwd, "/") == ""`; `SessionRunning` (`sessionread.go:707-715`) guards `if dir := claudeProjectDir(h, normCwd); dir != ""`; `SessionSpan` (`sessionread.go:773`) passes `claudeDir` to `filesUnder`, which returns `nil` immediately on `""` (`sessionread.go:581`). `guardutil_test.go:565-591` (`TestClaudeProjectDir/empty_and_root_cwd_match_nothing`) seeds both `~/.claude/projects/-some-other-project/s1.jsonl` and `~/.claude/projects/s1.jsonl` and asserts both `SessionSpan` and `SessionRunning` return no tokens/ai/model for `""` and `"/"`.

## Code & design checks summary (round 2)
- **Correctness**: `./zn check d0328` passes (`proof-cache: hit item-check d0328 (8887169a11ff)`). Direct `go test -count=1 ./internal/cmd/guardutil ./internal/cmd/spendutil ./internal/cmd/spend`, `go test -race -count=1 -run TestClaudeProjectDir ./internal/cmd/guardutil`, `go vet`, `go run ./cmd/sigguard .`, and `gofmt -l` all pass cleanly.
- **Sequestration**: `git diff --find-renames=100% --name-status origin/main...HEAD -- ...` lists only `A .trackers/z-nile/issues/active/d0328/acceptance/watch.txt`. `check.sh` and `acceptance/d0328_test.go` are unchanged.
- **Design check 13 (`explainer.html`)**: Pass (`./zn explain d0328` exits 0).
- **Other checks**: Weak tests, Design adherence, Architecture rules, Performance, Repository safety, Lessons, Ruling lines, Bounded commands, Regressions & Overrides, Mutants (suspended in `origin/main:z-nile/settings.toml`), Comprehension goldfish, Evidence verification, Code simplification, Avoid list, and Taste remain passing with no regressions from round 2's fixes.

## Judged criteria (final mode)
- none

Verdict: approve
