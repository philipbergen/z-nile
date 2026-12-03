# Trace: R0223

Commit: 28362ac8826deb4cd315f104543c03c6f79c1384

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0489:P1: Tracker state lives inside project homes under `<project>/.tracker/` and within `z-nile/`, which leaks workflow state into project directories and prevents `git rev-parse REV:<project>` from serving as a pure single-SHA code and documentation tree hash. | .trackers/z-nile/issues/active/c0489/c0489.md:21 | .trackers/z-nile/issues/active/c0489/check.sh:68, .trackers/z-nile/issues/active/c0489/check.sh:70 (layout-and-treehash.spec.luau AC1 and AC2) | z-nile/projects.toml:23, z-nile/engine/treehash.luau:139 |
| c0489:S1: All tracker state and live tracking files move into a unified `.trackers/<project>/` layout outside project directories while architecture and design documents move directly into project homes, ensuring `git rev-parse REV:<project>` hashes only code and documentation without tracker state. | .trackers/z-nile/issues/active/c0489/c0489.md:27 | .trackers/z-nile/issues/active/c0489/check.sh:68, .trackers/z-nile/issues/active/c0489/check.sh:70, .trackers/z-nile/issues/active/c0489/check.sh:72, .trackers/z-nile/issues/active/c0489/check.sh:74 (layout-and-treehash.spec.luau AC1-AC3 and host-and-docs.spec.luau AC4) | z-nile/projects.toml:23, z-nile/engine/projects.luau:34, z-nile/engine/treehash.luau:139, z-nile/go/internal/host/front.go:109 |
| c0489:AC1: Real repository uses `.trackers/<project>/` roots in `z-nile/projects.toml`, retires all `<project>/.tracker` roots with zero files remaining there, moves `compaction.txt` to `.trackers/compaction.txt`, moves `architecture.md` / `game-design.md` into project homes, provides `.trackers/<project>/.luaurc` for all 6 code projects, updates `.gitignore` and `deploy.yml`, and passes `./zn audit`. | .trackers/z-nile/issues/active/c0489/c0489.md:271 | .trackers/z-nile/issues/active/c0489/check.sh:68 (layout-and-treehash.spec.luau AC1) | z-nile/projects.toml:10, z-nile/projects.toml:23, z-nile/engine/ids.luau:11, .gitignore:10, .github/workflows/deploy.yml:7, z-nile/engine/audit.luau:137 |
| c0489:AC2: `git rev-parse REV:<project>` (including `REV:z-nile`) is invariant to tracker writes (`./zn new issue`), changes when `<project>/architecture.md` or `<project>/game-design.md` is edited, and a scoped `snake` `./zn done` skips re-gating on sibling `pickman` tracker moves while re-gating on `.trackers/compaction.txt`. | .trackers/z-nile/issues/active/c0489/c0489.md:272 | .trackers/z-nile/issues/active/c0489/check.sh:70 (layout-and-treehash.spec.luau AC2) | z-nile/engine/treehash.luau:41, z-nile/engine/treehash.luau:82, z-nile/engine/treehash.luau:106, z-nile/engine/treehash.luau:139 |
| c0489:AC3: Lazy cutover migrates `z-nile/next` -> `.trackers/next` with an unparseable tombstone at `z-nile/next` on first publish, `audit` enforces single live counter (`old-counter`), `watch-net` writes `.trackers/watch-passed` and removes `z-nile/watch-passed`, and `z-nile/bin/git` / `trackerstate` rejects forged `.trackers/watch-passed`, `.trackers/<project>/.luaurc`, and post-cutover `z-nile/next` writes. | .trackers/z-nile/issues/active/c0489/c0489.md:273 | .trackers/z-nile/issues/active/c0489/check.sh:72 (layout-and-treehash.spec.luau AC3) | z-nile/engine/ids.luau:10, z-nile/engine/publish.luau:105, z-nile/engine/trackerstate.luau:54, z-nile/engine/trackerstate.luau:100, z-nile/engine/trackerstate.luau:223, z-nile/engine/audit.luau:590, z-nile/engine/watchcmd.luau:540, z-nile/engine/dispatcher.luau:1897 |
| c0489:AC4: Go `host/` package uses `.trackers/`, reserves `next` and `watch-passed`, allows tracked in-repo `.trackers/` only when `.trackers` is a real directory without `.git` beside real `z-nile/engine/main.luau` + `z-nile/projects.toml`, refuses symlinks and untrusted hosts, resolves `ZN_CWD` inside `.trackers/<project>/`, and passes `go test -count=1 -timeout 240s ./internal/host/... ./cmd/zn/...`. | .trackers/z-nile/issues/active/c0489/c0489.md:274 | .trackers/z-nile/issues/active/c0489/check.sh:74 (host-and-docs.spec.luau AC4 and go test ./internal/host/... ./cmd/zn/...) | z-nile/go/internal/host/front.go:109, z-nile/go/internal/host/front.go:219, z-nile/go/internal/host/host.go:73, z-nile/go/internal/host/init.go:25, z-nile/go/internal/host/init.go:445, z-nile/go/internal/host/unusual.go:82, z-nile/go/cmd/zn/front.go:95, z-nile/go/cmd/zn/init.go:30 |
| c0489:AC5: Every project's `tests/meta/architecture.spec.luau` and `home.luau` read `<home>/architecture.md`, `home.luau` checks `.trackers/<project>/.luaurc` parity, and `z-nile/check.sh` ignores `**/.trackers/**` in `luau-lsp`. | .trackers/z-nile/issues/active/c0489/c0489.md:275 | .trackers/z-nile/issues/active/c0489/check.sh:76 (host-and-docs.spec.luau AC5) | z-nile/tests/lib/home.luau:200, z-nile/tests/lib/home.luau:474, z-nile/check.sh:296, z-nile/engine/main.luau:5173 |
| c0489:AC6: Historical readers (`projects.at`, `trail`/`capture`, `ids.MAP_FILES` reading `.trackers/compaction.txt`, `audit` refusing resurrected retired roots) follow items across `tracker/`, `<project>/.tracker/`, and `.trackers/<project>/`. | .trackers/z-nile/issues/active/c0489/c0489.md:276 | .trackers/z-nile/issues/active/c0489/check.sh:78 (host-and-docs.spec.luau AC6) | z-nile/engine/projects.luau:34, z-nile/engine/projects.luau:86, z-nile/engine/ids.luau:17, z-nile/engine/audit.luau:137 |
| c0489:AC7: `AGENTS.md`, `z-nile/README.md`, `z-nile/skills/{zz-rules,zz-review,zz-test,z-design}/SKILL.md`, and all six `<project>-arch/SKILL.md` files document `.trackers/<project>/` and `<project>/{architecture,game-design}.md` with no stale `.tracker/` doc paths. | .trackers/z-nile/issues/active/c0489/c0489.md:277 | .trackers/z-nile/issues/active/c0489/check.sh:80 (host-and-docs.spec.luau AC7) | z-nile/README.html:286, z-nile/engine/main.luau:6209 |
| c0489:AC8: `./zn` CLI `inDir` works from both `<project>/` and `.trackers/<project>/`, `z-nile/roots` and `z-nile/affected` handle `.trackers/<project>/`, and sequestered game acceptance specs under `.trackers/<project>/issues/<id>/acceptance/` resolve project `.luaurc` aliases. | .trackers/z-nile/issues/active/c0489/c0489.md:278 | .trackers/z-nile/issues/active/c0489/check.sh:82 (layout-and-treehash.spec.luau AC8) | z-nile/engine/projects.luau:206, z-nile/lib/select.luau:259, z-nile/tests/run.luau:267, z-nile/specs.luau:199, z-nile/lib/watch.luau:50, z-nile/lib/ac.sh:63, z-nile/lib/fence.sh:216 |
| c0489:AC9: none | .trackers/z-nile/issues/active/c0489/c0489.md:281 (vacuous: not a criterion, derived from 'none' under ### Judged) | .trackers/z-nile/issues/active/c0489/check.sh:85 (vacuous: not a criterion, derived from 'none' under ### Judged) | z-nile/projects.toml:23 (vacuous: not a criterion, derived from 'none' under ### Judged) |
| c0489:AC10: none | .trackers/z-nile/issues/active/c0489/c0489.md:284 (vacuous: not a criterion, derived from 'none' under ### Observed) | .trackers/z-nile/issues/active/c0489/check.sh:85 (vacuous: not a criterion, derived from 'none' under ### Observed) | z-nile/projects.toml:23 (vacuous: not a criterion, derived from 'none' under ### Observed) |

## Source files

| file | claims |
|---|---|
| .github/workflows/deploy.yml | c0489:S1, c0489:AC1 |
| .gitignore | c0489:S1, c0489:AC1 |
| arcade/tests/inputs.tsv | c0489:S1, c0489:AC5, c0489:AC8 |
| asteroids/tests/inputs.tsv | c0489:S1, c0489:AC5, c0489:AC8 |
| invaders/tests/inputs.tsv | c0489:S1, c0489:AC5, c0489:AC8 |
| pickman/tests/inputs.tsv | c0489:S1, c0489:AC5, c0489:AC8 |
| portal/tests/inputs.tsv | c0489:S1, c0489:AC5, c0489:AC8 |
| snake/tests/inputs.tsv | c0489:S1, c0489:AC5, c0489:AC8 |
| z-nile/README.html | c0489:S1, c0489:AC7 |
| z-nile/check.sh | c0489:S1, c0489:AC5 |
| z-nile/engine/audit.luau | c0489:S1, c0489:AC1, c0489:AC3, c0489:AC6 |
| z-nile/engine/board.luau | c0489:S1, c0489:AC1, c0489:AC6 |
| z-nile/engine/compact.luau | c0489:S1, c0489:AC1, c0489:AC6 |
| z-nile/engine/dispatcher.luau | c0489:S1, c0489:AC3 |
| z-nile/engine/ids.luau | c0489:S1, c0489:AC1, c0489:AC3, c0489:AC6 |
| z-nile/engine/light.luau | c0489:S1, c0489:AC1 |
| z-nile/engine/main.luau | c0489:S1, c0489:AC1, c0489:AC2, c0489:AC3, c0489:AC5, c0489:AC7, c0489:AC8 |
| z-nile/engine/modelconsent.luau | c0489:S1, c0489:AC1 |
| z-nile/engine/mutants.luau | c0489:S1, c0489:AC1 |
| z-nile/engine/projects.luau | c0489:P1, c0489:S1, c0489:AC1, c0489:AC6, c0489:AC8 |
| z-nile/engine/publish.luau | c0489:S1, c0489:AC1, c0489:AC3 |
| z-nile/engine/trackerstate.luau | c0489:S1, c0489:AC3 |
| z-nile/engine/treehash.luau | c0489:P1, c0489:S1, c0489:AC2 |
| z-nile/engine/unitsfacts.luau | c0489:S1, c0489:AC6 |
| z-nile/engine/unitswrite.luau | c0489:S1, c0489:AC1, c0489:AC6 |
| z-nile/engine/watchcmd.luau | c0489:S1, c0489:AC3, c0489:AC8 |
| z-nile/engine/work.luau | c0489:S1, c0489:AC1 |
| z-nile/engine/workread.luau | c0489:S1, c0489:AC1, c0489:AC6 |
| z-nile/go/cmd/zn/front.go | c0489:S1, c0489:AC4 |
| z-nile/go/cmd/zn/front_review_test.go | c0489:S1, c0489:AC4 |
| z-nile/go/cmd/zn/front_round3_test.go | c0489:S1, c0489:AC4 |
| z-nile/go/cmd/zn/front_round4_test.go | c0489:S1, c0489:AC4 |
| z-nile/go/cmd/zn/front_round5_test.go | c0489:S1, c0489:AC4 |
| z-nile/go/cmd/zn/front_round6_test.go | c0489:S1, c0489:AC4 |
| z-nile/go/cmd/zn/front_test.go | c0489:S1, c0489:AC4 |
| z-nile/go/cmd/zn/init.go | c0489:S1, c0489:AC4 |
| z-nile/go/cmd/zn/init_test.go | c0489:S1, c0489:AC4 |
| z-nile/go/internal/host/front.go | c0489:S1, c0489:AC4 |
| z-nile/go/internal/host/front_review_test.go | c0489:S1, c0489:AC4 |
| z-nile/go/internal/host/front_round3_test.go | c0489:S1, c0489:AC4 |
| z-nile/go/internal/host/front_round4_test.go | c0489:S1, c0489:AC4 |
| z-nile/go/internal/host/front_round_test.go | c0489:S1, c0489:AC4 |
| z-nile/go/internal/host/front_test.go | c0489:S1, c0489:AC4 |
| z-nile/go/internal/host/host.go | c0489:S1, c0489:AC4 |
| z-nile/go/internal/host/init.go | c0489:S1, c0489:AC4 |
| z-nile/go/internal/host/init_answers_test.go | c0489:S1, c0489:AC4 |
| z-nile/go/internal/host/init_review_test.go | c0489:S1, c0489:AC4 |
| z-nile/go/internal/host/init_test.go | c0489:S1, c0489:AC4 |
| z-nile/go/internal/host/unusual.go | c0489:S1, c0489:AC4 |
| z-nile/go/internal/host/unusual_test.go | c0489:S1, c0489:AC4 |
| z-nile/go/internal/web/approvals_test.go | c0489:S1, c0489:AC4 |
| z-nile/lib/ac.sh | c0489:S1, c0489:AC8 |
| z-nile/lib/fence.sh | c0489:S1, c0489:AC8 |
| z-nile/lib/select.luau | c0489:S1, c0489:AC8 |
| z-nile/lib/watch.luau | c0489:S1, c0489:AC8 |
| z-nile/projects.toml | c0489:P1, c0489:S1, c0489:AC1, c0489:AC6 |
| z-nile/specs.luau | c0489:S1, c0489:AC8 |
| z-nile/tests/acceptance/c0120/checkpaths.luau | c0489:S1, c0489:AC1, c0489:AC8 |
| z-nile/tests/acceptance/c0120/rewrites.luau | c0489:S1, c0489:AC1 |
| z-nile/tests/acceptance/c0156/kills.luau | c0489:S1, c0489:AC1 |
| z-nile/tests/acceptance/c0156/record.luau | c0489:S1, c0489:AC1 |
| z-nile/tests/acceptance/c0165/gatefix.luau | c0489:S1, c0489:AC8 |
| z-nile/tests/acceptance/c0374/reads-homes.luau | c0489:S1, c0489:AC1 |
| z-nile/tests/inputs.tsv | c0489:S1, c0489:AC6, c0489:AC8 |
| z-nile/tests/lib/cachepaths.luau | c0489:S1, c0489:AC5 |
| z-nile/tests/lib/deploylist.luau | c0489:S1, c0489:AC1 |
| z-nile/tests/lib/engine.luau | c0489:S1, c0489:AC1, c0489:AC3 |
| z-nile/tests/lib/fakecli.luau | c0489:S1, c0489:AC1 |
| z-nile/tests/lib/home.luau | c0489:S1, c0489:AC1, c0489:AC5, c0489:AC8 |
| z-nile/tests/lib/netfix.luau | c0489:S1, c0489:AC3 |
| z-nile/tests/lib/renamed.luau | c0489:S1, c0489:AC6 |
| z-nile/tests/lib/restackfix.luau | c0489:S1, c0489:AC1 |
| z-nile/tests/lib/scanners.luau | c0489:S1, c0489:AC1 |
| z-nile/tests/lib/trackerfix.luau | c0489:S1, c0489:AC1, c0489:AC3 |
| z-nile/tests/run.luau | c0489:S1, c0489:AC8 |
