# Idea review 001

## Findings

- F1: The Problem is false for f0207. Its server spec has no teleport or destination assertion. What it pins is publication and countdown state read from per-game IDs, for example `invaders.published == false` when there is no `InvadersPlaceId`.
- F2: "The f0550 shape" can't be checked. f0550 is a draft with an empty Design section, and it names no `GamesPlaceId`, `GamesHosted` or MemoryStore hash map. The idea must state the shape it assumes, including the attribute values and format and the calls made on the hash map.
- F3: "Every assertion is unchanged and passes" depends on an unstated `GamesHosted` value. If publication comes from that value and it includes invaders, `invaders.published == false` fails. The third and fourth tests supply only `PickmanPlaceId`, so which games the stub hosts matters there too.
- F4: The replacement destination rule does not do what the Problem needs. Every `Games.LIST` entry today has a `place` name ("Pickman", "Snake" and so on), not a place ID. So "the entry's own place when `Games.LIST` names one" always picks the per-game place and still fails under f0550, unless f0550 removes that field, which the idea does not say. The rule needs an observable condition that differs between the two shapes.

## Verdict

revise
