# Review 001: R0416 (final mode)
Inputs: commit d7606adf2ed25c4caafadce97c1ae47f304c249b (stack tip 70bff30322), `git diff origin/main...HEAD`, `.trackers/z-nile/rafts/active/R0416/R0416.md`, `.trackers/z-nile/issues/active/d0632/d0632.md`, `.trackers/z-nile/issues/active/d0632/check.sh`, `.trackers/z-nile/issues/active/d0632/guesses.md`, `./zn capture d0632`, `z-nile/go/internal/cmd/work/workerlive.go`, `z-nile/go/internal/cmd/model/model.go`, `z-nile/go/internal/cmd/guardutil/sessionread.go`, `z-nile/go/internal/cmd/guardutil/rotation.go`, `z-nile/tests/unit/d0632_agent_session_home.spec.luau`, `taste.md`

### F1 [high] Deleting `HOME` in `(*worker).canFor` breaks `agent` and `grok` session-model resolution and inverts the captured problem
Where: `z-nile/go/internal/cmd/work/workerlive.go:94-96`, `.trackers/z-nile/issues/active/d0632/d0632.md:20-35`
Evidence: `./zn capture d0632` (commit `2338a277ed46eead7f9be9aebdd368a95dca3ad9`) states `work next reads the agent session model, including HOME`. `model.SessionModel` (`z-nile/go/internal/cmd/model/model.go:108-112`) calls `guardutil.AgentModel(env)` (`z-nile/go/internal/cmd/guardutil/sessionread.go:219-236`) for `agent` and `guardutil.GrokModel(env)` (`z-nile/go/internal/cmd/guardutil/rotation.go:101-104`, which delegates to `AgentModel(env)`) for `grok`. `AgentModel` requires `env["HOME"] != ""` to read `$HOME/.grok/agent-host/sessions/<GROK_SESSION_ID>/grok-session-model`, returning `"HOME is not set, so the agent session file cannot be found"` when `HOME` is missing. `d0632.md` rewrote the Problem to "instead of avoiding `HOME` dependency" without a `Scope decision` or `Decided with the user` line, and `workerlive.go:95` added `delete(env, "HOME")`, which breaks `(*worker).canFor("agent")` and `(*worker).canFor("grok")` on every interactive `agent` and `grok` session.
Critique: This is a live correctness regression in `work next` capability filtering and a scope inversion of the original capture. Simply removing `delete(env, "HOME")` in `workerlive.go` would fail the sequestered `check.sh` / `d0632_agent_session_home.spec.luau` check.
Consequences: Because the inverted requirement is baked into `d0632.md` and its sequestered acceptance test, it cannot be fixed cleanly inside execution without violating sequestration. Raising `d0632` via `Level: normal` releases `R0416` and returns `d0632` to `design: draft` so the design can be re-evaluated against the original capture and `main` (and if `work next` already passes `HOME` on `main` as required, closed as already shipped per `taste.md`: "Never invent new product scope; close a ticket whose work already shipped").
Recommendation: Raise `d0632` to `normal` (`Level: normal`) to return it to `design: draft`. Verify against `main` whether `work next` already passes `HOME` into `model.SessionModel` for `agent`/`grok` sessions; if a real gap remains, design it with `HOME` preserved and add behavioral Go tests proving `agent` and `grok` session-model lookup succeeds with `HOME` set and fails closed when `HOME` is absent.
Erred: z-design
Upstream: z-idea

