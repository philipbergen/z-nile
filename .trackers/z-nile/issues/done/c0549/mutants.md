# c0549 mutants

Each mutant was an uncommitted edit on the committed layer, reverted with `git restore`; `git status --porcelain` printed nothing afterwards. `A/` is this item's `acceptance/` folder. Every case below failed on an assertion (or, for the link, the check's own report).

| rule | spec :: case | mutant | result |
|---|---|---|---|
| artillery is a registered project with the root .trackers/artillery | A/registry.spec :: AC8 registry | drop its `[[project]]` entry from z-nile/projects.toml | killed |
| artillery has a tributary artillery-work | A/registry.spec :: AC8 tributaries | rename the tributary artillery-other | killed |
| the deploy push ignores artillery's root | A/registry.spec :: AC8 paths-ignore | drop `.trackers/artillery/**` from deploy.yml | killed |
| artillery's skills folder is listed | A/registry.spec :: AC8 skills.json | drop `artillery/skills` from .agents/skills.json | killed |
| the docs name artillery | A/registry.spec :: AC8 docs | drop `c0549: artillery` from zz-rules | killed |
| a game home is read as a path prefix by the check.sh lint | A/pathlint.spec :: AC2 lint | drop `"artillery/"` from PREFIXES | killed |
| a game home's spec keeps another game home's file in its watch | A/watchmap.spec :: AC3 | drop `artillery = true` from GAME_HOME | killed |
| artillery's home passes the home rule | artillery tests/meta/home.spec :: has every file and setting | delete .trackers/artillery/.luaurc | killed |
| artillery's two skills are linked | `./zn skills --check` (check.sh AC4) | delete the .claude/skills/artillery-arch link | killed |
| every retired `<name>/.tracker` is one c0489 moved | z-nile tests/acceptance/c0114/registry.spec :: shipped registry | add `artillery/.tracker` to retired, after `tracker` | killed |
| every project c0489 moved keeps its retired `<name>/.tracker` | z-nile tests/acceptance/c0120/old-roots.spec :: the repository | drop `snake/.tracker` from retired | killed |

Three added list entries are not behavioural rules of the Design, and no spec fails without them (final-review-001 F2; the reviewer deleted all three at once and the specs stayed green). They have no row above:

- `artillery` in `watchGameHomes` (`z-nile/go/internal/cmd/deliveryutil/recording.go`) and `"artillery/"` in `checkPathPrefixes` (`.../checkpaths.go`): not live (`nativeGoCommands` has neither `check` nor the watch commands). The switch that makes them live replaces the Luau specs case for case and runs parity (`z-nile/go-migration.md`, Switch Checklist 1 and 4), which carries AC2's and AC3's every-game-home cases to the port.
- `"artillery"` in `DEFAULT_CROSS_HOMES` (`z-nile/tests/lib/speccache.luau`): the spec cache's fallback when no registry is read (guess G3).
