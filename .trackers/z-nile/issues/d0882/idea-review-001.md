# Idea review 001

## Findings

- F1: Solution bullet 2 ("can receive a follow-up design review to verify the fix" when the latest refute "passes required checks") is not falsifiable and risks nullifying the round cap: it does not state whether the cap allows a single bounded verification round or unbounded follow-up rounds if the follow-up review returns `Verdict: changes`, nor does it name which specific checks constitute "required checks".
- F2: Problem bullet 2 and Solution bullet 1 rely on an undefined "staging" location ("exists only in staging and not yet on the main ref") and do not state what prevents an agent from self-resetting its own design-review round counter with unmerged edits, since `d0855` intentionally anchors reopen epochs on `mainRef`.
- F3: Solution bullet 4 ("Every affected ticket (c0250, c0251, c0083, and c0691) reaches prepared only after...") is ambiguous between a general tooling invariant and a scope commitment to drive those four live tickets to `prepared`; if it is the latter, it exceeds the smallest solution for a `z-nile` guard fix.
- F4: Escalate `approval:` to `pre-code`: this change modifies `z-nile`'s own design-review round-cap and reopen-epoch guards, where overly permissive cap extensions or unauthenticated staging resets could weaken review-gate enforcement, so it should not default to `auto`.

## Verdict

revise
