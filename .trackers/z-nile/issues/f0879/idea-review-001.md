# Idea review 001

## Findings

- F1: not a ticket: a first incident is a lesson (zz-rules, Findings) — this is a `z-nile` tooling issue, and `## Problem` neither quotes a user ask nor cites two incidents.
- F2: The offending-ticket link rule in `## Solution` ("links to `#/inbox` when that ticket is waiting in the inbox queue (f0873), and to `#/ticket/<id>` otherwise") duplicates and conflicts with `f0875`, whose bottleneck analyzer already returns each offending ticket's target route (`#/inbox` for `HumanWait` and item detail otherwise), adding unnecessary coupling to `f0873` instead of rendering the routes `f0875` produces.
- F3: `## Problem` cites the existing Grand Plan slide-in Stats Pane (`f0446`), but neither `## Solution` nor `## Non-goals` fences whether that slide-in pane is left untouched, redirected, or removed.

## Verdict

revise
