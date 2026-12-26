# Review 002: c0291 (design mode)
Inputs: stage `/Users/philipbergen/code/pickman/.cache/plumbing/c0291` (base `ee9af69d2e4f47c76ffbfdd12b3407eaf6c64db7`: `c0291.md`, `check.sh`, `acceptance/notes_test.go`, `decisions.md`, `design-review-001.md`, `design-refute-001.md`, `harvest.md`); `./zn capture c0291` (`94e3422a`); `taste.md`; `z-nile/go/internal/cmd/lessons/lessons.go`; `z-nile/go/internal/dispatch/chain.go`; `z-nile/go/internal/plumbing/{pack,validate}.go`; `z-nile/go/internal/cmd/stagegate/stagegate.go`; `z-nile/go/internal/dream/lessons.go`; `z-nile/skills/zz-rules/SKILL.md`; `./zn check-design c0291` (exit 0), `./zn decision check c0291` (exit 0), `./zn explain c0291` (exit 1). Design-mode backlog modernization (replaces pre-Go `.spec.luau` files with `acceptance/notes_test.go`; no build-mode sequestered `acceptance/` adaptation applies).

Round 1 answers checked:
- F1–F9: all accepted as incorporated into the modernized Go design (`c0291.md`), `check.sh`, and `acceptance/notes_test.go` (verified on `main`: only `z-nile/skills/zz-rules/SKILL.md` still carries `"writes a new file only when none does"`, 94 lessons carry appended paragraphs, `c0112`/`c0181` are closed, `c0136` is done, `c0361` is absent, and `plumbing.ValidatePrepPaths` emits `"outside the issue's own folder and skill lessons"`).

### F1 [medium] Missing `<issue-dir>/explainer.html` fails `./zn explain c0291`
Where: `.trackers/z-nile/issues/c0291/explainer.html` (absent in stage `.cache/plumbing/c0291/.trackers/z-nile/issues/c0291/`)
Evidence: Running `ZN_STAGE_DIR=/Users/philipbergen/code/pickman/.cache/plumbing/c0291 ./zn explain c0291` exits 1:
```
explainer .trackers/z-nile/issues/c0291/explainer.html
contract 4f3dd9cdd284097da631de80e5928d7c04e686c4990f6a19137d025720041331
- .trackers/z-nile/issues/c0291/explainer.html: has no explainer page; copy z-nile/templates/explainer.html there and explain contract 4f3dd9cdd284097da631de80e5928d7c04e686c4990f6a19137d025720041331
```
Critique: `zz-review` Design mode item 13 and `z-design` step 5.5 require `<issue-dir>/explainer.html` to exist, accurately explain the current contract in plain words with distinct Before/After inline SVG diagrams, list every touched module, present pros/cons for the key choices, and pass `./zn explain c0291`. Round 1 (2026-11-15) could not have seen this because `explainer.html` was added later; the 2026-12-24 Go modernization rewrote the contract without adding the page. The tempting fix is copying the template without removing `class="zn-fill"` or stamping the final contract hash.
Consequences: Adding `explainer.html` does not alter `c0291.md`, `check.sh`, or `acceptance/notes_test.go`, so the contract hash stays `4f3dd9cdd284097da631de80e5928d7c04e686c4990f6a19137d025720041331` unless other files change. The page must follow `taste.md` (philip-bergen.com palette, zero purple, offline-safe).
Recommendation: Copy `z-nile/templates/explainer.html` to `.trackers/z-nile/issues/c0291/explainer.html` in the stage, fill every `zn-fill` section in plain English with distinct Before/After inline SVG diagrams (appending to `<slug>.md` causing merge conflicts vs separate `<slug>/<YYYY-MM-DD>-<label>.md` note files composed by `lessons.Load`/`Compose`), list all five paths from `### Touched modules`, present the pros/cons for D1 and D2, remove every `class="zn-fill"` marker, set `<meta name="zn-contract">` to the contract hash printed by `./zn explain c0291`, and verify `./zn explain c0291` exits 0.
Erred: z-design
Upstream: none

Verdict: changes
