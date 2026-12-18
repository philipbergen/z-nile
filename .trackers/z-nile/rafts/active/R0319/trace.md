# Trace: R0319

Commit: b255821bc26a05ba4d21f775433ef772e2633b40

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0524:P1: Wave 5 (c0447): Port orchestration commands, decouple game libs, and remove embedded Lune and Perl helpers | .trackers/z-nile/issues/active/c0524/c0524.md:20, .trackers/z-nile/issues/active/c0524/c0524.md:37 (Problem and Solution; design sections 1 to 11 from line 155) | .trackers/z-nile/issues/active/c0524/check.sh:10, .trackers/z-nile/issues/active/c0524/check.sh:75, .trackers/z-nile/issues/active/c0524/check.sh:77 (AC1, AC6 and AC8 runs; the whole of check.sh proves the problem line between them) | zn:4, z-nile/go/cmd/zn/commands.go:4, z-nile/go/internal/cmd/reachcheck/reachcheck.go:44, z-nile/check.sh:479 |
| c0524:AC1: Zero `.luau` files remain under `z-nile/engine/`, `z-nile/lib/`, or root `scripts/`; zero `.pl` files remain under `z-nile/lib/`; zero of the 14 retired standalone `z-nile/*.luau` scripts (including `local-limit.luau`, `watch-trace.luau`, `settings.luau`, `proof-cache.luau` and `static-cache.luau`), embedded-Lune packaging (`cmd/znpack`, `lune.sum`, `internal/payload`, `internal/lunepin`), or white-box engine helpers (`modelspin.luau`, `c0042/ondisk.luau`, `c0120/checkpaths.luau`) remain; `z-nile/templates/board.html` exists; and `nativeGoCommands` registers all 84 live `zn` commands (omitting `gate-queue`, including `local-limit`, `preflight`, `proof-cache`, `reach-check`, `replace-file`, `settings`, `static-cache`, `watch-trace`, `wrap`) with `TestNativeGoCommands` passing; no non-test Go file names a retired `z-nile/<script>` or builds a `lune run z-nile/<stage>` argv, and Go's done-tree check starts `z-nile/tests/validate-done`, which exists. | .trackers/z-nile/issues/active/c0524/c0524.md:680, .trackers/z-nile/issues/active/c0524/c0524.md:293, .trackers/z-nile/issues/active/c0524/c0524.md:358 (criterion; section 7 deletions; section 9 no retired Luau) | .trackers/z-nile/issues/active/c0524/check.sh:10; .trackers/z-nile/issues/active/c0524/acceptance/cutover-tree.spec.luau line 46 (no legacy engine Luau, lib Luau, root scripts Luau, lib Perl, standalone Luau, Lune packaging, or white-box helper files remain), line 110 (nativeGoCommands lists all live zn commands sorted and duplicate-free and TestNativeGoCommands passes), line 209 (non-test Go code starts no retired Luau script and the done-tree check runs from the test harness); focused-review-001 F1-F4 fixed and verified in focused-review-002 (approve) | z-nile/go/cmd/zn/commands.go:4, z-nile/go/cmd/zn/commands_test.go:27, z-nile/go/internal/proofcache/donevalidate.go:452, z-nile/go/internal/cmd/deliveryutil/donetree.go:144, z-nile/tests/validate-done.luau:1 (the deletions themselves are the rows under Source files) |
| c0524:AC2: Root `./zn` is a `<= 35`-line Go-only launcher shim with zero Lune, Perl, or command routing, passes `ZN_LAUNCHER_TOP` on `exec` (supporting out-of-repo and cross-worktree invocations), includes `-type d` in `find -newer` so `.go` deletions trigger rebuilds, fails closed (exit 2) on invalid `ZN_GO_BIN` or `ZN_PREBUILT_ZN`, execs valid `ZN_GO_BIN`, auto-builds/reuses `<checkout>/.cache/bin/zn` via `gobuild.sh --cmd zn`, preserves caller cwd for `run`, refuses removed `gate-queue` (exit 1), and serves bare `./zn` / `--help` / `version` natively in Go. | .trackers/z-nile/issues/active/c0524/c0524.md:681, .trackers/z-nile/issues/active/c0524/c0524.md:241 (criterion; section 6 front door) | .trackers/z-nile/issues/active/c0524/check.sh:11, .trackers/z-nile/issues/active/c0524/acceptance/zn-shim.spec.luau:30 (root ./zn is a minimal Go-only launcher shim with zero Lune, Perl, or command routing); the same spec line 76 (./zn fails closed on bad ZN_GO_BIN or ZN_PREBUILT_ZN, execs valid ZN_GO_BIN, anchors ZN_LAUNCHER_TOP across worktrees/out-of-repo, and rebuilds on .go deletion) | zn:4, zn:14, z-nile/lib/gobuild.sh:35, z-nile/go/cmd/zn/main.go:449 |
| c0524:AC3: `./zn reach-check` passes silently on the cutover repository, fails closed (exit 1 naming the offending path) in fixtures on any stray engine/lib/root-scripts `.luau`, `z-nile/lib/*.pl`, any of the 11 retired standalone `z-nile/*.luau` scripts (including `local-limit.luau` and `watch-trace.luau`), embedded-Lune packaging artifact, or live spec/helper referencing an engine Luau alias across `z-nile/tests/` and every registered game home (including `artillery/tests/`), and leaves historical `.trackers/**/done/` specs exempt and immutable. | .trackers/z-nile/issues/active/c0524/c0524.md:682, .trackers/z-nile/issues/active/c0524/c0524.md:171 (criterion; section 2 permanent cutover gate) | .trackers/z-nile/issues/active/c0524/check.sh:12, .trackers/z-nile/issues/active/c0524/acceptance/reach-check.spec.luau:83 (./zn reach-check passes silently on the cutover repository); the same spec line 89 (./zn reach-check fails closed on stray engine Luau, lib Perl, standalone Luau, Lune packaging, or live alias refs while leaving done/ immutable) | z-nile/go/internal/cmd/reachcheck/reachcheck.go:44, z-nile/check.sh:479 |
| c0524:AC4: `./zn replace-file [--] <dest> [<src>]` handles `-h`/`--help` (exit 0 without writing), rejects unknown `-*` flags before `--` (exit 2), supports `--` for dash-prefixed filenames, atomically replaces symlinks to files and directories without modifying targets, refuses real directories, writes mode `0644` from `<src>` or stdin, and preserves `<dest>` on errors with zero leftover temp files. | .trackers/z-nile/issues/active/c0524/c0524.md:683, .trackers/z-nile/issues/active/c0524/c0524.md:187 (criterion; section 3 atomic file replace) | .trackers/z-nile/issues/active/c0524/check.sh:13; .trackers/z-nile/issues/active/c0524/acceptance/replace-file.spec.luau line 45 (./zn replace-file handles --help and --, replaces symlinks atomically, refuses real directories, writes 0644 from file or stdin, and leaves zero temp files) | z-nile/go/internal/cmd/replacefile/replacefile.go:18, z-nile/go/cmd/zn/main.go:274 |
| c0524:AC5: `z-nile/lib/znbuild.sh` builds a static `0755` native Go `zn` binary without Lune or `cmd/znpack` and with zero writes to `<checkout>/z-nile/go/` on working-tree builds, `./zn install` from a checkout binary always builds from `origin/main` via `znbuild.sh`, `zn version` prints `z-nile <commit>` (no `lune` token, no `-dirty` on `--ref origin/main`) with zero cache extraction, standalone `zn app` serves embedded `index.html` and `live.js` from private `0700` per-user cache dirs after checkout deletion, and Go unit tests pass across `internal/assets`, `internal/release`, `internal/wrapper`, `internal/cmd/{wrap,reachcheck,replacefile}`, `internal/boundcmd`, `internal/dispatch`, `internal/trackerstate`, and `internal/host`. | .trackers/z-nile/issues/active/c0524/c0524.md:684, .trackers/z-nile/issues/active/c0524/c0524.md:155, .trackers/z-nile/issues/active/c0524/c0524.md:241 (criterion; section 1 embedded assets; section 6 build, install, version) | .trackers/z-nile/issues/active/c0524/check.sh:14; .trackers/z-nile/issues/active/c0524/acceptance/native-build.spec.luau line 64 (znbuild.sh builds a native 0755 Go binary with zero Lune and zero checkout writes, ./zn install builds origin/main, version prints z-nile commit with zero extraction, and standalone zn app serves embedded assets), line 277 (Go unit tests pass for internal/assets, internal/release, internal/wrapper, internal/cmd/wrap, internal/cmd/reachcheck, internal/cmd/replacefile, internal/boundcmd, internal/dispatch, internal/trackerstate, and internal/host) | z-nile/lib/znbuild.sh:86, z-nile/go/internal/assets/extract.go:32, z-nile/go/cmd/zn/install.go:275, z-nile/go/cmd/zn/main.go:358 |
| c0524:AC6: `z-nile/check.sh` (keeping `d0603` `sigguard` and `pickman_signal_jail`, dropping `lune run z-nile/local-limit`, switching `--touches z-nile/engine` to `./zn affected --touches z-nile/go`), `z-nile/lib/{ac,fence}.sh` (keeping `pickman_signal_jail`), `z-nile/bin/{git,gh}` (enforcing dispatch wrapper rules via Go `./zn wrap`), `z-nile/tests/run.luau`, `z-nile/tests/lib/{hostile,homespec,cachepaths,loops,scanners,speccache}.luau`, surviving `z-nile/tests/tooling/*.spec.luau`, and `scripts/hooks/pre-bash.sh` invoke Go `zn` with zero `z-nile/lib/*.pl` or Lune engine-script calls (preserving inline `perl -e` in `fence.sh` and `scripts/hooks/{post-edit,session-end}.sh`), `z-nile/check.sh --full --project z-nile --plan` lists `sigguard`, `pickman_signal_jail`, and both Go builds, and the guard/cachepaths/signal-jail/scanning-loops/home specs (`pickman` and `artillery`) stay green. The spec runner's suspension switch reads `[gate]` through `z-nile/tests/lib/testsettings.luau` (no `lib/settings` require), `z-nile/check.sh` and `z-nile/lib/ac.sh` start `zn settings --gate go_test_cache`, `zn proof-cache` and `zn static-cache` (never `lune run z-nile/{settings,proof-cache,static-cache}`), `./zn settings --gate luau_specs` prints `on` or `suspended` and `--gate bogus` exits 2 naming the switch, `./zn proof-cache`/`./zn static-cache` exit 2 on an unknown subcommand, and `z-nile/tests/lib/fencerules.luau` and `z-nile/tests/meta/bound-every-probe.spec.luau` name no `z-nile/engine/` file or `z-nile/lib/bounded.pl`. | .trackers/z-nile/issues/active/c0524/c0524.md:685, .trackers/z-nile/issues/active/c0524/c0524.md:196, .trackers/z-nile/issues/active/c0524/c0524.md:293, .trackers/z-nile/issues/active/c0524/c0524.md:332, .trackers/z-nile/issues/active/c0524/c0524.md:374 (criterion; section 4 wrappers; section 7 rewiring; section 8 gate tooling; section 10 Q3C coverage) | .trackers/z-nile/issues/active/c0524/check.sh:75; .trackers/z-nile/issues/active/c0524/acceptance/gate-and-hooks.spec.luau line 43 (gate, lib shims, spec runner, hostile helper, homespec, cachepaths, loops/scanners, bin wrappers, tooling guards, and pre-bash hook call Go zn with zero lib/*.pl or Lune engine calls while keeping sigguard, pickman_signal_jail, and inline perl in fence/hooks), line 147 (z-nile/bin/gh and z-nile/bin/git enforce dispatch wrapper rules via Go ./zn wrap without lune), line 185 (z-nile/check.sh --full --project z-nile --plan lists sigguard, signal-jailed go test, and both Go builds), line 201 (the runner's suspension switch, the gate's settings, proof-cache and static-cache stages, and the bound-probe lists run without z-nile/lib or standalone Luau scripts) | z-nile/check.sh:474, z-nile/check.sh:638, z-nile/bin/git:11, z-nile/bin/gh:10, scripts/hooks/pre-bash.sh:13, z-nile/tests/run.luau:532, z-nile/go/internal/cmd/wrap/wrap.go:49, z-nile/go/internal/cmd/settings/settings.go:27, z-nile/go/internal/cmd/proofcache/cmd.go:61, z-nile/go/internal/cmd/staticcache/staticcache.go:44 |
| c0524:AC7: `z-nile/go` passes `gofmt -l`, `go vet ./...`, `go run ./cmd/sigguard .`, stdlib-only `go.mod`, exported-identifier doc-comment checks (`zz-arch` Rule 2), and full `pickman_signal_jail -- go test -count=1 -timeout 300s ./...` (in an isolated `.cache/` copy bounded by `./zn run`); all `c0594` `go-migration.md` handoffs hold (`c0585`, `c0528`, `vacuous-exempt`, `Tombstone`, `c0545` gate-queue shim removal, `porttest` golden sync); and `.gitignore`, `z-nile/go-migration.md`, `SETUP.md`, `cmd/zn/main.go` usage, and `z-nile/skills/{zz-arch,zz-test,zz-rules}/SKILL.md` restate the Go-only architecture. | .trackers/z-nile/issues/active/c0524/c0524.md:686, .trackers/z-nile/issues/active/c0524/c0524.md:216 (criterion; section 5 c0594 handoffs and golden sync) | .trackers/z-nile/issues/active/c0524/check.sh:76, .trackers/z-nile/issues/active/c0524/acceptance/docs-and-go.spec.luau:51 (z-nile/go passes gofmt, go vet, sigguard, stdlib-only check, and doc-comment check); the same spec line 98 (c0594 go-migration.md handoffs hold and go-migration.md, SETUP.md, .gitignore, cmd/zn usage, and zz-arch/zz-test/zz-rules restate the completed Go-only architecture). Green in results.txt; with ZN_PROOF_CACHE=off or ZN_STATIC_CACHE=off exported too, since gittest.Env drops the session switches (final-review-001 F3) | z-nile/go/internal/boundcmd/boundcmd.go:31, z-nile/go/internal/dispatch/prompt.go:116, z-nile/go/internal/trackerstate/trackerstate.go:291, .gitignore:12 |
| c0524:AC8: Every narrowed or Q3C-retired promoted acceptance spec stays within `Overrides:`, preserves all unretired `it(...)` cases and assertions against the merge base (zero `pin.joined` comment-outs), deletes only Q3C white-box Engine Luau specs/helpers or explicit `RETIREMENT_FILES`, passes under `lune run tests/run`, and leaves zero surviving promoted specs invoking retired `lune run z-nile/*`, `z-nile/lib/*.pl`, `z-nile/engine/wrap`, `cmd/znpack`, `lune.sum`, `internal/payload`, or `internal/lunepin`. The same guard holds `z-nile/tests/tooling/` (deletions only white-box at the merge base, including relative requires that resolve into `z-nile/engine/` or `z-nile/lib/`; changes only to the 22 surviving specs, keeping every case) and `z-nile/tests/lib/` (changes only to `cachepaths`, `fence`, `fencerules`, `homespec`, `hostile`, `loops`, `scanners`, `speccache`, `suspend`; `modelspin` deleted; `testsettings` and `donecheck` added; `loops`/`scanners` lose only entries of deleted files and `@znile/` modules), and after the cutover no file under `z-nile/tests/` requires a retired helper (`modelspin`, `c0042/ondisk`, `c0120/checkpaths`) or a deleted engine/lib module. | .trackers/z-nile/issues/active/c0524/c0524.md:687, .trackers/z-nile/issues/active/c0524/c0524.md:374, .trackers/z-nile/issues/active/c0524/c0524.md:387, .trackers/z-nile/issues/active/c0524/c0524.md:654 (criterion; section 10 Q3C coverage; section 11 overrides; the Overrides line) | .trackers/z-nile/issues/active/c0524/check.sh:77; .trackers/z-nile/issues/active/c0524/acceptance/overrides-guard.spec.luau line 409 (narrowed and Q3C-retired promoted acceptance specs stay within Overrides:, preserve all unretired cases/assertions, and leave zero legacy engine invocations), line 511 (white-box tooling retirement and the shared test helpers loops, scanners, modelspin, ondisk and checkpaths stay within c0524's coverage) | z-nile/tests/lib/loops.luau:1, z-nile/tests/lib/scanners.luau:1, z-nile/tests/lib/hostile.luau:88, z-nile/tests/inputs.tsv:1 |
| c0524:AC9: none | .trackers/z-nile/issues/active/c0524/c0524.md:690 (the "none" under Judged; not a criterion) | .trackers/z-nile/issues/active/c0524/check.sh:10 (vacuous; nothing tests a "none") | zn:4 (vacuous) |
| c0524:AC10: none | .trackers/z-nile/issues/active/c0524/c0524.md:693 (the "none" under Observed; not a criterion) | .trackers/z-nile/issues/active/c0524/check.sh:10 (vacuous; nothing tests a "none") | zn:4 (vacuous) |

## Source files

| file | claims |
|---|---|
| .gitignore | c0524:AC7 |
| scripts/affected.luau | c0524:AC1 |
| scripts/hooks/pre-bash.sh | c0524:AC6 |
| scripts/lib/changed.luau | c0524:AC1 |
| scripts/lib/graph.luau | c0524:AC1 |
| scripts/lib/sh.luau | c0524:AC1 |
| scripts/tracker/audit.luau | c0524:AC1 |
| scripts/tracker/board.luau | c0524:AC1 |
| scripts/tracker/chart.luau | c0524:AC1 |
| scripts/tracker/claims.luau | c0524:AC1 |
| scripts/tracker/compact.luau | c0524:AC1 |
| scripts/tracker/gate.luau | c0524:AC1 |
| scripts/tracker/history.luau | c0524:AC1 |
| scripts/tracker/ids.luau | c0524:AC1 |
| scripts/tracker/ledger.luau | c0524:AC1 |
| scripts/tracker/lessons.luau | c0524:AC1 |
| scripts/tracker/paths.luau | c0524:AC1 |
| scripts/tracker/projects.luau | c0524:AC1 |
| scripts/tracker/publish.luau | c0524:AC1 |
| scripts/tracker/spend.luau | c0524:AC1 |
| scripts/tracker/stats.luau | c0524:AC1 |
| scripts/tracker/status.luau | c0524:AC1 |
| scripts/tracker/store.luau | c0524:AC1 |
| scripts/tracker/trail.luau | c0524:AC1 |
| z-nile/README.html | c0524:AC7 |
| z-nile/affected.luau | c0524:AC1 |
| z-nile/bin/gh | c0524:AC6 |
| z-nile/bin/git | c0524:AC6 |
| z-nile/check.sh | c0524:AC6 |
| z-nile/engine/adapters.luau | c0524:AC1 |
| z-nile/engine/agentenv.luau | c0524:AC1 |
| z-nile/engine/approval.luau | c0524:AC1 |
| z-nile/engine/approvalfacts.luau | c0524:AC1 |
| z-nile/engine/approveplace.luau | c0524:AC1 |
| z-nile/engine/approverun.luau | c0524:AC1 |
| z-nile/engine/approvewalk.luau | c0524:AC1 |
| z-nile/engine/audit.luau | c0524:AC1 |
| z-nile/engine/autospend.luau | c0524:AC1 |
| z-nile/engine/bindvet.luau | c0524:AC1 |
| z-nile/engine/board.luau | c0524:AC1 |
| z-nile/engine/boardprov.luau | c0524:AC1 |
| z-nile/engine/boardrefresh.luau | c0524:AC1 |
| z-nile/engine/boardview.luau | c0524:AC1 |
| z-nile/engine/boundcmd.luau | c0524:AC1 |
| z-nile/engine/broker.luau | c0524:AC1 |
| z-nile/engine/buffer.luau | c0524:AC1 |
| z-nile/engine/chart.luau | c0524:AC1 |
| z-nile/engine/checkdesign.luau | c0524:AC1 |
| z-nile/engine/checkdesigncmd.luau | c0524:AC1 |
| z-nile/engine/checkpaths.luau | c0524:AC1 |
| z-nile/engine/checks.luau | c0524:AC1 |
| z-nile/engine/claims.luau | c0524:AC1 |
| z-nile/engine/cli.luau | c0524:AC1 |
| z-nile/engine/closing.luau | c0524:AC1 |
| z-nile/engine/cmd/approve.luau | c0524:AC1 |
| z-nile/engine/cmd/audit.luau | c0524:AC1 |
| z-nile/engine/cmd/board.luau | c0524:AC1 |
| z-nile/engine/cmd/busy.luau | c0524:AC1 |
| z-nile/engine/cmd/capture.luau | c0524:AC1 |
| z-nile/engine/cmd/check-design.luau | c0524:AC1 |
| z-nile/engine/cmd/check.luau | c0524:AC1 |
| z-nile/engine/cmd/close.luau | c0524:AC1 |
| z-nile/engine/cmd/commit.luau | c0524:AC1 |
| z-nile/engine/cmd/compact.luau | c0524:AC1 |
| z-nile/engine/cmd/dispatch.luau | c0524:AC1 |
| z-nile/engine/cmd/doctor.luau | c0524:AC1 |
| z-nile/engine/cmd/done.luau | c0524:AC1 |
| z-nile/engine/cmd/find.luau | c0524:AC1 |
| z-nile/engine/cmd/finish.luau | c0524:AC1 |
| z-nile/engine/cmd/focus.luau | c0524:AC1 |
| z-nile/engine/cmd/fold.luau | c0524:AC1 |
| z-nile/engine/cmd/go-status.luau | c0524:AC1 |
| z-nile/engine/cmd/guess.luau | c0524:AC1 |
| z-nile/engine/cmd/guesses.luau | c0524:AC1 |
| z-nile/engine/cmd/idea.luau | c0524:AC1 |
| z-nile/engine/cmd/land.luau | c0524:AC1 |
| z-nile/engine/cmd/lessons.luau | c0524:AC1 |
| z-nile/engine/cmd/list.luau | c0524:AC1 |
| z-nile/engine/cmd/members.luau | c0524:AC1 |
| z-nile/engine/cmd/metrics.luau | c0524:AC1 |
| z-nile/engine/cmd/migrate.luau | c0524:AC1 |
| z-nile/engine/cmd/model.luau | c0524:AC1 |
| z-nile/engine/cmd/new.luau | c0524:AC1 |
| z-nile/engine/cmd/promote-check.luau | c0524:AC1 |
| z-nile/engine/cmd/prompt.luau | c0524:AC1 |
| z-nile/engine/cmd/provenance.luau | c0524:AC1 |
| z-nile/engine/cmd/raft-plan.luau | c0524:AC1 |
| z-nile/engine/cmd/ready.luau | c0524:AC1 |
| z-nile/engine/cmd/reap.luau | c0524:AC1 |
| z-nile/engine/cmd/recombine.luau | c0524:AC1 |
| z-nile/engine/cmd/record.luau | c0524:AC1 |
| z-nile/engine/cmd/release.luau | c0524:AC1 |
| z-nile/engine/cmd/remap.luau | c0524:AC1 |
| z-nile/engine/cmd/renumber.luau | c0524:AC1 |
| z-nile/engine/cmd/restack.luau | c0524:AC1 |
| z-nile/engine/cmd/rework.luau | c0524:AC1 |
| z-nile/engine/cmd/rounds.luau | c0524:AC1 |
| z-nile/engine/cmd/salvage.luau | c0524:AC1 |
| z-nile/engine/cmd/skills.luau | c0524:AC1 |
| z-nile/engine/cmd/spend.luau | c0524:AC1 |
| z-nile/engine/cmd/stack.luau | c0524:AC1 |
| z-nile/engine/cmd/stamp.luau | c0524:AC1 |
| z-nile/engine/cmd/start.luau | c0524:AC1 |
| z-nile/engine/cmd/status.luau | c0524:AC1 |
| z-nile/engine/cmd/stop.luau | c0524:AC1 |
| z-nile/engine/cmd/sync.luau | c0524:AC1 |
| z-nile/engine/cmd/trace.luau | c0524:AC1 |
| z-nile/engine/cmd/unfold.luau | c0524:AC1 |
| z-nile/engine/cmd/watch-bootstrap.luau | c0524:AC1 |
| z-nile/engine/cmd/watch-kick.luau | c0524:AC1 |
| z-nile/engine/cmd/watch-net.luau | c0524:AC1 |
| z-nile/engine/cmd/who.luau | c0524:AC1 |
| z-nile/engine/cmd/work.luau | c0524:AC1 |
| z-nile/engine/cmd/workstreams.luau | c0524:AC1 |
| z-nile/engine/cmd/worktree-prune.luau | c0524:AC1 |
| z-nile/engine/cmd/worktree.luau | c0524:AC1 |
| z-nile/engine/compact.luau | c0524:AC1 |
| z-nile/engine/contract.luau | c0524:AC1 |
| z-nile/engine/costrow.luau | c0524:AC1 |
| z-nile/engine/credential.luau | c0524:AC1 |
| z-nile/engine/depgraph.luau | c0524:AC1 |
| z-nile/engine/dispatch.luau | c0524:AC1 |
| z-nile/engine/dispatcher.luau | c0524:AC1 |
| z-nile/engine/doctor.luau | c0524:AC1 |
| z-nile/engine/easy.luau | c0524:AC1 |
| z-nile/engine/front.luau | c0524:AC1 |
| z-nile/engine/gate.luau | c0524:AC1 |
| z-nile/engine/gitroot.luau | c0524:AC1 |
| z-nile/engine/goreach.luau | c0524:AC1 |
| z-nile/engine/gostatus.luau | c0524:AC1 |
| z-nile/engine/guard.luau | c0524:AC1 |
| z-nile/engine/guesscheck.luau | c0524:AC1 |
| z-nile/engine/guesses.luau | c0524:AC1 |
| z-nile/engine/history.luau | c0524:AC1 |
| z-nile/engine/idalloc.luau | c0524:AC1 |
| z-nile/engine/idea.luau | c0524:AC1 |
| z-nile/engine/ids.luau | c0524:AC1 |
| z-nile/engine/kimisession.luau | c0524:AC1 |
| z-nile/engine/layergit.luau | c0524:AC1 |
| z-nile/engine/ledger.luau | c0524:AC1 |
| z-nile/engine/lessons.luau | c0524:AC1 |
| z-nile/engine/lifecycle.luau | c0524:AC1 |
| z-nile/engine/light.luau | c0524:AC1 |
| z-nile/engine/lightgit.luau | c0524:AC1 |
| z-nile/engine/lightready.luau | c0524:AC1 |
| z-nile/engine/livecall.luau | c0524:AC1 |
| z-nile/engine/liveemit.luau | c0524:AC1 |
| z-nile/engine/liveview.luau | c0524:AC1 |
| z-nile/engine/main.luau | c0524:AC1 |
| z-nile/engine/mainguards.luau | c0524:AC1 |
| z-nile/engine/mergerecords.luau | c0524:AC1 |
| z-nile/engine/modelcmd.luau | c0524:AC1 |
| z-nile/engine/modelconsent.luau | c0524:AC1 |
| z-nile/engine/modelguard.luau | c0524:AC1 |
| z-nile/engine/modelpreflight.luau | c0524:AC1 |
| z-nile/engine/models.luau | c0524:AC1 |
| z-nile/engine/modelstep.luau | c0524:AC1 |
| z-nile/engine/mutants.luau | c0524:AC1 |
| z-nile/engine/openlist.luau | c0524:AC1 |
| z-nile/engine/origin.luau | c0524:AC1 |
| z-nile/engine/paths.luau | c0524:AC1 |
| z-nile/engine/preflight.luau | c0524:AC1 |
| z-nile/engine/projects.luau | c0524:AC1 |
| z-nile/engine/projroot.luau | c0524:AC1 |
| z-nile/engine/promoted.luau | c0524:AC1 |
| z-nile/engine/provenance.luau | c0524:AC1 |
| z-nile/engine/prsync.luau | c0524:AC1 |
| z-nile/engine/publish.luau | c0524:AC1 |
| z-nile/engine/raftcheck.luau | c0524:AC1 |
| z-nile/engine/raftplan.luau | c0524:AC1 |
| z-nile/engine/readycheck.luau | c0524:AC1 |
| z-nile/engine/readyfacts.luau | c0524:AC1 |
| z-nile/engine/reap.luau | c0524:AC1 |
| z-nile/engine/recording.luau | c0524:AC1 |
| z-nile/engine/render.luau | c0524:AC1 |
| z-nile/engine/restackcmd.luau | c0524:AC1 |
| z-nile/engine/restackplan.luau | c0524:AC1 |
| z-nile/engine/reviewrec.luau | c0524:AC1 |
| z-nile/engine/rework.luau | c0524:AC1 |
| z-nile/engine/rounds.luau | c0524:AC1 |
| z-nile/engine/roundscmd.luau | c0524:AC1 |
| z-nile/engine/runner.luau | c0524:AC1 |
| z-nile/engine/salvagecmd.luau | c0524:AC1 |
| z-nile/engine/salvageplan.luau | c0524:AC1 |
| z-nile/engine/scan.luau | c0524:AC1 |
| z-nile/engine/scratch.luau | c0524:AC1 |
| z-nile/engine/sendback.luau | c0524:AC1 |
| z-nile/engine/sessionread.luau | c0524:AC1 |
| z-nile/engine/sessions.luau | c0524:AC1 |
| z-nile/engine/skills.luau | c0524:AC1 |
| z-nile/engine/spectrace.luau | c0524:AC1 |
| z-nile/engine/spend.luau | c0524:AC1 |
| z-nile/engine/stack.luau | c0524:AC1 |
| z-nile/engine/stamps.luau | c0524:AC1 |
| z-nile/engine/stats.luau | c0524:AC1 |
| z-nile/engine/status.luau | c0524:AC1 |
| z-nile/engine/store.luau | c0524:AC1 |
| z-nile/engine/themefacts.luau | c0524:AC1 |
| z-nile/engine/themewrite.luau | c0524:AC1 |
| z-nile/engine/trace.luau | c0524:AC1 |
| z-nile/engine/trackerstate.luau | c0524:AC1 |
| z-nile/engine/trail.luau | c0524:AC1 |
| z-nile/engine/treehash.luau | c0524:AC1 |
| z-nile/engine/tributaries.luau | c0524:AC1 |
| z-nile/engine/unitsfacts.luau | c0524:AC1 |
| z-nile/engine/unitswrite.luau | c0524:AC1 |
| z-nile/engine/waiting.luau | c0524:AC1 |
| z-nile/engine/watchcmd.luau | c0524:AC1 |
| z-nile/engine/who.luau | c0524:AC1 |
| z-nile/engine/work.luau | c0524:AC1 |
| z-nile/engine/workcan.luau | c0524:AC1 |
| z-nile/engine/workerlive.luau | c0524:AC1 |
| z-nile/engine/workgraph.luau | c0524:AC1 |
| z-nile/engine/workread.luau | c0524:AC1 |
| z-nile/engine/worktreeprune.luau | c0524:AC1 |
| z-nile/engine/wrap.luau | c0524:AC1 |
| z-nile/engine/wrapper.luau | c0524:AC1 |
| z-nile/engine/wsplan.luau | c0524:AC1 |
| z-nile/go-parity.luau | c0524:AC1 |
| z-nile/go/cmd/zn/commands.go | c0524:AC1 |
| z-nile/go/cmd/zn/commands_test.go | c0524:AC1 |
| z-nile/go/cmd/zn/engine_cache_test.go | c0524:AC1 |
| z-nile/go/cmd/zn/front.go | c0524:AC2, c0524:AC5 |
| z-nile/go/cmd/zn/front_review_test.go | c0524:AC2, c0524:AC5 |
| z-nile/go/cmd/zn/front_round3_test.go | c0524:AC2, c0524:AC5 |
| z-nile/go/cmd/zn/front_round4_test.go | c0524:AC2, c0524:AC5 |
| z-nile/go/cmd/zn/front_round5_test.go | c0524:AC1 |
| z-nile/go/cmd/zn/front_round6_test.go | c0524:AC1 |
| z-nile/go/cmd/zn/front_test.go | c0524:AC2, c0524:AC5 |
| z-nile/go/cmd/zn/install.go | c0524:AC5 |
| z-nile/go/cmd/zn/install_test.go | c0524:AC5 |
| z-nile/go/cmd/zn/live_launcher.go | c0524:AC2, c0524:AC5 |
| z-nile/go/cmd/zn/login_within_test.go | c0524:AC2, c0524:AC5 |
| z-nile/go/cmd/zn/lune.sum | c0524:AC1 |
| z-nile/go/cmd/zn/main.go | c0524:AC2, c0524:AC5 |
| z-nile/go/cmd/zn/main_test.go | c0524:AC2, c0524:AC5 |
| z-nile/go/cmd/zn/release.go | c0524:AC5 |
| z-nile/go/cmd/zn/release_test.go | c0524:AC5 |
| z-nile/go/cmd/zn/tty.go | c0524:AC2, c0524:AC5 |
| z-nile/go/cmd/zn/wave_a2_test.go | c0524:AC2, c0524:AC5 |
| z-nile/go/cmd/zn/wave_a3.go | c0524:AC2, c0524:AC5 |
| z-nile/go/cmd/zn/wave_a3_test.go | c0524:AC2, c0524:AC5 |
| z-nile/go/cmd/zn/wave_a_test.go | c0524:AC2, c0524:AC5 |
| z-nile/go/cmd/zn/wave_b.go | c0524:AC2, c0524:AC5 |
| z-nile/go/cmd/zn/wave_b2.go | c0524:AC2, c0524:AC5 |
| z-nile/go/cmd/zn/wave_b2_test.go | c0524:AC2, c0524:AC5 |
| z-nile/go/cmd/zn/wave_b3.go | c0524:AC2, c0524:AC5 |
| z-nile/go/cmd/zn/wave_b3_test.go | c0524:AC2, c0524:AC5 |
| z-nile/go/cmd/zn/wave_b4_test.go | c0524:AC2, c0524:AC5 |
| z-nile/go/cmd/zn/wave_b_test.go | c0524:AC2, c0524:AC5 |
| z-nile/go/cmd/zn/wave_c.go | c0524:AC2, c0524:AC5 |
| z-nile/go/cmd/zn/wave_c_test.go | c0524:AC2, c0524:AC5 |
| z-nile/go/cmd/zn/wave_d1.go | c0524:AC2, c0524:AC5 |
| z-nile/go/cmd/zn/wave_d1_test.go | c0524:AC2, c0524:AC5 |
| z-nile/go/cmd/zn/wave_d2.go | c0524:AC2, c0524:AC5 |
| z-nile/go/cmd/zn/wave_d2_test.go | c0524:AC2, c0524:AC5 |
| z-nile/go/cmd/zn/wave_d4.go | c0524:AC2, c0524:AC5 |
| z-nile/go/cmd/zn/wave_ported_test.go | c0524:AC2, c0524:AC5 |
| z-nile/go/cmd/zn/workui.go | c0524:AC2, c0524:AC5 |
| z-nile/go/cmd/znlive/watch_test.go | c0524:AC7 |
| z-nile/go/cmd/znpack/main.go | c0524:AC1 |
| z-nile/go/cmd/znpack/main_test.go | c0524:AC1 |
| z-nile/go/internal/assets/assets.go | c0524:AC5 |
| z-nile/go/internal/assets/assets_embed.go | c0524:AC5 |
| z-nile/go/internal/assets/assets_none.go | c0524:AC5 |
| z-nile/go/internal/assets/assets_test.go | c0524:AC5 |
| z-nile/go/internal/assets/extract.go | c0524:AC5 |
| z-nile/go/internal/boundcmd/boundcmd.go | c0524:AC7 |
| z-nile/go/internal/boundcmd/boundcmd_test.go | c0524:AC7 |
| z-nile/go/internal/boundcmd/testdata/verdicts.json | c0524:AC7 |
| z-nile/go/internal/cmd/approve/approve_test.go | c0524:AC7 |
| z-nile/go/internal/cmd/board/board_test.go | c0524:AC7 |
| z-nile/go/internal/cmd/board/render.go | c0524:AC1 |
| z-nile/go/internal/cmd/deliveryutil/deliveryutil_test.go | c0524:AC1 |
| z-nile/go/internal/cmd/deliveryutil/donetree.go | c0524:AC1, c0524:AC6 |
| z-nile/go/internal/cmd/deliveryutil/donetree_test.go | c0524:AC1, c0524:AC6 |
| z-nile/go/internal/cmd/deliveryutil/guesscheck.go | c0524:AC7 |
| z-nile/go/internal/cmd/deliveryutil/readycheck.go | c0524:AC1 |
| z-nile/go/internal/cmd/deliveryutil/stages.go | c0524:AC1 |
| z-nile/go/internal/cmd/deliveryutil/stages_test.go | c0524:AC1 |
| z-nile/go/internal/cmd/done/done.go | c0524:AC1 |
| z-nile/go/internal/cmd/finish/finish.go | c0524:AC1 |
| z-nile/go/internal/cmd/gostatus/gostatus_test.go | c0524:AC7 |
| z-nile/go/internal/cmd/guardutil/trail.go | c0524:AC8 |
| z-nile/go/internal/cmd/land/land.go | c0524:AC7 |
| z-nile/go/internal/cmd/land/land_test.go | c0524:AC7 |
| z-nile/go/internal/cmd/livefacts/jsoncompat.go | c0524:AC7 |
| z-nile/go/internal/cmd/livefacts/livefacts_test.go | c0524:AC7 |
| z-nile/go/internal/cmd/preflight/preflight.go | c0524:AC7 |
| z-nile/go/internal/cmd/preflight/preflight_test.go | c0524:AC7 |
| z-nile/go/internal/cmd/proofcache/cmd.go | c0524:AC6 |
| z-nile/go/internal/cmd/proofcache/cmd_test.go | c0524:AC6 |
| z-nile/go/internal/cmd/reachcheck/reachcheck.go | c0524:AC3 |
| z-nile/go/internal/cmd/reachcheck/reachcheck_test.go | c0524:AC3 |
| z-nile/go/internal/cmd/reap/reap.go | c0524:AC6 |
| z-nile/go/internal/cmd/reap/reap_test.go | c0524:AC6 |
| z-nile/go/internal/cmd/renumber/renumber.go | c0524:AC8 |
| z-nile/go/internal/cmd/renumber/renumber_test.go | c0524:AC8 |
| z-nile/go/internal/cmd/replacefile/replacefile.go | c0524:AC4 |
| z-nile/go/internal/cmd/replacefile/replacefile_test.go | c0524:AC4 |
| z-nile/go/internal/cmd/run/run.go | c0524:AC6 |
| z-nile/go/internal/cmd/run/run_test.go | c0524:AC6 |
| z-nile/go/internal/cmd/salvage/salvage.go | c0524:AC1 |
| z-nile/go/internal/cmd/settings/settings.go | c0524:AC6 |
| z-nile/go/internal/cmd/settings/settings_test.go | c0524:AC6 |
| z-nile/go/internal/cmd/specs/specs.go | c0524:AC7 |
| z-nile/go/internal/cmd/specs/specs_test.go | c0524:AC7 |
| z-nile/go/internal/cmd/stateutil/origin.go | c0524:AC8 |
| z-nile/go/internal/cmd/stateutil/publish.go | c0524:AC8 |
| z-nile/go/internal/cmd/stateutil/render.go | c0524:AC8 |
| z-nile/go/internal/cmd/stateutil/stateutil_test.go | c0524:AC8 |
| z-nile/go/internal/cmd/staticcache/staticcache.go | c0524:AC6 |
| z-nile/go/internal/cmd/staticcache/staticcache_test.go | c0524:AC6 |
| z-nile/go/internal/cmd/sync/sync.go | c0524:AC6 |
| z-nile/go/internal/cmd/sync/sync_test.go | c0524:AC6 |
| z-nile/go/internal/cmd/vacuousexempt/vacuousexempt.go | c0524:AC7 |
| z-nile/go/internal/cmd/watchcmd/bootstrap.go | c0524:AC6, c0524:AC7 |
| z-nile/go/internal/cmd/watchcmd/net.go | c0524:AC6, c0524:AC7 |
| z-nile/go/internal/cmd/watchcmd/watchcmd_test.go | c0524:AC6, c0524:AC7 |
| z-nile/go/internal/cmd/watchtrace/watchtrace.go | c0524:AC1 |
| z-nile/go/internal/cmd/wrap/wrap.go | c0524:AC5, c0524:AC6 |
| z-nile/go/internal/cmd/wrap/wrap_test.go | c0524:AC5, c0524:AC6 |
| z-nile/go/internal/dispatch/dispatch_test.go | c0524:AC7 |
| z-nile/go/internal/dispatch/prompt.go | c0524:AC7 |
| z-nile/go/internal/frontmatter/frontmatter.go | c0524:AC1, c0524:AC6 |
| z-nile/go/internal/frontmatter/frontmatter_test.go | c0524:AC1, c0524:AC6 |
| z-nile/go/internal/gittest/gittest.go | c0524:AC7 |
| z-nile/go/internal/gitx/gitx_test.go | c0524:AC7 |
| z-nile/go/internal/host/front.go | c0524:AC5 |
| z-nile/go/internal/host/front_review_test.go | c0524:AC5 |
| z-nile/go/internal/host/front_round3_test.go | c0524:AC5 |
| z-nile/go/internal/host/front_round4_test.go | c0524:AC5 |
| z-nile/go/internal/host/front_round5_test.go | c0524:AC5 |
| z-nile/go/internal/host/front_round_test.go | c0524:AC5 |
| z-nile/go/internal/host/front_test.go | c0524:AC5 |
| z-nile/go/internal/host/init_review_test.go | c0524:AC5 |
| z-nile/go/internal/livecmd/pool_review_test.go | c0524:AC7 |
| z-nile/go/internal/livecmd/term_test.go | c0524:AC7 |
| z-nile/go/internal/lunepin/lunepin.go | c0524:AC1 |
| z-nile/go/internal/lunepin/lunepin_test.go | c0524:AC1 |
| z-nile/go/internal/payload/cache_test.go | c0524:AC1 |
| z-nile/go/internal/payload/embed_off.go | c0524:AC1 |
| z-nile/go/internal/payload/embed_on.go | c0524:AC1 |
| z-nile/go/internal/payload/payload.go | c0524:AC1 |
| z-nile/go/internal/payload/payload_test.go | c0524:AC1 |
| z-nile/go/internal/payload/safe.go | c0524:AC1 |
| z-nile/go/internal/payload/sum.go | c0524:AC1 |
| z-nile/go/internal/porttest/port_cases_run_test.go | c0524:AC7 |
| z-nile/go/internal/porttest/port_cases_test.go | c0524:AC7 |
| z-nile/go/internal/porttest/port_golden_test.go | c0524:AC7 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__chain-design.txt | c0524:AC7 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__design-step.txt | c0524:AC7 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__files-a-review.txt | c0524:AC7 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__new-in-a-project.txt | c0524:AC7 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__new.txt | c0524:AC7 |
| z-nile/go/internal/porttest/testdata/port/golden-go-status__lists.txt | c0524:AC7 |
| z-nile/go/internal/porttest/testdata/port/golden-guard-bash__verdicts.txt | c0524:AC7 |
| z-nile/go/internal/porttest/testdata/port/golden-proof-cache__keys-and-usage.txt | c0524:AC7 |
| z-nile/go/internal/porttest/testdata/port/golden-reach-check__sound-and-dual.txt | c0524:AC3, c0524:AC7 |
| z-nile/go/internal/porttest/testdata/port/golden-settings__gate-keys.txt | c0524:AC7 |
| z-nile/go/internal/porttest/testdata/port/golden-static-cache__targets-and-usage.txt | c0524:AC7 |
| z-nile/go/internal/porttest/testdata/port/golden-vacuous-exempt__write-and-check.txt | c0524:AC7 |
| z-nile/go/internal/projects/atenv_test.go | c0524:AC7 |
| z-nile/go/internal/projects/projects_test.go | c0524:AC7 |
| z-nile/go/internal/proofcache/cli_support.go | c0524:AC1, c0524:AC6 |
| z-nile/go/internal/proofcache/cli_support_test.go | c0524:AC1, c0524:AC6 |
| z-nile/go/internal/proofcache/donevalidate.go | c0524:AC1, c0524:AC6 |
| z-nile/go/internal/proofcache/proofcache.go | c0524:AC6 |
| z-nile/go/internal/proofcache/stages.go | c0524:AC1, c0524:AC6 |
| z-nile/go/internal/proofcache/stages_test.go | c0524:AC1, c0524:AC6 |
| z-nile/go/internal/proofcache/tree_test.go | c0524:AC1, c0524:AC6 |
| z-nile/go/internal/publish/counter_test.go | c0524:AC8 |
| z-nile/go/internal/publish/guard.go | c0524:AC8 |
| z-nile/go/internal/publish/publish.go | c0524:AC8 |
| z-nile/go/internal/publish/publish_test.go | c0524:AC7 |
| z-nile/go/internal/publish/redact_test.go | c0524:AC7 |
| z-nile/go/internal/release/publish.go | c0524:AC5 |
| z-nile/go/internal/release/publish_test.go | c0524:AC5 |
| z-nile/go/internal/staticcache/staticcache.go | c0524:AC6 |
| z-nile/go/internal/staticcache/staticcache_test.go | c0524:AC6 |
| z-nile/go/internal/trackerstate/trackerstate.go | c0524:AC7 |
| z-nile/go/internal/trackerstate/trackerstate_test.go | c0524:AC7 |
| z-nile/go/internal/wrapper/wrapper.go | c0524:AC5, c0524:AC6 |
| z-nile/go/internal/wrapper/wrapper_test.go | c0524:AC5, c0524:AC6 |
| z-nile/guard-bash.luau | c0524:AC1 |
| z-nile/lib/ac.sh | c0524:AC6 |
| z-nile/lib/bounded.pl | c0524:AC1 |
| z-nile/lib/changed.luau | c0524:AC1 |
| z-nile/lib/context.luau | c0524:AC1 |
| z-nile/lib/cpulimit.luau | c0524:AC1 |
| z-nile/lib/fence.sh | c0524:AC6 |
| z-nile/lib/gobuild.sh | c0524:AC2, c0524:AC5 |
| z-nile/lib/graph.luau | c0524:AC1 |
| z-nile/lib/locallimit.luau | c0524:AC1 |
| z-nile/lib/measure.pl | c0524:AC1 |
| z-nile/lib/procstart.luau | c0524:AC1 |
| z-nile/lib/proofcache.luau | c0524:AC1 |
| z-nile/lib/replace-file.pl | c0524:AC1 |
| z-nile/lib/select.luau | c0524:AC1 |
| z-nile/lib/sh.luau | c0524:AC1 |
| z-nile/lib/staticcache.luau | c0524:AC1 |
| z-nile/lib/watch.luau | c0524:AC1 |
| z-nile/lib/watchrewrite.luau | c0524:AC1 |
| z-nile/lib/znbuild.sh | c0524:AC5 |
| z-nile/local-limit.luau | c0524:AC1 |
| z-nile/proof-cache.luau | c0524:AC1 |
| z-nile/reach-check.luau | c0524:AC1 |
| z-nile/record.luau | c0524:AC1 |
| z-nile/roots.luau | c0524:AC1 |
| z-nile/settings.luau | c0524:AC1 |
| z-nile/specs.luau | c0524:AC1 |
| z-nile/static-cache.luau | c0524:AC1 |
| z-nile/templates/board.html | c0524:AC1, c0524:AC5 |
| z-nile/tests/acceptance/c0042/ondisk.luau | c0524:AC1, c0524:AC8 |
| z-nile/tests/acceptance/c0114/rewrites.luau | c0524:AC8 |
| z-nile/tests/acceptance/c0120/checkpaths.luau | c0524:AC1, c0524:AC8 |
| z-nile/tests/acceptance/c0120/finished.luau | c0524:AC1, c0524:AC8 |
| z-nile/tests/acceptance/c0165/gatefix.luau | c0524:AC8 |
| z-nile/tests/acceptance/c0191/proof-bounded.luau | c0524:AC1, c0524:AC8 |
| z-nile/tests/acceptance/c0191/proof-limits.luau | c0524:AC1, c0524:AC8 |
| z-nile/tests/acceptance/c0500/lineup.luau | c0524:AC8 |
| z-nile/tests/acceptance/c0521/reap-parity.luau | c0524:AC8 |
| z-nile/tests/acceptance/c0594/golden-dispatch__chain-design.txt | c0524:AC7, c0524:AC8 |
| z-nile/tests/acceptance/c0594/golden-dispatch__design-step.txt | c0524:AC7, c0524:AC8 |
| z-nile/tests/acceptance/c0594/golden-dispatch__files-a-review.txt | c0524:AC7, c0524:AC8 |
| z-nile/tests/acceptance/c0594/golden-dispatch__new-in-a-project.txt | c0524:AC7, c0524:AC8 |
| z-nile/tests/acceptance/c0594/golden-dispatch__new.txt | c0524:AC7, c0524:AC8 |
| z-nile/tests/acceptance/c0594/golden-go-status__lists.txt | c0524:AC7, c0524:AC8 |
| z-nile/tests/acceptance/c0594/golden-guard-bash__verdicts.txt | c0524:AC7, c0524:AC8 |
| z-nile/tests/acceptance/c0594/golden-proof-cache__keys-and-usage.txt | c0524:AC7, c0524:AC8 |
| z-nile/tests/acceptance/c0594/golden-reach-check__sound-and-dual.txt | c0524:AC3, c0524:AC7 |
| z-nile/tests/acceptance/c0594/golden-settings__gate-keys.txt | c0524:AC7, c0524:AC8 |
| z-nile/tests/acceptance/c0594/golden-static-cache__targets-and-usage.txt | c0524:AC7, c0524:AC8 |
| z-nile/tests/acceptance/c0594/golden-vacuous-exempt__write-and-check.txt | c0524:AC7, c0524:AC8 |
| z-nile/tests/acceptance/c0594/port_cases_run_test.go | c0524:AC7, c0524:AC8 |
| z-nile/tests/acceptance/c0594/port_cases_test.go | c0524:AC7, c0524:AC8 |
| z-nile/tests/acceptance/c0594/port_golden_test.go | c0524:AC7, c0524:AC8 |
| z-nile/tests/acceptance/f0480/znlib.luau | c0524:AC8 |
| z-nile/tests/acceptance/f0486/znlib.luau | c0524:AC8 |
| z-nile/tests/inputs.tsv | c0524:AC8 |
| z-nile/tests/lib/cachepaths.luau | c0524:AC6 |
| z-nile/tests/lib/fence.luau | c0524:AC6 |
| z-nile/tests/lib/fencerules.luau | c0524:AC6 |
| z-nile/tests/lib/homespec.luau | c0524:AC6 |
| z-nile/tests/lib/hostile.luau | c0524:AC6 |
| z-nile/tests/lib/loops.luau | c0524:AC6, c0524:AC8 |
| z-nile/tests/lib/modelspin.luau | c0524:AC1, c0524:AC8 |
| z-nile/tests/lib/scanners.luau | c0524:AC6, c0524:AC8 |
| z-nile/tests/lib/speccache.luau | c0524:AC6 |
| z-nile/tests/lib/suspend.luau | c0524:AC6 |
| z-nile/tests/lib/testsettings.luau | c0524:AC1, c0524:AC6 |
| z-nile/tests/run.luau | c0524:AC6 |
| z-nile/tests/slow.tsv | c0524:AC8 |
| z-nile/tests/vacuous-exempt.txt | c0524:AC8 |
| z-nile/tests/validate-done.luau | c0524:AC1, c0524:AC6 |
| z-nile/vacuous-exempt.luau | c0524:AC1 |
| z-nile/watch-check.luau | c0524:AC1 |
| z-nile/watch-trace.luau | c0524:AC1 |
| zn | c0524:AC2 |
