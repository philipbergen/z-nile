# Trace: R0590

Commit: d5a2d1f3d92b5952a0412c473006d5d367b96137

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0846:P1: Clean up 12 residual non-done 'land' phrases in skills and internal/plumbing | .trackers/z-nile/issues/active/c0846/c0846.md:50 | .trackers/z-nile/issues/active/c0846/check.sh:73; .trackers/z-nile/issues/active/c0846/check.sh:74 | z-nile/go/internal/plumbing/pack.go:43; z-nile/go/internal/plumbing/stage.go:247; z-nile/go/internal/plumbing/validate.go:41 (plus 6 skill-prose lines in z-raft and zz-rules SKILL.md) |
| c0846:AC1: the 6 residual non-done land skill-prose lines in z-raft and zz-rules use merge/publish wording | .trackers/z-nile/issues/active/c0846/c0846.md:53 | .trackers/z-nile/issues/active/c0846/check.sh:73 | z-nile/go/internal/plumbing/pack.go:43 (skill prose edited in z-raft and zz-rules SKILL.md; trace source list tracks Go files only) |
| c0846:AC2: the 6 distinct plumbing refusal strings across 7 lines in pack.go, stage.go, and validate.go use publish/merge wording and bare zn | .trackers/z-nile/issues/active/c0846/c0846.md:64 | .trackers/z-nile/issues/active/c0846/check.sh:74 | z-nile/go/internal/plumbing/pack.go:43; z-nile/go/internal/plumbing/stage.go:247; z-nile/go/internal/plumbing/validate.go:41; z-nile/go/internal/plumbing/validate.go:44; z-nile/go/internal/plumbing/validate.go:68; z-nile/go/internal/plumbing/validate.go:106; z-nile/go/internal/plumbing/validate.go:141 |
| c0846:AC3: none | .trackers/z-nile/issues/active/c0846/c0846.md:146 | .trackers/z-nile/issues/active/c0846/check.sh:73 | z-nile/go/internal/plumbing/pack.go:43 (Judged section is "none") |
| c0846:AC4: none | .trackers/z-nile/issues/active/c0846/c0846.md:149 | .trackers/z-nile/issues/active/c0846/check.sh:74 | z-nile/go/internal/plumbing/pack.go:43 (Observed section is "none") |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/plumbing/pack.go | c0846:P1, c0846:AC2 |
| z-nile/go/internal/plumbing/stage.go | c0846:P1, c0846:AC2 |
| z-nile/go/internal/plumbing/validate.go | c0846:P1, c0846:AC2 |
