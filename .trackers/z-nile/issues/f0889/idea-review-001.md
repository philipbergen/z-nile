# Idea review 001

## Findings

- F1: `## Non-goals` are not real scope fences: all three bullets only restate the safety invariants already required by `## Solution` ("Existing path-overlap exclusion, approval gates, and model guards remain intact across both lanes") instead of fencing off adjacent scope (such as dynamic load-based throttling, changing `zn dispatch` internals, or adding more than two lanes).
- F2: `## Solution` bullet 1 leaves `code` / general raft dispatch tasks unclassified between the AI/network lane (`idea`, `design`, `zz-review`, `raft-review`) and the local CPU/test lane (`code finish`, `done`, local gates), so a reader cannot verify which lane those tasks belong to.
- F3: `## Solution` bullet 4 ("preserving `--concurrency` as a backwards-compatible fallback") is not falsifiable as written because it does not state what `--concurrency` governs when passed (for example, total tasks across both lanes, both lane caps, or only omitted lane flags).

## Verdict

revise
