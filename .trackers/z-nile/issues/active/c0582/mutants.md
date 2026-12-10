# Mutants: c0582

| rule | spec :: case | mutant | result |
|---|---|---|---|
| R1: the page-freeze spec no longer exists in f0483's promoted folder | `check.sh :: AC1` | Restore `z-nile/tests/acceptance/f0483/setup-ui.spec.luau` from the parent commit (AC1 fails, 4/5) | killed |
| R2: `setup-ui.node.js` stays in the folder and passes against `z-nile/app` | `check.sh :: AC1, AC3` | Move `z-nile/tests/acceptance/f0483/setup-ui.node.js` away (AC1 and AC3 fail, 3/5) | killed |
| R3: f0483's finished AC6 runs `setup-ui.node.js` directly against `$PWD/app`, rest unchanged | `check.sh :: AC2` | Change `"$PWD/app"` to `"$PWD"` in `.trackers/z-nile/issues/done/f0483/check.sh` (AC2 fails, 4/5) | killed |
| R4: the rewrite list loses exactly the one app-copy line | `check.sh :: AC4` | Restore the dropped app-copy line in `z-nile/tests/acceptance/c0462/rewrite-list.txt` (AC4 fails, 4/5) | killed |
| R5: `app-copy.spec.luau` still passes, pinning the page to the mockup | `check.sh :: AC5` | Append `<!-- m -->` to `z-nile/app/index.html` (AC5 fails, 4/5) | killed |
