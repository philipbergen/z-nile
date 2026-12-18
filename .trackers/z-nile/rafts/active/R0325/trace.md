# Trace: R0325

Commit: ec133a3fe950debb24ae7813041c0ed10b93ad99

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0644:P1: Run porttest's golden and host-refusal cases on a fixture template built once per test binary, in parallel, changing z-nile/go/internal/porttest and its promoted copy z-nile/tests/acceptance/c0594 byte for byte alike with every golden unchanged (after c0524; f0615 depends on it) |  |  |  |
| c0644:AC1: Both copies of `port_golden_test.go`, `port_cases_test.go`, and `port_cases_run_test.go` are byte-identical and stdlib-only, place the template behind a second `sync.Once` (`portTplOnce`) removed in `TestMain`, use the OS copy dispatch (darwin `clonefileat`, Linux `--reflink=auto`, `cp -Rp` fallback) and a legal measured semaphore, carry `f0615`'s parallel/serial and outside-read annotations, preserve `c0633`'s two exact anchors, and leave every golden and product file untouched. |  |  |  |
| c0644:AC2: The template builds once under concurrent callers, copies are isolated with `main/.git/config`, `main/.git/FETCH_HEAD`, `origin.git/config`, and `other/.git/config` rewritten, `portCopyTree` refuses existing destinations, `portAuditTemplate` catches unlisted path/symlink leaks, `portIsXcrunGitShim`/`portPreferRealGitPath` behave as `d0634` specifies, and `TestMain` removes `tpl-*` on exit (all under `go test -race`). |  |  |  |
| c0644:AC3: Every golden case and all 24 `TestPortHostRefusal` parallel command subtests pass with zero skips under `pickman_signal_jail` in both `z-nile/go/internal/porttest` and standalone `z-nile/tests/acceptance/c0594`. |  |  |  |
| c0644:AC4: Both copies of the three porttest files and the acceptance `.go` files are `gofmt`-clean, `internal/porttest` passes `go vet`, `cmd/sigguard`, and `linux/amd64` + `linux/arm64` cross-compilation, and `acceptance/` holds no `.luau` files. |  |  |  |
| c0644:AC5: none |  |  |  |
| c0644:AC6: none |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/porttest/port_golden_test.go |  |
| z-nile/tests/acceptance/c0594/port_golden_test.go |  |
