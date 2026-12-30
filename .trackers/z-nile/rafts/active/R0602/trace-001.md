# Trace: R0602

Commit: 8f691f3207c3a17bd015024c7923f54d51b3cfae

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0867:P1: Cache canonicalDir and openNative per session in internal/gitx |  |  |  |
| c0867:AC1: session caches canonicalDir and openNative with >=3x fewer allocations, parity with git, and uncached no-session Native |  |  |  |
| c0867:AC2: session invalidates on mutating gitx ops, InvalidateSession, Reader stamp mismatch (c0858), and end(), with fail-closed IsReadOnlyGitArgs |  |  |  |
| c0867:AC3: cli.GitRun uses session cache, eliminates double Native pass on fallthrough, and invalidates on mutating commands |  |  |  |
| c0867:AC4: gofmt, go vet, sigguard, touched Go package suites, and f0643 reader/hygiene checks pass |  |  |  |
| c0867:AC5: none |  |  |  |
| c0867:AC6: none |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/cli/cli_test.go |  |
| z-nile/go/internal/cmd/cli/env.go |  |
| z-nile/go/internal/cmd/dispatch/gitguard.go |  |
| z-nile/go/internal/gitx/memo.go |  |
| z-nile/go/internal/gitx/native.go |  |
| z-nile/go/internal/gitx/native_test.go |  |
| z-nile/go/internal/gitx/nativewrite.go |  |
| z-nile/go/internal/gitx/plumbing.go |  |
| z-nile/go/internal/gitx/reader.go |  |
| z-nile/go/internal/gitx/reader_test.go |  |
| z-nile/go/internal/gitx/session.go |  |
| z-nile/go/internal/gitx/session_test.go |  |
