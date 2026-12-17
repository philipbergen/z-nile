# Review 001: R0319 (focused mode, design)
Inputs: `git diff 6870e779d..HEAD` on `R0319/1/c0524` (HEAD `988b34d5c`, finished layer `97ba7e0de21dc59c299f99be10f3f0511891aae2`, 65 files changed, +1,565 / −3,005); `.trackers/z-nile/rafts/active/R0319/{R0319.md,final-review-002.md,final-refute-002.md,trace.md,harvest.md}`; `.trackers/z-nile/issues/active/c0524/{c0524.md,guesses.md,approval.md,provenance.md,acceptance/overrides-guard.spec.luau}`; `origin/main:.trackers/z-nile/issues/f0647/f0647.md`; `z-nile/go/internal/cmd/deliveryutil/{donetree.go,donetree_test.go,readycheck.go,checkpaths.go}`, `z-nile/go/internal/proofcache/{donevalidate.go,tree_test.go,proofcache.go}`, `z-nile/go/internal/cmd/proofcache/{cmd.go,cmd_test.go}`, `z-nile/go/internal/cmd/done/done.go`, `z-nile/go/internal/frontmatter/frontmatter.go`, `z-nile/go/internal/{gitx,projects,publish}/*_test.go`, `z-nile/go/internal/cmd/approve/approve_test.go`, `z-nile/tests/validate-done.luau`, `z-nile/tests/acceptance/{c0193/tree,c0463/docs-and-loops,c0500/isolated-pins,c0613/done-proof-reuse}.spec.luau`, `z-nile/tests/acceptance/c0500/watch.txt`, `z-nile/tests/lib/{cachepaths,fencerules,loops,scanners,graph}.luau`, and `6870e779d:z-nile/tests/lib/donecheck.luau`.

Read-only checks run in `/Users/philipbergen/code/pickman/.worktree/R0319`:
- `./zn trace R0319 --check` (`ok: R0319`), `./zn reach-check`, `./zn watch-check`, `./zn audit` (`0 errors, 1 warnings`), `./zn skills --check` (`30 skills, one link each, .agents/skills.json ok`): all exit 0.
- `./zn run --time 180 -- bash -c 'cd z-nile/go && gofmt -l . && go vet ./... && go run ./cmd/sigguard .'`: exit 0, no output.
- `./zn run --time 300 -- bash -c 'source z-nile/lib/fence.sh && cd z-nile/go && pickman_signal_jail -- go test -count=1 ./internal/cmd/deliveryutil ./internal/proofcache ./internal/cmd/proofcache ./internal/cmd/done ./internal/publish ./internal/gitx ./internal/projects ./internal/cmd/approve'`: all 8 packages `ok`.
- `stylua --check` and `selene --quiet` on `.trackers/z-nile/issues/active/c0524/acceptance/overrides-guard.spec.luau`, `z-nile/tests/validate-done.luau`, `z-nile/tests/acceptance/{c0193/tree,c0463/docs-and-loops,c0500/isolated-pins}.spec.luau`, and `z-nile/tests/lib/{cachepaths,fencerules,loops,scanners}.luau`: exit 0 (`0 errors, 0 warnings`).
- `./zn run --time 60 -- luau-lsp analyze --base-luaurc=.luaurc --platform=standard` on `z-nile/tests` and `.trackers/z-nile/issues/active/c0524/acceptance/overrides-guard.spec.luau`: exit 0.
- `./zn approve c0524 --check`: exit 1 (`guesses, overrides-guard.spec.luau`, expected pending post-review `./zn approve c0524` per `answered-4.md` Q2 Option A).
- Verified `origin/main:.trackers/z-nile/issues/f0647/f0647.md` exists in backlog with F10 outcome and `internal/cmd/run/run.go` is untouched; verified `overrides-guard.spec.luau:633-638` matches `answered-4.md` Q1 Option A with zero weakened assertions; verified `trace.md` cites `97ba7e0de21dc59c299f99be10f3f0511891aae2`, `donevalidate.go:452`, `donetree.go:126`, and accounts for all changed source files; verified zero `shipped:` or `Ruled (user, …), shipped: no:` lines added; verified `validate-done.luau` opens zero tracker files; verified PATH isolation in `approve_test.go`, `gitx_test.go`, `projects/*_test.go`, and `publish/*_test.go`.

