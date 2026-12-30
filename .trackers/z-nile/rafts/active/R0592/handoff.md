## 2026-12-30, d0849, step
### Decided and why
- Implemented the `d0849` design verbatim: added optional `Description` and `Details` fields to `SectionOption`, restricted option parsing to alternatives/options subsections with fence and nested-bullet handling and numbered options inside explicit option subsections in `z-nile/go/internal/questions/questions.go`, and reused `mdMake(esc)` (`qMd`) via `renderQMdBlock`/`renderQMdInline` in `z-nile/app/live.js` with gold-e CSS tokens and contrast pairs.
- Added `TestParseSubsectionFilteringDescriptionsAndDetails` in `z-nile/go/internal/questions/questions_test.go` (red first, then green).
- Mutants skipped because `z-nile/settings.toml` sets `[gate] mutants = "suspended"`.
- Stopped after two `zn finish d0849` runs failed `preflight static` purely on host-load contention (unrelated Go packages hitting 5m0s timeouts and `signal: killed` on `git init`/`clone`/`commit`/`push`), with all `d0849` checks green.

### Done and left
- Done: `d0849` code and tests committed on `R0592/1/d0849` (PR #1790). `zn check d0849` passes 4/4. `go -C z-nile/go test -count=1 ./internal/questions ./internal/cmd/livefacts ./internal/cmd/approve ./internal/trackerindex` passes. `app-live.node.js`, `app-md.node.js`, `app-surfaces.node.js`, `gofmt`, `go vet`, `go build (znlive)`, and `go build (zn)` pass. `Verification log` updated in `d0849.md`.
- Left: Re-run `zn finish d0849` once host load eases (or the machine is rebooted — `data.kalloc.1024` is at 5.98M elements vs 5M warn), then run Phase 3–5 (whole-raft verification, `zn trace R0592`, final review, `zn done R0592`).

### Key files
- `z-nile/go/internal/questions/questions.go`
- `z-nile/go/internal/questions/questions_test.go`
- `z-nile/app/live.js`
- `.trackers/z-nile/issues/active/d0849/d0849.md`

### Tried and failed
- `zn finish d0849` (twice): both passed `d0849 check.sh` (4/4), node app checks, `gofmt`, `go vet`, `internal/questions`, `internal/trackerindex`, and both Go builds, but `preflight static`'s parallel `go test` failed with 5m0s package timeouts and `signal: killed` on `git` subprocesses in unrelated packages (`cmd/zn`, `cmd/znlive`, `internal/cmd/{approve,dispatch,done,eval,mergeready,model,sync,work}`, `internal/livecmd`, `internal/publish`). Do not retry without reduced host load / reboot or passing `-p`/lower parallelism.
