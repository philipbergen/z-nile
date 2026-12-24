# Review 001: R0470 (final mode)
Inputs: `04cd48bbe88d66628410182ea27ba6ffa141121f` (`8694add8ad` trace skeleton), `git diff origin/main...HEAD`, `.trackers/z-nile/rafts/active/R0470/R0470.md`, `.trackers/z-nile/issues/active/c0764/c0764.md`, `.trackers/z-nile/issues/active/c0764/check.sh`, `.trackers/z-nile/issues/active/c0764/acceptance/callers_allowlist_test.go`, `.trackers/z-nile/issues/active/c0764/explainer.html`, `z-nile/tests/acceptance/c0194/callers.spec.luau`, `taste.md`, `z-nile/README.md`, `./zn capture c0764`

No findings.

## Checks reviewed
- **Trace**: Filled `trace.md` and verified `./zn trace R0470 --check --file .../trace.md` -> `ok: R0470`.
- **Correctness**: Diff adds the exact single line `['mktemp -d "${TMPDIR:-/tmp}/zn-plan.XXXXXX"'] = "c0764: temporary plan build/cache dir for d0724 check.sh --plan, removed in EXIT trap",` inside `ALLOWED["z-nile/check.sh"]` at `z-nile/tests/acceptance/c0194/callers.spec.luau:93`, matching `d0724`'s `mktemp -d "${TMPDIR:-/tmp}/zn-plan.XXXXXX"` call verbatim. Verified `./zn check c0764` (proof-cache hit `02aff0347565`), direct `go test -count=1 -v -run '^TestC0764AC1_AllowZnPlanMktemp$'` (`PASS`, 0.009s), `stylua --check` (ok), `selene --quiet` (0 errors, 0 warnings), and `z-nile/check.sh --affected` (format, lint, skills, parity, gofmt, go vet, `repoguards` go test, and `znlive`/`zn` builds all passed; Luau spec runner hit expected nested macOS `sandbox-exec` refusal inside this sandboxed session, while the unsandboxed build log and `results.txt` record all 10 `callers.spec.luau` cases passing).
- **Sequestration**: `git diff --find-renames=100% --name-status origin/main...HEAD` over sequestered `check.sh` and `acceptance/` paths is empty.
- **Weak tests**: `TestC0764AC1_AllowZnPlanMktemp` parses `ALLOWED["z-nile/check.sh"]`, enforces the exact 5-key set with non-empty reasons and no duplicates, and verifies `zn-plan.XXXXXX` does not appear anywhere else in `ALLOWED`. `AC2` enforces `stylua --check`, `selene --quiet`, and `ZN_LUAU_SPECS=run lune run tests/run`.
- **Design adherence & unreviewed design audit (`c0764`, `risk: normal`, no `design-review-NNN.md`)**: Scope matches `./zn capture c0764` and owner ruling Q1-1 on `d0724` (2026-12-24). `c0764.md` includes numbered behavioural rules, `Mutants: mutants.md`, bounded experiments E1–E3 (including stub + negative mutant check), Producer/Consumer/Lifecycle Matrix, and a passing explainer (`./zn explain c0764` -> `ok`). Implementation matches Design verbatim; no risk escalation (`Level:`) needed.
- **Architecture rules, Performance, Code simplification**: Minimal 1-line allowlist entry in a promoted spec; no production code touched, no unnecessary abstraction or runtime overhead.
- **Repository safety & Bounded commands**: Preserves fail-closed scanning in `c0194/callers.spec.luau` (only the exact owner-approved fragment under `z-nile/check.sh` is permitted); `callers_allowlist_test.go` is read-only; no unbounded commands introduced.
- **Regressions & Overrides**: Only promoted spec modified is `z-nile/tests/acceptance/c0194/callers.spec.luau`, declared in `Overrides:` (`c0764.md:103`). Confirmed `./zn affected` and `grep -rlF` match `c0764.md`.
- **Mutants**: Skipped because `origin/main:z-nile/settings.toml` sets `[gate] mutants = "suspended"`.
- **Ruling line, Lessons, Avoid list, Taste, Comprehension goldfish, Evidence verification**: No ruling line added in diff; `./zn lessons mktemp callers acceptance tmp` checked with no violation; no `z-nile/README.md` Avoid entry or `taste.md` rule violated; build evidence verified.

## Judged criteria (final mode)
- None (no judged criteria in `c0764`).

Verdict: approve
