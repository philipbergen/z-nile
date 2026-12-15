---
title: A Go test's git fixture shares nothing with the person's git or the agent's session
when: build
tags: [go, tests, fixtures, git, isolation, dispatch]
check: Does every Go test that runs git build its environment from one shared helper (fixture HOME and XDG_CONFIG_HOME, GIT_CONFIG_GLOBAL and GIT_CONFIG_SYSTEM at /dev/null, a <name>@example.invalid identity, the real git with z-nile/bin dropped from PATH), and does it replace, not append after, every inherited setting the command under test reads first (ZN_ACTOR, ZN_VIA, ZN_DISPATCH, ZN_LIVE)? Does a control step that proves a fixture's global config runs name that file in GIT_CONFIG_GLOBAL, rather than only setting HOME after the inherited environment?
recurs: R0269 final-review-001 F2
---
`go test ./...` runs outside the spec runner's jail, so a fixture's git reads the person's `~/.gitconfig` (a signing key, a hooks path, an `insteadOf`) and its commits take whatever identity is set, unless the test's environment says otherwise. Wave B's tests (R0269 F2) and Wave C's (R0273 final-review-001 F6) both passed the real `HOME` and committed as `test@example.com`; each wave fixed its own files, so the next wave copied the old pattern.

Three more ways the session leaks in showed up while fixing it in R0273:
- Under `./zn dispatch`, `PATH` starts with `z-nile/bin`, whose `git` wrapper refuses a push to `main`, a fixture's own bare origin included. The test must run the real git (`ZN_REAL_GIT`, or the first `git` on `PATH` without `z-nile/bin`) and hand the command under test that clean `PATH`, as `rework_test.go` does.
- A fixture `HOME` hides rokit's tool store, so a command that runs `lune` fails ("os error 35"); set `ROKIT_ROOT` to the person's own `~/.rokit` rather than keeping the real `HOME`.
- Commands read the first value of a name: a fixture that appends `ZN_ACTOR=...` after the inherited environment loses to the session's own `ZN_ACTOR` (a test green in the session, red in `./zn check`, which strips it). Drop the inherited value, then set the fixture's.

**How to apply:** use `internal/gittest` (`Env`, which drops an inherited value of every name it is given, so put the settings a fixture needs in its arguments; `RealGit`, `CleanPath`, `Email`) and, for a delivery command, `internal/cmd/deliverytest`, which replaces the session's z-nile settings; verify once with a hostile `GIT_CONFIG_GLOBAL` (`commit.gpgsign = true`, a bad `gpg.program`, a bad `core.hooksPath`) and once with `ZN_ACTOR` unset.

**Also** (d0607): f0428's `zn init` tests built their control steps ("a plain clone under the same config does run the filter") as `append(os.Environ(), "HOME="+home, ...)`. A session's own `GIT_CONFIG_GLOBAL` (Cursor's agent worker sets one) replaces `$HOME/.gitconfig`, and its `GIT_CONFIG_COUNT` entries override it, so the controls never saw the fixture's filter and hooks and stopped at "so the test proves nothing"; d0477 had cleared `GIT_CONFIG_COUNT` for one of the four sites only. The fix is one helper on `gittest.Env` that drops the inherited settings and sets `GIT_CONFIG_GLOBAL` to the fixture's `.gitconfig`, and a test that runs the controls with the session's git config variables set to hostile values.
