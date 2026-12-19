# Trace: R0316

Commit: 7931450ed4fe3cb153d02ccb4429f3b499853a94

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0646:P1: finish on Linux failed in five shipped places, and those fixes were first made on c0631, which may not edit z-nile/go | .trackers/z-nile/issues/active/d0646/d0646.md:20 | .trackers/z-nile/issues/active/d0646/check.sh:25 `check "AC4:` | z-nile/go/cmd/znlive/znlive_test.go:349 z-nile/go/internal/cmd/approve/approve_test.go:649 z-nile/go/internal/cmd/dispatch/run_test.go:18 z-nile/go/internal/cmd/remap/remap.go:224 z-nile/go/internal/modelstep/modelstep_test.go:23 z-nile/go/internal/porttest/port_golden_test.go:183 z-nile/go/internal/testpool/cpu_unix.go:11 z-nile/go/internal/testpool/worker.go:173 |
| d0646:S1: Linux amd64/arm64 chmod through the still-open O_PATH descriptor, and remappedBase returns the wrapping commit | .trackers/z-nile/issues/active/d0646/d0646.md:29 | .trackers/z-nile/issues/active/d0646/check.sh:16 `check "AC1:` | z-nile/go/internal/testpool/treemode_linux.go:52 z-nile/go/internal/cmd/remap/remap.go:221 |
| d0646:AC1: treemode_linux.go is built only for linux && !go1.25 && (amd64 or arm64), treemode_go124.go is the complement, and the walk chmods through /proc/self/fd/ | .trackers/z-nile/issues/active/d0646/d0646.md:83 | .trackers/z-nile/issues/active/d0646/check.sh:16 `check "AC1:` | z-nile/go/internal/testpool/treemode_linux.go:1 z-nile/go/internal/testpool/treemode_go124.go:1 z-nile/go/internal/testpool/treemode_linux.go:52 |
| d0646:AC2: swapping the directory for a symlink after the O_PATH open leaves the symlink target's mode unchanged and chmods the original inode | .trackers/z-nile/issues/active/d0646/d0646.md:84 | .trackers/z-nile/issues/active/d0646/check.sh:19 `check "AC2:` | z-nile/go/internal/testpool/treemode_linux_test.go:13 z-nile/go/internal/testpool/treemode_linux.go:47 |
| d0646:AC3: remappedBase returns the commit that wraps the remapped merge-base tree, and its comment says so | .trackers/z-nile/issues/active/d0646/d0646.md:85 | .trackers/z-nile/issues/active/d0646/check.sh:22 `check "AC3:` | z-nile/go/internal/cmd/remap/remap.go:221 z-nile/go/internal/cmd/remap/remap.go:224 |
| d0646:AC4: go test of internal/testpool and internal/cmd/remap passes | .trackers/z-nile/issues/active/d0646/d0646.md:86 | .trackers/z-nile/issues/active/d0646/check.sh:25 `check "AC4:` | z-nile/go/internal/testpool/treemode_linux.go:25 z-nile/go/internal/cmd/remap/remap.go:224 |
| d0646:AC5: none | .trackers/z-nile/issues/active/d0646/d0646.md:89 (vacuous: Judged section is none) | .trackers/z-nile/issues/active/d0646/check.sh:16 (vacuous: no Judged claim to prove) | z-nile/go/internal/testpool/treemode_linux.go:1 (vacuous: no code serves an empty Judged section) |
| d0646:AC6: none | .trackers/z-nile/issues/active/d0646/d0646.md:92 (vacuous: Observed section is none) | .trackers/z-nile/issues/active/d0646/check.sh:16 (vacuous: no Observed claim to prove) | z-nile/go/internal/testpool/treemode_linux.go:1 (vacuous: no code serves an empty Observed section) |
| c0631:P1: Promoted acceptance specs hardcode the retired 12-view left-rail mockup layout, blocking a single-screen God View | .trackers/z-nile/issues/active/c0631/c0631.md:21 | .trackers/z-nile/issues/active/c0631/check.sh:34 `check "AC2:` | z-nile/tests/acceptance/f0578/surfaces.test.mjs:1 |
| c0631:S1: Narrow those promoted acceptance specs, keeping the invariants the gate still enforces | .trackers/z-nile/issues/active/c0631/c0631.md:27 | .trackers/z-nile/issues/active/c0631/check.sh:32 `check "AC1:` | z-nile/tests/acceptance/f0578/live-table.test.mjs:1 |
| c0631:AC1: all 14 narrowed promoted specs pass whole-file pin checks with zero undeclared promoted-spec edits, untouched z-nile/app, and matching done check.sh digests | .trackers/z-nile/issues/active/c0631/c0631.md:154 | .trackers/z-nile/issues/active/c0631/check.sh:32 `check "AC1:` | z-nile/tests/acceptance/f0578/surfaces.test.mjs:1 |
| c0631:AC2: all 14 narrowed promoted specs pass against a synthetic single-screen God View app while negative mutants for kept invariants fail red | .trackers/z-nile/issues/active/c0631/c0631.md:155 | .trackers/z-nile/issues/active/c0631/check.sh:34 `check "AC2:` | z-nile/tests/acceptance/f0578/live-table.test.mjs:1 |
| c0631:AC3: all narrowed promoted specs and f0578-counts.spec.luau pass on the current repository | .trackers/z-nile/issues/active/c0631/c0631.md:156 | .trackers/z-nile/issues/active/c0631/check.sh:36 `check "AC3:` | z-nile/tests/acceptance/f0578/gate-checks.test.mjs:1 |
| c0631:AC4: the gate app page node checks pass on the current repository | .trackers/z-nile/issues/active/c0631/c0631.md:157 | .trackers/z-nile/issues/active/c0631/check.sh:38 `check "AC4:` | z-nile/tests/acceptance/f0483/setup-ui.node.js:1 |
| c0631:AC5: none | .trackers/z-nile/issues/active/c0631/c0631.md:160 (vacuous: Judged section is none) | .trackers/z-nile/issues/active/c0631/check.sh:32 (vacuous: no Judged claim to prove) | z-nile/tests/acceptance/f0483/setup-ui.node.js:1 (vacuous: no code serves an empty Judged section) |
| c0631:AC6: none | .trackers/z-nile/issues/active/c0631/c0631.md:163 (vacuous: Observed section is none) | .trackers/z-nile/issues/active/c0631/check.sh:32 (vacuous: no Observed claim to prove) | z-nile/tests/acceptance/f0483/setup-ui.node.js:1 (vacuous: no code serves an empty Observed section) |

## Source files

| file | claims |
|---|---|
| z-nile/go/cmd/znlive/znlive_test.go | d0646:P1 |
| z-nile/go/internal/cmd/approve/approve_test.go | d0646:P1 |
| z-nile/go/internal/cmd/dispatch/run_test.go | d0646:P1 |
| z-nile/go/internal/cmd/remap/remap.go | d0646:P1, d0646:S1, d0646:AC3, d0646:AC4 |
| z-nile/go/internal/modelstep/modelstep_test.go | d0646:P1 |
| z-nile/go/internal/porttest/port_golden_test.go | d0646:P1 |
| z-nile/go/internal/testpool/cpu_unix.go | d0646:P1 |
| z-nile/go/internal/testpool/pool_review_test.go | d0646:P1 |
| z-nile/go/internal/testpool/treemode_go124.go | d0646:P1, d0646:S1, d0646:AC1 |
| z-nile/go/internal/testpool/treemode_linux.go | d0646:P1, d0646:S1, d0646:AC1, d0646:AC2, d0646:AC4 |
| z-nile/go/internal/testpool/treemode_linux_test.go | d0646:P1, d0646:AC2 |
| z-nile/go/internal/testpool/worker.go | d0646:P1 |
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
