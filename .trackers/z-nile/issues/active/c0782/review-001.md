Commit: b590fbc16ec0d78e180ae4f5ef2fa8b31117b646
Patch: e729d7a35becaa2d677d376596237d89a4812d47
# Review 001: c0782 (code mode)
Inputs: b590fbc16ec0d78e180ae4f5ef2fa8b31117b646 (git diff origin/main...HEAD; .trackers/z-nile/issues/active/c0782/c0782.md, check.sh, decisions.md, acceptance/*.go; z-nile/go/internal/trackerfmt/{overrides.go,acceptance_audit.go,done_check_digest.go,done_check_digest_test.go}; z-nile/go/internal/cmd/query/{acceptance.go,acceptance_test.go}; z-nile/tests/tooling/live-cli.watch.txt)

Checks run:
- `ZN_PROOF_CACHE=off ./zn check c0782`: PASS (5/5 criteria passed: AC1–AC5).
- `z-nile/check.sh --affected`: PASS (`GATE PASSED (affected)`).
- `cd z-nile/go && go run ./cmd/sigguard . && gofmt -l internal/trackerfmt internal/cmd/query && go vet ./internal/trackerfmt ./internal/cmd/query`: clean.
- Sequestration diff (`git diff --find-renames=100% --name-status origin/main...HEAD -- ...`): only `A .trackers/z-nile/issues/active/c0782/acceptance/watch.txt` (written by `./zn finish`, ignored by `CheckAcceptanceAdaptations`); zero edits to `check.sh` or sequestered acceptance test files.

### F1 [medium] `extractShellHelpers` misparses bash `${#...}` length expansions as comments and loses quote state inside `"$(...)"`
Where: `z-nile/go/internal/trackerfmt/done_check_digest.go:130-139`, `z-nile/go/internal/trackerfmt/done_check_digest.go:166-225`
Evidence: `isShellCommentStart` treats `prev == '{' || prev == '}'` as starting a shell comment (`done_check_digest.go:138`). Because `extractShellHelpers` scans every top-level function in a `done/<id>/check.sh` (including unrelated helpers like `tidy()`), any helper containing an unquoted bash array/string length expansion such as `tidy() { local p=(a b); (( ${#p[@]} == 2 )) || return 1; }` hits `{` (`depth` becomes 2), then immediately sees `#` after `{` and skips to `\n`, missing the closing `}`. At `tidy()`'s closing `}`, `depth` drops only from 2 to 1, causing `extractShellHelpers` to swallow subsequent helpers (`digest()`, `same()`, `gotest()`, `pinned()`) and fail with `unclosed quote or brace in helper tidy()`. Separately, when `inDouble` is `true` (`done_check_digest.go:175-190`), `extractShellHelpers` does not track `$(...)` command substitutions inside double quotes: on a valid line like `local x="$(printf '%s' "a}b")"` (compare `f0588/check.sh:44`'s `d="$("$ZN_ROOT/zn" find f0578)/acceptance"`), the inner `"` flips `inDouble` to `false` so `}` inside `"a}b"` is scanned unquoted and decrements `depth` prematurely.
Critique: While both defects fail closed rather than opening a security bypass, `tidy()` helpers in Go acceptance `check.sh` scripts routinely declare bash arrays (`local p=(...)` in `f0706`, `f0731`, `c0782`), so unquoted `${#p[@]}` or nested `"$(... "..." ...)"` in any future `done/<id>/check.sh` will break legitimate declared digest overrides. Simply dropping `{` and `}` from `isShellCommentStart` fixes `${#...}` but leaves `"$(...)"` quote inversion unaddressed.
Consequences: Removing `'{'` and `'}'` from `isShellCommentStart` does not break real bash comments because `{` and `}` are reserved words in POSIX/bash and require separating whitespace (`{ # comment` has `prev == ' '`), whereas `{#` is never a comment. Adding a small context stack to `extractShellHelpers` for `$(` inside double quotes requires tracking nested `(` / `)` depth inside that substitution (ignoring parens inside inner quotes and handling escaped `\$` so `\$(` does not open a substitution), and failing closed with `unclosed quote or brace` if the stack is non-empty when the function ends or EOF is reached.
Recommendation: Remove `prev == '{' || prev == '}'` from `isShellCommentStart` (`done_check_digest.go:138`), and track nested `$(...)` command-substitution contexts inside double quotes in `extractShellHelpers` (`done_check_digest.go:166-225`) so inner quotes inside `"$(...)"` do not invert the outer `inDouble` state. Add unit tests in `z-nile/go/internal/trackerfmt/done_check_digest_test.go` verifying that `ResolveDigestTargets` succeeds when an unrelated helper before `digest()` contains unquoted `(( ${#p[@]} == 2 ))` and when a helper contains `local x="$(printf '%s' "a}b")"` (and still fails closed on genuinely unclosed quotes/braces).
Lesson: zz-test/shell-readers-carry-state-across-lines
Erred: zz-execute
Upstream: z-design

Verdict: changes
