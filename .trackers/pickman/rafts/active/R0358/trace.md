# Trace: R0358

Commit: 7d8b196a4de13b9e23921e6a941792bd36937173

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0356:P1: tests/place/main-walls.spec.luau reads Main.client.luau from the built place but its watch file names only tests/lib files, so --affected skips it on every change to Main (c0228 design review 001 F4); add pickman/src/client/Main.client.luau to tests/place/main-walls.watch.txt and check every tests/place spec that reads a client script's source has that script in its watch | .trackers/pickman/issues/active/c0356/c0356.md:27 | pickman/tests/meta/place-watches.spec.luau:40 (lists every client script each place spec reads) | none |
| c0356:AC1: `tests/meta/place-watches.spec.luau` | .trackers/pickman/issues/active/c0356/c0356.md:67 | pickman/tests/meta/place-watches.spec.luau:40 (lists every client script each place spec reads), pickman/tests/meta/place-watches.spec.luau:58 (keeps client-script place watch files sorted, unique, non-blank, and valid) | none |
| c0356:AC2: None. | .trackers/pickman/issues/active/c0356/c0356.md:76 | .trackers/pickman/issues/active/c0356/check.sh:12 | none |
| c0356:AC3: None. | .trackers/pickman/issues/active/c0356/c0356.md:79 | .trackers/pickman/issues/active/c0356/check.sh:12 | none |

## Source files

| file | claims |
|---|---|
