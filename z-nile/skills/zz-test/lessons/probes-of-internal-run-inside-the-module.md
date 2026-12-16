---
title: A probe of znile/internal runs inside a copy of the module, never as a module of its own
when: design
tags: [go, acceptance, probes]
check: Does any acceptance probe import a znile/internal/* package from a module of its own (a go.mod with `replace znile => ...`), or from a command-line test file outside z-nile/go? Has each probe been compiled once in prep (`go vet` in the place check.sh runs it), so the only build failure left is a package the issue creates?
---
Go lets only code inside the `znile` tree import `znile/internal/*`. A probe written as its own module (`module xprobe`, `replace znile => <z-nile/go>`, `require znile v0.0.0`) fails with `use of internal package znile/internal/gitx not allowed` before any test runs, whatever the implementation does, so its acceptance check can never pass. A command-line test file outside z-nile/go has the same limit.

**Why:** f0618 design round 1 (2026-12-16): all seven sequestered specs embedded their Go probes as separate modules importing `znile/internal/{gitx,plumbing,publish,trackerstate}`; a one-line bounded probe showed Go refuses the import (f0618 E5). f0617's prepared specs (`trackerindex`, `statebus`, `hot-znlive`, `cli-status-claims`, `cli-spend-broker`) use the same shape.

**How to apply:** put an in-package probe into a copy of `z-nile/go` under the home's `.cache` (as `c0520`'s promoted specs and f0618's `check.sh` do: copy once, drop each probe into the package it tests, `go test -run ^TestF<id>AC<n>_ ./<pkg>` in `pickman_signal_jail`), and keep black-box probes to the built `zn` binary and files on disk. Compile every probe in prep (`go vet` in that copy) and record it under Unknowns & experiments; only a missing package the issue itself creates may fail the build.
