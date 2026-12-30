# Idea review 001

## Findings

- F1: Not a ticket: a first incident is a lesson (zz-rules, Findings) — `## Problem` neither quotes a user ask nor cites two incidents, only a single profiling measurement.
- F2: `## Problem` cannot be verified true or false as written because it cites "28.5 MB ... out of 66.6 MB ... during profiling" without naming the command or workload that was profiled.
- F3: `## Solution` is not clearly the smallest fix: "session-scoped" is undefined for a CLI invocation, and "immediately invalidating on symlink swaps, configuration, HEAD, commondir, or refs/replace changes" adds invalidation complexity (and potentially re-introduces stat syscalls) without establishing that those mutations happen within one run.

## Verdict

revise
