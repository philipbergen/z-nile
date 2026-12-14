# Trace: R0271

Commit: 95043fe271bbc0ea1eec3a3de73cd5a90dbfb133

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0571:P1: In every not-done ticket of pickman, portal, arcade, snake, invaders and asteroids, at least one acceptance file or check.sh still reads architecture.md or game-design.md from a `.tracker/` folder that c0489 removed, so the check fails on a missing file (18 files in 10 tickets on origin/main 6e456301d, including f0396's place spec). | .trackers/z-nile/issues/active/c0571/c0571.md:34 | z-nile/tests/tooling/waiting-doc-paths.spec.luau:68 "no not-done ticket names a .tracker/ architecture.md or game-design.md" | none |
| c0571:S1: In those tickets, each path string that names architecture.md or game-design.md under a `.tracker/` folder is rewritten to the doc's home path (a relative read becomes home-relative, and `portal/.tracker/architecture.md` becomes `portal/architecture.md`), while an assertion that is true only because the doc sits at the old location is left unchanged and listed as open for the human, since the non-goal takes precedence over the rewrite. | .trackers/z-nile/issues/active/c0571/c0571.md:35 | z-nile/tests/tooling/waiting-doc-paths.spec.luau:68 "no not-done ticket names a .tracker/ architecture.md or game-design.md" | none |
| c0571:AC1: tests/tooling/waiting-doc-paths.spec.luau | .trackers/z-nile/issues/active/c0571/c0571.md:37 | z-nile/tests/tooling/waiting-doc-paths.spec.luau:68 "no not-done ticket names a .tracker/ architecture.md or game-design.md" | none |

## Source files

| file | claims |
|---|---|
