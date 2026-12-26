## 2026-12-25, c0784, step

### Decided and why
- Updated all 8 drifted promoted Luau acceptance specs strictly per `c0784.md` Design and `Overrides:`, keeping zero edits to production Go/Luau, skill docs, `z-nile/check.sh`, `c0581/docs.spec.luau`, or wrapper specs (`c0636`, `c0637`, `c0638`, `c0716`).
- Did not work around `c0581/docs.spec.luau`'s `AC1` failure by editing `z-nile/check.sh` or `c0581/docs.spec.luau`: both are explicitly out of scope in `c0784.md` Non-goals, and backlog defect `d0785` already owns the Bash 3.2 here-string (`<<<`) sandbox fix.

### Done and left
- Done:
  - Applied minimal edits to all 8 specs (`c0116`, `c0117`, `c0172`, `c0458`, `c0523`, `c0547`, `c0611`, `f0464`).
  - `stylua --check` and `selene` pass (0 errors, 0 warnings, 0 parse errors) on all 8 edited files.
  - Verified all 8 edited specs + `c0049/spec-isolation.spec.luau` pass under `ZN_LUAU_SPECS=run`.
  - Verified all 4 wrapper specs (`c0636`, `c0637`, `c0638`, `c0716`) pass under `ZN_LUAU_SPECS=run` (30 passed, 0 failed).
  - Verified `./zn check c0784` `AC2` (`TestC0784AC2_OverriddenSpecsRetainPinnedContracts`) passes.
  - Confirmed `c0581/docs.spec.luau` fails in `AC1` solely due to `d0785`: on a clean `origin/main` checkout `goaffected` prints nothing so `z-nile/check.sh:400` (`done <<<"$go_sel"`) is skipped and `c0581` passes (8/8); on `R0505` with 8 modified specs `goaffected` returns `./internal/znguards/repoguards`, triggering Bash 3.2's `/tmp` here-string temp file inside `sandbox-exec` before `go test:`/`go build: znlive`/`specs:`. Outside the sandbox, `bash z-nile/check.sh --project z-nile --plan` prints all expected lines.
- Left:
  - Land `d0785` (or authorize editing `z-nile/check.sh` / waiving `c0581` inside `AC1`).
  - Re-run `./zn check c0784`, finish layer `c0784` (`./zn finish c0784`), run Phase 3–5 (`trace.md`, final review, `harvest.md`, `./zn done R0505`).

### Key files
- `z-nile/tests/acceptance/c0116/docs.spec.luau`
- `z-nile/tests/acceptance/c0117/docs.spec.luau`
- `z-nile/tests/acceptance/c0172/narrowed.spec.luau`
- `z-nile/tests/acceptance/c0458/docs.spec.luau`
- `z-nile/tests/acceptance/c0523/ready-stop-start.spec.luau`
- `z-nile/tests/acceptance/c0547/stack-checkdesign-lessons-trace.spec.luau`
- `z-nile/tests/acceptance/c0611/go-and-docs.spec.luau`
- `z-nile/tests/acceptance/f0464/docs.spec.luau`
- `.trackers/z-nile/issues/d0785/d0785.md` (existing backlog defect blocking `c0581` under `AC1`)

### Tried and failed
- Running `./zn check c0784` while `d0785` is unlanded: `AC1` runs `c0581/docs.spec.luau` inside macOS `sandbox-exec`, which invokes `bash z-nile/check.sh --project z-nile --plan` on the dirty/branched tree and hits `d0785`'s Bash 3.2 `<<<` `/tmp` failure at `z-nile/check.sh:400`.
