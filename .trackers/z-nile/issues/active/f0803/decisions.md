# decisions

## D1 | design | 2026-12-27 | Pure consent format in trackerfmt
- Trigger: choice
- Choice: Place model-consent.md parsing/rendering/append-only validation and deduplicated substitution-guess formatting in internal/trackerfmt/modelconsent.go
- Alternatives: Keep in guardutil and duplicate in trackerstate/publish; create internal/modelconsent
- Pros: Single reader per zz-arch Rule 5, zero import cycles, re-exported by guardutil
- Cons: Slightly expands trackerfmt beyond item files
- Ref: none

## D2 | design | 2026-12-27 | Single gate in resolveAtConsent
- Trigger: choice
- Choice: Block !SessionReadCLIs from ultra and final-review and forbid final-review substitution in resolveAtConsent, with FallbackSpecsAt passing nil consent
- Alternatives: Gate only in zn model or dispatch; allow consent in FallbackSpecsAt
- Pros: Unbypassable across model, --can, work, dispatch, modelguard, and preserves f0612 no-downgrade fallback
- Cons: Blocks kimi from final-review even if a caller only wanted heavy
- Ref: none

## D3 | design | 2026-12-27 | Interactive prompt vs headless exit 1 in work next
- Trigger: choice
- Choice: Interactive TTY zn work next prints missing tier, stand-in, and ./zn model --consent <cli>; headless/non-TTY exits 1 reporting the gap
- Alternatives: Always exit 0 wait; prompt on /dev/tty inside work next
- Pros: Satisfies Solution bullet 4 without bypassing human-terminal consent guards
- Cons: Non-TTY scripts calling work next must handle exit 1 on CLI gaps
- Ref: none

## D4 | implementation | 2026-12-27 | Fixture agy transcript for AC2
- Trigger: guess
- Choice: Pass a temp PLANNER_RESPONSE transcript for gemini-4-neon-medium to the four --cli agy calls in acceptance/consent_test.go AC2
- Alternatives: Relax SessionModel when consent exists; skip AC2
- Pros: Keeps f0459 fail-closed multi-model transcript verification intact with all AC2 invariants unchanged
- Cons: Modifies an existing acceptance fixture file (audited by final review)
- Ref: G1

## D5 | implementation | 2026-12-27 | Propagate CLIGap on named wait and explicit --cli under ZN_DISPATCH
- Trigger: choice
- Choice: Attach CLIGap/Gaps when second pass returns wait matching lacking[u], and evaluate capability when --cli is explicitly passed under ZN_DISPATCH=1
- Alternatives: Always ignore capability under ZN_DISPATCH; only attach CLIGap on Action==none
- Pros: Headless work next --cli grok and named-issue interactive prompts both report gaps accurately without altering unflagged dispatch calls
- Cons: Small extra state (worker.explicitCLI) and match loop in Decide
- Ref: none
