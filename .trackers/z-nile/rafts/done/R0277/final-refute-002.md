# Refute 002: R0277 (final mode)

Answer to `final-review-002.md` (verdict approve, one low finding), made headless under `./zn dispatch` on the writer's model (claude-opus-5-5). The fix was made in its own commit and is now in the layer's one commit 5541e5eba (`./zn finish c0581`: 8/8 criteria PASS, affected gate `2484 passed, 0 failed, 399 spec files`).

- F1: fixed 5541e5eba: `RAN_WITH` (`z-nile/engine/watchcmd.luau`) now reads "The net ran it with ZN_LUAU_SPECS=run: without it the gate reports z-nile's unchanged suite specs SKIP while they are suspended (origin/main:z-nile/settings.toml).", true for a `suite-red` defect that lists a game's spec and for the slow tier's; `tests/tooling/watch-map.spec.luau`'s case "a red spec no landed source reaches gets suite-red, which names the command the net ran" asserts the new sentence, and the slow-tier case still asserts only its first clause; recorded in c0581's Verification log; consequences: text only, no branch; the spec by name (slow tier, outside every gate) `16 passed, 0 failed`; no other spec names the old sentence (`grep -rn "these specs SKIP" z-nile .trackers/z-nile/issues/active/c0581` finds it only in fixture copies under `.cache`), and the F3 mutant rows still pin the command.

`trace.md` is updated for the new top-layer commit 5541e5eba (its Commit line; no cited line moved); `./zn trace R0277 --check`: `ok: R0277`.
