# Trace: R0295

Commit: a62f3217d605307939a0f892ceb3362dbcd8413b

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0535:P1: The done-tree affected gate ran all 388 z-nile spec files for R0239, whose diff adds only a root README.md and tracker files, although its own `--affected` checks selected no spec. | .trackers/z-nile/issues/active/d0535/d0535.md:53 | .trackers/z-nile/issues/active/d0535/check.sh:89 | z-nile/go/internal/cmd/deliveryutil/layergit_ext.go:504 |
| d0535:S1: On the done tree, a raft whose diff selects no spec runs no spec, the whole-suite fallback that R0239 hit is removed for that case, and a bounded run that fails names the failing spec as its cause instead of "stopped at the CPU limit". | .trackers/z-nile/issues/active/d0535/d0535.md:53 | .trackers/z-nile/issues/active/d0535/check.sh:89 | z-nile/go/internal/cmd/deliveryutil/layergit_ext.go:504 |
| d0535:AC1: `./zn done` gates the done tree with plain `z-nile/check.sh --affected` (no `--base`) after `main` gained code in the raft's blast radius, both for a root README raft and for a code raft. | .trackers/z-nile/issues/active/d0535/d0535.md:53 | .trackers/z-nile/issues/active/d0535/check.sh:89 | z-nile/go/internal/cmd/done/done.go:883 |
| d0535:AC2: `zn run` keeps a multi-process direct executable's exit `1` with a CPU note (never exit `125` / `"stopped at the CPU limit"`) and returns exit `125` for `128+SIGXCPU`. | .trackers/z-nile/issues/active/d0535/d0535.md:41 | .trackers/z-nile/issues/active/d0535/check.sh:90 | z-nile/tests/run.luau:581 |
| d0535:AC3: a failing spec run prints `failed: <spec file>` for each failed or unloadable spec file, in input order, on the lines immediately before its summary, which stays the last line; a passing run prints none. | .trackers/z-nile/issues/active/d0535/d0535.md:73 | .trackers/z-nile/issues/active/d0535/check.sh:91 | z-nile/tests/run.luau:581 |
| d0535:AC4: `z-nile/skills/zz-execute/SKILL.md` Phase 5 step 2 states the done gate selects specs from the done tree's own changes (never from what `main` gained since the fork), and `z-nile/skills/zz-test/SKILL.md` Bounded commands states direct executables keep status `1` and only `128+SIGXCPU` (or Rokit single-process kills) exit `125`. | .trackers/z-nile/issues/active/d0535/d0535.md:81 | .trackers/z-nile/issues/active/d0535/check.sh:92 | z-nile/go/internal/cmd/deliveryutil/layergit_ext.go:504 |
| d0535:AC5: existing Go `deliveryutil`, `done`, `run`, and `reap` package tests and promoted `d0331/docs.spec.luau` and `c0191/docs.spec.luau` stay green. | .trackers/z-nile/issues/active/d0535/d0535.md:141 | .trackers/z-nile/issues/active/d0535/check.sh:93 | z-nile/go/internal/cmd/deliveryutil/deliveryutil_test.go:189 |
| d0535:AC6: none | .trackers/z-nile/issues/active/d0535/d0535.md:169 | .trackers/z-nile/issues/active/d0535/check.sh:95 | z-nile/go/internal/cmd/deliveryutil/layergit_ext.go:504 |
| d0535:AC7: none | .trackers/z-nile/issues/active/d0535/d0535.md:172 | .trackers/z-nile/issues/active/d0535/check.sh:95 | z-nile/go/internal/cmd/deliveryutil/layergit_ext.go:504 |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/deliveryutil/deliveryutil_test.go | d0535:AC1, d0535:AC5 |
| z-nile/go/internal/cmd/deliveryutil/layergit_ext.go | d0535:P1, d0535:S1, d0535:AC1, d0535:AC4 |
| z-nile/go/internal/cmd/done/done.go | d0535:P1, d0535:S1, d0535:AC1 |
| z-nile/tests/run.luau | d0535:S1, d0535:AC2, d0535:AC3 |
