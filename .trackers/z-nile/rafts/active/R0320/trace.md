# Trace: R0320

Commit: 462ca1dc7b9e84bd1630681e4d0fc0c6f6d780c9

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0645:P1: Final review on the claude CLI resolves to `claude-fable-5-2` at normal and risky levels because `[roles.final-review]` in `.models.toml:90` pins it, instead of agy's `gemini-4-carbon` ids. | .trackers/z-nile/issues/active/c0645/c0645.md:31 | .trackers/z-nile/issues/active/c0645/check.sh:26 (runs TestC0645FinalReviewCarbon) (reads preset rows only, see final review F1, F3) | .models.toml:91 (inert, see final review F1) |
| c0645:S1: Final review uses agy's `gemini-4-carbon-medium` at easy and normal risk and `gemini-4-carbon-high` at risky, set in a final-review-only mapping that changes the `[roles.final-review]` pin and the `z-nile/go/internal/setup/models.go:522-526` claude entries to match (the agy entry at `models.go:501` says `argon-high` for normal and must be made to match too), a fallback run to any other model counts as a violation and fails the check, and the specs that assert the old final-review CLI and model are updated in the same change. | .trackers/z-nile/issues/active/c0645/c0645.md:32 | .trackers/z-nile/issues/active/c0645/check.sh:26 (runs TestC0645FinalReviewCarbon) (no resolution or fallback case, see final review F2, F3) | z-nile/go/internal/setup/models.go:499 |
| c0645:AC1: `z-nile/go/internal/setup/finalreview_test.go`: final review resolves to agy's `gemini-4-carbon-medium` at easy and normal and `gemini-4-carbon-high` at risky, on the agy preset and the claude preset's rows, and to no other model or CLI. | .trackers/z-nile/issues/active/c0645/c0645.md:65 | .trackers/z-nile/issues/active/c0645/check.sh:26 (runs TestC0645FinalReviewCarbon) | z-nile/go/internal/setup/models.go:522 |

## Source files

| file | claims |
|---|---|
| .models.toml | c0645:P1, c0645:S1 |
| z-nile/go/internal/setup/finalreview_test.go | c0645:AC1 |
| z-nile/go/internal/setup/models.go | c0645:S1, c0645:AC1 |
