# Review 001: c0440 (design mode)
Inputs: base 24eec30637772a6a9946b4d8e34134b608ebea19; staged `.trackers/z-nile/issues/c0440/{c0440.md,check.sh,acceptance/cd_chain_test.go,idea-review-001..003.md,idea-refute-001..003.md}`; `z-nile/go/internal/boundcmd/{boundcmd.go,split.go,hook.go,boundcmd_test.go,testdata/verdicts.json}`; `z-nile/go/internal/cmd/{guardbash/guardbash.go,hook/hook.go}`; `z-nile/lib/{ac.sh,goenv.sh}`; `taste.md`; `z-nile/README.md`

### F1 [high] Unquoted `\<newline>` line continuations corrupt the following command word in `split.go`, so `checkCdChain` misses `cd` after a line continuation
Where: `.trackers/z-nile/issues/c0440/c0440.md` (Design items 1–2, Behavioral rules, AC2); `z-nile/go/internal/boundcmd/split.go:117-120`
Evidence: `split.go:117-120` treats every backslash identically by appending the next byte to `word` and setting `started = true`:
```go
case c == `\`:
	word.WriteString(sub(text, i+1, i+1))
	started = true
	i += 2
```
Tracing three valid shell lines through `split` and the designed `checkCdChain`:
1. `echo hi && \` + `\n` + `cd x; ./zn gate` produces `p.commands[1] = ["\ncd", "x"]`, `p.ends[1] = ";"`. `resolve(p.commands[1])` returns `program = "\ncd"`, `basename("\ncd") != "cd"`, `seenCD` stays `false`, and the hook allows the command even though `;` runs `./zn gate` in the original folder when `cd x` fails.
2. `echo hi && \` + `\n` + `  cd x; ./zn gate` (indented continuation) emits `"\n"` as a separate leading word (`p.commands[1] = ["\n", "cd", "x"]`), so `resolve` returns `program = "\n"` and the hook allows it.
3. `cd x && make && \` + `\n` + `cd y | tail -5` produces `p.commands[2] = ["\ncd", "y"]`, `p.ends[2] = "|"`. Because `basename("\ncd") != "cd"`, `checkCdChain` does not reset `inAnd = false`, so the direct pipe after `cd y` is allowed.
AC2's `"cd x && make && \\\necho ok"` passes only because `echo` is not matched (`p.commands[2]` is actually `["\necho", "ok"]`).
Critique: Multi-line shell commands wrapped with `&& \` are common in agent tool calls, and the Design's Behavioral rules explicitly claim line continuations are handled like the shell. A tempting quick fix is to strip leading `"\n"` inside `checkCdChain` or `resolve`, which would still fail on indented continuations (`["\n", "cd", "x"]`), mid-word continuations (`c\\\nd x; make`), and other `boundcmd` rules on continued lines (`cd x && \\\n  lune run probe`).
Consequences: Handling unquoted `\<newline>` in `split.go`'s `case c == '\\':` by eliding it (`if sub(text, i+1, i+1) == "\n" { i += 2 }` without touching `word` or `started`, keeping the existing branch for all other escaped bytes) matches POSIX/bash/zsh line-continuation removal:
- `echo hi && \\\ncd x; echo after`, `echo hi && \\\n  cd x; echo after`, and `c\\\nd x; echo after` all produce `["cd", "x"]` and are refused with rule `cd`;
- `cd x && make && \\\ncd y | tail -5` resets `inAnd = false` on `cd y` and is refused with rule `cd`;
- `cd x && make && \\\necho ok`, `echo hi && \\\ncd x && make`, and `cd x \\\n&& make` remain allowed;
- `cd x \\\n# comment\nmake` leaves `!started` intact after elision so `#` skips to `\n` and `\n` ends `cd x` (refused, matching the shell);
- a trailing `\` at EOF (`sub(text, i+1, i+1) == ""`) still takes the `else` branch and advances `i += 2`, so the loop terminates cleanly;
- `testdata/verdicts.json` has zero `\\\n` vectors across all 1,079 entries, so no golden vector changes.
Recommendation: Update Design item 1 (`z-nile/go/internal/boundcmd/split.go`) to elide unquoted `\<newline>` in `case c == '\\':` without writing to `word` or setting `started`. Add `echo hi && \\\ncd x; echo after`, `echo hi && \\\n  cd x; echo after`, and `cd x && make && \\\ncd y | tail -5` to the refused cases and `echo hi && \\\ncd x && make` to the allowed cases in `acceptance/cd_chain_test.go` and `boundcmd_test.go`, and record the rule in `### Behavioral rules (for mutants.md)` so `mutants.md` kills a missing-elision mutant.
Erred: z-design
Upstream: none

