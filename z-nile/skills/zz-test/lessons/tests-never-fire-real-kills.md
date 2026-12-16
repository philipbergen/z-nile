---
title: Tests prove destructive guards with an injected recording function, never real kills
when: both
tags: [guards, signals, mutants, safety, fixtures]
check: Does any test or mutant run call a destructive or machine-wide operation (`kill`, `pkill`, `launchctl`, `rm` outside the fixture) directly instead of proving the guard through an injected recording function inside a signal-confined fixture?
cause: defect d0603
from: defect d0603, TestDriveKillsGroup mutant terminated the owner's login session
---
On 2026-12-14 (`d0603`), `TestDriveKillsGroup` called real `KillGroup(1)` and `KillGroup(-1)` against the host kernel, and a worker's mutant disabling the `pgid <= 1` guard executed `kill(-1, SIGTERM)` and terminated every process in the owner's login session.

**Why:** a guard that rejects unsafe targets (`pid <= 1`, `pgid <= 1`, or paths outside a fixture) is only tested to be necessary when a mutant disables it. If the test exercises the real syscall or shell command rather than an injected recording function, that mutant runs the unguarded destructive call against the host machine.

**How to apply:**
- Prove destructive or machine-wide guards (`kill`, `pkill`, `launchctl`, `rm` outside the fixture) through an injected recording function (or fixture-local target) rather than real syscalls, asserting both that the guard refuses bad inputs and never invokes the recorder.
- Never run mutants against uncontained code that can signal or delete outside its fixture; run signal-using tests and mutant checks inside a signal-confining sandbox or with real signaling replaced by a recorder.

**Also** (f0533 design review 001 F2): a black-box test that puts fake `launchctl`, `crontab` or a model CLI first on `PATH` still leaves the real ones behind it, so a wrong build or a mutant that resolves the name another way reaches the real tool. Give the built binary a `PATH` of only the fixture's fakes and links to the plain tools it needs, and fail the test when a forbidden name resolves anywhere else; keep mutants of tool resolution and refusal in-package against a recording fake runner.
