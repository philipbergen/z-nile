# decisions

## D1 | design | 2026-12-31 | Use bufio.Reader.ReadSlice with ErrBufferFull instead of bufio.Scanner
- Trigger: choice
- Choice: Stream git log with bufio.NewReaderSize(64 KiB) and ReadSlice('\n'), accumulating bufio.ErrBufferFull fragments into a reusable scratch slice
- Alternatives: bufio.Scanner with a raised MaxScanTokenSize buffer; keeping cli.GitRun buffered output
- Pros: Zero line-length cap (real corpus max line is 62,193 bytes, close to Scanner's 64 KiB default) and zero-copy fast path for 98.1% irrelevant diff body lines (401 KiB total alloc across 161.6 MB)
- Cons: Slightly more manual loop logic for ErrBufferFull and final-chunk-without-newline handling
- Ref: none

## D2 | design | 2026-12-31 | Stream history.go only without speculative warm-path changes
- Trigger: choice
- Choice: Change only z-nile/go/internal/cmd/spendutil/history.go and leave board/ and gitx/ untouched
- Alternatives: Also optimize board/ or gitx/ warm-path code
- Pros: Warm zn sync --board-only is already 7.06s (<10s) and 240.8 MiB RSS (<=250 MiB) on HEAD 2e7ea944c7 after c0866 and c0867 landed; minimal diff and blast radius
- Cons: Warm RSS sits 9.2 MiB below the 250 MiB cap, so OC1 must re-verify after streaming lands
- Ref: none

## D3 | design | 2026-12-31 | Share streamHistory and ParseHistoryReader across HistoryRead and HistoryDoneDays
- Trigger: choice
- Choice: Wire both HistoryRead and HistoryDoneDays to streamHistory with a 64 KiB limitedWriter for stderr and keep ParseHistory as a thin wrapper
- Alternatives: Stream HistoryRead only and keep HistoryDoneDays buffered via cli.GitRun
- Pros: One parser, one bounded git subprocess helper, and both full-history callers avoid the ~650 MB heap spike
- Cons: Slightly broader unit-test coverage (tested in AC2 via zn metrics)
- Ref: none
