# Trace: R0558

Commit: 37da0e15571fcd43dba4f2ca85df2c0e9c58b2c1

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0814:P1: Single-ID `zn approve <id>` calls `confirmExplainer` (`approve.go:646`, `plumbing.go:353`, `plumbing.go:511`) and pops `explainer.html` in the browser, but multi-ID `zn approve <id1> <id2> ...` routes into `batch.go:170` and never calls `confirmExplainer` or `OpenBrowser`, so approvals silently happen without showing any explainer page. | .trackers/z-nile/issues/active/d0814/d0814.md:45 | .trackers/z-nile/issues/active/d0814/check.sh:41 (TestD0814AC1_BatchOpensAndPromptsInOrder) | z-nile/go/internal/cmd/approve/batch.go:180 |
| d0814:S1: Update `z-nile/go/internal/cmd/approve/batch.go` so multi-ID `zn approve <id1> <id2> ...` always opens each validated `explainer.html` and prompts for confirmation instead of silently skipping `confirmExplainer`. Default mode opens all explainer pages at once, then confirms each ID in order. Add flag `--one-by-one` to open each explainer page and wait for approve/refute before opening the next. | .trackers/z-nile/issues/active/d0814/d0814.md:31 | .trackers/z-nile/issues/active/d0814/check.sh:41 (TestD0814AC1_BatchOpensAndPromptsInOrder) | z-nile/go/internal/cmd/approve/batch.go:441 |
| d0814:AC1: Multi-ID `zn approve <id1> <id2>` validates each ticket's `explainer.html`, opens each valid page via the system opener, and prompts `[y/N]` sequentially in first-seen input order before recording approvals, with no new CLI flag and unchanged single-ID `zn approve <id>` behavior. | .trackers/z-nile/issues/active/d0814/d0814.md:57 | .trackers/z-nile/issues/active/d0814/check.sh:41 (TestD0814AC1_BatchOpensAndPromptsInOrder) | z-nile/go/internal/cmd/approve/batch.go:441 |
| d0814:AC2: Missing, invalid, or uncommitted/dirty explainer pages refuse before opening or prompting; rejected answers (`n`, EOF, non-yes) record nothing for that ticket without blocking confirmed siblings (exiting 1 on partial failure); opener failures warn before prompting and still approve on `y`. | .trackers/z-nile/issues/active/d0814/d0814.md:67 | .trackers/z-nile/issues/active/d0814/check.sh:43 (TestD0814AC2_BatchExplainerGatesAndPartialFailure) | z-nile/go/internal/cmd/approve/batch.go:1040 |
| d0814:AC3: Contract drift while an explainer page is open refuses the drifted ticket before recording (on `origin/main` and local worktree destinations) without blocking unaffected confirmed siblings. | .trackers/z-nile/issues/active/d0814/d0814.md:70 | .trackers/z-nile/issues/active/d0814/check.sh:45 (TestD0814AC3_BatchTOCTOURefusesDriftedContract) | z-nile/go/internal/cmd/approve/batch.go:1227 |
| d0814:AC4: Mixed-destination batches (`origin/<layer>`, `origin/main`, local worktree) preserve one commit and one push per destination while prompting in input order, and `--publish` and pre-confirmed `zn approve --apply` (digest checkpoint) emit zero opener calls and zero per-ticket `[y/N]` prompts. | .trackers/z-nile/issues/active/d0814/d0814.md:71 | .trackers/z-nile/issues/active/d0814/check.sh:47 (TestD0814AC4_BatchDestinationsAndPreconfirmedFlows) | z-nile/go/internal/cmd/approve/batch.go:186 |
| d0814:AC5: None. | .trackers/z-nile/issues/active/d0814/d0814.md:129 | .trackers/z-nile/issues/active/d0814/check.sh:41 | z-nile/go/internal/cmd/approve/batch.go:180 |
| d0814:AC6: None. | .trackers/z-nile/issues/active/d0814/d0814.md:132 | .trackers/z-nile/issues/active/d0814/check.sh:41 | z-nile/go/internal/cmd/approve/batch.go:180 |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/approve/apply.go | d0814:AC4 |
| z-nile/go/internal/cmd/approve/batch.go | d0814:P1, d0814:S1, d0814:AC1, d0814:AC2, d0814:AC3, d0814:AC4 |
| z-nile/go/internal/cmd/approve/batch_test.go | d0814:AC1, d0814:AC2, d0814:AC3, d0814:AC4 |
| z-nile/go/internal/cmd/approve/digest.go | d0814:AC4 |
