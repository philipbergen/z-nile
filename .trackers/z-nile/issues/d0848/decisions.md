# decisions

## D1 | design | 2026-12-29 | Opt-in async withdrawn refresh in Config
- Trigger: choice
- Choice: Add Config.AsyncWithdrawn bool (default false; set true in znlive serve.go) with an owned single-flight background goroutine and Index.Close()
- Alternatives: Always run withdrawn git log asynchronously for every Index; or add incremental prevSHA..mainSHA scanning on idx.mu
- Pros: Preserves synchronous cold-start parity for existing unit tests like TestTrackerIndexFormatAndWebParity without spawning unclosed goroutines; keeps exact git log deletion semantics across force-pushes and rebases; completely removes withdrawn git log from idx.mu in znlive
- Cons: Requires znlive serve.go to set AsyncWithdrawn: true and call defer idx.Close(); first cold-start /api/units in znlive omits withdrawn stubs briefly until the background scan finishes
- Ref: none

## D2 | design | 2026-12-29 | Cache raw deletion records and keep loadDoneAt/loadReadyHolders unchanged
- Trigger: choice
- Choice: Cache unfiltered ParseWithdrawn(logOut, nil, nil) results by mainSHA, re-apply current byID and compactionMap when publishing a new Snapshot with a fresh unitsOnce, and leave loadDoneAtLocked and loadReadyHoldersLocked untouched
- Alternatives: Cache the entire raw git log string; or refactor loadDoneAtLocked and loadReadyHoldersLocked in the same defect fix
- Pros: Stores only compact parsed structs instead of multi-megabyte log text while producing byte-for-byte identical WithdrawnStub slices; avoids touching unrelated history scans (smallest change)
- Cons: loadDoneAtLocked (0.85s quiet) and loadReadyHoldersLocked (0.15s quiet) remain synchronous on mainSHA advance, though Stats() becomes lock-free via atomic.Pointer[Snapshot]
- Ref: none