### F1 [medium] `ValidateDoneTree` uses lenient `frontmatter.IDList` for `issues:`, silently accepting malformed tokens, over-long IDs, and unbracketed values
Where: `z-nile/go/internal/cmd/deliveryutil/donetree.go:155` (calling `z-nile/go/internal/frontmatter/frontmatter.go:13,208-214`).
Evidence: `donetree.go:155` parses the raft's `issues:` field with `frontmatter.IDList(field(fm, "issues"))`, which runs `regexp.MustCompile("[fdcR][0-9]{4}").FindAllString(value, -1)`. Against `dtTree` (`R0090` with member `c0090`):
1. `issues: [c0090, bogus]` yields `["c0090"]` and passes `ValidateDoneTree` with `ok=true` (silently dropping `bogus`). The retired `donecheck.luau` (`parseIssuesList`) matched `^%[(.*)%]$`, split on `[^,%s]+`, inserted `"bogus"` into `raftListed`, and failed with `issues: lists bogus, which is missing from moved non-emergent members`.
2. `issues: [c00901]` matches the 5-char prefix `"c0090"` (no boundary check), ignores the trailing `1`, and passes `ValidateDoneTree`.
3. `issues: c0090` (unbracketed) or `issues: garbage c0090` extracts `"c0090"` and passes `ValidateDoneTree`, where `donecheck.luau` returned `{}` and failed.
Critique: `ValidateDoneTree` is the static integrity guard that lets `./zn done` skip the affected gate on a proof-cache hit (`c0613`). Using a substring extractor bends `zz-arch` Rules 6 ("Parsers refuse ambiguity... an out-of-shape value is a problem") and 7 ("Guards fail closed") and regresses parity with the deleted `donecheck.luau`. The author will be tempted to write a private bracket parser inside `donetree.go`, which would create a second ID-list parser outside `internal/frontmatter`.
Consequences: Adding a strict parser helper in `internal/frontmatter` (for example `ParseIDList(value string) ([]string, error)` requiring `[...]` with comma/whitespace-separated exact `^[fdcR][0-9]{4}$` tokens and no duplicate or trailing garbage, while keeping `IDList` for lenient callers) preserves `zz-arch` Rule 5 (one reader per format). An empty list `[]` or `[ ]` must still be valid (e.g., an emergent-only raft or empty list that then triggers the missing-member check); missing `issues:` key must also fail cleanly.
Recommendation: Add a documented strict parser `frontmatter.ParseIDList(value string) ([]string, error)` in `z-nile/go/internal/frontmatter/frontmatter.go` (requiring `[...]` syntax and rejecting malformed tokens, non-4-digit suffixes, or stray text), call it from `donetree.go:155`, and report a problem naming `raftDocRel` and the invalid `issues:` value on error. Add unit tests in `frontmatter_test.go` and refusal cases in `donetree_test.go` for `[c0090, bogus]`, `[c00901]`, and unbracketed `c0090`.
Erred: zz-arch
Upstream: none

### F2 [medium] `ValidateDoneTree` swallows `os.ReadDir` errors and follows symlinks on `m.PromotedDir` and in `collectSpecs`
Where: `z-nile/go/internal/cmd/deliveryutil/donetree.go:77-97` and `z-nile/go/internal/cmd/deliveryutil/donetree.go:290-297`.
Evidence:
- Lines 290-297:
  ```go
  if m.PromotedDir == "" || !exists(abs(m.PromotedDir)) {
      continue
  }
  pd := promotedDir{member: m}
  entries, err := os.ReadDir(abs(m.PromotedDir))
  if err != nil {
      continue
  }
  ```
  If `m.PromotedDir` exists as a regular file, a symlink to a file, or an unreadable directory (`chmod 000`), `exists` (`os.Stat`) returns `true`, `os.ReadDir` returns `ENOTDIR` or `EACCES`, and `if err != nil { continue }` silently skips the entire promoted directory (`--!strict`, repo-fence, require checks, `watch.txt`, `results.txt`, `.cache` collisions) and returns `ok=true`. In `donecheck.luau`, `fs.readDir` threw an unhandled error and failed closed. If `m.PromotedDir` is a symlink to another directory, `os.Stat` + `os.ReadDir` silently follow it even though `readRegular` refuses symlinked files inside it.
- Lines 77-97 (`collectSpecs`): uses `os.Stat(childAbs)` when recursing into subdirectories (following directory symlinks, so a symlink cycle under `tests/` recurses until stack overflow) and silently returns on `os.ReadDir` error (`if err != nil { return }`), which would silently drop existing specs from `cacheUsers` and miss `.cache/<dir>` collisions.
Critique: Swallowing `os.ReadDir` errors in a security/integrity gate violates `zz-arch` Rules 2 ("errors returned and never swallowed") and 7 ("Guards fail closed"). The author will be tempted to replace `exists` with `os.Stat` + `IsDir()` on `m.PromotedDir` alone, which would still follow a symlinked directory and still silently ignore a regular file at `m.PromotedDir`.
Consequences: Checking `os.Lstat(abs(m.PromotedDir))` preserves the legitimate "no promoted specs" case (`errors.Is(err, fs.ErrNotExist)` -> `continue`) while refusing symlinks, regular files, and unreadable directories with an explicit problem naming `m.PromotedDir`. Similarly, in `collectSpecs`, using `os.Lstat` (skipping or refusing non-regular/symlinked dirs instead of following them, and recording any `ReadDir` error on an existing `tests/` directory as a problem) eliminates the symlink-cycle crash and keeps `.cache` collision scanning fail-closed. (Also check `exists` on `ActiveDir` at lines 140 and 167: using `os.Lstat` catches a dangling symlink left behind at `active/<id>`.)
Recommendation: In `donetree.go:290-297`, replace `exists` + silent `ReadDir` skip with `os.Lstat`: `continue` only on `fs.ErrNotExist`; add a problem naming `m.PromotedDir` when `Lstat` fails, when `!st.IsDir()` (covers symlinks and regular files), or when `os.ReadDir` returns an error. In `collectSpecs`, inspect `e.Type()&fs.ModeSymlink != 0` / `os.Lstat` so directory symlinks are never followed, and surface `os.ReadDir` failures as problems. Add refusal cases to `donetree_test.go` for a symlinked `PromotedDir`, a regular-file `PromotedDir`, and an unreadable `PromotedDir` (skipped only if running as root).
Erred: zz-arch
Upstream: none

