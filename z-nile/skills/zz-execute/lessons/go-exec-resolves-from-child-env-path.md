---
title: Resolve bare executables from child env PATH before exec.Command
when: both
tags: [go, exec, path, host, security]
check: Does every Go helper that accepts an explicit env slice (Options.Env or host.CleanPath) resolve bare command names against env's PATH and dir before calling exec.CommandContext instead of letting Go look up os.Getenv("PATH")?
recurs: R0265 final-review-001 F1
---
In Go, `exec.Command(name, ...)` and `exec.CommandContext(ctx, name, ...)` resolve a bare executable name against the parent process's `os.Getenv("PATH")` at construction time, before `cmd.Env` is assigned.

**Why:** In both `R0265` (`c0521`, `cmd/run` and `cmd/gatequeue`) and `R0266` (`c0546`, `internal/cmd/cli.GitRun`), Go CLI commands received a sanitized or caller-supplied `env []string` (`host.CleanPath` or `Options.Env`) without mutating process-global `os.Environ()`, yet passed a bare command name (`"git"` or a user tool) to `exec.CommandContext`. That bypassed `host.CleanPath` and ignored caller `PATH` overrides whenever the parent process had an untrusted or different `PATH`.

**How to apply:** Whenever a Go helper accepts `env []string` and `env != nil`, look up bare executable names by scanning `filepath.SplitList` of `env`'s `PATH=` value (taking the last `PATH=` entry to match `os/exec.Cmd.Env`, defaulting to `"/usr/bin:/bin"` only when `env` has no `PATH=` key, resolving empty/relative segments against `dir`, and failing closed with `exec.ErrNotFound` when `PATH=""` or no regular executable matches). Pass the resolved path to `exec.CommandContext`, set `cmd.Args[0]` back to the bare name, and pin the behaviour with a unit test that puts a failing decoy executable first on `t.Setenv("PATH", ...)`.
