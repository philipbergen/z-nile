# Engine Luau-to-Go Migration Plan

This document defines the canonical rules, verification gates, and wave ordering for moving the `z-nile` tracker engine from Luau on Lune to native Go in `z-nile/go/cmd/zn`, one command or module at a time, until `zn` needs no embedded Luau interpreter, no Perl helpers, and no shell helpers.

**Status: done (`c0524`, the wave d cutover).** Every `zn` command is Go in `z-nile/go/` (Go 1.24 or newer, standard library only), and `./zn` is a short shell script that builds `.cache/bin/zn` from it and runs it. The Luau engine (`z-nile/engine/`), `z-nile/lib/*.luau`, the Perl helpers (`bounded.pl`, `measure.pl`, `replace-file.pl`; `gatequeue.pl` went with `c0545`), the root `scripts/**/*.luau`, the standalone `z-nile/*.luau` scripts and the embedded-Lune packaging are deleted. `./zn run`, `./zn replace-file` and `./zn wrap -- git|gh` replace the Perl helpers and `z-nile/engine/wrap.luau`. `./zn reach-check` is the permanent gate that keeps them deleted: it fails when an engine or `z-nile/lib` Luau file, a `z-nile/lib` Perl file, a retired standalone script, the Lune packaging, or a live spec requiring `@znile/engine` or `@znile/lib` comes back. Lune stays only for the spec runner and test harness under `z-nile/tests/` and each home's `tests/`. The rest of this document is the record of how the migration was run.

## Canonical Definitions

Until `c0524`, the tooling checks (`lune run z-nile/reach-check`, `./zn go-status`, and `lune run z-nile/go-parity`; the two Luau scripts and `z-nile/engine/goreach.luau` are gone, and `./zn reach-check` and `./zn go-status` are Go) shared one module (`z-nile/engine/goreach.luau`) and used these exact definitions:

- **Engine Luau**: every `.luau` file under `z-nile/engine/`, `z-nile/lib/`, and `scripts/` (used for `Engine Luau lines:` directory counting). Per the owner's 2026-12-06 ruling, any `@scripts/...` alias in any project (such as `pickman`'s `@scripts/lib/beta` and `@scripts/lib/opencloud`) also counts as naming/reaching Engine Luau in `reach-check`, `go-status`, and `bothFormSpecs`, and its `.luaurc`-resolved target file is checked on disk.
- **Every spec**: every `*.spec.luau` file across:
  - `z-nile/tests/tooling`
  - `z-nile/tests/acceptance`
  - `z-nile/tests/meta`
  - each registered project's `tests/` folder (`<home>/tests`, or `tests` for a catch-all root project)
  - every registered project's tracker root (`.trackers/<name>` or legacy `<name>/.tracker`), including `issues/done/`, `rafts/done/`, `acceptance/`, `experiments/`, `proofs/`, backlog, and `active/`.
- **Names**: a file names an Engine Luau module when `@znile/engine/...`, `@znile/lib/...`, `@scripts/...`, or exact `z-nile/engine/main[.luau]` appears in any non-comment string literal (as a `require` argument or any other string).
- **Reaches**: a spec or helper reaches an Engine Luau module when the module is named by the file itself or by any file in its transitive static `require` closure, followed through `z-nile/tests/lib`, each project's `<home>/tests/lib`, sibling non-`tests/lib` helpers, `@znile/*` intermediaries, and engine modules.
- **Run-time load rule**: a helper that loads a module from a path built at run time may take that path only from full alias strings written out in a spec or helper file. The Luau reach check (`lune run z-nile/reach-check`, gone since `c0524`) failed closed on:
  - dynamic `require(expr)` or `pcall(require, expr)` in any spec or helper (excluding `z-nile/tests/run.luau`);
  - runtime-constructed engine alias paths (`"@znile/engine/" .. x`, backtick interpolation `` `@znile/lib/{x}` ``, or `string.format` with `@scripts/%`);
  - non-literal `module = <expr>` table fields in any file referencing `hostile` (excluding `z-nile/tests/lib/hostile.luau` itself).

## Owner Rulings (2026-12-06)

