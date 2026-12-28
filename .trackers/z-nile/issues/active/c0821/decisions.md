# decisions

## D1 | design | 2026-12-28 | Accept both 5-band and 6-band orders during transition (Q1 Option A)
- Trigger: choice
- Choice: Keep the 5-band contract verbatim when ready is absent and accept the 6-band order when ready is present
- Alternatives: Option B: invariants only (drop band ordering in f0755); Option C: require 6-band-only and move c0821 after f0745
- Pros: Keeps main and done/f0755/check.sh green while preserving every f0755 invariant; matches c0780 precedent; f0745 pins 6-band-only
- Cons: During the transition window before f0745 lands, f0755 AC1 allows either of the two specific orders
- Ref: none

## D2 | design | 2026-12-28 | Check rendered 6-band sequence without locking f0745 internals (Q2 Option B)
- Trigger: choice
- Choice: Detect 6-band mode via data-gp-section=ready using h.doc.querySelector and verify strictly increasing rendered band order without asserting R.god.PLACEMENTS
- Alternatives: Option A: lock R.god.PLACEMENTS = [running, blocked, blocking, ready, recent]; Option C: pause c0821 until f0745 finishes design
- Pros: Avoids coupling c0821 to f0745 internal array names and handles omitted empty sections (e.g. blocking) plus 7-day recent/done split cleanly
- Cons: Does not pin f0745's internal R.god.PLACEMENTS constant inside f0755's test (f0745 pins that itself)
- Ref: none
