# Trace: R0602

Commit: 8f691f3207c3a17bd015024c7923f54d51b3cfae

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0867:P1: Cache canonicalDir and openNative per session in internal/gitx | .trackers/z-nile/issues/active/c0867/c0867.md:41 | .trackers/z-nile/issues/active/c0867/check.sh:54 | z-nile/go/internal/gitx/session.go:177 |
| c0867:AC1: session caches canonicalDir and openNative with >=3x fewer allocations, parity with git, and uncached no-session Native | .trackers/z-nile/issues/active/c0867/c0867.md:41 | .trackers/z-nile/issues/active/c0867/check.sh:54 | z-nile/go/internal/gitx/session.go:221 |
| c0867:AC2: session invalidates on mutating gitx ops, InvalidateSession, Reader stamp mismatch (c0858), and end(), with fail-closed IsReadOnlyGitArgs | .trackers/z-nile/issues/active/c0867/c0867.md:59 | .trackers/z-nile/issues/active/c0867/check.sh:55 | z-nile/go/internal/gitx/session.go:316 |
| c0867:AC3: cli.GitRun uses session cache, eliminates double Native pass on fallthrough, and invalidates on mutating commands | .trackers/z-nile/issues/active/c0867/c0867.md:72 | .trackers/z-nile/issues/active/c0867/check.sh:56 | z-nile/go/internal/cmd/cli/env.go:57 |
| c0867:AC4: gofmt, go vet, sigguard, touched Go package suites, and f0643 reader/hygiene checks pass | .trackers/z-nile/issues/active/c0867/c0867.md:78 | .trackers/z-nile/issues/active/c0867/check.sh:57 | z-nile/go/internal/gitx/session.go:17 |
| c0867:AC5: none | .trackers/z-nile/issues/active/c0867/c0867.md:174 | .trackers/z-nile/issues/active/c0867/check.sh:57 | z-nile/go/internal/gitx/session.go:17 |
| c0867:AC6: none | .trackers/z-nile/issues/active/c0867/c0867.md:177 | .trackers/z-nile/issues/active/c0867/check.sh:57 | z-nile/go/internal/gitx/session.go:17 |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/cli/cli_test.go | c0867:AC3, c0867:AC4 |
| z-nile/go/internal/cmd/cli/env.go | c0867:AC3 |
| z-nile/go/internal/cmd/dispatch/gitguard.go | c0867:AC2, c0867:AC4 |
| z-nile/go/internal/gitx/memo.go | c0867:P1, c0867:AC1, c0867:AC3 |
| z-nile/go/internal/gitx/native.go | c0867:P1, c0867:AC1, c0867:AC2 |
| z-nile/go/internal/gitx/native_test.go | c0867:AC1, c0867:AC2, c0867:AC4 |
| z-nile/go/internal/gitx/nativewrite.go | c0867:AC2 |
| z-nile/go/internal/gitx/plumbing.go | c0867:AC1, c0867:AC2 |
| z-nile/go/internal/gitx/reader.go | c0867:P1, c0867:AC1, c0867:AC2 |
| z-nile/go/internal/gitx/reader_test.go | c0867:AC2, c0867:AC4 |
| z-nile/go/internal/gitx/session.go | c0867:P1, c0867:AC1, c0867:AC2, c0867:AC4 |
| z-nile/go/internal/gitx/session_test.go | c0867:AC1, c0867:AC2, c0867:AC4 |
