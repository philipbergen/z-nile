# decisions

## D1 | design | 2026-12-31 | Implement BM25 ranker in pure Go inside internal/cmd/lessons
- Trigger: choice
- Choice: Add pure stdlib Go bm25.go inside z-nile/go/internal/cmd/lessons and reuse docs already read by resolveForTarget
- Alternatives: Separate internal/bm25 package, or external search/embedding tool
- Pros: Zero extra file reads or packages, aligns with taste.md Go-only tooling rule, <1 ms offline execution
- Cons: BM25 helpers live in cmd/lessons package rather than a reusable top-level internal package until a second caller exists
- Ref: G1, G2

## D2 | design | 2026-12-31 | Standard Okapi BM25 parameters (k1=1.5, b=0.75) and --limit 0 core-only semantics
- Trigger: guess
- Choice: k1=1.5, b=0.75 over lowercase >=2-char alphanumeric tokens with ASCII stopwords stripped, ties by ascending ID, --limit 0 returns core only
- Alternatives: Configurable k1/b flags, or rejecting --limit 0
- Pros: Zero tuning knobs, deterministic tie-breaking, --limit 0 cleanly tests core-only behavior
- Cons: Callers cannot tune k1/b via CLI flags
- Ref: G2
