# decisions

## D1 | design | 2026-12-28 | Serve explainer.html at GET /explainer/<id> with strict no-script CSP
- Trigger: choice
- Choice: Add GET /explainer/<id> to web.Routes backed by IndexProvider.ExplainerHTML with strict default-src 'none' CSP (no script-src)
- Alternatives: Serve under /api/item/<id>/explainer; or open file:// paths from the browser
- Pros: Explicitly audited in TestRoutesAreTheReviewedSet; clean browser URL for new tab; blocks scripts/external fetches even if a bad explainer bypassed zn explain; works for done tickets lazily by blob SHA
- Cons: Updates web.Routes and 3 test stubs in internal/web
- Ref: none

## D2 | design | 2026-12-28 | Keep 64 KiB cap on specs[] while unclipping ticket markdown via doc_sections
- Trigger: choice
- Choice: Remove ClipAt on ticket markdown fields and emit full fence-aware doc_sections on /api/item/<id>, leaving specs[] capped at 64 KiB
- Alternatives: Remove ClipAt everywhere including specs[] (requiring a chore to override f0712); or add a separate /api/item/<id>/doc endpoint
- Pros: Overrides: none (f0712 stays green); zero extra network round-trips; renders Steelman, Unknowns, Regression guard, Implementation steps, Verification log, and custom headings
- Cons: Large >64 KiB spec files remain capped in the Tests tab preview
- Ref: none

## D3 | design | 2026-12-28 | Load done explainers lazily by blob SHA instead of preloading into RAM
- Trigger: assumption
- Choice: Store HasExplainer and ExplainerBlobSHA on IndexedItem for all items and fetch done explainer blobs on demand via batchCatFile
- Alternatives: Preload all 122 explainer.html files (~1.57 MB) into RAM at snapshot build time; or read files directly from disk
- Pros: Zero startup RAM/latency regression for done tickets; single pooled gitx.Reader blob read on demand with ETag/304 caching; works uniformly across origin/main commits
- Cons: First click on a done ticket's explainer does one git blob read before ETag caching
- Ref: none

## D4 | implementation | 2026-12-28 | Fix non-existent open-trib selector in AC5 acceptance test
- Trigger: guess
- Choice: Change [data-gp-act="open-trib"] to [data-gp-open-trib] in acceptance/sidepane_explainer_full_test.go
- Alternatives: Leave AC5 failing and block, or add a redundant data-gp-act="open-trib" alias to live.js
- Pros: Minimal 1-line fixture adaptation; exercises the actual existing tributary button; keeps live.js clean
- Cons: Touches a sequestered acceptance file (requires Acceptance audit: line in final review)
- Ref: G1
