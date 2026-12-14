# Idea review 001

## Findings

- F1: "Each game installs arcade's Receipts" is false in the current code. Only Pickman (`pickman/src/lobby/server/Paid.luau`, `pickman/src/server/Continues.luau`) and the portal (`portal/src/server/Plays.luau`) call `Receipts.start`; Snake, Invaders and Asteroids do not.
- F2: The remotes are not a separate install, because `Receipts.start` creates the `ArcadePaidPlay` folder and `TestPurchase` remote itself and already runs only once. The real defect is that a later caller's handlers are silently dropped, and the Problem should name that and who loses what. "The host installs none" describes the current design, not a harm.
- F3: The Solution is not shown to be the smallest. Having `Receipts.start` add each later caller's handlers (existing handlers already filter by title and kind) would fix the dropped handlers without any host install step or a new rule that games must not install.
- F4: "Grant and revive handlers" does not match the code, where the handlers are `granted` and `closed` and revive is a product kind. Registering only grants would lose `closed`, which restarts or holds Pickman's revive countdown.

## Verdict

revise
