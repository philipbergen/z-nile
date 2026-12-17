# Trace: R0316

Commit: ac881163c140e219f3062d036e16c41053b1ef25

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0631:P1: Promoted acceptance specs from f0481, f0483, f0578, f0579, f0580, f0588, and c0596 hardcode the retired 12-view left-rail mockup layout (41 surface IDs, 12 left-rail navigation buttons, and separate `#/ideas`, `#/designs`, `#/raftlist`, `#/themes`, and `#/approvals` routes), blocking f0630 from replacing the multi-view mockup with a single-screen God View Control Center. |  |  |  |
| c0631:S1: Narrow those promoted acceptance specs (with whole-file pins per `zz-test`) by removing assertions that require the exact 41-surface registry count, 12 left-rail navigation buttons, or separate `#/ideas`, `#/designs`, `#/raftlist`, `#/themes`, and `#/approvals` page routes, while keeping all assertions for the `SURFACES` registry and piecemeal mock-block deletion rules, zero-purple and WCAG 4.5:1/3:1 light/dark contrast, untrusted markdown/XSS escaping, owner-token Setup security, and desktop/title waiting notifications so the gate passes on the current repository. |  |  |  |
| c0631:AC1: all 14 narrowed promoted specs pass whole-file `@tests/lib/pin` checks (killing `pin.joined` and `pin.without` mutants) with zero undeclared promoted-spec edits, untouched `z-nile/app`, and matching done `check.sh` digests |  |  |  |
| c0631:AC2: all 14 narrowed promoted specs pass against a synthetic single-screen God View app (no `#rail`, no 12 `NAV` buttons, no legacy routes, zero `owner: null`) while negative mutants for kept invariants fail red |  |  |  |
| c0631:AC3: all narrowed promoted specs (`f0481`, `f0483`, `f0578`, `f0579`, `f0580`, `f0588`, `c0596`) and `f0578-counts.spec.luau` pass on the current repository |  |  |  |
| c0631:AC4: the gate app page node checks (`app-surfaces`, `app-live`, `app-links`, `app-md`, `f0483 setup-ui`) pass on the current repository |  |  |  |
| c0631:AC5: none |  |  |  |
| c0631:AC6: none |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/go/cmd/zn/main_test.go |  |
| z-nile/go/cmd/zn/release_test.go |  |
| z-nile/go/internal/cmd/remap/remap.go |  |
| z-nile/go/internal/porttest/port_golden_test.go |  |
| z-nile/go/internal/publish/publish_test.go |  |
| z-nile/go/internal/testpool/cpu_unix.go |  |
| z-nile/go/internal/testpool/pool_review_test.go |  |
| z-nile/go/internal/testpool/treemode_go124.go |  |
| z-nile/go/internal/testpool/treemode_linux.go |  |
| z-nile/go/internal/testpool/worker.go |  |
| z-nile/tests/acceptance/c0596/mutants.mjs |  |
| z-nile/tests/acceptance/f0483/setup-ui.node.js |  |
| z-nile/tests/acceptance/f0578/gate-checks.test.mjs |  |
| z-nile/tests/acceptance/f0578/live-table.test.mjs |  |
| z-nile/tests/acceptance/f0578/surfaces.test.mjs |  |
| z-nile/tests/acceptance/f0579/colours.test.mjs |  |
| z-nile/tests/acceptance/f0579/flow.test.mjs |  |
| z-nile/tests/acceptance/f0579/views.test.mjs |  |
| z-nile/tests/acceptance/f0580/approvals.test.mjs |  |
| z-nile/tests/acceptance/f0580/colours.test.mjs |  |
| z-nile/tests/acceptance/f0580/surfaces.test.mjs |  |
| z-nile/tests/acceptance/f0580/views.test.mjs |  |
| z-nile/tests/acceptance/f0588/list.test.mjs |  |
