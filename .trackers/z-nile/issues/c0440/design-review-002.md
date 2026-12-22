# Review 002: c0440 (design mode)
Inputs: base b651c2cb2ff3ca580a838c3f4b2fdc8d771fc910; staged `.trackers/z-nile/issues/c0440/{c0440.md,check.sh,acceptance/cd_chain_test.go,design-review-001.md,design-refute-001.md,harvest.md}`; `z-nile/go/internal/boundcmd/{boundcmd.go,split.go,boundcmd_test.go,testdata/verdicts.json}`; `z-nile/lib/{ac.sh,fence.sh,goenv.sh}`

Round 2 verification of `design-review-001.md` and `design-refute-001.md`:
- F1 (fixed): verified `c0440.md` Design item 1 (`case c == '\\':` elides unquoted `\<newline>` without touching `word` or `started`, preserving `\\` + `\n`, EOF `\`, and double-quoted escapes), Behavioral rules, Regression guard, Test plan, Implementation steps, and `acceptance/cd_chain_test.go` (`echo hi && \\\ncd x; echo after`, `echo hi && \\\n  cd x; echo after`, `cd x && make && \\\ncd y | tail -5`, and `echo hi && \\\ncd x && make`).
- F2 (fixed): verified `c0440.md` Design item 1 (`split.go` carry-over extended to `p.ends[len(p.ends)-1] == "}"` alongside `")"` with `sep != "(" && sep != ")"`), replacement of the unbalanced subshell string with `( (cd x && make) ); echo after` in both `c0440.md` and `acceptance/cd_chain_test.go`, addition of `{ cd x && make }; echo after` and `{ cd x && make } && echo ok` to `acceptance/cd_chain_test.go`, and planned nested/brace unit cases in `boundcmd_test.go`.
- F3 (fixed): verified `check.sh` creates unique temp directories under `$PWD/.cache/` (cleaned on every return path), sources `$PWD/lib/goenv.sh` via `go_cache()` inside `gotest()`/`ac4()` (keeping `AC_LIST=1` side-effect-free), and passes `GOCACHE`, `TMPDIR`, `GOTOOLCHAIN=local`, `GOTELEMETRY=off`, and `GOFLAGS=-buildvcs=false` to every `go` invocation; re-ran `./zn promote-check c0440` (OK) and `./zn check c0440` against `main` (2/4: AC2 and AC4 pass; AC1 and AC3 fail only on the unimplemented `cd` refusal; no `.cache/c0440-*` leftovers).
- F4 (fixed): verified all `testdata/verdicts.json` citations in `c0440.md` now match exact 1-based lines `43`, `100`, and `101`.
- `harvest.md`: matches `design-review-001.md` attributions (`F1`–`F4`).

No new defects found in the touched lines.

Verdict: approve
