# Harvest: R0622

- final-review-001 F1 (erred z-design): one-off: `ExtractTicketQuery` omitted code-fence tracking when scanning `## ` headings; fixed by reusing `fenceOf`/`fenceCloseRe` from `lessons.go`.
- final-review-001 F2 (erred z-design): one-off: pairwise `1e-12` epsilon check in `sort.Slice` violated strict weak ordering; fixed with `math.Round(score*1e12)` quantized sort keys.
- final-review-001 F3 (erred zz-test, upstream z-design): zz-test/no-vacuous-pass
- questions.md Q1 (erred zz-execute): one-off: host load saturation and elevated `data.kalloc.1024` during concurrent sibling rafts caused unrelated Go package timeouts in `zn finish c0516`; resolved after sibling rafts R0623 and R0625 landed.
