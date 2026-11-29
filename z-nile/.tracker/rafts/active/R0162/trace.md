# Trace: R0162

Commit: e97b3e4b308fabeb6eea03e01f7d135ff2aae15a

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0478:P1: `idea.prose` in `z-nile/engine/idea.luau` only keeps Claude stream-json events (`type == "result"` with a string `result`, and `type == "assistant"` text blocks). It ignores agy-cli's result event (`event == "result"` with `result.response`), so `./zn idea --cli agy` always gets empty prose and fails with "the answer was not in the required shape". | z-nile/.tracker/issues/active/d0478/d0478.md:31 (Short note Problem) and z-nile/.tracker/issues/active/d0478/d0478.md:32 (Short note Change) | z-nile/.tracker/issues/active/d0478/check.sh:12 (AC1 runs `tests/tooling/idea.spec.luau`, whose case "prose extracts agy result response on SUCCESS and yields empty on other status" passed in `./zn check d0478`; the file is in `slow.tsv` so `results.txt` omits it; see F1 for the non-SUCCESS weakness) | z-nile/engine/idea.luau:379-387 (`elseif j.event == "result"` extracts `j.result.response` when `j.result.status == "SUCCESS"`) |
| d0478:S1: `idea.prose` returns `result.response` from an agy stream-json line whose `event` is `"result"` and whose `result.status` is `"SUCCESS"`. It returns nothing from an agy result with any other status. A spec case for `idea.prose` covers both: the SUCCESS line yields its response text and the non-SUCCESS line yields no text. | z-nile/.tracker/issues/active/d0478/d0478.md:32 (Short note Change) and z-nile/.tracker/issues/active/d0478/d0478.md:57-58 (Implementation steps 1-2) | z-nile/.tracker/issues/active/d0478/check.sh:12 (AC1 runs `tests/tooling/idea.spec.luau`, case "prose extracts agy result response on SUCCESS and yields empty on other status"; weak on the non-SUCCESS branch, see F1) | z-nile/engine/idea.luau:379-387 (`j.event == "result"`, `type(j.result) == "table"`, `j.result.status == "SUCCESS"`, `type(j.result.response) == "string"` -> `keep(j.result.response)`) |
| d0478:AC1: `tests/tooling/idea.spec.luau` | z-nile/.tracker/issues/active/d0478/d0478.md:34 (Short note Test) and z-nile/.tracker/issues/active/d0478/d0478.md:48 (AC1) | z-nile/.tracker/issues/active/d0478/check.sh:12 (AC1 runs `tests/tooling/idea.spec.luau`, passing 1/1 in `./zn check d0478`; weak on non-SUCCESS status check, see F1) | z-nile/engine/idea.luau:379-387 |
| d0478:AC2: None. | z-nile/.tracker/issues/active/d0478/d0478.md:51 (Judged, None: empty list, not a criterion; `trace.deriveClaims` derives a row from it) | z-nile/.tracker/issues/active/d0478/check.sh:12 (vacuous: empty Judged list; no test applies) | z-nile/engine/idea.luau:379 (vacuous: no code implements an empty list) |
| d0478:AC3: None. | z-nile/.tracker/issues/active/d0478/d0478.md:54 (Observed, None: empty list, not a criterion; `trace.deriveClaims` derives a row from it) | z-nile/.tracker/issues/active/d0478/check.sh:12 (vacuous: empty Observed list; no test applies) | z-nile/engine/idea.luau:379 (vacuous: no code implements an empty list) |

## Source files

| file | claims |
|---|---|
| z-nile/engine/idea.luau | d0478:P1, d0478:S1, d0478:AC1 |
