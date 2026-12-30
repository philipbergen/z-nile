# decisions

## D1 | idea | 2026-12-30 | Depend on c0858 before designing c0866
- Trigger: choice
- Choice: Set depends_on: [c0858] so c0866 designs against R0598's merged snapshot/cache baseline
- Alternatives: Design c0866 in parallel against pre-c0858 main
- Pros: Exact baseline matches pprof numbers from R0598 final-review-001 F2; avoids merge conflicts in board/collect.go and gitx
- Cons: Waits for R0598 to land before c0866 prep starts
- Ref: none

## D2 | design | 2026-12-30 | Stream provenance frontmatter instead of buffering full historical doc blobs
- Trigger: choice
- Choice: Add guardutil.StreamBlobs and who.FrontOfBytes and parse status/raft frontmatter in boardprov.go while discarding doc bodies immediately
- Alternatives: Raise GOGC or keep BatchBlobs map[string]string and only optimize JSON encoding
- Pros: Directly eliminates the +355.3 MB live HeapAlloc spike measured in board.readProvenance without changing ProvEntry output
- Cons: Adds two small additive helper functions (StreamBlobs and FrontOfBytes)
- Ref: none

## D3 | design | 2026-12-30 | Replace reflection string-join EncodeJSON with single-buffer EncodeJSONTo and RenderBytes
- Trigger: choice
- Choice: Stream JSON directly into a bytes.Buffer using a sync.Map-cached sorted struct field table, keeping EncodeJSON as a wrapper
- Alternatives: Switch to encoding/json (cannot preserve empty-struct/map as [] and custom < escaping verbatim) or keep current encode.go
- Pros: Cuts EncodeJSON allocations from 538.65 MB to ~35 MB while preserving byte-for-byte identical output
- Cons: Slightly more reflection metadata setup code once per type
- Ref: none

## D4 | design | 2026-12-30 | Scope approve.reader git reads to subtrees and memoize revShort and CollectAcceptanceSummary
- Trigger: choice
- Choice: Read blobs directly in reader.text, add OID-cached listSubtree for active rafts/issues, memoize rev-parse --short, cache CollectAcceptanceSummary per (repoRoot, tipRef, issueID), and pass readyRecs to loadUnit
- Alternatives: Leave approve.reader full-tree ls-tree walks and edit gitx.Reader.Walk internals
- Pros: Subtree ls-tree is 160x faster (0.01s vs 1.60s) on the real corpus with zero changes to gitx/reader.go
- Cons: Adds small per-reader caches that live only for one refresh call
- Ref: none

## D5 | design | 2026-12-30 | Short-circuit lessons.LoadRuled when no lesson carries tag ruled
- Trigger: choice
- Choice: Load skill lesson files first in lessons.LoadRuled and return without scanning .trackers/ when zero lessons carry tag ruled
- Alternatives: Skip RuledLessons inside approve.RefreshAll (would change brief.md behavior when ruled lessons exist)
- Pros: Eliminates 5.02s and 121.99 MB scan on repos without ruled lessons while preserving exact brief.md behavior when ruled lessons exist
- Cons: Repos with ruled lessons still fall back to full lessons.Load(root)
- Ref: none
