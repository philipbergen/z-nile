# Review 001: R0346 (final mode)
Inputs: afb6e37ec754c58abd8a9f62aa9a4de4d1749156, 122f16cf7a; `.trackers/z-nile/rafts/active/R0346/R0346.md`, `.trackers/z-nile/rafts/active/R0346/trace.md`, `.trackers/z-nile/issues/active/c0695/c0695.md`, `.trackers/z-nile/issues/active/c0695/check.sh`, `z-nile/tests/acceptance/d0605/watch-extend.spec.luau`

No findings.

## Checks
- **Trace**: `trace.md` filled and verified with `./zn trace R0346 --check` (`ok: R0346`).
- **Correctness**: `watchMissDocsOnMain` in `z-nile/tests/acceptance/d0605/watch-extend.spec.luau` falls back to matching `slug: watch-map-miss` with frontmatter `type: chore` and `tributary: gate` when no legacy `watch-miss-pickman-tests-unit-miss-spec-luau` doc is present, preserving all `Live.luau` / `Gone.luau` / `Other.luau` assertions in case 1 and keeping cases 2–4 intact. Verified with `./zn check c0695` and `z-nile/check.sh --affected` (`GATE PASSED (affected)`).
- **Sequestration**: `git diff --find-renames=100% --name-status origin/main...HEAD` on sequestered paths is empty.
- **Weak tests**: Case 1 still checks `watch-net` stdout, `miss.watch.txt` exact content, `watch-check` exit status, and ticket body contents; cases 2–4 still assert zero watch-miss docs and one `suite-red` defect.
- **Design adherence & unreviewed easy design**: `c0695` (`risk: easy`) matches its capture and `### Short note`; no `Level:` raise needed.
- **Architecture rules & simplification**: Minimal 22-line helper update in a strict Luau spec; stylua and selene clean.
- **Performance**: One additional `git grep` inside a small fixture only when the legacy slug is absent.
- **Repository safety & bounded commands**: All git calls run inside the `.cache/` fixture `f.main`; no unbounded commands or guard changes.
- **Overrides & Mutants**: `Overrides: z-nile/tests/acceptance/d0605/watch-extend.spec.luau (c0695)` names the modified promoted spec; `risk: easy` spec-only change does not require `mutants.md`.
- **Ruling line & Evidence verification**: No ruling lines in diff; verification log matches observed command output.

## Judged criteria (final mode)
- None.

Verdict: approve
