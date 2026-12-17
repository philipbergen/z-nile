# Trace: R0316

Commit: ac881163c140e219f3062d036e16c41053b1ef25

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0631:P1: Promoted acceptance specs from f0481, f0483, f0578, f0579, f0580, f0588, and c0596 hardcode the retired 12-view left-rail mockup layout (41 surface IDs, 12 left-rail navigation buttons, and separate `#/ideas`, `#/designs`, `#/raftlist`, `#/themes`, and `#/approvals` routes), blocking f0630 from replacing the multi-view mockup with a single-screen God View Control Center. | .trackers/z-nile/issues/active/c0631/c0631.md:20 | .trackers/z-nile/issues/active/c0631/check.sh:34 `check "AC2:` (`godview-compat.spec.luau`) | z-nile/tests/acceptance/f0578/surfaces.test.mjs:1 |
| c0631:S1: Narrow those promoted acceptance specs (with whole-file pins per `zz-test`) by removing assertions that require the exact 41-surface registry count, 12 left-rail navigation buttons, or separate `#/ideas`, `#/designs`, `#/raftlist`, `#/themes`, and `#/approvals` page routes, while keeping all assertions for the `SURFACES` registry and piecemeal mock-block deletion rules, zero-purple and WCAG 4.5:1/3:1 light/dark contrast, untrusted markdown/XSS escaping, owner-token Setup security, and desktop/title waiting notifications so the gate passes on the current repository. | .trackers/z-nile/issues/active/c0631/c0631.md:26 | .trackers/z-nile/issues/active/c0631/check.sh:32 `check "AC1:` (`overrides-pinned.spec.luau`) | z-nile/tests/acceptance/f0578/live-table.test.mjs:1 |
| c0631:AC1: all 14 narrowed promoted specs pass whole-file `@tests/lib/pin` checks (killing `pin.joined` and `pin.without` mutants) with zero undeclared promoted-spec edits, untouched `z-nile/app`, and matching done `check.sh` digests | .trackers/z-nile/issues/active/c0631/c0631.md:154 | .trackers/z-nile/issues/active/c0631/check.sh:32 `check "AC1:` (`overrides-pinned.spec.luau`) | z-nile/tests/acceptance/f0578/surfaces.test.mjs:1 |
| c0631:AC2: all 14 narrowed promoted specs pass against a synthetic single-screen God View app (no `#rail`, no 12 `NAV` buttons, no legacy routes, zero `owner: null`) while negative mutants for kept invariants fail red | .trackers/z-nile/issues/active/c0631/c0631.md:155 | .trackers/z-nile/issues/active/c0631/check.sh:34 `check "AC2:` (`godview-compat.spec.luau`) | z-nile/tests/acceptance/f0578/live-table.test.mjs:1 |
| c0631:AC3: all narrowed promoted specs (`f0481`, `f0483`, `f0578`, `f0579`, `f0580`, `f0588`, `c0596`) and `f0578-counts.spec.luau` pass on the current repository | .trackers/z-nile/issues/active/c0631/c0631.md:156 | .trackers/z-nile/issues/active/c0631/check.sh:36 `check "AC3:` (`run_current_repo_suites`) | z-nile/tests/acceptance/f0578/gate-checks.test.mjs:1 |
| c0631:AC4: the gate app page node checks (`app-surfaces`, `app-live`, `app-links`, `app-md`, `f0483 setup-ui`) pass on the current repository | .trackers/z-nile/issues/active/c0631/c0631.md:157 | .trackers/z-nile/issues/active/c0631/check.sh:38 `check "AC4:` (`run_app_gate_node`) | z-nile/tests/acceptance/f0483/setup-ui.node.js:1 |
| c0631:AC5: none | .trackers/z-nile/issues/active/c0631/c0631.md:160 (vacuous: Judged section is "none", no claim) | .trackers/z-nile/issues/active/c0631/check.sh:32 (vacuous: no Judged claim to prove) | z-nile/tests/acceptance/f0483/setup-ui.node.js:1 (vacuous: no code serves an empty Judged section) |
| c0631:AC6: none | .trackers/z-nile/issues/active/c0631/c0631.md:163 (vacuous: Observed section is "none", no claim) | .trackers/z-nile/issues/active/c0631/check.sh:32 (vacuous: no Observed claim to prove) | z-nile/tests/acceptance/f0483/setup-ui.node.js:1 (vacuous: no code serves an empty Observed section) |

