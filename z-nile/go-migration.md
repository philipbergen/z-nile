# Engine Luau-to-Go Migration Plan

This document defines the canonical rules, verification gates, and wave ordering for moving the `z-nile` tracker engine from Luau on Lune to native Go in `z-nile/go/cmd/zn`, one command or module at a time, until `zn` needs no embedded Luau interpreter, no Perl helpers, and no shell helpers.

## Canonical Definitions

All tooling checks (`lune run z-nile/reach-check`, `./zn go-status`, and `lune run z-nile/go-parity`) share one module (`z-nile/engine/goreach.luau`) and use these exact definitions:

- **Engine Luau**: every `.luau` file under `z-nile/engine/`, `z-nile/lib/`, and `scripts/` (used for `Engine Luau lines:` directory counting). Per the owner's 2026-12-06 ruling, any `@scripts/...` alias in any project (such as `pickman`'s `@scripts/lib/beta` and `@scripts/lib/opencloud`) also counts as naming/reaching Engine Luau in `reach-check`, `go-status`, and `bothFormSpecs`, and its `.luaurc`-resolved target file is checked on disk.
- **Every spec**: every `*.spec.luau` file across:
  - `z-nile/tests/tooling`
  - `z-nile/tests/acceptance`
  - `z-nile/tests/meta`
  - each registered project's `tests/` folder (`<home>/tests`, or `tests` for a catch-all root project)
  - every registered project's tracker root (`.trackers/<name>` or legacy `<name>/.tracker`), including `issues/done/`, `rafts/done/`, `acceptance/`, `experiments/`, `proofs/`, backlog, and `active/`.
- **Names**: a file names an Engine Luau module when `@znile/engine/...`, `@znile/lib/...`, `@scripts/...`, or exact `z-nile/engine/main[.luau]` appears in any non-comment string literal (as a `require` argument or any other string).
- **Reaches**: a spec or helper reaches an Engine Luau module when the module is named by the file itself or by any file in its transitive static `require` closure, followed through `z-nile/tests/lib`, each project's `<home>/tests/lib`, sibling non-`tests/lib` helpers, `@znile/*` intermediaries, and engine modules.
- **Run-time load rule**: a helper that loads a module from a path built at run time may take that path only from full alias strings written out in a spec or helper file. `lune run z-nile/reach-check` fails closed on:
  - dynamic `require(expr)` or `pcall(require, expr)` in any spec or helper (excluding `z-nile/tests/run.luau`);
  - runtime-constructed engine alias paths (`"@znile/engine/" .. x`, backtick interpolation `` `@znile/lib/{x}` ``, or `string.format` with `@scripts/%`);
  - non-literal `module = <expr>` table fields in any file referencing `hostile` (excluding `z-nile/tests/lib/hostile.luau` itself).

## Owner Rulings (2026-12-06)

