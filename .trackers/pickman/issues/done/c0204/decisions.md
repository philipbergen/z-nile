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

## D3 | implementation | 2026-12-31 | Serve Arcade Rng in three missed Sessions stub-loader specs
- Trigger: guess
- Choice: Update f0025/sessions.spec.luau, f0145/runs.spec.luau, and f0186/submit.spec.luau to serve @game/ReplicatedStorage/Arcade/Logic/Rng in their inline Sessions.luau stub loaders, keep f0025's exact-requires assertion strict over Maze, Session, and Arcade/Logic/Rng, refresh c0198/c0649/c0650/c0737 digests, and add the three specs to Overrides
- Alternatives: Keep numeric seed fallback or avoid requiring Arcade/Logic/Rng in Sessions.luau; stop and wait for human input before editing the three missed specs
- Pros: Preserves AC1, AC3, and the owner ruling (Q2 Option A) with minimal fixture edits and no weakened gameplay invariants
- Cons: Widens Overrides by three promoted specs missed during prep and records build guess G1 for human review
- Ref: G1
