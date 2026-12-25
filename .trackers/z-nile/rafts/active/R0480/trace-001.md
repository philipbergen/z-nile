# Trace: R0480

Commit: 6a961e2f3d02707ae469c3c135207062823505a2

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0771:P1: `TestSpendSpanReadsSessionsAndSharesTokensOnce` in `z-nile/go/internal/cmd/spend/spend_test.go:322` seeds the fake Claude transcript directory using `strings.ReplaceAll(f.wtDir, "/", "-")` instead of replacing both `/` and `.` with `-` (as `claudeProjectDir` in `z-nile/go/internal/cmd/guardutil/sessionread.go:674-684` does with `strings.NewReplacer("/", "-", ".", "-")`). | `.trackers/z-nile/issues/active/d0771/d0771.md:38-46` | `.trackers/z-nile/issues/active/d0771/check.sh:38` (`TestD0771AC1_SpendTestPassesWithDottedTmpDir`) | `z-nile/go/internal/cmd/spend/spend_test.go:322-323` |
| d0771:P2: Whenever `go test ./internal/cmd/spend` runs with `TMPDIR` inside a dotted path such as `.cache/` (which happens on every jailed Lune spec run of `z-nile/tests/acceptance/c0552/record-spend.spec.luau` and any session using `TMPDIR=<repo>/.cache/.tmp/...`), `f.wtDir` contains `.cache`, so `spend` looks in `-...--cache-...` while the test wrote `-...-.cache-...`, reporting `claude unmeasured` and failing `spend_test.go:334` (`c0010 must carry the span's 150 Claude + 1000 Grok tokens`). | `.trackers/z-nile/issues/active/d0771/d0771.md:39,47` | `.trackers/z-nile/issues/active/d0771/check.sh:38` (`TestD0771AC1_SpendTestPassesWithDottedTmpDir`) | `z-nile/go/internal/cmd/spend/spend_test.go:322-323` |
| d0771:P3: This blocks `ZN_LUAU_SPECS=run` acceptance runs of `c0552/record-spend.spec.luau` (and active raft `R0448` / `c0734`). | `.trackers/z-nile/issues/active/d0771/d0771.md:57,68` | `.trackers/z-nile/issues/active/d0771/check.sh:38` (`TestD0771AC1_SpendTestPassesWithDottedTmpDir`) | `z-nile/go/internal/cmd/spend/spend_test.go:322-323` |
| d0771:S1: Update `z-nile/go/internal/cmd/spend/spend_test.go:322` to encode `f.wtDir` with the same `/` and `.` → `-` rule used by `claudeProjectDir` (`strings.NewReplacer("/", "-", ".", "-").Replace(strings.TrimRight(f.wtDir, "/"))`, or an exported `guardutil.ClaudeProjectFolder` helper if shared), and add a regression check verifying `TestSpendSpanReadsSessionsAndSharesTokensOnce` passes when `TMPDIR` contains dotted segments such as `.cache`. | `.trackers/z-nile/issues/active/d0771/d0771.md:38-47` | `.trackers/z-nile/issues/active/d0771/check.sh:38` (`TestD0771AC1_SpendTestPassesWithDottedTmpDir`) | `z-nile/go/internal/cmd/spend/spend_test.go:322-323` |
| d0771:AC1: `TestSpendSpanReadsSessionsAndSharesTokensOnce` passes when `TMPDIR` contains dotted segments (`.cache/tmp`) | `.trackers/z-nile/issues/active/d0771/d0771.md:47,121` | `.trackers/z-nile/issues/active/d0771/check.sh:38` (`TestD0771AC1_SpendTestPassesWithDottedTmpDir`) | `z-nile/go/internal/cmd/spend/spend_test.go:322-323` |
| d0771:AC2: Go formatting, vet, sigguard, and `modtest`/`spend`/`guardutil` package tests pass | `.trackers/z-nile/issues/active/d0771/d0771.md:122` | `.trackers/z-nile/issues/active/d0771/check.sh:29-39` (`ac2`) | `z-nile/go/internal/cmd/spend/spend_test.go:322-323` |
| d0771:AC3: none | `.trackers/z-nile/issues/active/d0771/d0771.md:124-125` | `.trackers/z-nile/issues/active/d0771/check.sh:38-39` (none: no Judged criteria) | `z-nile/go/internal/cmd/spend/spend_test.go:322-323` |
| d0771:AC4: none | `.trackers/z-nile/issues/active/d0771/d0771.md:127-128` | `.trackers/z-nile/issues/active/d0771/check.sh:38-39` (none: no Observed criteria) | `z-nile/go/internal/cmd/spend/spend_test.go:322-323` |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/spend/spend_test.go | d0771:P1, d0771:P2, d0771:P3, d0771:S1, d0771:AC1, d0771:AC2, d0771:AC3, d0771:AC4 |
