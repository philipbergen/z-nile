| rule | spec :: case | mutant | result |
|---|---|---|---|
| R1 | acceptance/helpers.spec.luau :: a half-moved tree is an error, never a fallback to either layout | layout.of: `shared == pickman` becomes `not shared and not pickman` | killed |
| R2 | acceptance/helpers.spec.luau :: a half-moved tree is an error, never a fallback to either layout | layout.of: the left-over entry check becomes `if false` | killed |
| R3 | acceptance/helpers.spec.luau :: layout.get is the layout of this home's default.project.json and entry files (namespaced tree) | layout.get returns LEGACY | killed |
| R4 | acceptance/helpers.spec.luau :: nest puts the remotes under Pickman only in the namespaced layout, and only for the name Pickman | layout.nest drops the name test | killed |
| R5 | acceptance/helpers.spec.luau :: start runs a namespaced entry's start once with its arguments, and takes nothing from a legacy Main | layout.start drops the legacy nil assert | killed |
| R6 | acceptance/helpers.spec.luau :: the fake engine still takes a legacy plain place as before, and refuses one with both roots | fakeengine placeRoot: the both-roots error becomes `if false` | killed |
| R7 | acceptance/helpers.spec.luau :: a view module gets the Logic root of the game project's layout, and not the other (namespaced tree) | fake.module: root fixed to "Shared" | killed |
| R8 | acceptance/pinned.spec.luau :: tests/acceptance/f0065/client.spec.luau is exactly the narrowed file | delete one assertion from the narrowed f0065/client spec | killed |
| R9 | tests/acceptance/c0164/walls.spec.luau :: R0056's main-walls.spec is exactly the narrowed one: where the calls sit, not what they are handed | WALLS_SHA gets a wrong digit | killed |
