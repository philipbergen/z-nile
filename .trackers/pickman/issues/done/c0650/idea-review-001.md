# Idea review 001

## Findings

- F1: The Problem and Solution don't say which files they cover, and "the two helper files they share" doesn't match the repo if it means c0650's pair, `tests/lib/fakeengine.luau` and `tests/place/main-walls.spec.luau`. `main-walls.spec.luau` is a place spec, not a helper the specs share: `c0164/walls.spec` pins its whole text. Name the 29 specs, or cite the list that defines them, and name the two files for what they are.
- F2: The Solution only requires "behavioral" checks to pass, but c0650 also covers whole-file digest pins, and narrowing a pinned file moves its hash. A change could meet the Solution while leaving those pins red. The Non-goals also don't say whether a digest may be re-pinned or a whole-file pin loosened. Require every check in the named files to pass on both layouts, and state that the only allowed pin change is updating a digest to match a narrowed file, with the pin still covering the whole file.

## Verdict

revise