### F3 [medium] `ValidateDoneTree` defaults empty `input.Root` to `"."` for Go reads but passes `""` to `validate-done.luau`, causing `graph.requiresOf` to resolve under `/`
Where: `z-nile/go/internal/cmd/deliveryutil/donetree.go:127-133,212` and `z-nile/tests/validate-done.luau:55,69-70`.
Evidence: `donetree.go:127-130` explicitly handles an omitted/empty `input.Root` by setting `root = "."` (joined with `dir`), so Go reads every tracker and promoted file under `dir`. However, `donetree.go:212` sets `ruleIn := proofcache.DoneRuleInput{Root: input.Root, Roots: []string{}}`, forwarding `""` unchanged. `validate-done.luau:55` accepts `""` (`type(payload.root) == "string"`), and line 70 runs:
`graph.requiresOf(if input.root == "." then f.path else "{input.root}/{f.path}", f.text)`
For `input.root == ""`, `input.root == "."` is false, so `graph.requiresOf` receives `"/" .. f.path` (e.g., `/z-nile/tests/acceptance/c0090/ok.spec.luau`), an absolute path at the filesystem root `/`. `graph.requiresOf` then walks `.luaurc` from `/` instead of `dir` and falsely reports every `@tests/...` require as unresolved on a valid done tree.
Critique: `done.go` passes `Root: "."` and `c0613/done-proof-reuse` passes an absolute path, so existing tests never hit the `input.Root == ""` branch that `donetree.go:128-130` itself supports. Passing `""` across the Go/Luau boundary leaves a latent contract mismatch between Go's root resolution and Luau's path join.
Consequences: Fixing `donetree.go:212` to pass `ruleRoot` (`"."` when `input.Root == ""`, else `input.Root`) and tightening `validate-done.luau:55` to refuse `payload.root == ""` (`failUsage("validate-done --json is not a valid rule input")`) ensures direct callers of `validate-done.luau` also fail closed instead of silently probing filesystem root `/`.
Recommendation: Set `ruleRoot := input.Root; if ruleRoot == "" { ruleRoot = "." }` and pass `Root: ruleRoot` in `donetree.go:212`; reject `payload.root == ""` in `z-nile/tests/validate-done.luau:55`; add a test case in `donetree_test.go` (`in.Root = ""`) asserting `l.asked.Root == "."` and a clean pass.
Erred: zz-execute
Upstream: none

### F4 [low] `z-nile/tests/acceptance/c0500/watch.txt` does not watch the Go test files and `lineup.luau` pinned by `c0500/isolated-pins.spec.luau`
Where: `z-nile/tests/acceptance/c0500/watch.txt` and `z-nile/tests/acceptance/c0500/isolated-pins.spec.luau:199-250`.
Evidence: Answering `final-review-002` F2, `c0500/isolated-pins.spec.luau` now reads and asserts exact markers and absence of `../.models.toml` in four files: `z-nile/tests/acceptance/c0500/lineup.luau`, `z-nile/go/internal/cmd/guardutil/guardutil_test.go`, `z-nile/go/internal/cmd/model/model_test.go`, and `z-nile/go/internal/cmd/work/work_test.go`. None of those four paths appears in `z-nile/tests/acceptance/c0500/watch.txt`; running `./zn affected z-nile/go/internal/cmd/guardutil/guardutil_test.go z-nile/go/internal/cmd/model/model_test.go z-nile/go/internal/cmd/work/work_test.go z-nile/tests/acceptance/c0500/lineup.luau` does not select any `c0500` spec.
Critique: Unlike `c0463/watch.txt` and `c0613/watch.txt`, which were updated in this diff to include the Go files their specs read, `c0500/watch.txt` was left unchanged. A future PR editing or deleting `TestModelLineAndCan`, `TestRecordedDecisions`, or `TestModelsAndConsentAndPreflight` will pass `z-nile/check.sh --affected` and trigger a post-merge `watch-net` watch-miss defect.
Consequences: Adding those four paths to `z-nile/tests/acceptance/c0500/watch.txt` (in sorted order) only causes `c0500` specs to be selected when those files change; verify with `./zn watch-check` and `./zn affected`.
Recommendation: Add `z-nile/go/internal/cmd/guardutil/guardutil_test.go`, `z-nile/go/internal/cmd/model/model_test.go`, `z-nile/go/internal/cmd/work/work_test.go`, and `z-nile/tests/acceptance/c0500/lineup.luau` to `z-nile/tests/acceptance/c0500/watch.txt` in sorted order and verify `./zn watch-check`.
Erred: zz-test
Upstream: none

Verdict: changes
