# decisions

## D1 | design | 2026-12-27 | Mount Approval Walkthrough as sidepane view mode
- Trigger: choice
- Choice: Render Approval Walkthrough inside .gv-sidepane with data-sp-view=walkthrough instead of adding a 6th tab or separate route.
- Alternatives: Add a 6th [data-gv-sp-tab] tab button; add a separate /walkthrough route beside God View.
- Pros: Preserves f0712 AC5 exact 5-tab assertion with zero extra override chores and honors single God View rule in taste.md.
- Cons: Entry is a toolbar/card/sidebar button rather than a persistent tab inside item view.
- Ref: none

## D2 | design | 2026-12-27 | Separate Most Recent from Done using a 7-day UTC window
- Trigger: assumption
- Choice: All-done tributaries with lastRun within 7 days of now appear in Most Recent; older or undated all-done tributaries appear below the green Done divider, while open unblocked non-active tributaries appear in Ready.
- Alternatives: Put all completed tributaries directly under Done and keep Ready empty; use a 30-day window.
- Pros: Gives every one of the 6 owner-ruled bands a clear, deterministic, mutually exclusive meaning.
- Cons: The 7-day cutoff is a convention recorded for owner review at approval.
- Ref: none

## D3 | design | 2026-12-27 | Reuse internal/decisions.Parse and existing endpoints for walkthrough and worked_by
- Trigger: choice
- Choice: Expose worked_by, decisions_count, decisions_none, and decisions via omitempty fields on existing /api/units and /api/item/<id> endpoints using internal/decisions.Parse.
- Alternatives: Add dedicated /api/decisions and /api/who HTTP routes; parse decisions.md in browser JS.
- Pros: One reader per format (zz-arch rule 5), zero new HTTP routes, zero extra initial fetches, and byte-identical JSON when absent.
- Cons: Adds small omitempty structs to trackerindex and web/units.go.
- Ref: none

## D4 | design | 2026-12-27 | Record unruled cutoff, urgency, and worked_by conventions as guesses
- Trigger: guess
- Choice: Expose the 7-day Most Recent cutoff, 0-3/4-7 day deadline urgency thresholds, and approved-excluding worked_by provenance rule in guesses.md for owner approval.
- Alternatives: Keep the conventions only in decisions.md; hard-code them without owner visibility.
- Pros: zn approve walks guesses.md so the owner reviews and rules on every unruled convention before execution.
- Cons: Adds three reviewable guess entries on the ticket.
- Ref: G1, G2, G3
