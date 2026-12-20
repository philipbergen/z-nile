# Design Refute 003: f0219

- F1: fixed: Replaced `{ KeyCode = { Name = keyName } }` with `{ KeyCode = enum.KeyCode[keyName] }` in `acceptance/client.spec.luau`'s `w.fireKey` helper so both `input.KeyCode == Enum.KeyCode.*` and `input.KeyCode.Name == *` work for single-action and split-action `OfferView` handlers; consequences: none.
- F2: fixed: Updated `Implementation steps` to explicitly name writing `invaders/src/server/Endings.luau` and wiring `Endings.start(...)`, `Endings.enterGameOver`, and `Endings.step` (plus `OfferView.start`/`ReturnView.start`), and added `invaders/src/server/Endings.luau`, `invaders/src/server/init.luau`, and `invaders/src/client/init.luau` to `Affected specs`; consequences: none.
