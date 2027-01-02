# Idea review 001

## Findings

- F1: Not a ticket: a first incident is a lesson (zz-rules, Findings) — this is a z-nile UI issue whose `## Problem` neither quotes a user ask nor cites two incidents.
- F2: The solution is not the smallest that solves one problem: it bundles four separate concerns into a single ticket — a five-view navigation shell (with shortcuts, badges, and auto-pull status), a full client-side performance/sync architecture (local cache, hover/next prefetching, optimistic updates with rollback, targeted live refresh, and large-list rendering), a Grand Plan Actions-drawer layout bug fix, and a visual restyle ("the philip-bergen.com palette with zero purple") that is never mentioned in `## Problem`.
- F3: Several Problem and Solution statements are not cleanly falsifiable as written: "the philip-bergen.com palette" is an undefined external reference; "large lists of completed items" and "perceived latency" lack concrete sizes or measurement criteria; and the `< 16ms` and `< 10ms` latency targets are stricter than the `0.1`-second bar in `## Problem` without specifying the environment or dataset.
- F4: The non-goals are leaky fences: excluding "full Inbox ranking" and "full Stats bottleneck analyzer" leaves ambiguous what partial functionality the "dedicated view panels" must deliver, and requiring a live Outbox badge count while excluding the Outbox PDI backend leaves the data source for that badge undefined.

## Verdict

revise
