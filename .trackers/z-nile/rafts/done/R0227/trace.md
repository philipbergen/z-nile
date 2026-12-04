# Trace: R0227

Commit: 34f2dd9d5cebcdd577c5bd0796e4c862c217cf8a

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0486:P1: Publish zn platform binaries to GitHub Releases and add zn upgrade for machines without a source checkout | .trackers/z-nile/issues/active/f0486/f0486.md:38-92 | .trackers/z-nile/issues/active/f0486/check.sh:10-15; .trackers/z-nile/issues/active/f0486/acceptance/first-install.spec.luau:36 :: downloaded zn-darwin-arm64 and SHA256SUMS pass shasum -a 256 -c and zn install writes 0755 ~/.local/bin/zn | zn:22-41, z-nile/go/cmd/zn/main.go:95-100, z-nile/go/cmd/zn/release.go:21-249, z-nile/go/internal/release/publish.go:70-271, z-nile/go/internal/release/sums.go:35-159, z-nile/go/internal/release/upgrade.go:97-259 |
| f0486:AC1: `zn release` builds `zn-darwin-arm64` from `origin/main`, writes `SHA256SUMS` and first-install release notes, syncs commit if missing and creates the release on `philipbergen/z-nile`, while keeping `zn release <R-id>` on the engine | .trackers/z-nile/issues/active/f0486/f0486.md:42-70 | .trackers/z-nile/issues/active/f0486/check.sh:10 (runs release.spec.luau cases "zn release builds darwin/arm64 from origin/main..." and "zn release refuses outside a pickman checkout...") | zn:22-41, z-nile/go/cmd/zn/main.go:98-100, z-nile/go/cmd/zn/release.go:21-177, z-nile/go/internal/release/publish.go:49-271, z-nile/go/internal/release/sums.go:35-159 |
| f0486:AC2: Downloaded `zn-darwin-arm64` and `SHA256SUMS` pass `shasum -a 256 -c` and install `0755` `~/.local/bin/zn` with no checkout | .trackers/z-nile/issues/active/f0486/f0486.md:54-68 | .trackers/z-nile/issues/active/f0486/acceptance/first-install.spec.luau:36 :: downloaded zn-darwin-arm64 and SHA256SUMS pass shasum -a 256 -c and zn install writes 0755 ~/.local/bin/zn; .trackers/z-nile/issues/active/f0486/check.sh:11 | z-nile/go/internal/release/sums.go:51-82, z-nile/go/internal/release/sums.go:138-159, z-nile/go/internal/release/publish.go:209-225 |
| f0486:AC3: `zn upgrade` checks GitHub compare API before downloading, upgrades atomically on `behind` with matching SHA-256, and deletes download leaving `zn` unchanged on mismatch | .trackers/z-nile/issues/active/f0486/f0486.md:74-92 | .trackers/z-nile/issues/active/f0486/check.sh:12 (runs upgrade.spec.luau case "zn upgrade compares before downloading...") | z-nile/go/cmd/zn/main.go:95-97, z-nile/go/cmd/zn/release.go:208-249, z-nile/go/internal/release/upgrade.go:49-259, z-nile/go/internal/release/upgrade.go:340-413 |
| f0486:AC4: `zn upgrade` downloads nothing and leaves `zn` unchanged on `identical`, `ahead`, `diverged`, unknown commit, API error, or unknown flags | .trackers/z-nile/issues/active/f0486/f0486.md:46, .trackers/z-nile/issues/active/f0486/f0486.md:85-88 | .trackers/z-nile/issues/active/f0486/check.sh:13 (runs upgrade-guards.spec.luau case "zn upgrade skips downloads and leaves binary unchanged...") | z-nile/go/cmd/zn/front.go:22-31, z-nile/go/cmd/zn/release.go:208-216, z-nile/go/internal/release/upgrade.go:49-78, z-nile/go/internal/release/upgrade.go:203-215 |
| f0486:AC5: `zn upgrade` exits non-zero and changes nothing when the repository has no release or the installed `zn` is owned by root/another user (printing `sudo zn upgrade`) | .trackers/z-nile/issues/active/f0486/f0486.md:76-82 | .trackers/z-nile/issues/active/f0486/acceptance/upgrade-refusals.spec.luau:18 :: zn upgrade exits non-zero when repository has no release or binary is owned by root/another user; .trackers/z-nile/issues/active/f0486/check.sh:14 | z-nile/go/internal/release/upgrade.go:138-148, z-nile/go/internal/release/upgrade.go:155-162, z-nile/go/internal/release/upgrade.go:415-425 |
| f0486:AC6: Go formatting, `go vet`, and release/upgrade unit tests pass across `z-nile/go/internal/release` and `z-nile/go/cmd/zn` | .trackers/z-nile/issues/active/f0486/f0486.md:93-116 | .trackers/z-nile/issues/active/f0486/check.sh:15 (runs go-suite.spec.luau case "passes gofmt...") | z-nile/go/cmd/zn/front_review_test.go:23-107, z-nile/go/cmd/zn/release_test.go:19-381, z-nile/go/internal/release/publish_test.go:31-303, z-nile/go/internal/release/sums_test.go:8-132, z-nile/go/internal/release/upgrade_test.go:18-347 |
| f0486:AC7: OC1: In a pickman checkout on macOS arm64, run `zn release --dry-run` (and then `zn release` when ready to publish to `philipbergen/z-nile`), run the first-install `curl`, `shasum -a 256 -c`, and `./zn-darwin-arm64 install` commands in a clean folder, and run `zn upgrade` against a live release. | .trackers/z-nile/issues/active/f0486/f0486.md:336 (Observed step; proxy, not yet run by a person) | .trackers/z-nile/issues/active/f0486/check.sh:10-15 (automated fixture proxy, not yet run live by a person) | z-nile/go/internal/release/publish.go:70-271, z-nile/go/internal/release/upgrade.go:97-259 (proxy, not yet run live by a person) |

## Source files

| file | claims |
|---|---|
| z-nile/go/cmd/zn/front.go | f0486:P1, f0486:AC4 |
| z-nile/go/cmd/zn/front_review_test.go | f0486:AC1, f0486:AC6 |
| z-nile/go/cmd/zn/main.go | f0486:P1, f0486:AC1, f0486:AC3 |
| z-nile/go/cmd/zn/release.go | f0486:P1, f0486:AC1, f0486:AC3, f0486:AC4 |
| z-nile/go/cmd/zn/release_test.go | f0486:AC1, f0486:AC4, f0486:AC5, f0486:AC6 |
| z-nile/go/internal/release/publish.go | f0486:P1, f0486:AC1, f0486:AC2, f0486:AC7 |
| z-nile/go/internal/release/publish_test.go | f0486:AC1, f0486:AC6 |
| z-nile/go/internal/release/sums.go | f0486:P1, f0486:AC1, f0486:AC2 |
| z-nile/go/internal/release/sums_test.go | f0486:AC1, f0486:AC2, f0486:AC6 |
| z-nile/go/internal/release/upgrade.go | f0486:P1, f0486:AC3, f0486:AC4, f0486:AC5, f0486:AC7 |
| z-nile/go/internal/release/upgrade_test.go | f0486:AC3, f0486:AC4, f0486:AC5, f0486:AC6 |
| zn | f0486:P1, f0486:AC1 |
