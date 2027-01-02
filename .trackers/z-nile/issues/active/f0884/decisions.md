# decisions

## D1 | design | 2027-01-01 | Versioned binary envelope with SHA-256 and gob
- Trigger: choice
- Choice: Use a 56-byte big-endian binary header (magic, schema version, flags, payload length, SHA-256) wrapping an encoding/gob payload at <liveDir>/trackerindex-snapshot.v1.bin
- Alternatives: Plain JSON file; gzipped JSON file
- Pros: Preserves json:'-' fields (TributaryDef.Dropped, decisions.Entry.Line), verifies integrity before decoding, and round-trips 900 items + 2.5 MB explainers in ~77 ms (E1) with stdlib only
- Cons: Not human-readable plain text
- Ref: none

## D2 | design | 2027-01-01 | Hydrate snapPtr only with invalidated=true
- Trigger: choice
- Choice: Store the disk-hydrated Snapshot in idx.snapPtr only, keep idx.snap nil, and set idx.invalidated=true
- Alternatives: Populate both idx.snap and idx.snapPtr from disk
- Pros: Guarantees cold restarts serve hydrated data as X-Zn-Index-State: stale in <100 ms while forcing the first Get(ctx) to run a clean authoritative fullRebuildLocked that repopulates all auxiliary caches without crash leftovers
- Cons: First background refresh after restart runs a full rebuild instead of an overlay-only pass (off the request path)
- Ref: none

## D3 | design | 2027-01-01 | Persist off-request in runBackgroundRebuild plus Close flush
- Trigger: choice
- Choice: Write the disk snapshot atomically (temp file, fsync, rename) in runBackgroundRebuild outside idx.mu and flush any unpersisted non-hydrated snapshot in Index.Close
- Alternatives: Write synchronously inside Get(ctx); write only in Index.Close
- Pros: Zero disk write/fsync latency on synchronous CLI RPCs or HTTP GETs, crash-safe on every background rebuild, and clean-shutdown safe after synchronous Get(ctx)
- Cons: A SIGKILL after a synchronous-only Get(ctx) before any background rebuild misses that delta until next restart
- Ref: none

## D4 | design | 2027-01-01 | Non-blocking TriggerWarmRefresh in znlive serve startup
- Trigger: choice
- Choice: Replace the blocking 10-second idx.Get(warmCtx) pre-warm in livecmd/serve.go with idx.TriggerWarmRefresh()
- Alternatives: Keep synchronous idx.Get(warmCtx) before opening HTTP listener
- Pros: Opens Unix socket and HTTP server immediately on cold restart so hydrated snapshots serve in <100 ms while coalescing the startup refresh with incoming GETs; CLI RPCs still block in Get(ctx) for strong consistency
- Cons: First boot with no valid disk snapshot serves X-Zn-Index-State: absent until the concurrent background rebuild finishes
- Ref: none