### F2 [high] Closing brace `}` in `split.go` drops the following operator, so zsh brace groups `{ cd x && make }; echo after` bypass `checkCdChain`
Where: `.trackers/z-nile/issues/c0440/c0440.md` (Design item 1, lines 47–55); `z-nile/go/internal/boundcmd/split.go:139-150`; `.trackers/z-nile/issues/c0440/acceptance/cd_chain_test.go:148`
Evidence: On macOS (whose default shell and Antigravity's `run_command` shell is `zsh`), `{ cd x && make }; echo after`, `{ cd x && make } || echo after`, `{ cd x && make }\necho after`, and `{ cd x } | tail -5` are valid shell syntax without a semicolon before `}` (`zsh -n -c '{ cd x && make }; echo after'` exits 0).
In `split.go:148-150`, `}` ends the preceding command with `p.ends[len(p.ends)-1] = "}"`. Design item 1's proposed `split.go` condition only checks `p.ends[len(p.ends)-1] == ")"`:
```go
if len(words) == 0 && !started && len(p.ends) > 0 && (sep == "&" || (p.ends[len(p.ends)-1] == ")" && sep != "(" && sep != ")")) {
```
When `;`, `||`, `\n`, or `|` follows `}` with `len(words) == 0 && !started`, execution falls into `else { endCommand(sep, i) }`, which is a no-op because `len(words) == 0`, leaving `p.ends[1] == "}"`. `checkCdChain` only inspects `&&`, `|`, `|&`, `;`, `\n`, `||`, and `&`, so `p.ends[1] == "}"` is ignored and all four commands pass the hook even though the second command runs in the original folder when `cd` fails.
In addition, both `c0440.md:55` and `acceptance/cd_chain_test.go:148` write `"(cd x && make)) ; echo after"` (one opening `(` and two closing `)`), which is unbalanced invalid shell syntax rather than a real nested subshell `"( (cd x && make) ); echo after"`.
Critique: `split.go:140` already groups `(cmd)` and `{ cmd; }` together, so carrying the operator across `)` alone leaves the same bypass on `}` in zsh. A tempting quick fix is to refuse `sep == "}"` inside `checkCdChain`, which would wrongly reject valid `{ cd x && make } && echo ok` and `{ cd x && make } | tail -5`.
Consequences: Checking `(p.ends[len(p.ends)-1] == ")" || p.ends[len(p.ends)-1] == "}") && sep != "(" && sep != ")"` in `split.go` attaches the following operator after both `)` and `}` while preserving every adjacent case:
- `{ cd x && make }; echo after`, `{ cd x && make } || echo after`, `{ cd x && make }\necho after`, and `{ cd x } | tail -5` are refused with rule `cd` and the actual operator;
- `{ cd x && make } && echo ok` and `{ cd x && make } | tail -5` are allowed;
- nested groups `{ { cd x && make } }; echo after`, `( { cd x && make } ); echo after`, and `{ (cd x && make) }; echo after` keep the inner `)`/`}` across the outer closing delimiter (`endCommand("}", i)` is a no-op on empty words and `sep != ")"` skips `)`), so the following `;` still attaches and is refused;
- `{ cd x && make; }; echo after` keeps `p.ends[1] == ";"` (already refused) and existing `verdicts.json` entries (`{ sleep 1; }&`, `(sleep 1)&`) are unchanged.
Recommendation: Extend Design item 1's `split.go` condition to accept `p.ends[len(p.ends)-1] == "}"` as well as `")"`. Replace the unbalanced `"(cd x && make)) ; echo after"` in `c0440.md:55` and `acceptance/cd_chain_test.go:148` with `"( (cd x && make) ); echo after"`. Add `{ cd x && make }; echo after` (refused) and `{ cd x && make } && echo ok` (allowed) to `acceptance/cd_chain_test.go`, and add `{ cd x && make } || echo after`, `{ cd x && make }\necho after`, `{ cd x } | tail -5`, and nested `{ { cd x && make } }; echo after` to `boundcmd_test.go`.
Erred: z-design
Upstream: none

### F3 [high] `check.sh` writes temporary build trees to `${TMPDIR:-/tmp}` instead of `$PWD/.cache/` and omits `lib/goenv.sh` (`GOTOOLCHAIN=local`, `go_shared_cache`)
Where: `.trackers/z-nile/issues/c0440/check.sh:16-22, 37`
Evidence: `check.sh:16-22` runs:
```bash
tmp=$(mktemp -d "${TMPDIR:-/tmp}/c0440-ac${ac}.XXXXXX") || return 1
log="$tmp/test.log"
if ! (cd "$PWD/go" && GOTELEMETRY=off go build -o "$tmp/zn" ./cmd/zn) >"$log" 2>&1; then
  ...
fi
(source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off C0440_ZN="$tmp/zn" pickman_signal_jail -- go test -count=1 -v -timeout 120s -run "$want" "$A/cd_chain_test.go") >"$log" 2>&1
```
and `ac4()` at line 37 runs `go vet ./...`, `go run ./cmd/sigguard .`, and `go test` without `lib/goenv.sh` or a `.cache/` `TMPDIR`.
1. Outside an agent session's `TMPDIR` shim (a human shell, CI, or `watch-net`), `${TMPDIR:-/tmp}` resolves to `/tmp` or macOS's `/var/folders/...`, writing the compiled `zn` binary and test log into the system temp folder instead of the project home's `.cache/`, violating `AGENTS.md` ("Temporary trees live in `.cache/.tmp/`, never in the system temp folder") and `zz-test` ("Specs never touch the real repository": a check's allowed write area is its project home's `.cache/`, while `/tmp` and the system temp folder are closed under the macOS spec jail).
2. Because `check.sh` never sources `$PWD/lib/goenv.sh` (`GOTOOLCHAIN=local` and `GOCACHE=$(go_shared_cache "$PWD/.cache/go-build")`), running `check.sh` inside `PICKMAN_TEST_JAIL` without `GOCACHE` exported causes `go build` / `go test` / `go vet` to write Go's build cache under `$HOME`, which the macOS jail denies.
3. Omitting `-buildvcs=false` causes `go build` to invoke `git` under `ac.sh`'s ref-guard hooks three times (once per AC1–AC3).
Critique: Recent Go acceptance `check.sh` files (`f0661/check.sh`, `c0667/check.sh`, `c0243/check.sh`) keep temporary directories inside `$PWD/.cache/` and configure Go via `lib/goenv.sh`. A tempting quick fix is a fixed path like `$PWD/.cache/c0440-tmp`, which is unsafe under concurrent runs and violates `zz-test/check-scripts-copy-trees-outside-the-repo`.
Consequences: Creating a unique directory under `$PWD/.cache/` (`mkdir -p "$PWD/.cache" && tmp=$(mktemp -d "$PWD/.cache/c0440-ac${ac}.XXXXXX")`), sourcing `$PWD/lib/goenv.sh` to set `GOCACHE=$(go_shared_cache "$PWD/.cache/go-build")` and `GOTOOLCHAIN=local`, passing `TMPDIR="$tmp"` and `GOFLAGS=-buildvcs=false` (or `-buildvcs=false` on `go build`) in both `gotest()` and `ac4()`, and removing `$tmp` on every return path works in both jailed and unjailed runs, never touches `/tmp` or system `TMPDIR`, keeps `AC_LIST=1` side-effect-free (all setup stays inside `gotest`/`ac4`), and remains exempt from `cachepaths.luau` (which skips `.trackers/z-nile`).
Recommendation: Update `gotest()` and `ac4()` in `.trackers/z-nile/issues/c0440/check.sh` to create their unique temporary directory under `$PWD/.cache/`, source `$PWD/lib/goenv.sh`, pass `GOCACHE="$(go_shared_cache "$PWD/.cache/go-build")" TMPDIR="$tmp" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false` to every `go` invocation, and clean up `$tmp` on every return path. Re-run `./zn promote-check c0440` and E2's stub-fixture check after the edit.
Erred: zz-test
Upstream: z-design

### F4 [low] `c0440.md` cites `testdata/verdicts.json` line numbers off by one (`42`, `99`, `100` instead of `43`, `100`, `101`)
Where: `.trackers/z-nile/issues/c0440/c0440.md:74, 102, 148, 150, 161, 170, 189`
Evidence: `z-nile/go/internal/boundcmd/testdata/verdicts.json` opens with `[` on line 1, so the three referenced vectors sit on lines 43 (`sh -lc "cd d; lune run x.luau"`), 100 (`cd x && while true; do date; sleep 1; done` non-monitor), and 101 (`cd x && while true; do date; sleep 1; done` with `"monitor": true`), not lines 42, 99, and 100.
Critique: Because the command text is also quoted verbatim, the builder can still locate the entry, so this is a clarity defect rather than a functional blocker, but off-by-one line citations cause unnecessary friction during execution and final trace verification.
Consequences: none
Recommendation: Update the `testdata/verdicts.json` line citations in `c0440.md` from `42`/`99`/`100` to `43`/`100`/`101` (or cite by command text and `monitor: true`).
Erred: z-design
Upstream: none

Verdict: changes
