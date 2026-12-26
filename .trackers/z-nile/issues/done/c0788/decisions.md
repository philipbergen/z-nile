# decisions

## D1 | design | 2026-12-26 | Export CheckSelfContained with shared helper
- Trigger: choice
- Choice: Export CheckSelfContained(htmlSrc, page string) []string and share checkSelfContainedTags with Check.
- Alternatives: Keep isSelfContainedRef unexported and only add isLocalMockupHref inside Check.
- Pros: Matches the issue Solution wording directly, gives callers and black-box tests a standalone self-containment validator, and avoids duplicating scan rules.
- Cons: Adds one exported symbol and its doc comment to internal/explainer.
- Ref: none

## D2 | design | 2026-12-26 | Commented optional wireframe and mock-frame slots
- Trigger: choice
- Choice: Add CSS styles for .wireframe and .mock-frame in explainer.html plus commented optional slot snippets in #before and #after.
- Alternatives: Render visible placeholder wireframe and mock-frame blocks by default in the template.
- Pros: Preserves f0339's exact two-problem template check and keeps non-UI ticket explainer pages uncluttered while giving UI tickets copy-ready slots.
- Cons: UI ticket authors uncomment the optional snippet instead of editing an already-visible block.
- Ref: none

## D3 | design | 2026-12-26 | Strict decoded checks on local mockup href
- Trigger: assumption
- Choice: Allow case-insensitive mockup/ prefix only on <a href> after checking raw, HTML-entity-decoded, and percent-decoded forms for :, backslash, //, .., control chars, whitespace, empty path before ?/#, and double encoding.
- Alternatives: Check only raw strings.HasPrefix(v, "mockup/") and raw substrings for .., //, and backslash.
- Pros: Blocks entity, percent, double-encoding, whitespace, and parser-confusion bypasses while preserving Check's uppercase page test compatibility.
- Cons: Adds stdlib html and net/url imports and ~30 lines of validation code.
- Ref: none

## D4 | implementation | 2026-12-26 | Preserve #idea class=zn-fill after c0787 restack
- Trigger: choice
- Choice: Keep #idea as class=zn-fill and style section.card, section#idea in CSS
- Alternatives: Edit acceptance/mockup_slots_test.go (breaks hardcoded T1 digest in immutable check.sh); or block with questions.md
- Pros: Preserves c0787 visual styling and keeps both c0787 and c0788 acceptance tests green with zero sequestered edits
- Cons: Minor class attribute difference from c0787 prose description
- Ref: none
