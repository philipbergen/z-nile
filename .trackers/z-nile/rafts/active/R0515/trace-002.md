# Trace: R0515

Commit: eb7fa9bc0fe418c22dce65f5f492430405abc5e8

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0189:P1: The real repository refuses any ref update to a commit authored or committed under @example.invalid, so prototype branches can't trip every running gate | .trackers/z-nile/issues/active/c0189/c0189.md:53 | .trackers/z-nile/issues/active/c0189/check.sh:100 | z-nile/lib/repo-hooks/reference-transaction:1 |
| c0189:AC1: The repository hook (`z-nile/lib/repo-hooks/reference-transaction`) refuses, in git's `prepared` phase, any update of `HEAD` or a ref (commit, branch, tag, `update-ref`, `worktree add -b`, detached commit, fetch, a push into the repository, a rebase that replays one) to a commit whose author or committer address ends in `@example.invalid` in any letter case, naming the ref, the role, the address and the fix; it allows ordinary identities, lookalike domains, deleting a ref, a no-op update, a branch that already sits at a fixture commit, pseudo-refs, symbolic updates, non-commit objects and every other phase; it refuses when it cannot read the new commits; a repository without it (every spec fixture, a clone) is unaffected; and the fence's own ref guard still decides first and passes what it allows on to it. | .trackers/z-nile/issues/active/c0189/c0189.md:74 | .trackers/z-nile/issues/active/c0189/check.sh:100 | z-nile/lib/repo-hooks/reference-transaction:1 |
| c0189:AC2: `hooks.Plan` returns `ok` only for an exact, executable copy of our own file with no moved hooks folder, `install` for a missing, differing or non-executable copy of our own file (flagged `Older` when the differing, executable copy is a text `origin/main`'s first-parent history has held, which `--check` accepts with a note), `refuse` for a hook without our marker, a link or other non-file, a moved hooks folder, or a reference text without our marker, and `none` when `origin/main` has no hook yet, naming every problem, its fix and whose copy it compared with; `hooks.Redirects` returns only the value git follows (the last), dropping the fence's `command` scope and the repository's own folder; `hooks.BlobIDs` reads the texts the source has had. | .trackers/z-nile/issues/active/c0189/c0189.md:84 | .trackers/z-nile/issues/active/c0189/check.sh:102 | z-nile/go/internal/cmd/hooks/plan.go:56 |
| c0189:AC3: `./zn hooks` installs `origin/main`'s copy of the hook (the tree's own only when the repository has no `origin` remote), byte for byte and executable (`0755`), atomically via `fsx.ReplaceFile`, into the git directory every worktree shares (from the main checkout or any worktree), never a checkout's unmerged edit, so that every checkout's `--check` agrees; it is a no-op when the hook is current, replaces our own stale or non-executable copy, never overwrites an unknown hook, a link or a folder, and does nothing when `origin/main` has no hook yet; `./zn hooks --check` writes nothing, exits 0 for `ok`, `none` and an older reviewed copy (with a note), and 1 for every other state, including a failed read of `origin/main` and an origin whose main was never fetched; an install that cannot write, a reference without the hook and a bad option each exit 1 with their message. | .trackers/z-nile/issues/active/c0189/c0189.md:84 | .trackers/z-nile/issues/active/c0189/check.sh:104 | z-nile/go/internal/cmd/hooks/hooks.go:26 |
| c0189:AC4: The gate's static stage runs `./zn hooks --check` after the skills stage and `--plan` lists it; `setup.sh` runs `./zn hooks` after its `--tools` exit and before its gate; `cmd/zn` registers `"hooks"` and lists `hooks [--check]` in usage; `zz-rules` (table, main-checkout list, read-only list, Merging step 2), `zz-arch`, `zz-review` and `SETUP.md` name the command or the folder; the prototype rule sends a scratch clone to `.cache/.tmp/` (never `$TMPDIR` or the scratchpad) across `z-design`, `zz-execute`, `zz-test`, and the hook's message; `zz-test` states the gate-in-a-clone rule and the `branch -m`/`-c` limit; the retry-once rule appears in `zz-test` and `AGENTS.md`; only `internal/cmd/hooks/plan.go` spells `hooksPath`; and the hook and tripwire both name `@example.invalid`. | .trackers/z-nile/issues/active/c0189/c0189.md:116 | .trackers/z-nile/issues/active/c0189/check.sh:106 | z-nile/check.sh:716 |
| c0189:AC5: Promoted specs `repo-fence`, `c0131/accept`, `c0131/refuse`, `c0055/setup-run`, `c0116/docs`, `c0172/merge`, `c0077/replace-file`, and `c0077/cache-paths` still pass. | .trackers/z-nile/issues/active/c0189/c0189.md:133 | .trackers/z-nile/issues/active/c0189/check.sh:108 | z-nile/setup.sh:108 |
| c0189:AC6: None. | .trackers/z-nile/issues/active/c0189/c0189.md:233 | .trackers/z-nile/issues/active/c0189/check.sh:100 | z-nile/lib/repo-hooks/reference-transaction:1 |
| c0189:AC7: None. (After the merge, run `./zn hooks` in the main checkout and confirm `./zn hooks --check` exits 0.) | .trackers/z-nile/issues/active/c0189/c0189.md:236 | .trackers/z-nile/issues/active/c0189/check.sh:104 | z-nile/go/internal/cmd/hooks/hooks.go:26 |

## Source files

| file | claims |
|---|---|
| z-nile/check.sh | c0189:AC4, c0189:AC5 |
| z-nile/go/cmd/zn/commands.go | c0189:AC3, c0189:AC4 |
| z-nile/go/cmd/zn/commands_test.go | c0189:AC4 |
| z-nile/go/cmd/zn/main.go | c0189:AC3, c0189:AC4 |
| z-nile/go/internal/cmd/gostatus/gostatus_test.go | c0189:AC4 |
| z-nile/go/internal/cmd/hooks/hooks.go | c0189:AC3 |
| z-nile/go/internal/cmd/hooks/hooks_test.go | c0189:AC2, c0189:AC3 |
| z-nile/go/internal/cmd/hooks/plan.go | c0189:AC2, c0189:AC4 |
| z-nile/lib/repo-hooks/reference-transaction | c0189:P1, c0189:AC1, c0189:AC4 |
| z-nile/setup.sh | c0189:AC4, c0189:AC5 |
