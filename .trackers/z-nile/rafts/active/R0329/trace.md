# Trace: R0329

Commit: bafc2c78257af7943670c8552980441663546dda

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0648:P1: Allow portal/games.project.json to mount registered game homes in home.luau, resolve @game per owning project in graph.luau, and type-check multi-place homes per project in check.sh (prerequisite for f0568; tested prototype in f0568 experiments). | `.trackers/z-nile/issues/active/c0648/c0648.md:21`; `.trackers/z-nile/issues/active/c0648/c0648.md:27-28` (Problem and Solution: the home rule, the @game owner, the per-place type check) | `.trackers/z-nile/issues/active/c0648/check.sh:69`; `.trackers/z-nile/issues/active/c0648/check.sh:71`; `.trackers/z-nile/issues/active/c0648/check.sh:85` | `z-nile/tests/lib/home.luau:267`; `z-nile/tests/lib/graph.luau:504`; `z-nile/check.sh:578` |
| c0648:AC1: the home rule lets `portal/games.project.json` map a registered game's `src/shared`, `src/server` and `src/client` at its three shared-place nodes only, reports a wrong node, a missing folder and a link out of the game's home, and still refuses every other `$path` out of a home (R1). | `.trackers/z-nile/issues/active/c0648/c0648.md:37-42` (R1) | `.trackers/z-nile/issues/active/c0648/acceptance/home.spec.luau:147`; `.trackers/z-nile/issues/active/c0648/check.sh:69` (which also runs the three AC1 cases that open `it(` on their own line: the three nodes, another node, every other path stays refused) | `z-nile/tests/lib/home.luau:267`; `z-nile/tests/lib/home.luau:320` |
| c0648:AC2: `@game` resolves through the place that maps the requiring file, `default.project.json` first, in `z-nile/tests/lib/graph.luau` and in the Go resolver (R2). | `.trackers/z-nile/issues/active/c0648/c0648.md:43` (R2) | `.trackers/z-nile/issues/active/c0648/check.sh:71` (runs graph.spec.luau's AC2 case, the resolve rule with default first, and owner_test.go TestC0648GameRequiresGoThroughTheMappingPlace; the case name holds a comma, so the checker cannot cite it whole) | `z-nile/tests/lib/graph.luau:504`; `z-nile/go/internal/watchmap/places.go:78`; `z-nile/go/internal/watchmap/graph.go:155` |
| c0648:AC3: the spec cache's project digest of a home follows the folders its places mount, the radius rule takes them, and a place that does not read turns the cache off (R8). | `.trackers/z-nile/issues/active/c0648/c0648.md:56-60` (R8) | `.trackers/z-nile/issues/active/c0648/acceptance/cache.spec.luau:108`; `.trackers/z-nile/issues/active/c0648/acceptance/cache.spec.luau:152`; `.trackers/z-nile/issues/active/c0648/check.sh:73` (which also runs the mountedFolders and radius-rule cases) | `z-nile/tests/lib/graph.luau:431`; `z-nile/tests/lib/speccache.luau:447`; `z-nile/tests/lib/speccache.luau:1099` |
| c0648:AC4: `zn affected --static` adds the home that mounts a changed folder, and refuses a place that does not read (R3, R4). | `.trackers/z-nile/issues/active/c0648/c0648.md:44-48` (R3, R4) | `.trackers/z-nile/issues/active/c0648/check.sh:75` (runs places_test.go TestStaticProjectsFollowMounts) | `z-nile/go/internal/watchmap/places.go:103`; `z-nile/go/internal/watchmap/select.go:210`; `z-nile/go/internal/cmd/affected/affected.go:105`; `z-nile/go/internal/cmd/deliveryutil/treehash.go:292` |
| c0648:AC5: `zn affected` selects the specs that watch the project file mounting a changed folder, and nothing for an unmounted folder (R5). | `.trackers/z-nile/issues/active/c0648/c0648.md:49` (R5) | `.trackers/z-nile/issues/active/c0648/check.sh:77` (runs places_test.go TestAffectedSelectsTheMountingPlacesSpecs) | `z-nile/go/internal/watchmap/select.go:230`; `z-nile/go/internal/watchmap/select.go:265`; `z-nile/go/internal/watchmap/context.go:36` |
| c0648:AC6: `zn roots --place-dirs <home>` lists each `src/` folder only a place other than `default.project.json` maps; exit 1 for an unreadable place, exit 2 for no such home (R9). | `.trackers/z-nile/issues/active/c0648/c0648.md:61-63` (R9) | `.trackers/z-nile/issues/active/c0648/check.sh:79` (runs places_test.go TestPlaceDirs) | `z-nile/go/internal/cmd/roots/roots.go:37`; `z-nile/go/internal/watchmap/places.go:182` |
| c0648:AC7: the static-cache keys of a place follow the folders it mounts (the `roblox` key all of the home's, the `build` key its file's), and a place that does not read gives no key (R6). | `.trackers/z-nile/issues/active/c0648/c0648.md:50-54` (R6) | `.trackers/z-nile/issues/active/c0648/check.sh:81` (runs places_test.go TestStaticCacheKeysFollowMounts) | `z-nile/go/internal/cmd/staticcache/staticcache.go:402`; `z-nile/go/internal/staticcache/staticcache.go:248`; `z-nile/go/internal/staticcache/staticcache.go:289` |
| c0648:AC8: the proof cache's blast radius follows the mounts in both directions, read at the revision (R7). | `.trackers/z-nile/issues/active/c0648/c0648.md:55` (R7) | `.trackers/z-nile/issues/active/c0648/check.sh:83` (runs places_test.go TestProofBlastRadiusFollowsMounts; the unreadable-place branch is held by the blast_mounts_test.go cases) | `z-nile/go/internal/proofcache/proofcache.go:1213`; `z-nile/go/internal/proofcache/donevalidate.go:306`; `z-nile/go/internal/cmd/deliveryutil/treehash.go:210`; `z-nile/go/internal/watchmap/places.go:216` |
| c0648:AC9: the gate type-checks each place's own folders against that place's sourcemap under `$TMPDIR`, ignores them in the home's own pass, fails the stage on any failure or an unreadable list, and runs a home with one place exactly as before (R10). | `.trackers/z-nile/issues/active/c0648/c0648.md:64-69` (R10) | `.trackers/z-nile/issues/active/c0648/acceptance/gate.spec.luau:215`; `.trackers/z-nile/issues/active/c0648/acceptance/gate.spec.luau:225`; `.trackers/z-nile/issues/active/c0648/check.sh:85` (which also runs the case on the place's own sourcemap) | `z-nile/check.sh:578` |
| c0648:AC10: `z-nile/README.md`, the zz-test skill and pickman-arch say what a place may mount, where `@game` resolves and what a mounted folder selects, in the sentences `docs.spec.luau` pins (R11). | `.trackers/z-nile/issues/active/c0648/c0648.md:70` (R11) | `.trackers/z-nile/issues/active/c0648/check.sh:87` (runs docs.spec.luau's three AC10 cases: the README bullet, zz-test's Places bullet and pickman-arch's @game line; their names open `it(` on their own line) | `z-nile/go/internal/watchmap/places.go:78` (the place-owner rule the AC10 sentences describe; the sentences are README.md line 233, zz-test SKILL.md line 75 and pickman-arch SKILL.md line 38, which the checker does not take as code) |
| c0648:AC11: none | `.trackers/z-nile/issues/active/c0648/c0648.md:259-260` (the "none" under Judged; not a criterion, the tool derives a claim from it) | `.trackers/z-nile/issues/active/c0648/check.sh:87` (vacuous: nothing tests a "none") | `z-nile/check.sh:578` (vacuous) |
| c0648:AC12: none | `.trackers/z-nile/issues/active/c0648/c0648.md:262-263` (the "none" under Observed; not a criterion, the tool derives a claim from it) | `.trackers/z-nile/issues/active/c0648/check.sh:87` (vacuous: nothing tests a "none") | `z-nile/check.sh:578` (vacuous) |

## Source files

| file | claims |
|---|---|
| z-nile/check.sh | c0648:P1, c0648:AC9 |
| z-nile/go/cmd/zn/main.go | c0648:AC6 |
| z-nile/go/internal/cmd/affected/affected.go | c0648:AC4, c0648:AC5 |
| z-nile/go/internal/cmd/deliveryutil/blast_mounts_test.go | c0648:AC4, c0648:AC8 |
| z-nile/go/internal/cmd/deliveryutil/treehash.go | c0648:AC4, c0648:AC8 |
| z-nile/go/internal/cmd/done/done.go | c0648:AC4 |
| z-nile/go/internal/cmd/finish/finish.go | c0648:AC4 |
| z-nile/go/internal/cmd/roots/roots.go | c0648:AC6 |
| z-nile/go/internal/cmd/staticcache/staticcache.go | c0648:AC7 |
| z-nile/go/internal/proofcache/blast_mounts_test.go | c0648:AC8 |
| z-nile/go/internal/proofcache/donevalidate.go | c0648:AC8 |
| z-nile/go/internal/proofcache/proofcache.go | c0648:AC4, c0648:AC8 |
| z-nile/go/internal/staticcache/staticcache.go | c0648:AC7 |
| z-nile/go/internal/staticcache/staticcache_test.go | c0648:AC7 |
| z-nile/go/internal/watchmap/context.go | c0648:AC5 |
| z-nile/go/internal/watchmap/graph.go | c0648:AC2 |
| z-nile/go/internal/watchmap/places.go | c0648:AC2, c0648:AC4, c0648:AC5, c0648:AC6, c0648:AC7, c0648:AC8 |
| z-nile/go/internal/watchmap/places_rev_test.go | c0648:AC2, c0648:AC8 |
| z-nile/go/internal/watchmap/places_test.go | c0648:AC2, c0648:AC4, c0648:AC6 |
| z-nile/go/internal/watchmap/select.go | c0648:AC4, c0648:AC5 |
| z-nile/go/internal/watchmap/select_test.go | c0648:AC4, c0648:AC5 |
| z-nile/tests/lib/graph.luau | c0648:P1, c0648:AC2, c0648:AC3 |
| z-nile/tests/lib/home.luau | c0648:P1, c0648:AC1 |
| z-nile/tests/lib/speccache.luau | c0648:AC3 |
