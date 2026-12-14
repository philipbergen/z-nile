# Idea review 001

## Findings

- F1: "f0550's design" does not exist yet. `.trackers/portal/issues/f0550/f0550.md` is `design: draft` with an empty Design section. Its Solution names no "Games" place, no `PlaceId` reads it keeps and no change to what Places requires. So a reader cannot find "passes on f0550's design", "f0550 keeps", "f0550 removes" or "which f0550 changes" true or false. The idea needs to state the assumed shape itself: the place names, the attributes and that Places still requires Travel.
- F2: "checks only the Portal place name and the `PlaceId` attribute reads" cuts more than the problem needs. Read literally, it drops checks that need not depend on the five game names: invalid ids read as unpublished (including 0), each answer is fresh and frozen, `NAMES` is frozen and an unknown name raises. The Non-goals promise that 0 still means unpublished, so the smallest fix keeps these checks, run against Portal, and removes only the pins on per-game names, count and order.

## Verdict

revise
