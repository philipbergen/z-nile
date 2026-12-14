# Mutants: f0580

Each mutant is an edit of a copy of the built page (and live.js) under `.cache/f0580-mut-*`, never the layer's files, run against the named case; the copy is removed after. Command (from the worktree root, final run at the commit that carries this file):

`./zn run --time 900 -- node .trackers/z-nile/issues/active/f0580/experiments/mutants.mjs "$PWD"`

It first prints `unmutated: surfaces AC1 exit 0, app-live exit 0`, then one line per mutant (below, with the first failing assertion it printed), and ends `all killed`. Spec cases: `acceptance/<file>.test.mjs :: ACn` runs `node --test --test-name-pattern "^ACn:"` with `ZN_APP_DIR` on the copy; `app-live` is `z-nile/tests/tooling/app-live.node.js` (run by the gate's app page stage), where the cases for what the sequestered specs miss live (final review 001 F2).

| rule | spec :: case | mutant | result |
|---|---|---|---|
| R1 | `surfaces AC1` | approvals.passkey row removed (output: ) | killed |
| R2 | `surfaces AC1` | the provisional chip never shows (output: ) | killed |
| R3 | `approvals AC2` | the drawer sends an empty note (output: ) | killed |
| R4 | `approvals AC2` | Approve never tells ruled (output: ) | killed |
| R5 | `approvals AC3` | a key acts while a field has focus (output: ) | killed |
| R5 | `app-live` | the shortcut ignores data-keys-off (keys act behind the passkey prompt) (output: ) | killed |
| R3 | `app-live` | every act focuses the first prompt (the newly-opened guard dropped) (output: ) | killed |
| R3 | `app-live` | Escape closes the first prompt, not the one opened last (output: ) | killed |
| R4 | `app-live` | approvals.guesses takes a ruled for any g (output: ) | killed |
| R6 | `approvals AC4` | the staged banner does not land (output: ) | killed |
| R7 | `approvals AC5` | the diff says nothing for an unknown id (output: ) | killed |
| R8 | `app-live` | triage Save does not check fixes (output: ) | killed |
| R9 | `views AC7` | Next up is empty (output: ) | killed |
| R10 | `views AC7` | Release claim does nothing (output: ) | killed |
| R11 | `app-live` | loading a saved view keeps the bucket (output: exit 1: FAIL stats: loading a saved view sets every selector, its bucket too: rework_pct\|none\|tributary\|month) | killed |
| R12 | `app-live` | the Talk note is not cut at 300 (output: ) | killed |
| R13 | `app-live` | a blob: picture URL is accepted (output: ) | killed |
| R14 | `surfaces AC11` | Launch background worker does nothing (output: ) | killed |
| R15 | `surfaces AC12` | Coverage has no No ticket yet list (output: ) | killed |
| R16 | `colours AC13` | refusals in --line-ui (contrast) (output: ) | killed |
| R17 | `colours AC14` | the workers repaint drops the parts it did not place (output: ) | killed |
| R18 | `colours AC15` | approvals.rulings sets document.title (output: ) | killed |
| R19 | `surfaces AC16` | workers.queue owner changed to f0437 (output: ) | killed |
| R20 | `surfaces AC12` | the No ticket yet list holds owned rows too (output: ) | killed |
| R21 | `colours AC15` | the kit holds a state every block would share (a plain array in KIT) (output: ) | killed |
| R22 | `colours AC15` | a block fetches (output: ) | killed |
| R23 | `surfaces AC1` | stats.explorer block deleted and no live part registered (output: ) | killed |
| R24 | `colours AC15` | a part row added with no block (output: ) | killed |

Also killed, found by the final review (each run by hand on a copy, output as `app-live` printed it): a file dragover not prevented outside the area (`FAIL files: a file dragged over anything else is prevented too`), the stray file drop not prevented (`FAIL files: a file dropped outside the area is prevented and attaches nothing`), the passkey prompt without `data-focus-in` (`FAIL passkey: the prompt takes focus`, `FAIL passkey: focus goes back to the control that opened it`).