### F2 [high] `d0632_agent_session_home.spec.luau` is a Luau source-text grep instead of a behavioral Go test
Where: `z-nile/tests/unit/d0632_agent_session_home.spec.luau:1-24`, `.trackers/z-nile/issues/active/d0632/check.sh:13`
Evidence: `d0632_agent_session_home.spec.luau` reads `z-nile/go/internal/cmd/work/workerlive.go` via `fs.readFile` and asserts `string.find(body, 'delete(env, "HOME")', 1, true) ~= nil`. It never executes `(*worker).canFor` or `model.SessionModel`, so it passed even though `delete(env, "HOME")` breaks `AgentModel` and `GrokModel` at runtime. It also adds a new Luau spec for Go tooling code, violating `taste.md` (`- Build z-nile's tooling in Go; Luau stays only for tests in Roblox games (2026-12-08, f0512)`) and `zz-arch` Rule 2.
Critique: A source-text grep proves nothing about runtime behavior, misses real regressions, and breaks on harmless refactors.
Consequences: Replacing the Luau spec with a Go test requires changing `check.sh`, which is sequestered during execution; returning `d0632` to `design: draft` via `Level: normal` allows replacing both cleanly.
Recommendation: On re-design, remove `z-nile/tests/unit/d0632_agent_session_home.spec.luau` and `z-nile/tests/unit/d0632_agent_session_home.watch.txt`, and add behavioral Go tests in `z-nile/go/internal/cmd/work/` exercising `(*worker).canFor` with fixture `env` maps and a `t.TempDir()` session file (covering both positive resolution and fail-closed missing-`HOME`/missing-file cases), invoked from `check.sh` via `go test`.
Erred: z-design
Upstream: none

### F3 [high] `d0632` is not `easy`: it modifies `workerlive.go` without a full design or Producer/Consumer/Lifecycle Matrix
Where: `.trackers/z-nile/issues/active/d0632/d0632.md` (`risk: easy`, `### Short note`), `.trackers/z-nile/issues/active/d0632/guesses.md:2`
Evidence: `d0632` was prepared as `risk: easy` with only a `### Short note` and no `design-review-001.md`, yet its diff modifies `z-nile/go/internal/cmd/work/workerlive.go`, a file that protects the repository and the pipeline (worker capability and session-model resolution in `work next`). It omitted the Producer/Consumer/Lifecycle Matrix (`zz-review` Design mode item 15), which would have identified `guardutil.AgentModel` and `guardutil.GrokModel` as consumers of `env["HOME"]`.
Critique: Classifying a change to `workerlive.go` as `easy` bypassed the design checks that would have caught F1 and F2 before execution.
Consequences: Raising `Level: normal` stops `R0416` and returns `d0632` to `design: draft` at `risk: normal`.
Recommendation: Raise `d0632` with `Level: normal` so it undergoes full `normal` design (including Producer/Consumer/Lifecycle Matrix, `Mutants: mutants.md`, and behavioral Go tests).
Erred: z-design
Upstream: none

## Code mode checks
- **Correctness**: Fail (F1: `delete(env, "HOME")` breaks `agent` and `grok` session-model lookup in `(*worker).canFor`).
- **Sequestration**: Pass (`git diff --find-renames=100% --name-status origin/main...HEAD` on sequestered paths is empty).
- **Weak tests**: Fail (F2: `d0632_agent_session_home.spec.luau` is a source-text grep with no behavioral execution or negative case).
- **Design adherence**: Fail (F1: design and code invert the captured problem without a user scope decision).
- **Architecture rules**: Fail (F2: adds a new Luau unit spec for Go tooling code, contrary to `zz-arch` Rule 2).
- **Performance**: Pass (no per-frame or scaling issues).
- **Judged criteria**: None declared (`none`).
- **Repository safety**: Pass (no spec or script touches the real repository; no signal/kill or guard weakening).
- **Everything in the first round**: Pass (full diff, design, capture, and downstream callers audited).
- **Lessons**: Checked via `./zn lessons`; no prior lesson repeated.
- **Ruling line**: Pass (no `shipped:` or `Ruled` line added in diff).
- **Bounded commands**: Pass (no unbounded commands in diff).
- **Overrides**: Pass (`Overrides: none`; no promoted acceptance spec modified).
- **Mutants**: N/A (`risk: easy`; once raised to `normal`, `Mutants: mutants.md` will apply).
- **Avoid list**: Pass (no Avoid entry violated).
- **Taste**: Fail (F2 violates `taste.md` line `- Build z-nile's tooling in Go; Luau stays only for tests in Roblox games (2026-12-08, f0512)`).

## Judged criteria (final mode)
none

Level: normal
Verdict: changes
