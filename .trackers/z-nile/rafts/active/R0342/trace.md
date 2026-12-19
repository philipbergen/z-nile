# Trace: R0342

Commit: a2922beee6913bcc807e43997ef0d49930002cd2

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0669:P1: z-nile's model tables, presets and `.models.toml` still list Gemini Hydrogen (`gemini-4-hydrogen-*`) as the model for the `agy` heavy alias and for the `design`, `raft` and `code` defaults, and they list no Gemini Helium ID anywhere. | `.trackers/z-nile/issues/active/c0669/c0669.md:31-32` | `z-nile/tests/tooling/helium-defaults.spec.luau:21` ("the agy preset names Helium and no Hydrogen"); `z-nile/tests/tooling/helium-defaults.spec.luau:34` (".models.toml names Helium for agent light and agy review light") | `z-nile/go/internal/setup/models.go:484-540`; `.models.toml:130,162` |
| c0669:S1: Every live Hydrogen model ID in the z-nile Go presets and in `.models.toml` is replaced by its Helium equivalent, with the same effort-suffix form (suffixed for `agy`, bare for `agent`). Helium is also assigned to the `agy` `review.light` and `agent` `light` defaults, and tests assert those IDs. | `.trackers/z-nile/issues/active/c0669/c0669.md:32` | `z-nile/tests/tooling/helium-defaults.spec.luau:21` ("the agy preset names Helium and no Hydrogen"); `z-nile/tests/tooling/helium-defaults.spec.luau:34` (".models.toml names Helium for agent light and agy review light") | `z-nile/go/internal/setup/models.go:484-540`; `.models.toml:130,162`; `z-nile/go/internal/setup/setup_test.go:313`; `z-nile/go/cmd/zn/init_test.go:387` |
| c0669:AC1: `z-nile/tests/tooling/helium-defaults.spec.luau` | `.trackers/z-nile/issues/active/c0669/c0669.md:34` | `.trackers/z-nile/issues/active/c0669/check.sh:14` (`z-nile/tests/tooling/helium-defaults.spec.luau:21` "the agy preset names Helium and no Hydrogen"; `z-nile/tests/tooling/helium-defaults.spec.luau:34` ".models.toml names Helium for agent light and agy review light") | `z-nile/go/internal/setup/models.go:484-540`; `.models.toml:130,162` |

## Source files

| file | claims |
|---|---|
| .models.toml | c0669:P1, c0669:S1, c0669:AC1 |
| z-nile/go/cmd/zn/init_test.go | c0669:S1 |
| z-nile/go/internal/setup/models.go | c0669:P1, c0669:S1, c0669:AC1 |
| z-nile/go/internal/setup/setup_test.go | c0669:S1 |