## Source files

| file | claims |
|---|---|
| z-nile/go/cmd/zn/main_test.go | none (untracked Linux Go edit outside c0631 scope; see final-review-001 F1) |
| z-nile/go/cmd/zn/release_test.go | none (untracked Linux Go edit outside c0631 scope; see final-review-001 F1) |
| z-nile/go/internal/cmd/remap/remap.go | none (untracked Linux Go edit outside c0631 scope; see final-review-001 F1) |
| z-nile/go/internal/porttest/port_golden_test.go | none (untracked Linux Go edit outside c0631 scope; see final-review-001 F1) |
| z-nile/go/internal/publish/publish_test.go | none (untracked Linux Go edit outside c0631 scope; see final-review-001 F1) |
| z-nile/go/internal/testpool/cpu_unix.go | none (untracked Linux Go edit outside c0631 scope; see final-review-001 F1) |
| z-nile/go/internal/testpool/pool_review_test.go | none (untracked Linux Go edit outside c0631 scope; see final-review-001 F1) |
| z-nile/go/internal/testpool/treemode_go124.go | none (untracked Linux Go edit outside c0631 scope; see final-review-001 F1) |
| z-nile/go/internal/testpool/treemode_linux.go | none (untracked Linux Go edit outside c0631 scope; see final-review-001 F1, F2) |
| z-nile/go/internal/testpool/worker.go | none (untracked Linux Go edit outside c0631 scope; see final-review-001 F1) |
| z-nile/tests/acceptance/c0596/mutants.mjs | c0631:P1, c0631:S1, c0631:AC1, c0631:AC2, c0631:AC3 |
| z-nile/tests/acceptance/f0483/setup-ui.node.js | c0631:P1, c0631:S1, c0631:AC1, c0631:AC2, c0631:AC3, c0631:AC4 |
| z-nile/tests/acceptance/f0578/gate-checks.test.mjs | c0631:P1, c0631:S1, c0631:AC1, c0631:AC2, c0631:AC3 |
| z-nile/tests/acceptance/f0578/live-table.test.mjs | c0631:P1, c0631:S1, c0631:AC1, c0631:AC2, c0631:AC3 |
| z-nile/tests/acceptance/f0578/surfaces.test.mjs | c0631:P1, c0631:S1, c0631:AC1, c0631:AC2, c0631:AC3 |
| z-nile/tests/acceptance/f0579/colours.test.mjs | c0631:P1, c0631:S1, c0631:AC1, c0631:AC2, c0631:AC3 |
| z-nile/tests/acceptance/f0579/flow.test.mjs | c0631:P1, c0631:S1, c0631:AC1, c0631:AC2, c0631:AC3 |
| z-nile/tests/acceptance/f0579/views.test.mjs | c0631:P1, c0631:S1, c0631:AC1, c0631:AC2, c0631:AC3 |
| z-nile/tests/acceptance/f0580/approvals.test.mjs | c0631:P1, c0631:S1, c0631:AC1, c0631:AC2, c0631:AC3 |
| z-nile/tests/acceptance/f0580/colours.test.mjs | c0631:P1, c0631:S1, c0631:AC1, c0631:AC2, c0631:AC3 |
| z-nile/tests/acceptance/f0580/surfaces.test.mjs | c0631:P1, c0631:S1, c0631:AC1, c0631:AC2, c0631:AC3 |
| z-nile/tests/acceptance/f0580/views.test.mjs | c0631:P1, c0631:S1, c0631:AC1, c0631:AC2, c0631:AC3 |
| z-nile/tests/acceptance/f0588/list.test.mjs | c0631:P1, c0631:S1, c0631:AC1, c0631:AC2, c0631:AC3 |
