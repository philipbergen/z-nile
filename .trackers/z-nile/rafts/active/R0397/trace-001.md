# Trace: R0397

Commit: 22621f4e5df9dd4c86f7e797abd0163a2ab2032a

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0243:P1: On a GNU/Linux host the full gate (`z-nile/check.sh --full`) fails two z-nile acceptance specs, which blocks `./zn land` and the merging machine's final check. Both specs assume a macOS host; the behavior they test is correct on Linux: | .trackers/z-nile/issues/active/c0243/c0243.md:41 | .trackers/z-nile/issues/active/c0243/check.sh:42 | none |
| c0243:P2: `z-nile/tests/acceptance/c0172/cicd.spec.luau` ("the token file is mode 600", line 399) shells out to `stat -f %Lp <path>`. On macOS/BSD `stat -f` formats the output; on GNU coreutils `-f` instead selects the fileSYSTEM, so the spec compares the expected mode against a filesystem dump (observed 2026-11-04 on linux aarch64: expected `"600"`, got the `stat -f` filesystem report for the spec's fixture volume). | .trackers/z-nile/issues/active/c0243/c0243.md:56 | .trackers/z-nile/issues/active/c0243/check.sh:42 | none |
| c0243:P3: `z-nile/tests/acceptance/c0076/sweeper.spec.luau` ("the launcher form refuses, and stops nothing, when its parent is already gone", line 185) forks, lets the parent exit, and expects the orphaned sweeper to see `getppid() == 1`. On Linux an orphan reparents to a subreaper ancestor when one registered `PR_SET_CHILD_SUBREAPER` (a systemd user session, a session supervisor), not necessarily to PID 1. The sweeper then skips the parent-1 refusal and its interlock refuses with `no jail on linux; nothing swept` (exit 70 — the refusal itself is correct off-macOS), so the spec's `no launcher above me` assertion fails. | .trackers/z-nile/issues/active/c0243/c0243.md:81 | .trackers/z-nile/issues/active/c0243/check.sh:44 | none |
| c0243:P4: What should happen: both specs pass on an unjailed GNU/Linux host exactly as on macOS, still asserting the production behavior (the lease file is mode 600; the launcher-form sweeper started with no launcher above it refuses and sweeps nothing). | .trackers/z-nile/issues/active/c0243/c0243.md:49 | .trackers/z-nile/issues/active/c0243/check.sh:46 | none |
| c0243:S1: The cicd spec reads the file's mode through a portable means: lune's fs API if it exposes permissions, otherwise a platform branch (`stat -c %a` on Linux, `stat -f %Lp` on macOS), still asserting mode 600. | .trackers/z-nile/issues/active/c0243/c0243.md:56 | .trackers/z-nile/issues/active/c0243/check.sh:42 | none |
| c0243:S2: The sweeper spec's orphan case no longer depends on the orphan's reparent target: it pins the observable contract (exit 70, nothing swept, no launcher found) whichever refusal the sweeper reaches first, and still exercises the parent-1 fast path where the host provides it. | .trackers/z-nile/issues/active/c0243/c0243.md:81 | .trackers/z-nile/issues/active/c0243/check.sh:44 | none |
| c0243:S3: `z-nile/check.sh --full` runs green on the GNU/Linux aarch64 host, and the macOS jail run stays green. | .trackers/z-nile/issues/active/c0243/c0243.md:204 | .trackers/z-nile/issues/active/c0243/check.sh:42 | none |
| c0243:AC1: `cicd.spec.luau` reads the lease file mode portably via POSIX `perl` `stat()` (no BSD `stat -f`), marks its override, asserts mode `600`, and passes. | .trackers/z-nile/issues/active/c0243/c0243.md:56 | .trackers/z-nile/issues/active/c0243/check.sh:42 | none |
| c0243:AC2: `sweeper.spec.luau` keeps the parent-1 fast path on macOS/ppid-1, accepts the non-macOS subreaper interlock, pins survival, marks its override, and passes. | .trackers/z-nile/issues/active/c0243/c0243.md:81 | .trackers/z-nile/issues/active/c0243/check.sh:44 | none |
| c0243:AC3: `fence.SWEEPER` in launcher form under a simulated Linux subreaper exits `70`, prints `no jail on linux` / `nothing swept`, and leaves the candidate process alive. | .trackers/z-nile/issues/active/c0243/c0243.md:128 | .trackers/z-nile/issues/active/c0243/check.sh:46 | none |
| c0243:AC4: acceptance folder is Go-only and `gofmt`-clean, and `repo-fence.spec.luau` passes with both edited specs. | .trackers/z-nile/issues/active/c0243/c0243.md:139 | .trackers/z-nile/issues/active/c0243/check.sh:48 | none |
| c0243:AC5: None. | .trackers/z-nile/issues/active/c0243/c0243.md:201 | .trackers/z-nile/issues/active/c0243/check.sh:42 | none |
| c0243:AC6: Run `z-nile/check.sh --full` once on a real GNU/Linux host (including one with a subreaper if present) and confirm both `z-nile/tests/acceptance/c0172/cicd.spec.luau` and `z-nile/tests/acceptance/c0076/sweeper.spec.luau` pass. | .trackers/z-nile/issues/active/c0243/c0243.md:204 | .trackers/z-nile/issues/active/c0243/check.sh:46 | none |

## Source files

| file | claims |
|---|---|
