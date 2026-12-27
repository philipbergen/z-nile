# decisions

## D1 | design | 2026-12-27 | Keep exported API signatures and change only PickIndex to return 0
- Trigger: choice
- Choice: Keep PickIndex, TurnOf, TicketTurn, TurnFor, TurnIn, Spec.Entry, Spec.Entries, and the *At wrappers intact, making PickIndex always return 0 so writers and bare aliases pick entry 0 and reviews scan forward from 0 for the first non-author entry.
- Alternatives: Delete rotation.go and remove all *At functions and turn parameters across query, dispatch, idea, model, work, and approve; or add a second parallel strict-order resolver alongside rotation.
- Pros: Minimal blast radius; zero breakage to promoted Go drivers and callers (c0494, c0500, f0505, approve, query); pickEntry already implements first-entry-for-writing and first-non-author-for-reviews once PickIndex returns 0.
- Cons: Leaves turn parameters and PickIndex name in place until f0421 or a later cleanup removes unused turn plumbing.
- Ref: none

## D2 | design | 2026-12-27 | Keep entry=<i>/<n> suffix on zn model output for multi-entry lists
- Trigger: choice
- Choice: Keep model.Line appending entry=<i>/<n> whenever spec.Entries > 1.
- Alternatives: Drop entry=<i>/<n> from model.Line and update model.go, model_test.go, model/rotation_test.go, and c0500/lineup.luau expectedLine.
- Pros: Still visibly reports when a review skips entry 1 to avoid an author; keeps model.go and c0500/lineup.luau expectedLine untouched; stays strictly inside c0801 scope.
- Cons: Writer lines on multi-entry lists carry entry=1/<n> even though the index no longer rotates by ticket.
- Ref: none

## D3 | design | 2026-12-27 | Preserve non-rotation f0661 features and include f0505/ac2_fallback_lists_test.go in Overrides
- Trigger: choice
- Choice: Keep grok multi-family support, GrokModel, Delegated/DelegatingSession, modelguard grok checks, plain-id parsing, tomlx, and setup.RotatingLevels overwrite protection; narrow f0661 rotation specs, c0500/lineup.luau, f0612/model-defaults.spec.luau, and f0505/ac2_fallback_lists_test.go.
- Alternatives: Revert all of f0661 (R0339) wholesale; or narrow only z-nile/tests/acceptance/f0661/ and omit f0505/ac2_fallback_lists_test.go.
- Pros: Honors c0801 Non-goals (no changes outside replacing ticket-index rotation with strict preference order), keeps setup UI from flattening f0421 multi-entry lists, and prevents f0505/ac2_fallback_lists_test.go from breaking.
- Cons: Touches one promoted spec outside f0661 (f0505/ac2_fallback_lists_test.go) plus c0500/lineup.luau and f0612/model-defaults.spec.luau.
- Ref: none
