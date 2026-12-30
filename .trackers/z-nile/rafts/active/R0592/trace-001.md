# Trace: R0592

Commit: 43d9a86e4cce8376fda0dda4d5459a89e6d70574

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0849:P1: Question answer UI treats evidence bullets as options, drops Option A/B/C text, and renders raw markdown |  |  |  |
| d0849:AC1: questions.Parse restricts option extraction to alternatives/options subsections while preserving evidence, other headings, fenced blocks, and headingless legacy docs |  |  |  |
| d0849:AC2: questions.Parse preserves option description and nested detail/trade-off bullets (including numbered options in alternatives) with backwards-compatible Key/Label/Cost and ApplyAnswers |  |  |  |
| d0849:AC3: renderOwnerQuestionForm renders sec.prompt, q.raw, opt.label, opt.description, and opt.details via safe markdown with XSS escaping, zero nested interactives, and working submission |  |  |  |
| d0849:AC4: existing f0482, f0580, and internal/questions regressions pass |  |  |  |
| d0849:AC5: none |  |  |  |
| d0849:AC6: OC1: Optional visual check in a browser (`./zn app --owner`, open an unanswered question such as `R0319`) confirming evidence bullets render cleanly in the prompt, Options A/B/C show descriptions and trade-off bars, and dark mode contrast is legible. |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/app/live.js |  |
| z-nile/go/internal/questions/questions.go |  |
| z-nile/go/internal/questions/questions_test.go |  |
