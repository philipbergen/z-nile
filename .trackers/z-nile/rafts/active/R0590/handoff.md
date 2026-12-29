## 2026-12-28, c0846, step

### Decided and why
- Applied all 13 exact wording replacements (+13/-13 lines across 5 files) from `c0846.md` after confirming `c0372`/`R0500` are in `done/`.
- Did not bypass or modify `pickman_signal_jail`, `z-nile/lib/fence.sh`, or any sequestered `check.sh`. Stopped cleanly with `questions.md` and a `BLOCKED:` PR comment because this Antigravity outer sandbox blocks nested `/usr/bin/sandbox-exec` and `ps`.

### Done and left
- Done: started `R0590/1/c0846` (PR #1784), ran `wording_test.go` red then green directly via `go test`, verified `gofmt`, `zn skills --check`, `go vet`, `go build` (`zn`, `znlive`), and `go test ./internal/plumbing ./internal/cmd/stagegate ./internal/cmd/land ./internal/modtest`. Committed the 5-file wording change on `R0590/1/c0846`.
- Left: run `zn check c0846`, `zn finish c0846`, `zn trace R0590` + commit `trace.md`, run the final adversarial review (`final-review-001.md`), confirm harvest, and run `zn done R0590` (or re-dispatch on a CLI/host where `pickman_signal_jail` can run).

### Key files
- `z-nile/skills/z-raft/SKILL.md`
- `z-nile/skills/zz-rules/SKILL.md`
- `z-nile/go/internal/plumbing/pack.go`
- `z-nile/go/internal/plumbing/stage.go`
- `z-nile/go/internal/plumbing/validate.go`
- `.trackers/z-nile/issues/active/c0846/c0846.md`
- `.trackers/z-nile/issues/active/c0846/acceptance/wording_test.go`

### Tried and failed
- `zn check c0846`, `z-nile/check.sh --static` (`go test (z-nile/go)` step), and `zn finish c0846` all exited 1 with: `signal-jail: signal confinement could not be enforced on macOS (/usr/bin/sandbox-exec unavailable or outer sandbox does not confine signals); refusing to start`.
