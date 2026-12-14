---
title: No statement exists only to keep an import or a symbol alive
when: build
tags: [go, dead-code, imports, hygiene]
check: Does the diff add any `_ = <expr>` or `var _ =` line, or a call whose result is discarded, that exists only so an import or a helper stays used; and if so, is the import, or the helper, deleted instead?
recurs: R0269 final-review-001 F4
---
Wave B left three `var _ =` lines (R0269 F4); Wave C kept `_ = slices.Contains(ids, "")` in `ready.go` (R0273 final-review-001 F9). `go vet` and the compiler accept both, so no check catches them, and a reader takes the line for logic.

**How to apply:** when the compiler reports an unused import or symbol after an edit, delete the import or the symbol; grep the diff for `_ = ` and `var _ =` before finishing a layer.