1. **Tracker `done/` and game `@scripts/` enforcement**: `reach-check` blocks unconditionally on any missing Engine Luau target reached by `.trackers/**/done/` specs and treats any `@scripts/` alias in any project as Engine Luau. Closed backlog items fail only when a reached missing target existed at `baseRef`; open `design: ready` items may reference planned new modules declared in their (or transitive `depends_on`'s) `### Touched modules`.
2. **Parity runner cadence**: `lune run z-nile/go-parity` is a required pre-switch check (and runnable on demand) rather than running on every everyday `z-nile/check.sh` gate, avoiding doubled everyday spec runs and macOS kernel memory leaks (`d0426`).
3. **Spec decoupling and white-box cutover waiver (2026-12-07, Q3C)**: `c0557` decouples all 7 game/library suites (153 specs), all shared `z-nile/tests/lib/` CLI helpers (keeping the ~111+ black-box CLI specs green against Go `zn`), the 11 permanent Luau guard/runner specs in `z-nile/tests/` (including `z-nile/tests/tooling/repo-fence.spec.luau`, which every `<game>/tests/meta/fence.spec.luau` runs), and `z-nile/tests/meta/`, and waives `c0447`'s manual 2,515-row case-for-case ledger for internal white-box `z-nile/engine/*.luau` unit specs at `c0524` cutover (relying on Waves A–D2 Go unit tests, `go-parity`, and surviving CLI specs). Q3C supersedes `c0524`'s earlier Q3A preparation (`ffe84b749`, PR #1170, approved `14be3ff9f`) and requires running `./zn rework c0524 --stage design` before `./zn ready c0524` so `c0524`'s `Touched modules` and `acceptance/overrides-guard.spec.luau` cover white-box `z-nile/tests/{acceptance,tooling}/` spec retirement, `z-nile/tests/lib/{loops,scanners,modelspin}.luau`, and `z-nile/tests/acceptance/{c0042/ondisk,c0120/checkpaths}.luau`. The rework also covers the spec runner's suspension switch: `z-nile/tests/run.luau` requires `z-nile/tests/lib/suspend.luau`, which requires `z-nile/lib/settings.luau` (since c0609), so `c0524` decides whether the runner keeps that switch or reads `z-nile/settings.toml` another way before it deletes `z-nile/lib/*.luau`.

   `c0524` carried out this ruling (2026-12-16): it retired the white-box specs and helpers named above, moved the runner's suspension switch reader to `z-nile/tests/lib/testsettings.luau`, and deleted `z-nile/lib/graph.luau`, so `z-nile/tests/lib/graph.luau` is the one Luau graph reader and no change is made to two copies in the same change any more.

## Switch Checklist (Per Command or Module)

Every Luau-to-Go switch had to satisfy all seven rules before merging (`c0524` was the last switch; the checklist is kept as the record):

1. **Replace reaching specs case-for-case**: before deleting any Engine Luau module, replace every spec reaching it (including game project specs and `.trackers/` specs) case-for-case with a both-form spec (reaching zero Engine Luau) or a Go unit test in `z-nile/go/`.
2. **Decouple game library specs**: before deleting `@znile/lib/graph`, `@znile/lib/select`, `@scripts/lib/beta`, or `@scripts/lib/opencloud`, migrate each game spec that uses it to get the same result from the Go `zn` CLI or from a game-owned non-`@scripts/` copy, keeping every case.
3. **Update or remove test helpers**: update every test helper that names a deleted module so it no longer names it, or delete the helper together with the last spec that uses it.
4. **Prove parity and Go unit tests**:
   - run `lune run z-nile/go-parity` over all fast-tier `bothFormSpecs` (which runs each engine-free command spec against both Luau and the freshly built Go `zn` via `ZN_GO_BIN` with `ZN_SPEC_CACHE=off`) and confirm both forms pass;
   - run `go test ./...` in `z-nile/go` (including `TestNativeGoCommands`) and confirm all Go unit tests pass.
5. **Single live implementation**: in the switching change itself, register the command in `nativeGoCommands` (`z-nile/go/cmd/zn/commands.go`), delete its Luau implementation (post-`c0441`: `z-nile/engine/cmd/<name>.luau` and its `DISPATCH` entry in `z-nile/engine/main.luau`; pre-`c0441`: its `cmd.<name>` / `cmd["<name>"]` handler in `z-nile/engine/main.luau`), and delete the replaced Luau specs. There are never two live implementations of one command; `lune run z-nile/reach-check` enforced this in the gate until `c0524` deleted the Luau forms, and `./zn reach-check` now refuses any that comes back.
6. **Spec replacement ledger**: no spec case is removed without a named replacement that covers it. Every switching ticket must include a `### Spec replacements` table listing each removed spec/case beside its replacement both-form spec or Go test.
7. **Keep embedded Lune until last switch**: do not remove the embedded Lune runtime (`z-nile/go/cmd/znpack`, `lune.sum`, `z-nile/go/internal/payload`) before the last Luau command and module have switched.

## Inventory & Progress

Run `./zn go-status` from any checkout or worktree to inspect live progress (since `c0524` every command is Go and every count is 0):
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
| **Wave 3 (Wave B)** | `c0522` | `c0521` | Tracker state-mutating commands: `new`, `status`, `close`, `fold`, `unfold`, `recombine`, `release` (tracker half), `guess`, `raft-plan`, `provenance`, `spend`, `record`, etc. |
| **Wave 4 (Wave C)** | `c0523` | `c0522` | Delivery lifecycle commands: `ready`, `stop`, `worktree`, `worktree-prune`, `focus`, `start`, `commit`, `finish`, `restack`, `salvage`, `done`, `rework`. |
| **The rest of the commands** | `c0594` | `c0523`, `c0552` | In one batch, in place of `c0553` to `c0556`: `sync`, `land`, `approve`, `go-status`, `renumber`, `compact`, `remap`, `migrate`, `board`, `work`, `idea`, `dispatch`, `watch-bootstrap`, `watch-kick`, `watch-net`, and the gate's and hook's scripts `affected`, `roots`, `guard-bash`, `watch-check`, `watch-trace`, `reach-check`, `vacuous-exempt`, `local-limit`, `specs` and `preflight`. Their output is pinned by goldens captured from the Luau original (`z-nile/go/internal/porttest`). `./zn` still runs the Luau form: these commands are not in `nativeGoCommands` until `c0524` switches them. `c0524` switched them. |
| **Wave 5 (Wave D)**, done | `c0524` | `c0557` (which depends on `c0594`) | Done: the switch of the commands `c0594` ported, after the duties listed below, game library decoupling (`@znile/lib/graph`, `@znile/lib/select`, `@scripts/*`), deletion of remaining `z-nile/lib/*.luau` and `scripts/*.luau`, and removal of embedded Lune (`cmd/znpack`, `lune.sum`, `internal/payload`) and remaining Perl/shell helpers (`replace-file.pl`, `measure.pl`, `cpu.sh`, `kzone.sh`). The Perl helpers are gone; `cpu.sh` and `kzone.sh` stay, because the spec runner, the hooks and the gate still use them. |

### What `c0594` leaves to `c0524`

`c0524` resolved every item below (its design, sections 4 and 5): the list is kept as the record.

While both forms exist, the goldens hold what the Luau original printed when they were captured. The list below is kept by hand, so it can miss a change: no check compares the two forms after `c0594` lands. The design of `c0524` therefore starts from a fresh comparison of both forms of all 24 commands, not from this list. The goldens were captured on 2026-12-13, so every later change to the original is in

```
git log --oneline --no-merges bcc78c226..origin/main -- z-nile/engine z-nile/lib 'z-nile/*.luau'
```

and each commit it lists that touches one of the 24 commands is either in the Go form, with its golden captured again, or a reason why not is in `c0524`'s design. Before `c0524` deletes the engine it must also:

1. Port `z-nile/engine/wrap.luau`. It is no `zn` command, but `z-nile/bin/git` and `z-nile/bin/gh` start it in every dispatched step, so deleting the engine first would break every dispatched run. Resolved by `c0524`: `z-nile/go/internal/wrapper` and `./zn wrap -- git|gh`, which `z-nile/bin/git` and `z-nile/bin/gh` run.
2. Change the goldens whose text names something the switch removes, in both copies (`z-nile/tests/acceptance/c0594/` and `z-nile/go/internal/porttest/testdata/port/`), and the Go text with them. `golden-vacuous-exempt__write-and-check.txt` advises running a Luau script. Resolved by `c0524`: it and the Go text advise `./zn vacuous-exempt`.
3. Bring `golden-guard-bash__verdicts.txt` and `z-nile/go/internal/boundcmd` to the limit `c0585` set. The golden was captured before it, so the Go form's refusals still say `zn run` takes up to 3600 seconds, and the Luau original says 129600. Only the advice differs: `zn run` itself takes 129600 in both. Resolved by `c0524`: the refusals quote 129600.
4. Bring the five `golden-dispatch__*.txt` that hold a step's prompt (`chain-design`, `design-step`, `files-a-review`, `new`, `new-in-a-project`) and `z-nile/go/internal/dispatch/prompt.go` to the text `c0528` gave `z-nile/engine/dispatch.luau`: two or three alternatives before a block, and the stops that are immediate. `c0528` landed after the goldens were captured. `./zn dispatch` runs the Luau form until then and sends the new text; an installed Go `zn` sends the old one, and the skills the step reads hold the rule either way. Resolved by `c0524`: `prompt.go` and the five goldens hold the `c0528` text.
5. Decide the mark of a moved id counter (`Tombstone` in `z-nile/go/internal/trackerstate`). Both forms compare it, newline included, with what `git show` printed after its white space was trimmed, so a run refuses a true mark. That fails closed, and this repository's counter moved long ago. Resolved by `c0524`: the comparison also accepts the mark without its trailing newline.
6. Remove the remaining `c0545` (`9893a08b7` / `e689a1f5e`, Remove gate queue) gate-queue compatibility shims at cutover once AC7's checksum-pinned folded specs are retired: remove `"gatequeue"` and `notStarted = 75` from `z-nile/go/internal/cmd/preflight/preflight.go` (and the `"gatequeue"` filter in `z-nile/go/internal/cmd/deliveryutil/guesscheck.go`), `gateNotStarted = 75` / `errNotStarted` from `z-nile/go/internal/cmd/land/land.go`, `exitNotRun = 75` from `z-nile/go/internal/cmd/watchcmd/net.go`, and the `lockHeld = 75` branch in `z-nile/go/internal/cmd/specs/specs.go`. Resolved by `c0524`: the shims are removed.
