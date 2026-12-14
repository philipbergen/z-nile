# Review 001: R0257 (final mode)
Inputs: commit 75aac0f1c (`R0257: trace skeleton`, code commit 9023830fb), `git diff origin/main...HEAD`, `.trackers/z-nile/rafts/active/R0257/R0257.md`, `.trackers/z-nile/rafts/active/R0257/trace.md`, `.trackers/z-nile/issues/active/d0544/d0544.md`, `.trackers/z-nile/issues/active/d0544/guesses.md`, `.trackers/z-nile/issues/active/d0544/check.sh`, `.trackers/z-nile/issues/active/d0544/acceptance/agy-idle-not-quota.spec.luau`, `z-nile/engine/adapters.luau`, `z-nile/engine/runner.luau`.

Verification run by reviewer:
- `./zn sync --fetch` (synced to `311be2454`).
- `./zn trace R0257 --check` (`ok: R0257` after filling `trace.md`).
- `./zn check d0544` (1/1 criteria passed).
- `z-nile/check.sh --affected` (GATE PASSED: format, lint, types, skills, parity, go build, 550 passed, 0 failed across 62 spec files).
- Sequestration check (`git diff --find-renames=100% --name-status origin/main...HEAD -- ...`): empty (no edits to sequestered files).
- Scope fidelity (`./zn capture d0544` vs `d0544.md`): Problem, Non-goals and Solution match capture verbatim; `guesses.md` has G1 (`risk: easy`) with rationale.
- Design review of `d0544` (easy ticket, short note): fits `risk: easy` (small localized defect fix, no guard/gate/data move, `Overrides: none`, repository-safe fixture under `.cache/d0544-agy-idle`, no unbounded commands, no ruling lines in diff); no `Level:` raise needed.

### F1 [high] Stderr 4KB truncation and chunk-boundary splits bypass `isAgyBackgroundIdle` and falsely latch `waitingPhrase` as `"quota"`
Where: `z-nile/engine/runner.luau:219-227`, `z-nile/engine/runner.luau:276-278`, `z-nile/engine/adapters.luau:203-235`
Evidence:
1. **>4096-byte stderr truncation**: `agy-cli` writes `"root agent idle; waiting for 1 background task(s) to finish\n"` (60 bytes) to stderr, followed by 4,040 bytes of ordinary non-waiting stderr before any stdout JSON progress event. `runner.luau:224` executes `stderrTail = string.sub(stderrTail .. chunk, -4096)`, slicing off the first 4 bytes (`"root"`) so `stderrTail` begins mid-line with `" agent idle; waiting for 1 background task(s) to finish\n..."`. `adapters.isAgyBackgroundIdle` returns `false` (no leading `root agent idle;`), `adapters.stripAgyBackgroundIdle` keeps the truncated line, `adapters.mentions(waitStderr, adapters.WAITING)` returns `"waiting for"`, `waitingPhrase` latches `"waiting for"`, and `runner.run` kills the healthy run as `"quota"` after `quotaWaitSeconds` (60s).
2. **Partial chunk split**: `child.stderr:read()` returns `"root agent idle; waiting for "` in chunk 1 and `"1 background task(s) to finish\n"` in chunk 2. On chunk 1, `stderrTail` holds the incomplete line; `adapters.isAgyBackgroundIdle` returns `false`, `adapters.mentions(waitStderr, adapters.WAITING)` returns `"waiting for"`, and `waitingPhrase` latches `"waiting for"`. Even after chunk 2 completes the line, `waitingPhrase` remains latched until a JSON progress event, killing the healthy run as `"quota"`.
Critique: Both scenarios reproduce the exact false `"quota"` kill `d0544` exists to eliminate. The author will be tempted to assign `stderrTail = waitStderr` after `adapters.noteStderr`, which drops complete idle lines from `stderrTail` (mitigating scenario 1 only for complete lines) but still fails scenario 2 (chunk 1 latches `waitingPhrase` immediately before chunk 2 arrives) and still re-scans up to 4KB of `stderrTail` (splitting, lowercasing, table allocation, `table.concat`) on every 50ms tick at `runner.luau:276`.
Consequences: Line-buffering stderr in the reader coroutine (like stdout at `runner.luau:193-215`) fixes both truncation and chunk splits and removes the 20Hz per-tick 4KB re-scan, while introducing three edge cases that must be handled: (1) a genuine quota-waiting phrase printed on stderr without a trailing newline (e.g. `"waiting for quota"` followed by a hang) must still trigger `waitingPhrase` rather than sitting unread in `errPending`; (2) `errPending` must be cleared alongside `stderrTail` when `acc.progress` advances in `feedLine` (`runner.luau:184-187`) and bounded (flushed if `#errPending > 4096`) so an unterminated flood cannot grow unboundedly; (3) any trailing `errPending` fragment must be flushed at stderr EOF so `adapters.finish` still sees the final line.
Recommendation:
1. In `z-nile/engine/adapters.luau`, add a pure helper `adapters.isAgyBackgroundIdlePrefix(text: string): boolean` that returns `true` only when `text` (lowercased, leading whitespace stripped) is a valid prefix of `"root agent idle; waiting for <digits> background task(s) to finish"` or `"root agent idle; waiting for <digits> background tasks? to finish"` (so `"root agent idle; waiting for "` returns `true`, while `"root agent idle; waiting for quota"` returns `false` immediately).
2. In `z-nile/engine/runner.luau`, line-buffer `child.stderr:read()` with `errPending` (splitting on `\n`, flushing on EOF or when `#errPending > 4096`):
   - For each complete line, if `r.adapter.runtime == "agy-cli"` and `adapters.isAgyBackgroundIdle(line)` is true, set `acc.backgroundIdle = true` and do not append the line to `stderrTail` or check `adapters.WAITING`. Otherwise append `line .. "\n"` to `stderrTail` (bounded to `-4096`) and latch `waitingPhrase = waitingPhrase or adapters.mentions(line, adapters.WAITING)`.
   - For an incomplete `errPending` fragment, check `adapters.mentions(errPending, adapters.WAITING)` whenever `r.adapter.runtime ~= "agy-cli" or not adapters.isAgyBackgroundIdlePrefix(errPending)`.
   - Reset `errPending = ""` in `feedLine` when `acc.progress ~= before`, and remove the redundant `adapters.noteStderr(acc, r.adapter.runtime, stderrTail)` call from the 50ms tick loop at `runner.luau:276`.
