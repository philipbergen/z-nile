# decisions

## D1 | design | 2026-12-31 | Test helper for Arcade Rng streams
- Trigger: choice
- Choice: Add pickman/tests/lib/rng.luau exporting Pickman's three arcade stream builders while keeping local stub draws in tests/unit/
- Alternatives: Inline Rng.draw(Rng.new(seed, stream)) in every spec; add a shared Pickman src/shared helper
- Pros: Eliminates duplicated stream magic numbers across ~80 specs while respecting tests/meta/tiers.luau unit-spec rules
- Cons: Adds one small test helper file under pickman/tests/lib/
- Ref: none

## D2 | design | 2026-12-31 | Explicit steerFold parameter on Touch.track
- Trigger: choice
- Choice: Pass steerFold as a required 4th parameter to Touch.track and map Dir to Movement.Intent via Pad.intent
- Alternatives: Embed steerFold inside Touch.Context; duplicate Pad.steer inside Touch
- Pros: Makes the dependency explicit at every call site, keeps Touch.Context pure layout geometry, and preserves zero math duplication
- Cons: Updates Touch.track call sites in Touch specs
- Ref: none
