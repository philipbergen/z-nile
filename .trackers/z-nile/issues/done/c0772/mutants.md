| rule | spec :: case | mutant | result |
| --- | --- | --- | --- |
| 1. CRLF normalization | `z-nile/go/internal/cmd/checkdesign/checkdesign_test.go` :: `TestPassLineAnchorGuardRejections/crlf_line_endings_still_rejected` | `strings.ReplaceAll(checkSh, "\r\n", "\n\n")` (breaks 1-indexed line numbering on CRLF; note `norm := checkSh` is equivalent under Go RE2 because `\s` matches `\r`) | killed |
| 2. Comment stripping | `z-nile/go/internal/cmd/checkdesign/checkdesign_test.go` :: `TestPassLineAnchorGuardAcceptances/commented_out_grep_and_anchored_test` | `return line` at top of `stripShellComment` | killed |
| 3. Anchored-test trigger | `z-nile/go/internal/cmd/checkdesign/checkdesign_test.go` :: `TestPassLineAnchorGuardAcceptances/prefix_pattern_without_trailing_dollar` | `if false && !hasAnchored` | killed |
| 4. Per-function stripped-variable scoping | `z-nile/go/internal/cmd/checkdesign/checkdesign_test.go` :: `TestPassLineAnchorGuardRejections/cross_function_reset_catches_second_helper` | `_ = stripped` instead of `clear(stripped)` | killed |
| 5. Trailing-`$` strip recognition | `z-nile/go/internal/cmd/checkdesign/checkdesign_test.go` :: `TestPassLineAnchorGuardAcceptances/strip_percent_escaped_dollar` | `_ = m` instead of `stripped[m[1]] = true` | killed |
| 6. Offending `grep` detection | `z-nile/go/internal/cmd/checkdesign/checkdesign_test.go` :: `TestPassLineAnchorGuardRejections/plain_strip_caret_with_anchored_test` | `if false && !stripped[v]` | killed |
| 7. Refusal wiring | `z-nile/go/internal/cmd/checkdesign/checkdesign_test.go` :: `TestPassLineAnchorGuardRejections/plain_strip_caret_with_anchored_test` | `_ = input.CheckSh` instead of `checkPassLineAnchor(input.CheckSh, &out)` | killed |
