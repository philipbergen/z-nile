# decisions

## D1 | design | 2026-12-27 | Keep tributary filter link and add Details button plus card-header click for drill-down
- Trigger: choice
- Choice: Keep a[href="#/tributary/<trib>"] toggling the tributary filter (preserving f0630 AC7 and app-links.node.js), and open the right-sidebar drill-down via a sibling Details button [data-gp-open-trib] and card/header clicks outside links and buttons.
- Alternatives: Override f0630/godview.test.mjs AC7 with a blocking chore ticket so a[href="#/tributary/..."] opens the sidebar; add a second right-hand aside beside .gv-sidepane.
- Pros: Zero promoted spec overrides (Overrides: none), preserves inline filter links, accessible keyboard trigger, no nested interactive elements, and keeps one unified .gv-sidepane per taste.md.
- Cons: Clicking the tributary name link text filters instead of opening the sidebar; users click Details or the card header around the link to inspect.
- Ref: none

## D2 | design | 2026-12-27 | Reuse .gv-sidepane and /api/item/<id> with optional raft theme field
- Trigger: choice
- Choice: Extend .gv-sidepane with data-sp-view=trib|item and add optional theme (json:"theme,omitempty") to trackerindex.ItemJSON using a shared extractSection helper.
- Alternatives: Embed full ticket/raft markdown in initial /api/units payload; build a separate Grand Plan detail drawer.
- Pros: Follows Steelman premise and taste.md (one god view, fast initial load), serves real raft ## Theme prose via existing /api/item/<id>, and leaves /api/units, /api/themes, and z-nile/go/internal/web/ unchanged.
- Cons: Adds a small additive Go change in z-nile/go/internal/trackerindex/itemview.go and a unit test in parity_test.go.
- Ref: none

## D3 | design | 2026-12-27 | Preserve originTrib and originScroll across multi-hop sidebar navigation
- Trigger: choice
- Choice: Save originTrib and spEl.scrollTop only when leaving trib view for item view, keep both through multi-hop item/raft/dep links and async /api/item repaints, restore scrollTop on Back, and clear on Close, Escape, or direct river/outbox clicks.
- Alternatives: Push a full navigation stack for every hop; reset originTrib on every item click.
- Pros: Matches captured contract (Back at top restores tributary list and previous scroll position) cleanly even after drilling trib -> raft -> ticket -> dep, with minimal state and zero stale Back buttons.
- Cons: Back jumps directly to the originating tributary rather than stepping backward through intermediate items.
- Ref: none

## D4 | implementation | 2026-12-27 | Suppress self-ID autolinking in mdMake
- Trigger: choice
- Choice: Add optional opt.selfId in mdMake so an item's own ID stays plain text inside its Theme, Problem, and Solution prose
- Alternatives: Remove mdOpt from Theme/Problem/Solution; edit sequestered sidebar_detail_test.go
- Pros: Preserves f0630 cross-link and md-miss behavior, avoids useless self-links, and keeps H.textOf contiguous for TestAC2
- Cons: One small optional field on mdMake options
- Ref: none
