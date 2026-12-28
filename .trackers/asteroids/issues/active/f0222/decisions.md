# decisions

## D1 | design | 2026-12-27 | W1 revive resume, optional outcome snapshot, and open stub loaders
- Trigger: choice
- Choice: Align CockpitSession (clear doneSent/pairDoneSent when phase ~= 'gameover'), CockpitSnapshot (optional ship.revives and 9-field outcome), View.luau (suppress GAME OVER when snap.outcome ~= nil), and acceptance/{server,client}.spec.luau (open @self/ and Logic/ fallbacks with anchored suffix matching and sandboxed env) with f0223
- Alternatives: Keep f0222 frozen and defer revive resume/stub fixes into f0223; or widen f0222 to directly import f0223's Outcome module
- Pros: Matches f0218 and f0223's approved W1 contract with zero coupling from f0222 to f0223, prevents OfferView/ReturnView substring collisions in client.spec, and avoids downstream f0223 rework
- Cons: Requires a fresh design review round (design-review-004) on the reworked f0222 contract
- Ref: none

## D2 | implementation | 2026-12-28 | Store Config.COLORS as RGB triples
- Trigger: choice
- Choice: Keep asteroids/src/shared/Config.luau engine-free with {r, g, b} triples and convert via rgb() in View.luau
- Alternatives: Keep Color3.fromRGB in Config.luau and hardcode BACK_SECONDS in server/init.luau
- Pros: Server adapters can require Config.luau under Lune without Color3 stubs; single source of truth for BACK_SECONDS and tuning
- Cons: View.luau calls a tiny rgb() helper for Config.COLORS
- Ref: none
