## 2026-12-27, c0838, step
### Decided and why
- Implemented `--go` mode (with `--go-dir`, `--go-prefix`, `--repo-root`) in `z-nile/go/internal/cmd/affected/affected.go` calling `goaffected.LoadGraph` and `goaffected.Select` directly without requiring `projects.toml`.
- Wrote `TestGoFlag` red first, confirmed failure, implemented, and confirmed `go test -v ./internal/cmd/affected` passes (0.278s).
- Updated `z-nile/check.sh` line 383–385 to check `-x ./zn` and call `./zn affected --go --repo-root "$root_dir"`.
### Done and left
- Done: implementation and unit tests in `affected.go`, `affected_test.go`, and `z-nile/check.sh`.
- Left: `zn check c0838` fails because the sequestered `.trackers/z-nile/issues/active/c0838/check.sh` runs `cd z-nile/go` after `ac.sh` has already `cd`'d into `z-nile/`. Cannot edit `check.sh` during execution; escalated in `questions.md`.
### Key files
- `z-nile/go/internal/cmd/affected/affected.go`
- `z-nile/go/internal/cmd/affected/affected_test.go`
- `z-nile/check.sh`
- `.trackers/z-nile/issues/active/c0838/check.sh`
### Tried and failed
- `zn check c0838` failed with `bash: line 0: cd: z-nile/go: No such file or directory`.
