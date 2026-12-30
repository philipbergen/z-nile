# Trace: R0597

Commit: cc4a1d4544d8fc75fafd45146d7ba79ae86a86fa

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0857:P1: Narrow f0630 and f0563 mock pins for f0438 (idea.attach, god.sidepane-openers) and f0564 (god.outbox-rulings, god.sidepane-triage) | `.trackers/z-nile/issues/active/c0857/c0857.md:33` | `.trackers/z-nile/issues/active/c0857/check.sh:12` | `z-nile/tests/acceptance/f0630/godview.test.mjs:557`, `z-nile/tests/acceptance/f0563/godview-ideas.test.mjs:145` |
| c0857:AC1: `tests/tooling/narrowed-godview-mock-pins.spec.luau` | `.trackers/z-nile/issues/active/c0857/c0857.md:53` | `.trackers/z-nile/issues/active/c0857/check.sh:12` | `z-nile/tests/acceptance/f0630/godview.test.mjs:670`, `z-nile/tests/acceptance/f0630/godview.test.mjs:755` |
| c0857:AC2: none | `.trackers/z-nile/issues/active/c0857/c0857.md:56` | `.trackers/z-nile/issues/active/c0857/check.sh:12` | `z-nile/tests/acceptance/f0630/godview.test.mjs:557` |
| c0857:AC3: none | `.trackers/z-nile/issues/active/c0857/c0857.md:59` | `.trackers/z-nile/issues/active/c0857/check.sh:12` | `z-nile/tests/acceptance/f0630/godview.test.mjs:557` |

## Source files

| file | claims |
|---|---|
| z-nile/tests/acceptance/f0563/godview-ideas.test.mjs | c0857:P1, c0857:AC1 |
| z-nile/tests/acceptance/f0630/godview.test.mjs | c0857:P1, c0857:AC1 |
