# decisions

## D1 | design | 2026-12-27 | Option 1 shared game place alignment (W1 rework)
- Trigger: choice
- Choice: Align f0223 with f0550 and f0222 shared game place layout: ReplicatedStorage.Asteroids.Logic.Outcome, ReplicatedStorage.Asteroids.Remotes, ServerStorage.Games.asteroids, ReplicatedStorage.Games.asteroids, zero load-time side effects, admission gating (admitted/onAdmit), additive Receipts.start (c0569), and priorities 2400/2600
- Alternatives: Keep pre-f0550 standalone paths (ReplicatedStorage.Remotes, ServerScriptService.Server, StarterPlayerScripts.Client); move post-run modules into arcade/
- Pros: Matches W1 owner ruling, f0222, pickman (f0568), snake (f0215), and invaders (f0219); zero changes to arcade/ or portal/games.project.json; prevents CockpitInput priority tie at 2000
- Cons: Waits for f0222 to land first; keeps small per-game adapters instead of one shared arcade post-run module
- Ref: none
