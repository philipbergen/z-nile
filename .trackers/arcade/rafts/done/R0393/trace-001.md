# Trace: R0393

Commit: 35da29903e4a893cbeb9e9629d48152961a4dd69

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0569:P1: In a shared place, a second game that calls `Receipts.start` has its `granted` and `closed` handlers silently dropped, so its revive, such as Pickman's, never reaches the running game. | .trackers/arcade/issues/active/c0569/c0569.md:53 | .trackers/arcade/issues/active/c0569/acceptance/receipts.spec.luau:352 ("each caller filters for its own title and kind across live receipts and prompt closes") | arcade/src/server/Receipts.luau:36 |
| c0569:S1: `Receipts.start` keeps its one install of the purchase processing and the `ArcadePaidPlay` remotes, and each later caller's handlers are added to the set that `granted` and `closed` run, so each game's handlers receive only the titles and kinds they filter for. | .trackers/arcade/issues/active/c0569/c0569.md:53 | .trackers/arcade/issues/active/c0569/acceptance/receipts.spec.luau:352 ("each caller filters for its own title and kind across live receipts and prompt closes") | arcade/src/server/Receipts.luau:118 |
| c0569:AC1: `Receipts.start` keeps one install (returning `true` first, `false` after) and adds each later caller's `granted`/`closed` handlers (deduped by function identity), fanning out in registration order with presence check, entry snapshot, and `task.spawn` isolation. | .trackers/arcade/issues/active/c0569/c0569.md:113 | .trackers/arcade/issues/active/c0569/check.sh:12 (.trackers/arcade/issues/active/c0569/acceptance/receipts.spec.luau:398 "a test purchase confirm spawns all registered closed handlers before any granted handler") | arcade/src/server/Receipts.luau:36 |
| c0569:AC2: `arcade/architecture.md` documents multi-caller `Receipts.start` handler registration while keeping every-place install and `PaidPlay` as a leaf. | .trackers/arcade/issues/active/c0569/c0569.md:123 | .trackers/arcade/issues/active/c0569/check.sh:13 (.trackers/arcade/issues/active/c0569/acceptance/docs.spec.luau:35 "PaidPlay stays a leaf with no new deps edge") | arcade/src/server/Receipts.luau:116 |
| c0569:AC3: Existing `arcade` paid-play, place, docs, and meta architecture/home specs stay green. | .trackers/arcade/issues/active/c0569/c0569.md:184 | .trackers/arcade/issues/active/c0569/check.sh:14 | arcade/src/server/Receipts.luau:118 |
| c0569:AC4: none | .trackers/arcade/issues/active/c0569/c0569.md:206 | .trackers/arcade/issues/active/c0569/check.sh:12 | arcade/src/server/Receipts.luau:118 |
| c0569:AC5: none | .trackers/arcade/issues/active/c0569/c0569.md:209 | .trackers/arcade/issues/active/c0569/check.sh:12 | arcade/src/server/Receipts.luau:118 |

## Source files

| file | claims |
|---|---|
| arcade/src/server/Receipts.luau | c0569:P1, c0569:S1, c0569:AC1, c0569:AC2, c0569:AC3, c0569:AC4, c0569:AC5 |
