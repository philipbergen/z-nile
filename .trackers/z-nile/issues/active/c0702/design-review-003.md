# Review 003: c0702 (design mode)
Inputs: stage `.cache/plumbing/c0702` (base `b085e698ad7db68b344b2d46b2ad9590745dde5f`, main `a804ca625ac36afe52007586c3d963f08f8f383f`); `.trackers/z-nile/issues/c0702/c0702.md`, `design-review-002.md`, `design-refute-002.md`, `harvest.md`, `guesses.md`, `check.sh`, `acceptance/c0702_test.go`; `z-nile/go/internal/cmd/audit/audit.go`, `z-nile/go/internal/cmd/stagegate/stagegate.go`

Round 2 disposition:
- **F1 (accepted)**: Replaced `"deleting sole file in done acceptance dir removes dir cleanly"` in `acceptance/c0702_test.go:400-408` with `"deleting sole file in item dir removes dir cleanly"`, which starts from clean `main` (zero `before` errors), removes `.trackers/z-nile/issues/c0010/c0010.md` (the sole file in `c0010/`), and asserts `wantClean: true` matching `refWhy == ""` (note: ignoring `D` in `applyDiffTree` is already caught by `"deleted counter refused"` and `"deleted projects.toml refused"`, while a stale `c0010` directory left in `gitTree.dirs` triggers a new `no-document` error in `after` absent from `before` and turns this subtest red). Independently verified `gofmt -l` clean and ran the subtest in a throwaway copy of `z-nile/go` via `./zn run --time 60 -- ...` (`PASS` in 2.28 s). `c0702.md:252` (`## Regression guard`) is updated to match, and `check.sh` is unchanged so E5 remains valid.
- **F2 (accepted)**: Added ``- `z-nile/tests/acceptance/f0480/version.spec.luau` `` to `c0702.md:211` (`### Affected specs`) and updated `c0702.md:108` (`Confirmed overrides`) to drop removed `tree.go` and reflect `batch.go`, `BatchReadOIDs`, and `f0480/version.spec.luau`. Independently ran `./zn affected` across all 6 touched modules on `a804ca62` and diffed against `c0702.md`'s `### Affected specs`: exact 103-for-103 match (Round 2's "105" count was off by 2; `c0702.md`'s "103 specs" is exact).
- **`harvest.md`**: Covers both `design-review-002 F1 (erred zz-review)` and `design-review-002 F2 (erred z-design)` with matching step attributions and valid `one-off:` reasons.

No findings remain.

Verdict: approve
