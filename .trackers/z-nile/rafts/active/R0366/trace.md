# Trace: R0366

Commit: b8ada5b650aa9cb4c217a4a89cdd979e7b12df3c

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0703:P1: Cluster same-level tickets inside compact boxes per tributary using a graph layout engine across past, current, blocking, blocked, and future tiers |  |  |  |
| f0703:AC1: `R.god.TIERS` equals `["past", "current", "blocking", "blocked", "future"]`, and `R.god.classifyTier` assigns every non-terminal unit to exactly one tier using strict precedence `past` > `blocked` (unmet effective dependency or waiting on approval, including raft member approval) > `blocking` (unlanded, unblocked, and waited on by an unlanded top-level unit) > `current` (active/in-flight) > `future` (backlog/planned), returning `null` for closed/retired/withdrawn units. |  |  |  |
| f0703:AC2: Every tributary column keeps fixed width `288` px (`NODE_W = 240`, `COL_PAD = 16`, `BOX_PAD = 8`) regardless of how many tickets share a `(tributary, tier, depth)` cell, and `unlandedDepCount` is computed over all unlanded top-level units so filtering out a downstream unit never demotes an upstream `blocking` unit. |  |  |  |
| f0703:AC3: Shared tier bands render top-to-bottom (`past` < `current` < `blocking` < `blocked` < `future`) with matching `data-band` and `data-tier`, same `(tier, depth)` rows share identical `top` `y` across tributaries, and every acyclic edge carries `data-from-tier`/`data-to-tier` and flows strictly downward (`y2 > y1`) with cycle back-edges flagged `data-cycle-back="true"`. |  |  |  |
| f0703:AC4: Within each tributary and tier, all tickets sharing the same dependency depth stack vertically (`NODE_H + STACK_GAP = 112` px step, identical `data-x`) inside exactly one compact `.gv-depth-box` (`data-depth-box="<trib>:<tier>:<depth>"`, `data-box-trib`, `data-box-tier`, `data-box-depth`, `data-box-count`) with zero nested interactive elements and zero DOM measurement calls in `live.js`. |  |  |  |
| f0703:AC5: Existing 4-state filters (`done`, `active`, `blocked`, `future`), `data-node-state`/`data-from-state`/`data-to-state`, `[data-parallel-count]` (excluding active nodes with an acyclic visible active dependency), empty filter state (`.gv-empty` with zero columns/bands/boxes), theme-only CSS tokens (no literal colors, purple names, or opacity/filter dimming), and stacking order `gv-band <= gv-depth-box < gv-edges < gv-node < gv-col-h` (`gv-cols`/`gv-col` at `z-index: 0`) remain valid. |  |  |  |
| f0703:AC6: `app-surfaces.node.js`, updated `app-live.node.js`, `app-links.node.js`, `app-md.node.js`, `f0630/colours.test.mjs`, and non-overridden `f0630/godview.test.mjs` criteria (AC1–AC4, AC6–AC10, AC12) all pass. |  |  |  |
| f0703:AC7: none |  |  |  |
| f0703:AC8: none |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/app/index.html |  |
| z-nile/app/live.js |  |
| z-nile/tests/tooling/app-live.node.js |  |
