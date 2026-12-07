# Trace: R0249

Commit: 133f47d473ef2e8e84d80afa2e060c87f05701cf

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0447:P1: The engine is Luau run by the Lune interpreter: about 41,600 lines in `z-nile/engine`, 1,946 lines in the 8 Luau files of `z-nile/lib` (beside its shell and perl helpers) and 171 lines in the 22 Luau files under `scripts/`, and nothing records which command or module moves to Go next or in what order. |  |  |  |
| c0447:P2: Nothing defines how a moved command is proven to behave the same as its Luau form. |  |  |  |
| c0447:P3: Specs in every spec tree name an engine Luau path (`@znile/engine`, `@znile/lib` or `@scripts/`) and break when that module is deleted: 62 of the 111 files in `z-nile/tests/tooling`, 131 of the 283 in `z-nile/tests/acceptance`, 1 of the 3 in `z-nile/tests/meta`, 24 in the game projects' `tests/` folders and 196 in the `.tracker` folders. |  |  |  |
| c0447:P4: More specs in those trees name no engine Luau path themselves and load one only through a test helper (12 in `z-nile/tests/tooling` by the earlier count), so a count of specs that name a path is still too low. |  |  |  |
| c0447:P5: Game specs are among them: `pickman/tests/meta/architecture.spec.luau` and `pickman/tests/place/main-walls.spec.luau` require `@znile/lib/graph`, `portal/tests/acceptance/f0205/place.spec.luau` requires `@znile/lib/select`, and `pickman/tests/acceptance/c0064/plan.spec.luau` requires `@scripts/lib/beta`. |  |  |  |
| c0447:P6: Seven helpers in `z-nile/tests/lib` name engine Luau: `seal`, `netfix`, `loops`, `fakecli`, `deploylist` and `cachepaths` by `require`, and `scanners` as strings (`@znile/engine/{paths,ids,skills,raftcheck,boundcmd,trace}` and `@znile/lib/graph`) that `hostile.luau` loads at run time, so a closure over static `require`s misses it. |  |  |  |
| c0447:P7: No one can see how much of the engine has moved to Go and how much is left. |  |  |  |
| c0447:S1: The engine moves to native Go one command or module at a time, until the Go program needs no Luau interpreter, no perl and no shell helper. |  |  |  |
| c0447:S2: "Engine Luau" means every Luau file under `z-nile/engine`, `z-nile/lib` and `scripts/`, and every rule and count below uses that one definition. |  |  |  |
| c0447:S3: "Every spec" means every spec file in `z-nile/tests/tooling`, `z-nile/tests/acceptance`, `z-nile/tests/meta`, each registered project's `tests/` folder and every `.tracker` folder, and every rule and count below uses that one set. |  |  |  |
| c0447:S4: A file "names" an engine Luau module when the module's alias path (`@znile/engine/…`, `@znile/lib/…`, `@scripts/…`) appears anywhere in it, as a `require` argument or as any other string. |  |  |  |
| c0447:S5: A spec "reaches" an engine Luau module when the module is named by the spec, or by any file in the transitive closure of what the spec names, followed through `z-nile/tests/lib` helpers, the projects' own test helpers and other engine modules. |  |  |  |
| c0447:S6: A helper that loads a module from a path it builds at run time takes that path only from alias strings written out in full in a spec or helper file, and the reach check fails on any run-time load in a spec or helper that it cannot trace to such a string. |  |  |  |
| c0447:S7: Each move keeps the command line, the output, the exit codes and the files written exactly as they are. |  |  |  |
| c0447:S8: Every spec that reaches no engine Luau module and runs an engine command runs against both the Luau engine and the Go program. |  |  |  |
| c0447:S9: Before a switch, every spec that reaches a module the switch deletes (game project specs and tracker acceptance specs included) is replaced, case for case, by a spec that runs on both forms or by a Go unit test of the Go form. |  |  |  |
| c0447:S10: A game spec that uses an engine Luau module as a library (`@znile/lib/graph`, `@znile/lib/select`, `@scripts/lib/beta`) is changed, before the switch that deletes that module, to get the same result from the Go program's command line or from a copy of the module the game project owns, and its cases stay. |  |  |  |
| c0447:S11: Before a switch, every test helper that reaches a module the switch deletes is changed to no longer name it, or is deleted together with the last spec that uses it. |  |  |  |
| c0447:S12: A command switches to its Go form only when all its both-form specs pass on both forms, its replacement Go unit tests pass, and no remaining spec or test helper reaches a module the switch deletes. |  |  |  |
| c0447:S13: A check in the gate computes the reach of every spec and helper and fails when any of them reaches an engine Luau path that does not exist, so a switch that deletes a still-reached module cannot pass. |  |  |  |
| c0447:S14: The reach check has a spec that proves it fails for a deleted module named only as a string in a helper, and for one required only by a game project spec. |  |  |  |
| c0447:S15: The change that switches a command deletes its Luau form and the replaced specs, so there are never two live implementations of one command and the gate passes with no spec broken or skipped. |  |  |  |
| c0447:S16: No spec case is removed without a named replacement that covers it, and the switching change lists each removed spec beside its replacement. |  |  |  |
| c0447:S17: One command prints every engine command marked Luau or Go, the Luau lines left in each of `z-nile/engine`, `z-nile/lib` and `scripts/`, the count of specs that still reach engine Luau per spec tree (split into naming it and through-helper), and the helpers that still name it. |  |  |  |
| c0447:S18: The order favours what the omarchy run needs first and what removes a perl or shell dependency. |  |  |  |
| c0447:AC1: `lune run z-nile/reach-check` passes on the real repository and on clean fixtures (including existing game `@scripts/` targets, existing `done/` targets, and closed backlog items), and fails for a deleted module reached only by a `.trackers/**/done/` spec, a deleted `@scripts/` module required only by a game project spec, a deleted module named only as a string in a helper, a deleted module required only by a game project spec, a deleted module reached through a multi-hop helper chain or sibling non-`tests/lib` helper, a deleted module reached only by an open tracker acceptance spec, untraceable run-time loads, and a command present in both Luau and Go. |  |  |  |
| c0447:AC2: `./zn go-status` prints every engine command marked `Luau` or `Go`, the Luau lines left in each of `z-nile/engine`, `z-nile/lib` and `scripts/`, the count of specs reaching engine Luau per spec tree split into `naming` and `through-helper` (counting any `@scripts/` alias in any project as naming engine Luau), and the helpers that still name engine Luau, computed live from disk. |  |  |  |
| c0447:AC3: `./zn` fails closed (exit 2) when `ZN_GO_BIN` is not an executable regular file and execs it when executable; `lune run z-nile/go-parity -- --list` lists engine-free command specs and excludes engine-Luau, wrapper-only, `@tests/lib/live`, and `.git`-less sandbox specs; `go-parity` refuses engine-Luau specs, runs clean specs against both Luau and Go forms, and fails when the Go form diverges; `z-nile/tests/run.luau` bypasses the spec-pass cache when `ZN_GO_BIN` is set (proven behaviourally in `$TMPDIR` with cache-write, cache-hit, and `ZN_GO_BIN` cache-bypass assertions). |  |  |  |
| c0447:AC4: `lune run z-nile/go-parity` passes end-to-end against both Luau and the freshly built Go `zn` binary for all fast-tier `bothFormSpecs`. |  |  |  |
| c0447:AC5: `z-nile/check.sh` runs `lune run z-nile/reach-check`, `z-nile/engine/boundcmd.luau` lists `z-nile/reach-check` and `z-nile/go-parity` in `TOOLING`, `z-nile/go/cmd/zn/commands.go` defines `nativeGoCommands`, `z-nile/go-migration.md` records all definitions, switch rules, `### Spec replacements` rule, child-chore wave ownership (`c0520`–`c0524`), and ordered waves favouring omarchy and perl/shell removal, and `zz-arch`, `zz-test` and `zz-rules` restate the new rules and `go-status`. |  |  |  |
| c0447:AC6: `go test -v -count=1 -run '^TestNativeGoCommands$' ./cmd/zn` passes in `z-nile/go`, proving `TestNativeGoCommands` ran and verified `nativeGoCommands`. |  |  |  |
| c0447:AC7: `z-nile/tests/acceptance/c0193/finishes.spec.luau` and `z-nile/tests/acceptance/c0460/requires.spec.luau` match their whole-file `pin.digest` pins and fast `c0460/requires.spec.luau` passes (`c0193/finishes.spec.luau` is in `z-nile/tests/slow.tsv` and is run once during execution and logged in `## Verification log`). |  |  |  |
| c0447:AC8: `z-nile/tests/meta/architecture.spec.luau` and `z-nile/tests/meta/scanning-loops.spec.luau` pass (all `goreach` scanning loops advance via `scan.advance` and are covered in `z-nile/tests/lib/scanners.luau`). |  |  |  |
| c0447:AC9: none |  |  |  |
| c0447:AC10: none |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/check.sh |  |
| z-nile/engine/boundcmd.luau |  |
| z-nile/engine/goreach.luau |  |
| z-nile/engine/gostatus.luau |  |
| z-nile/engine/main.luau |  |
| z-nile/go-parity.luau |  |
| z-nile/go/cmd/zn/commands.go |  |
| z-nile/go/cmd/zn/commands_test.go |  |
| z-nile/reach-check.luau |  |
| z-nile/tests/lib/cachepaths.luau |  |
| z-nile/tests/lib/loops.luau |  |
| z-nile/tests/lib/scanners.luau |  |
| z-nile/tests/lib/speccache.luau |  |
| z-nile/tests/run.luau |  |
| zn |  |
