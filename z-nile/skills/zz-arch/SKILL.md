---
name: zz-arch
description: Code structure rules for z-nile's own tooling (the zn program, the gate, the guards, the runner and harness, the tooling specs) - Go in z-nile/go, the spec runner and harness in strict Luau on Lune under z-nile/tests, pure modules over texts with reads at the edge, one reader per format, guards that fail closed. Read before designing or writing anything in z-nile/ (its tests/ included), zn or scripts/. A project's own code follows its own skill (pickman-arch).
---

# Architecture (z-nile)

These rules are for the tooling: z-nile's files, which belong to no game. A project's code (pickman's `src/`) follows that project's own architecture rules, `pickman-arch` for pickman.

## Layout
| path | contains |
|---|---|
| `zn` | the command, at the repository root: a short bash shim that builds `.cache/bin/zn` from `z-nile/go` (`z-nile/lib/gobuild.sh`) when its Go sources changed, and runs it |
| `z-nile/go/cmd/zn/` | the `zn` program. `main.go` parses arguments, runs the guard and `ZN_SPEC_TRACE`, and dispatches every command in `nativeGoCommands` (`commands.go`) to its package in `z-nile/go/internal/cmd/<name>` (including `internal/cmd/hook` for `zn hook <pre-bash|post-edit|post-steps|session-end>` and `internal/cmd/query` with its stat-validated `.cache/zn/list-front.v1` frontmatter cache); shared multi-command helpers live in acyclic packages beside them (`cli`, `guardutil`, `stateutil`, `deliveryutil`, …). Every other package is one concern (`projects`, `publish`, `gitx`, `proc`, `fsx`, `host` including `gitplaces.go` and `gitindex.go`, `trackerstate`, `dispatch`, `lessons`, `skills`, `doctor`, `modelpreflight` in `guardutil`, …) |
| `z-nile/go/internal/cmd/run`, `z-nile/lib/cpu.sh`, `z-nile/go/internal/cmd/reap`, `z-nile/go/internal/boundcmd`, `z-nile/go/internal/cmd/guardbash` | the bounded runner (`./zn run`), the reaper's rules, the hook's rules and its entry |
| `z-nile/go/` | the tooling's Go module (`module znile`, standard library only): `cmd/zn` is the `zn` program, `cmd/sigguard` the static signal-safety check the gate runs before `go test`, `internal/assets` the static files (the app page, the templates, the vendored scripts) a standalone `zn` built by `z-nile/lib/znbuild.sh` embeds, and `cmd/znlive` is the live layer's one binary (flags and exit codes), `internal/live` its state and ops (pure over requests and events), `internal/store` the log and snapshot, `internal/wire` the Unix-socket server and client, `internal/where` the state directory, socket and processes. `z-nile/lib/gobuild.sh` builds the binary, and `./zn live build` runs it |
| `z-nile/lib/` | what the gate, the runner and `zn` share, all shell: `ac.sh` (every `check.sh`), `fence.sh` and `git-hooks/` (the repository guards), `par.sh`, `cpu.sh`, `kzone.sh`, `gobuild.sh` and `znbuild.sh` (the builds of `zn`) |
| `z-nile/skills/` | z-nile's skills: the pipeline (`z-…`) and the skills called from inside a step (`zz-…`), linked into `.claude/skills/` by `./zn skills` |
| `z-nile/templates/` | the item, raft and prompt templates |
| `z-nile/projects.toml` | the project registry: each project's name and root (its home is the folder holding the root) |
| `<root>/tributaries.toml`, `z-nile/go/internal/cmd/query/tributaries.go` | a project's tributary definitions (name and purpose, in order) and the one reader of that file; a unit names its own tributary in a `tributary:` line (f0422) |
| `z-nile/check.sh`, `./zn affected`, `./zn roots`, `setup.sh` | the gate, the affected-spec selector, the registry's shell reader and the bootstrap |
| `./zn reach-check`, `z-nile/go-migration.md` | the permanent cutover gate (it fails when an engine or `z-nile/lib` Luau file, a `z-nile/lib` Perl helper, a retired standalone script, the Lune packaging or a live spec requiring `@znile/engine` or `@znile/lib` comes back), and the record of the finished Luau-to-Go migration: its definitions, switch checklist (`### Spec replacements`), and wave plan (`c0447`, `c0520`–`c0524`) |
| `./zn local-limit`, `./zn watch-trace` | the `<= 150` `^local` line check over a folder of Luau files and the command-trace watch rewriter |
| `z-nile/tests/run.luau`, `validate-done.luau`, `lib/`, `tooling/`, `meta/`, `acceptance/` | the shared spec runner and harness (Luau on Lune, the only Luau the tooling keeps; `lib/testsettings.luau` reads the runner's suspension switch), the thin rule-owner helper that Go's done-tree check asks for fence/cache/require rules, the tooling's specs, its structural rules and z-nile's promoted specs; they run from z-nile's home, `z-nile/` |
| `z-nile/app/index.html`, `z-nile/app/live.js`, `z-nile/tests/tooling/app-surfaces.node.js` | the app page: its registry of surfaces (`SURFACES`), its kit, one `<script data-mock>` block for each surface not live yet (each holds its own made-up data) and its shell; the data layer, whose one table paints each live surface from the daemon's facts; and the gate's node check of both. A UI ticket changes the in-app mock in `z-nile/app/index.html` first when its design differs from it, and when built it registers its surfaces live in `z-nile/app/live.js` and deletes their mock blocks in the same change. |

## Rules (the first and third are enforced by `z-nile/tests/meta/architecture.spec.luau`, the ninth by `z-nile/tests/acceptance/c0193/tree.spec.luau`)
1. **`--!strict` is the first line of every Luau file**, `.trackers/` folders aside.
2. **The tooling is Go in `z-nile/go/` (Go 1.24 or newer); the only Luau on Lune left is the spec runner and test harness in `z-nile/tests/`. The Go code is standard library only, no CGO, `gofmt -l` empty, `go vet ./...` clean, every exported identifier documented in one line, no goroutine without an owner and an exit, no wait without a deadline or a context, errors returned and never swallowed.** Shell only where a shell must run it: `zn`, `check.sh` files, `ac.sh`, `fence.sh` and the hooks. Every command is registered in `nativeGoCommands` (`z-nile/go/cmd/zn/commands.go`); the migration that put them there is recorded in `z-nile/go-migration.md`, and `./zn reach-check` in the gate keeps the retired Luau engine, its libraries and Perl helpers from coming back.
3. **Requires are relative, or through the root `.luaurc` aliases** (`@znile`, `@tests`, `@scripts`, `@lune`); `@znile` names `z-nile/`, because an alias can't hold a hyphen. Every require under `z-nile/tests/` resolves. Specs require only through aliases, because `done` moves them.
4. **Pure over texts, reads at the edge.** A module that parses, plans or checks takes text and data and returns results or problems; one `load` function, or the command (`z-nile/go/cmd/zn`, its package in `internal/cmd/`, and their shared helper packages), does the reading and writing. Spec the pure part directly and the command through a fixture (zz-test skill, "Specs never touch the real repository").
5. **One reader per format.** Each file format has one reader, and every command uses it: `internal/projects` for `projects.toml` (and `./zn roots` for the shell), `internal/cmd/query/tributaries.go` for each root's `tributaries.toml`, `internal/cmd/lessons` for lessons and `harvest.md`, `internal/cmd/skills` for the skill folders and their links, `internal/cmd/idutil` for the counter and the compaction map.
6. **Parsers refuse ambiguity.** A repeated single-value field, an unknown key or an out-of-shape value is a problem the parser names, with the file and the rule.
7. **Guards fail closed.** A guard acts only on its one explicit "no" answer and treats every other outcome as guarded. Configuration that widens a guard is read from `origin/main`, never from the working tree a branch can edit.
8. **Every refusal names the path, the item or the rule** it broke, so the person reading it can fix it without reading the code.
9. **Every scanning loop advances on every pass, or fails closed.** A `while` or `repeat` loop steps its position by a literal at its top level (`i += 1`) or through `scan.advance(i, next)`; any other loop is listed with why it ends in `z-nile/tests/lib/loops.luau`. "Proven" means no write that the loop's own lines show; a loop that reads text is never proven, always listed and swept, because a write through a call, a closure or an alias is the reviewer's question. A function that walks a text gets a case in `z-nile/tests/lib/scanners.luau`, with a witness (an input and the result only the scanner's work gives), which runs it over every short hostile text under a limit (`z-nile/tests/lib/hostile.luau`, through the bounded runner of zz-test).

A Lune entry the gate runs, and so an agent may start bare, joins `ToolingTargets` in `z-nile/go/internal/boundcmd/boundcmd.go` (the PreToolUse hook refuses every other `lune run` that is not wrapped).

## Design checklist (answer these in every tooling issue's Design section)
- **Scalability**: the git calls, file reads and processes per command, and how they grow with the items, the roots and the projects.
- **Maintainability**: where the next project, root, skill or command plugs in, and which one reader it goes through.
- **Usability**: the command line (usage text, refusals that name the rule) and every exhaustive list a new command or file kind must join (the main checkout's command list, the read-only set, the usage text).
- **Touched modules**: the exact paths, used for spend attribution and for choosing affected tests.

## Lessons
Read the `## Lessons` section of `z-nile/skills/zz-rules/SKILL.md` and follow it.
