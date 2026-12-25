# Trace: R0377

Commit: 4f80635faa7bd5603c1b692acb0749aaf99dcddf

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0534:P1: Across z-nile's 16 skills (over 1,100 lines), rules are stated as abstract prose with zero concrete examples of accepted vs. rejected output, leaving unknown whether replacing prose with examples improves `./zn eval` pass rate or reduces prompt token cost. | .trackers/z-nile/issues/active/c0534/c0534.md:30 | .trackers/z-nile/issues/active/c0534/check.sh:37 | z-nile/go/internal/skillexamples/examples_test.go:46 |
| c0534:S1: Once `f0529` (`./zn eval`) lands, run a controlled A/B experiment on `zz-review`, `z-approve`, and `z-design` (the easy `Short note` section) by replacing verbose prose paragraphs inline in each `SKILL.md` with 1 accepted and 1 rejected example totaling at most 60 lines per skill. | .trackers/z-nile/issues/active/c0534/c0534.md:31 | .trackers/z-nile/issues/active/c0534/check.sh:37 | z-nile/go/internal/skillexamples/examples_test.go:80 |
| c0534:S2: Keep the inline examples and slimmed prose only if `./zn eval` shows pass rate increases or token cost decreases with no pass-rate regression; otherwise revert the skill edits and record the experiment result. | .trackers/z-nile/issues/active/c0534/c0534.md:35 | .trackers/z-nile/issues/active/c0534/check.sh:37 | z-nile/go/internal/skillexamples/examples_test.go:114 |
| c0534:AC1: `z-nile/go/internal/skillexamples/examples_test.go`: the experiment record names each skill as kept or reverted, and each kept skill has exactly one accepted and one rejected example within 60 lines while each reverted skill has none | .trackers/z-nile/issues/active/c0534/c0534.md:38 | .trackers/z-nile/issues/active/c0534/check.sh:37 | z-nile/go/internal/skillexamples/examples_test.go:63 |
| c0534:AC2: the promoted specs that quote the three skills still pass | .trackers/z-nile/issues/active/c0534/c0534.md:64 | .trackers/z-nile/issues/active/c0534/check.sh:39 | z-nile/go/internal/skillexamples/examples_test.go:114 |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/skillexamples/examples_test.go | c0534:P1, c0534:S1, c0534:S2, c0534:AC1, c0534:AC2 |