1. **Tracker `done/` and game `@scripts/` enforcement**: `reach-check` blocks unconditionally on any missing Engine Luau target reached by `.trackers/**/done/` specs and treats any `@scripts/` alias in any project as Engine Luau. Closed backlog items fail only when a reached missing target existed at `baseRef`; open `design: ready` items may reference planned new modules declared in their (or transitive `depends_on`'s) `### Touched modules`.
2. **Parity runner cadence**: `lune run z-nile/go-parity` is a required pre-switch check (and runnable on demand) rather than running on every everyday `z-nile/check.sh` gate, avoiding doubled everyday spec runs and macOS kernel memory leaks (`d0426`).

## Switch Checklist (Per Command or Module)

Every Luau-to-Go switch must satisfy all seven rules before merging:

1. **Replace reaching specs case-for-case**: before deleting any Engine Luau module, replace every spec reaching it (including game project specs and `.trackers/` specs) case-for-case with a both-form spec (reaching zero Engine Luau) or a Go unit test in `z-nile/go/`.
2. **Decouple game library specs**: before deleting `@znile/lib/graph`, `@znile/lib/select`, `@scripts/lib/beta`, or `@scripts/lib/opencloud`, migrate each game spec that uses it to get the same result from the Go `zn` CLI or from a game-owned non-`@scripts/` copy, keeping every case.
3. **Update or remove test helpers**: update every test helper that names a deleted module so it no longer names it, or delete the helper together with the last spec that uses it.
4. **Prove parity and Go unit tests**:
   - run `lune run z-nile/go-parity` over all fast-tier `bothFormSpecs` (which runs each engine-free command spec against both Luau and the freshly built Go `zn` via `ZN_GO_BIN` with `ZN_SPEC_CACHE=off`) and confirm both forms pass;
   - run `go test ./...` in `z-nile/go` (including `TestNativeGoCommands`) and confirm all Go unit tests pass.
5. **Single live implementation**: in the switching change itself, register the command in `nativeGoCommands` (`z-nile/go/cmd/zn/commands.go`), delete its Luau implementation (post-`c0441`: `z-nile/engine/cmd/<name>.luau` and its `DISPATCH` entry in `z-nile/engine/main.luau`; pre-`c0441`: its `cmd.<name>` / `cmd["<name>"]` handler in `z-nile/engine/main.luau`), and delete the replaced Luau specs. There are never two live implementations of one command; `lune run z-nile/reach-check` enforces this in the gate.
6. **Spec replacement ledger**: no spec case is removed without a named replacement that covers it. Every switching ticket must include a `### Spec replacements` table listing each removed spec/case beside its replacement both-form spec or Go test.
7. **Keep embedded Lune until last switch**: do not remove the embedded Lune runtime (`z-nile/go/cmd/znpack`, `lune.sum`, `z-nile/go/internal/payload`) before the last Luau command and module have switched.

## Inventory & Progress

Run `./zn go-status` from any checkout or worktree to inspect live progress:
- every engine command marked `Go` or `Luau` (with helper notes such as `perl: bounded.pl`);
- remaining Luau files and lines in `z-nile/engine`, `z-nile/lib`, and `scripts/`;
- per-tree spec counts split into `naming`, `through-helper`, and `clean`;
- every test helper that still names or reaches Engine Luau.

## Ordered Wave Plan

The wave order favours what the `omarchy` run needs first and prioritizes removing Perl and shell helper dependencies (`bounded.pl`, `gatequeue.pl`, `replace-file.pl`, `measure.pl`, `cpu.sh`, `kzone.sh`):

| Wave | Ticket | Depends on | Scope |
|---|---|---|---|
| **Already Go** | — | — | `app`, `init`, `install`, `live`, `upgrade`, `version` (plus GitHub-release half of `release`). |
| **Wave 0** | `c0447` | — | Reach gate (`z-nile/reach-check.luau` in `z-nile/check.sh`), `./zn go-status`, both-form parity harness (`ZN_GO_BIN` + `z-nile/go-parity.luau` + cache bypass in `z-nile/tests/run.luau`), `z-nile/go/cmd/zn/commands.go`, `z-nile/go-migration.md`, and updated skills. |
| **Wave 1** | `c0520` | `c0441`, `c0447` | Core Go foundations: `projects`, `store`, `frontmatter`, `proc`/`fsx`, `gitx`, `publish`. |
| **Wave 2 (Wave A)** | `c0521` | `c0520` | Read-only, guard, and host commands (22 commands), including `run` (eliminating `bounded.pl`) and `gate-queue` (eliminating `gatequeue.pl`) plus `omarchy` read/status/guard commands (`list`, `find`, `members`, `audit`, `stamp`, `guesses`, `stack`, `workstreams`, `capture`, `who`, `busy`, `doctor`, `check`, `check-design`, `model`, `rounds`, `prompt`, `skills`, `lessons`, `trace`, `promote-check`, `metrics`). |
| **Wave 3 (Wave B)** | `c0522` | `c0521` | Tracker state-mutating commands (20 commands): `new`, `status`, `close`, `fold`, `unfold`, `recombine`, `release` (tracker half), `guess`, `renumber`, `compact`, `remap`, `migrate`, `raft-plan`, `provenance`, `spend`, `record`, etc. |
| **Wave 4 (Wave C)** | `c0523` | `c0522` | Delivery lifecycle commands (13 commands): `ready`, `stop`, `worktree`, `worktree-prune`, `focus`, `start`, `commit`, `finish`, `restack`, `salvage`, `sync`, `land`, `done`, `approve`, `rework`. |
| **Wave 5 (Wave D)** | `c0524` | `c0523` | Orchestration commands (`work`, `dispatch`, `idea`, `board`, `watch-*`, `reap`, `go-status`), game library decoupling (`@znile/lib/graph`, `@znile/lib/select`, `@scripts/*`), deletion of remaining `z-nile/lib/*.luau` and `scripts/*.luau`, and removal of embedded Lune (`cmd/znpack`, `lune.sum`, `internal/payload`) and remaining Perl/shell helpers (`replace-file.pl`, `measure.pl`, `cpu.sh`, `kzone.sh`). |
