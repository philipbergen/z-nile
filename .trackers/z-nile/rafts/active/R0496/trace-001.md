# Trace: R0496

Commit: f21ffa1e8689b1040949adc3e34418503a413b85

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0778:P1: Narrow z-nile/tests/acceptance/f0482/app-owner-ui.node.js (line 337-344) and z-nile/tests/acceptance/f0630/godview.test.mjs (line 673-677) and recompute done/f0630/check.sh digest G so f0563 can delete <script data-mock="idea"> from z-nile/app/index.html and register surface idea live in z-nile/app/live.js SURF while keeping main green. Accepts either data-mock-of="idea" or live owner-idea-form / data-owner-act="idea-submit" when [data-gv-act="open-idea"] is clicked, while still asserting data-mock-of="idea.attach" (f0438). | .trackers/z-nile/issues/active/c0778/c0778.md:38 | .trackers/z-nile/issues/active/c0778/check.sh:29, .trackers/z-nile/issues/active/c0778/check.sh:30, .trackers/z-nile/issues/active/c0778/check.sh:31 | z-nile/tests/acceptance/f0482/app-owner-ui.node.js:337, z-nile/tests/acceptance/f0630/godview.test.mjs:676 |
| c0778:AC1: `f0482/app-owner-ui.node.js` accepts mock or live `owner-idea-form`/`idea-submit` on `[data-gv-act="open-idea"]` click and rejects an empty modal. | .trackers/z-nile/issues/active/c0778/c0778.md:39 | .trackers/z-nile/issues/active/c0778/check.sh:29 | z-nile/tests/acceptance/f0482/app-owner-ui.node.js:337 |
| c0778:AC2: `f0630/godview.test.mjs` AC9 accepts mock (`data-owner="f0563"`) or live `owner-idea-form`/`idea-submit`, still enforces `data-mock-of="idea.attach"` (`f0438`), and rejects empty or missing-attach modals. | .trackers/z-nile/issues/active/c0778/c0778.md:62 | .trackers/z-nile/issues/active/c0778/check.sh:30 | z-nile/tests/acceptance/f0630/godview.test.mjs:676 |
| c0778:AC3: `done/f0630/check.sh` `G=` digest matches the ID-masked SHA-256 of `godview.test.mjs` + `page-harness.mjs` + `facts.mjs` and all `f0630` `godview.test.mjs` tests pass on `z-nile/app`. | .trackers/z-nile/issues/active/c0778/c0778.md:81 | .trackers/z-nile/issues/active/c0778/check.sh:31 | z-nile/tests/acceptance/f0630/godview.test.mjs:676 |
| c0778:AC4: none | .trackers/z-nile/issues/active/c0778/c0778.md:170 | .trackers/z-nile/issues/active/c0778/check.sh:29 | z-nile/tests/acceptance/f0482/app-owner-ui.node.js:337 |
| c0778:AC5: none | .trackers/z-nile/issues/active/c0778/c0778.md:173 | .trackers/z-nile/issues/active/c0778/check.sh:29 | z-nile/tests/acceptance/f0482/app-owner-ui.node.js:337 |

## Source files

| file | claims |
|---|---|
| z-nile/tests/acceptance/f0482/app-owner-ui.node.js | c0778:P1, c0778:AC1 |
| z-nile/tests/acceptance/f0630/godview.test.mjs | c0778:P1, c0778:AC2, c0778:AC3 |