3. Add regression cases in `z-nile/tests/tooling/quota-fail-fast.spec.luau` (do not edit the sequestered `acceptance/agy-idle-not-quota.spec.luau`) covering: (a) `agy-cli` idle notice followed by >4,096 bytes of non-waiting stderr still finishes `"ok"`; (b) `agy-cli` idle notice split across two stderr writes (`"root agent idle; waiting for "` then `"1 background task(s) to finish\n"`) still finishes `"ok"`; (c) `agy-cli` unterminated `"waiting for quota"` on stderr (no newline) still kills as `"quota"` at `quotaWaitSeconds`.
Erred: zz-execute
Upstream: z-design

### F2 [medium] Non-`agy-cli` runtime isolation and near-miss quota phrases are untested
Where: `z-nile/engine/adapters.luau:203-235`, `.trackers/z-nile/issues/active/d0544/acceptance/agy-idle-not-quota.spec.luau`
Evidence: Deleting `if runtime ~= "agy-cli" then return text end` at `adapters.luau:227-229` or loosening `adapters.isAgyBackgroundIdle` to match `"root agent idle; waiting for quota"` leaves all 4 cases in `agy-idle-not-quota.spec.luau` and all 62 affected specs green.
Critique: The Short note's Risk line specifically relies on restricting the filter to `agy-cli` and exact phrase matching so genuine quota-waiting messages are never masked, yet neither invariant is pinned by a test.
Consequences: Adding pure unit cases in `z-nile/tests/tooling/quota-fail-fast.spec.luau` avoids touching the sequestered acceptance spec, adds zero subprocess overhead, and reuses a spec file whose watch file already tracks `z-nile/engine/adapters.luau` and `z-nile/engine/runner.luau`.
Recommendation: Add pure unit cases in `z-nile/tests/tooling/quota-fail-fast.spec.luau` (do not edit the sequestered acceptance spec) asserting that: (a) `adapters.noteStderr(acc, "claude-cli", "root agent idle; waiting for 1 background task(s) to finish")` returns the text unstripped and leaves `acc.backgroundIdle == false`; (b) `adapters.isAgyBackgroundIdle` accepts `task(s)`, `task`, `tasks`, and mixed case, and rejects near-miss phrases such as `"root agent idle; waiting for quota"` and `"root agent idle; waiting for 1 background task(s) to finish; waiting for quota"`.
Erred: z-design
Upstream: none

## Judged criteria (final mode)
none

Verdict: changes
