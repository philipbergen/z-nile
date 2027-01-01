# Idea review 001

## Findings

- F1: Not a ticket: a first incident is a lesson (zz-rules, Findings) — this is a z-nile issue, and `## Problem` neither quotes a user ask nor cites two incidents (it only states that gzip and weak ETags are currently absent).
- F2: "All six endpoints respond in under 100 ms on cache hits" is not cleanly falsifiable without specifying dataset size, concurrency, and host environment, and introduces a wall-clock latency target not motivated by `## Problem` (while zero per-request encoding/compression on cache hits is already stated).

## Verdict

revise
