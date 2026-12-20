# Trace: R0363

Commit: 33a00f7497cc06546d31a0367f527af570068695

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0696:P1: `z-nile/go/internal/cmd/stagegate/stagegate.go` lines 666–741 (`audited`) export the entire ~103 MB `.trackers/` tree and run `git add -A` **twice** per `./zn land --prep` (once for `main`, once for `merged`). This generates thousands of VFS file events feeding `fseventsd` (contributing to 39 GB RAM leak / 187% CPU) and times out under `defaultGitTimeout = 30s` whenever machine load spikes (as seen on `c0664`: 3 consecutive timeouts at load 54.5 and a 4th at load 83.75). | .trackers/z-nile/issues/active/d0696/d0696.md:36-44 | .trackers/z-nile/issues/active/d0696/check.sh:77-78 | z-nile/go/internal/cmd/stagegate/stagegate.go:660-710, z-nile/go/internal/cmd/audit/source.go:227-370 |
| d0696:S1: Go only, no Luau: stop `stagegate.audited` from exporting and running `git add -A` on the entire ~103 MB `.trackers/` tree twice per `land --prep` (audit directly from the git tree / bare object store or reuse a single staged index/delta), eliminating the file-write storm and 30s timeout; add a Go test verifying `land --prep` passes audit without double-exporting `.trackers/`. | .trackers/z-nile/issues/active/d0696/d0696.md:46-108 | .trackers/z-nile/issues/active/d0696/check.sh:76-79 | z-nile/go/internal/cmd/audit/source.go:227-393, z-nile/go/internal/cmd/stagegate/stagegate.go:660-710, z-nile/go/internal/cmd/dispatch/gate.go:397-407 |
| d0696:AC1: `audit.NewTreeCache` and `audit.OpenTree` read commit and raw tree objects in memory matching disk `RunAudit` and `Membership`, serve `ReadFile` for audited files, fail closed on invalid revisions, and reuse cached blob OIDs across revisions. | .trackers/z-nile/issues/active/d0696/d0696.md:48-87 | .trackers/z-nile/issues/active/d0696/check.sh:76 | z-nile/go/internal/cmd/audit/source.go:16-393, z-nile/go/internal/cmd/audit/audit_test.go:175-377 |
| d0696:AC2: `stagegate.Audit` and `dispatch.backstop` audit `main` and `merged` (commit and raw tree OIDs) directly from git objects with zero scratch files in `home` and zero `git archive`/`init`/`add` or `tar` calls, preserving baseline-delta, raft membership, and fail-closed checks. | .trackers/z-nile/issues/active/d0696/d0696.md:96-108 | .trackers/z-nile/issues/active/d0696/check.sh:77 | z-nile/go/internal/cmd/stagegate/stagegate.go:660-710, z-nile/go/internal/cmd/stagegate/stagegate_test.go:57-167, z-nile/go/internal/cmd/dispatch/gate.go:397-407 |
| d0696:AC3: End-to-end `zn land --prep` passes audit with zero `git archive`/`init`/`add` or `tar` calls and cleans its stage, while refusing a staged prep that introduces an audit error. | .trackers/z-nile/issues/active/d0696/d0696.md:37-44, .trackers/z-nile/issues/active/d0696/d0696.md:96-103 | .trackers/z-nile/issues/active/d0696/check.sh:78 | z-nile/go/internal/cmd/stagegate/stagegate.go:255, z-nile/go/internal/cmd/stagegate/stagegate.go:660-710, z-nile/go/internal/cmd/audit/source.go:227-393 |
| d0696:AC4: Touched packages pass `audit`/`stagegate`/`dispatch` tests and `zz-arch` Rule 2 checks, and `dispatch/gate.go` delegates to `stagegate.Audit` without duplicated `audited`/`untar` helpers. | .trackers/z-nile/issues/active/d0696/d0696.md:67-73, .trackers/z-nile/issues/active/d0696/d0696.md:103-108 | .trackers/z-nile/issues/active/d0696/check.sh:79 | z-nile/go/internal/cmd/audit/source.go:16-393, z-nile/go/internal/cmd/stagegate/stagegate.go:660-710, z-nile/go/internal/cmd/dispatch/gate.go:397-407 |
| d0696:AC5: (none) | .trackers/z-nile/issues/active/d0696/d0696.md:299 (vacuous: no Judged criteria; tool derives a row from "(none)") | .trackers/z-nile/issues/active/d0696/check.sh:79 (vacuous: no Judged criteria) | z-nile/go/internal/cmd/stagegate/stagegate.go:660 (vacuous: no Judged criteria) |
| d0696:AC6: (none) | .trackers/z-nile/issues/active/d0696/d0696.md:302 (vacuous: no Observed criteria; tool derives a row from "(none)") | .trackers/z-nile/issues/active/d0696/check.sh:79 (vacuous: no Observed criteria) | z-nile/go/internal/cmd/stagegate/stagegate.go:660 (vacuous: no Observed criteria) |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/audit/audit_test.go | d0696:AC1, d0696:AC4 |
| z-nile/go/internal/cmd/audit/source.go | d0696:P1, d0696:S1, d0696:AC1, d0696:AC2, d0696:AC3, d0696:AC4 |
| z-nile/go/internal/cmd/dispatch/gate.go | d0696:S1, d0696:AC2, d0696:AC4 |
| z-nile/go/internal/cmd/stagegate/stagegate.go | d0696:P1, d0696:S1, d0696:AC2, d0696:AC3, d0696:AC4 |
| z-nile/go/internal/cmd/stagegate/stagegate_test.go | d0696:AC2, d0696:AC4 |
