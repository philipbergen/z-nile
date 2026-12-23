# Trace: R0405

Commit: 06d7e0896453ae740bb8c622e89dcedd7dde665a

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0575:P1: Add valid explainer.html fixtures, stub open/xdg-open on PATH, and yes y / script terminal input to z-nile/tests/acceptance/f0399/land.spec.luau, z-nile/tests/acceptance/f0465/rework-code.spec.luau, and z-nile/tests/acceptance/f0465/rework-design-idea.spec.luau so they stay green before and after f0339. | .trackers/z-nile/issues/active/c0575/c0575.md:60 | .trackers/z-nile/issues/active/c0575/check.sh:66 | z-nile/tests/acceptance/c0594/port_cases_test.go:29 |
| c0575:AC1: all 10 surviving promoted approve specs carry valid `explainer.html` fixtures, `open`/`xdg-open` stubs, `y` terminal input, and zero `@znile/engine` requires, and deleted `f0399/land.spec.luau` stays absent. | .trackers/z-nile/issues/active/c0575/c0575.md:162 | .trackers/z-nile/issues/active/c0575/check.sh:66 | z-nile/tests/acceptance/c0594/port_cases_test.go:29 |
| c0575:AC2: only the 10 owned specs, mandatory `c0594` lockstep twins, tracker files, and `lessons/` change against `origin/main`, zero promoted specs are deleted, and all 4 `c0594` twin pairs stay byte-identical. | .trackers/z-nile/issues/active/c0575/c0575.md:163 | .trackers/z-nile/issues/active/c0575/check.sh:68 | z-nile/go/internal/porttest/port_cases_test.go:29 |
| c0575:AC3: all 10 updated promoted approve specs (5 `f0465` Luau + `c0594/approve`, `f0512`, `f0618`, `f0690`, `f0709` Go), `spec-isolation`, and architecture meta spec pass on the current codebase. | .trackers/z-nile/issues/active/c0575/c0575.md:164 | .trackers/z-nile/issues/active/c0575/check.sh:70 | z-nile/tests/acceptance/f0709/batch_test.go:61 |
| c0575:AC4: none | .trackers/z-nile/issues/active/c0575/c0575.md:167 | .trackers/z-nile/issues/active/c0575/check.sh:66 | z-nile/tests/acceptance/c0594/port_cases_test.go:29 |
| c0575:AC5: none | .trackers/z-nile/issues/active/c0575/c0575.md:170 | .trackers/z-nile/issues/active/c0575/check.sh:66 | z-nile/tests/acceptance/c0594/port_cases_test.go:29 |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/porttest/port_cases_test.go | c0575:P1, c0575:AC1, c0575:AC2, c0575:AC3 |
| z-nile/go/internal/porttest/testdata/port/golden-approve__apply.txt | c0575:AC2, c0575:AC3 |
| z-nile/go/internal/porttest/testdata/port/golden-approve__publish.txt | c0575:AC2, c0575:AC3 |
| z-nile/go/internal/porttest/testdata/port/golden-approve__records.txt | c0575:AC2, c0575:AC3 |
| z-nile/tests/acceptance/c0594/golden-approve__apply.txt | c0575:AC2, c0575:AC3 |
| z-nile/tests/acceptance/c0594/golden-approve__publish.txt | c0575:AC2, c0575:AC3 |
| z-nile/tests/acceptance/c0594/golden-approve__records.txt | c0575:AC2, c0575:AC3 |
| z-nile/tests/acceptance/c0594/port_cases_test.go | c0575:P1, c0575:AC1, c0575:AC2, c0575:AC3 |
| z-nile/tests/acceptance/f0512/approve_autoland_test.go | c0575:P1, c0575:AC1, c0575:AC2, c0575:AC3 |
| z-nile/tests/acceptance/f0618/ac3_approve_test.go | c0575:P1, c0575:AC1, c0575:AC2, c0575:AC3 |
| z-nile/tests/acceptance/f0690/distributed_test.go | c0575:P1, c0575:AC1, c0575:AC2, c0575:AC3 |
| z-nile/tests/acceptance/f0709/batch_test.go | c0575:P1, c0575:AC1, c0575:AC2, c0575:AC3 |
