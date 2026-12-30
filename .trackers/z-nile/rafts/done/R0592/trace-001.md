# Trace: R0592

Commit: 43d9a86e4cce8376fda0dda4d5459a89e6d70574

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0849:P1: Question answer UI treats evidence bullets as options, drops Option A/B/C text, and renders raw markdown | .trackers/z-nile/issues/active/d0849/d0849.md:57 | .trackers/z-nile/issues/active/d0849/check.sh:43, .trackers/z-nile/issues/active/d0849/check.sh:45, .trackers/z-nile/issues/active/d0849/check.sh:47 | z-nile/go/internal/questions/questions.go:175, z-nile/app/live.js:6631 |
| d0849:AC1: questions.Parse restricts option extraction to alternatives/options subsections while preserving evidence, other headings, fenced blocks, and headingless legacy docs | .trackers/z-nile/issues/active/d0849/d0849.md:57 | .trackers/z-nile/issues/active/d0849/check.sh:43 (`TestAC1_ParseRestrictsOptionsToAlternativesSubsection`) | z-nile/go/internal/questions/questions.go:175 |
| d0849:AC2: questions.Parse preserves option description and nested detail/trade-off bullets (including numbered options in alternatives) with backwards-compatible Key/Label/Cost and ApplyAnswers | .trackers/z-nile/issues/active/d0849/d0849.md:57 | .trackers/z-nile/issues/active/d0849/check.sh:45 (`TestAC2_ParsePreservesOptionDescriptionAndDetails`) | z-nile/go/internal/questions/questions.go:14, z-nile/go/internal/questions/questions.go:129, z-nile/go/internal/questions/questions.go:240 |
| d0849:AC3: renderOwnerQuestionForm renders sec.prompt, q.raw, opt.label, opt.description, and opt.details via safe markdown with XSS escaping, zero nested interactives, and working submission | .trackers/z-nile/issues/active/d0849/d0849.md:86 | .trackers/z-nile/issues/active/d0849/check.sh:47 (`TestAC3_OwnerQuestionFormRendersSafeMarkdownAndOptionDetails`) | z-nile/app/live.js:4720, z-nile/app/live.js:5036, z-nile/app/live.js:6621, z-nile/app/live.js:6631 |
| d0849:AC4: existing f0482, f0580, and internal/questions regressions pass | .trackers/z-nile/issues/active/d0849/d0849.md:139 | .trackers/z-nile/issues/active/d0849/check.sh:49 (`TestAC4_ExistingQuestionRegressionsGreen`) | z-nile/go/internal/questions/questions.go:129, z-nile/go/internal/questions/questions_test.go:131, z-nile/app/live.js:6631 |
| d0849:AC5: none | .trackers/z-nile/issues/active/d0849/d0849.md:154 | .trackers/z-nile/issues/active/d0849/check.sh:43 | z-nile/go/internal/questions/questions.go:175 |
| d0849:AC6: OC1: Optional visual check in a browser (`./zn app --owner`, open an unanswered question such as `R0319`) confirming evidence bullets render cleanly in the prompt, Options A/B/C show descriptions and trade-off bars, and dark mode contrast is legible. | .trackers/z-nile/issues/active/d0849/d0849.md:157 | .trackers/z-nile/issues/active/d0849/check.sh:47 | z-nile/app/live.js:4720, z-nile/app/live.js:6631 |

## Source files

| file | claims |
|---|---|
| z-nile/app/live.js | d0849:P1, d0849:AC3, d0849:AC4, d0849:AC6 |
| z-nile/go/internal/questions/questions.go | d0849:P1, d0849:AC1, d0849:AC2, d0849:AC4, d0849:AC5 |
| z-nile/go/internal/questions/questions_test.go | d0849:AC1, d0849:AC2, d0849:AC4 |
