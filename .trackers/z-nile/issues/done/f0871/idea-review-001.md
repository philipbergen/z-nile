# Idea review 001

## Findings

- F1: Not a ticket: a first incident is a lesson (zz-rules, Findings) — this is a `z-nile` (`znlive`) issue whose `## Problem` neither quotes a user ask nor cites two incidents.
- F2: Solution bullet 3 introduces an `absent` state, which conflicts with Solution bullets 1 and 4: bullet 1 requires returning "the last published snapshot" and bullet 4 requires HTTP 200 or 304 with `X-Zn-Index-State: stale` whenever a background rebuild is in progress, leaving behavior during a cold-start rebuild (when no snapshot has been published yet) contradictory and not clearly falsifiable.

## Verdict

revise
