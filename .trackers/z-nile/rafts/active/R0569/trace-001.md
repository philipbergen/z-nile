# Trace: R0569

Commit: 39024e28c44e2e8fc160b3a58c561c90bb0c6cfb

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0745:P1: God View has no vertical time axis, no tributary deadline, no ticket or tributary assignee, no tributary POC, no filters for assignee, POC, who did the work, waiting on approval, or risk tier, and no Approval Walkthrough, so a reviewer cannot see when tributaries run or who owns them. | .trackers/z-nile/issues/active/f0745/f0745.md:37 | .trackers/z-nile/issues/active/f0745/check.sh:91 | z-nile/app/live.js:1691 |
| f0745:S1: God View gains a vertical time axis showing tributaries as completed, active, or upcoming, with deadline drift and urgency cues, drill-down from each tributary into its rafts and tickets, fast filters for waiting on approval, risk tier, assignee, tributary POC, and who did the work, one or several assignees per ticket and per tributary, one designated POC per tributary, and an Approval Walkthrough panel inside God View that steps through f0744 decision records with a one-click link from each step to the full design and diff. | .trackers/z-nile/issues/active/f0745/f0745.md:57 | .trackers/z-nile/issues/active/f0745/check.sh:91 | z-nile/app/live.js:1691 |
| f0745:AC1: Grand Plan renders the 6-band vertical time axis (Running -> Blocked -> Blocking -> Ready -> Most Recent -> Done) with per-card deadline drift and urgency cues and neutral badges on completed tributaries | .trackers/z-nile/issues/active/f0745/f0745.md:99 | .trackers/z-nile/issues/active/f0745/check.sh:91 | z-nile/app/live.js:1691 |
| f0745:AC2: Tributary cards and unit nodes display POC, assignees, and worked-by handles, and all five fast filters (waiting on approval, risk tier, assignee, POC, worked by) compose deterministically and reset cleanly | .trackers/z-nile/issues/active/f0745/f0745.md:129 | .trackers/z-nile/issues/active/f0745/check.sh:93 | z-nile/app/live.js:2127 |
| f0745:AC3: Approval Walkthrough mode inside God View sidepane steps through f0744 decision records (including raft members, sentinel, and parse errors) with one-click links to full design and diff and Back-to-walkthrough navigation, without adding a 6th sidepane tab or second view | .trackers/z-nile/issues/active/f0745/f0745.md:145 | .trackers/z-nile/issues/active/f0745/check.sh:95 | z-nile/app/live.js:1741 |
| f0745:AC4: trackerindex and web/units.go expose and sanitize worked_by and decisions metadata (using internal/decisions.Parse, omitempty, fail-closed errors) without adding new HTTP routes | .trackers/z-nile/issues/active/f0745/f0745.md:59 | .trackers/z-nile/issues/active/f0745/check.sh:97 | z-nile/go/internal/trackerindex/index.go:810 |
| f0745:AC5: Gold-e light/dark theme tokens, zero purple, zero literal colors, zero DOM measurement, zero browser storage, Go hygiene checks, and existing app/trackerindex/web suites pass | .trackers/z-nile/issues/active/f0745/f0745.md:182 | .trackers/z-nile/issues/active/f0745/check.sh:99 | z-nile/app/index.html:376 |

## Source files

| file | claims |
|---|---|
| z-nile/app/index.html | f0745:P1, f0745:S1, f0745:AC1, f0745:AC2, f0745:AC3, f0745:AC5 |
| z-nile/app/live.js | f0745:P1, f0745:S1, f0745:AC1, f0745:AC2, f0745:AC3, f0745:AC5 |
| z-nile/go/internal/trackerindex/index.go | f0745:P1, f0745:S1, f0745:AC4, f0745:AC5 |
| z-nile/go/internal/trackerindex/itemview.go | f0745:P1, f0745:S1, f0745:AC3, f0745:AC4, f0745:AC5 |
| z-nile/go/internal/trackerindex/trackerindex_test.go | f0745:AC4, f0745:AC5 |
| z-nile/go/internal/trackerindex/types.go | f0745:AC4, f0745:AC5 |
| z-nile/go/internal/trackerindex/webviews.go | f0745:P1, f0745:S1, f0745:AC2, f0745:AC4, f0745:AC5 |
| z-nile/go/internal/web/units.go | f0745:AC4, f0745:AC5 |
| z-nile/go/internal/web/units_test.go | f0745:AC4, f0745:AC5 |
| z-nile/tests/tooling/app-live.node.js | f0745:AC1, f0745:AC2, f0745:AC3, f0745:AC5 |
