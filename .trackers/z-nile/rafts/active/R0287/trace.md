# Trace: R0287

Commit: 5ea47d38905d679f618e40e43bc7c90c7f89574e

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0549:P1: Artillery is registered by c0548 but has no home, so the gate does not check it, and the watch net and path checks miss it because `GAME_HOME` and `PREFIXES` do not list it. | .trackers/z-nile/issues/active/c0549/c0549.md:43, .trackers/z-nile/issues/active/c0549/c0549.md:44, .trackers/z-nile/issues/active/c0549/c0549.md:46 | .trackers/z-nile/issues/active/c0549/check.sh:51 (AC1, the home and its gate), .trackers/z-nile/issues/active/c0549/check.sh:52 (AC2: runs both cases of pathlint.spec; the one at its line 51 is the proof), .trackers/z-nile/issues/active/c0549/acceptance/watchmap.spec.luau:46 :: AC3: the watch map keeps another game home's file in every game home's spec | z-nile/projects.toml:50, artillery/check.sh:4, z-nile/lib/watch.luau:102, z-nile/engine/checkpaths.luau:79 |
| c0549:S1: Scaffold `artillery/` as a home (check.sh, .luaurc, stylua.toml, selene.toml, default.project.json, src/shared/Logic, src/server, src/client, tests/, skills/artillery-arch and artillery-test linked by `./zn skills`, architecture.md with one deps block, and game-design.md copied verbatim from c0548) so the gate checks it, and add artillery to `GAME_HOME` in z-nile/lib/watch.luau and `PREFIXES` in z-nile/engine/checkpaths.luau so those two checks cover it, leaving registration as c0548 made it. | .trackers/z-nile/issues/active/c0549/c0549.md:44, .trackers/z-nile/issues/active/c0549/c0549.md:45, .trackers/z-nile/issues/active/c0549/c0549.md:46 | .trackers/z-nile/issues/active/c0549/check.sh:51 (AC1), .trackers/z-nile/issues/active/c0549/check.sh:75 (AC4), .trackers/z-nile/issues/active/c0549/check.sh:123 (AC9), .trackers/z-nile/issues/active/c0549/check.sh:52 (AC2: runs both cases of pathlint.spec; the one at its line 51 is the proof), .trackers/z-nile/issues/active/c0549/acceptance/watchmap.spec.luau:46 :: AC3: the watch map keeps another game home's file in every game home's spec | artillery/check.sh:4, artillery/.luaurc:4, artillery/default.project.json:2, artillery/src/server/Main.server.luau:2, artillery/src/client/Main.client.luau:2, artillery/tests/run.luau:5, z-nile/lib/watch.luau:102, z-nile/engine/checkpaths.luau:79 |
| c0549:AC1: artillery has the home scaffold, copied from asteroids and renamed, with no feature, and passes its own gate. | .trackers/z-nile/issues/active/c0549/c0549.md:44 | .trackers/z-nile/issues/active/c0549/check.sh:51 (AC1: the files, the sibling diff and artillery/check.sh --full) | artillery/check.sh:4, artillery/.luaurc:4, artillery/default.project.json:2, artillery/src/server/Main.server.luau:2, artillery/src/client/Main.client.luau:2, artillery/tests/run.luau:5, artillery/tests/lib/t.luau:4, artillery/tests/lib/renamed.luau:4, artillery/tests/lib/place.luau:4 |
| c0549:AC2: ./zn check's path lint reads a path under every game home, artillery's included, as a repository path. | .trackers/z-nile/issues/active/c0549/c0549.md:46 | .trackers/z-nile/issues/active/c0549/check.sh:52 (AC2: runs both cases of pathlint.spec; the one at its line 51 is the proof), .trackers/z-nile/issues/active/c0549/acceptance/pathlint.spec.luau:46 :: AC2: artillery is one of the game homes the rule reads | z-nile/engine/checkpaths.luau:79 |
| c0549:AC3: the watch map keeps another game home's file in every game home's spec, artillery's included. | .trackers/z-nile/issues/active/c0549/c0549.md:46 | .trackers/z-nile/issues/active/c0549/acceptance/watchmap.spec.luau:46 :: AC3: the watch map keeps another game home's file in every game home's spec | z-nile/lib/watch.luau:102 |
| c0549:AC4: artillery-arch and artillery-test are in the home, linked by ./zn skills, extend pickman's and state the leaf, authority and fog rules. | .trackers/z-nile/issues/active/c0549/c0549.md:45 | .trackers/z-nile/issues/active/c0549/check.sh:75 (AC4: ./zn skills --check, the links, the frontmatter and the rules' sentences) | .agents/skills.json:10 |
| c0549:AC5: the eight cases that registration alone turns red (the two this chore narrows among them) pass. | .trackers/z-nile/issues/active/c0549/c0549.md:38, .trackers/z-nile/issues/active/c0549/c0549.md:47 | .trackers/z-nile/issues/active/c0549/check.sh:77 (AC5: four of its six files print SKIP while z-nile's Luau specs are suspended; all six passed in this review with ZN_LUAU_SPECS=run) | z-nile/projects.toml:50, artillery/check.sh:4 |
| c0549:AC6: AGENTS.md, both READMEs and zz-rules name artillery's home, and z-nile/README.md's skills table its skills. | .trackers/z-nile/issues/active/c0549/c0549.md:48 | .trackers/z-nile/issues/active/c0549/check.sh:96 (AC6) | .agents/skills.json:10 (the skills folder the table names; the claim itself is met in documents, which are not source: AGENTS.md line 3, README.md line 13, z-nile/README.md lines 25, 227 and 230, the zz-rules SKILL.md line 8) |
| c0549:AC7: artillery is registered and not retired, and no other home, place or workflow changes. | .trackers/z-nile/issues/active/c0549/c0549.md:43, .trackers/z-nile/issues/active/c0549/c0549.md:47 | .trackers/z-nile/issues/active/c0549/check.sh:113 (AC7) | z-nile/projects.toml:50, .github/workflows/deploy.yml:7 |
| c0549:AC8: artillery is registered: registry, tributaries, deploy paths-ignore, skills list and the docs. | .trackers/z-nile/issues/active/c0549/c0549.md:43 | .trackers/z-nile/issues/active/c0549/acceptance/registry.spec.luau:47 :: AC8: the registry lists artillery with the root .trackers/artillery, .trackers/z-nile/issues/active/c0549/acceptance/registry.spec.luau:56 :: AC8: the deploy workflow's push paths-ignore lists .trackers/artillery/** | z-nile/projects.toml:50, .github/workflows/deploy.yml:7, .agents/skills.json:10 |
| c0549:AC9: artillery/game-design.md is the owner's approved design, byte for byte. | .trackers/z-nile/issues/active/c0549/c0549.md:43 | .trackers/z-nile/issues/active/c0549/check.sh:123 (AC9: the SHA-256) | artillery/check.sh:4 (the home it sits in; the claim itself is met by a document, artillery/game-design.md, which is not source) |
| c0549:AC10: none | .trackers/z-nile/issues/active/c0549/c0549.md:126 (Judged: "none"; not a criterion, the tool derives a claim from it) | .trackers/z-nile/issues/active/c0549/check.sh:51 (vacuous: an empty Judged list has no test; AC1's line only because the cell cannot be empty) | artillery/check.sh:4 (vacuous: no code answers an empty list) |
| c0549:AC11: none (no place is published, f0550; the home has no feature to play) | .trackers/z-nile/issues/active/c0549/c0549.md:129 (Observed: "none"; not a criterion, the tool derives a claim from it) | .trackers/z-nile/issues/active/c0549/check.sh:113 (vacuous: no Observed step; AC7 holds that no workflow publishes a place) | artillery/check.sh:4 (vacuous: no code answers an empty list) |

## Source files

| file | claims |
|---|---|
| .agents/skills.json | c0549:S1, c0549:AC4, c0549:AC8 |
| .github/workflows/deploy.yml | c0549:AC7, c0549:AC8 |
| artillery/.luaurc | c0549:S1, c0549:AC1 |
| artillery/check.sh | c0549:S1, c0549:AC1 |
| artillery/default.project.json | c0549:S1, c0549:AC1 |
| artillery/selene.toml | c0549:S1, c0549:AC1 |
| artillery/src/client/Main.client.luau | c0549:S1, c0549:AC1 |
| artillery/src/server/Main.server.luau | c0549:S1, c0549:AC1 |
| artillery/src/shared/Logic/.gitkeep | c0549:S1, c0549:AC1 |
| artillery/stylua.toml | c0549:S1, c0549:AC1 |
| artillery/tests/inputs.tsv | c0549:S1, c0549:AC1 |
| artillery/tests/lib/place.luau | c0549:S1, c0549:AC1 |
| artillery/tests/lib/renamed.luau | c0549:S1, c0549:AC1 |
| artillery/tests/lib/t.luau | c0549:S1, c0549:AC1 |
| artillery/tests/run.luau | c0549:S1, c0549:AC1 |
| z-nile/engine/checkpaths.luau | c0549:P1, c0549:S1, c0549:AC2 |
| z-nile/go/internal/cmd/deliveryutil/checkpaths.go | c0549:P1, c0549:S1, c0549:AC2 |
| z-nile/go/internal/cmd/deliveryutil/recording.go | c0549:P1, c0549:S1, c0549:AC3 |
| z-nile/lib/watch.luau | c0549:P1, c0549:S1, c0549:AC3 |
| z-nile/projects.toml | c0549:P1, c0549:AC5, c0549:AC7, c0549:AC8 |
| z-nile/tests/lib/speccache.luau | c0549:P1, c0549:S1 |

After final-review-001 the layer was finished again with only tracker documents added (verification log, review, refute, harvest, guess G11), so the rows are unchanged.
