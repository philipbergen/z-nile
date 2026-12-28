# decisions

## D1 | design | 2026-12-27 | Align f0212 to Option 1 shared place layout
- Trigger: choice
- Choice: Place ArenaSession under ServerStorage.Games.snake, ArenaHud under ReplicatedStorage.Games.snake, shared Arena Logic under ReplicatedStorage.Snake.Logic.Arena, look up ReplicatedStorage.Snake.Remotes inside start() with zero load-time side effects, route mode == 'arena' from server/init.luau via @self/ArenaSession, and mount ArenaHud lazily in client/init.luau only when snap.t3 ~= nil
- Alternatives: Option A: keep pre-f0550 ServerScriptService.Server and StarterPlayerScripts.Client paths; Option B: mount ArenaHud unconditionally inside client/init.luau
- Pros: Matches the owner's W1 rework ruling, f0213's approved layout, and f0215 G9; leaves f0213's solo client stub and HudView untouched
- Cons: Requires updating f0212's adapters.spec.luau to load from ServerStorage.Games.snake and ReplicatedStorage.Games.snake
- Ref: G9

## D2 | design | 2026-12-27 | Defer override chore for f0213 mode = 'arena' throw assertion
- Trigger: assumption
- Choice: Document the future override requirement in Regression guard and leave f0213's approved prep untouched; once f0213 lands in done/, narrow its mode = 'arena' .toThrow() assertion in a chore before executing f0212's server/init.luau routing
- Alternatives: Option A: reopen and re-approve f0213 now; Option B: keep server/init.luau throwing on mode == 'arena' in f0212
- Pros: Preserves f0213's existing human approval and avoids a chore targeting a non-existent promoted spec
- Cons: Requires a small narrowing chore immediately after f0213 lands and before f0212 updates server/init.luau
- Ref: G10
