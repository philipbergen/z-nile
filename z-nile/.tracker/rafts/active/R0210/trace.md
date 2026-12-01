# Trace: R0210

Commit: 16b5ab7f40b842960f94651af51c805ec54fb595

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0492:P1: agy has retired `gemini-3.8-flash-high` and `gemini-4-argon-high`, yet `.models.toml` still uses them for `[clis.agy].xlight` and `[clis.agy.review].heavy`. | z-nile/.tracker/issues/active/c0492/c0492.md:21 | z-nile/.tracker/issues/active/c0492/acceptance/agy-model-cli.spec.luau:109 :: AC2: ./zn model preserves unchanged agy and non-agy resolutions and rejects retired flash-high and argon-high | .models.toml:141, .models.toml:147 |
| c0492:S1: Replace `xlight` with `gemini-4-hydrogen-medium` and `review.heavy` with `gemini-4-carbon-medium` in `.models.toml`, update its header comment and every spec and fixture that pins the agy lineup (with explicit Overrides for any promoted acceptance spec), and keep the table xhigh-free: no agy id is xhigh today, so none needs changing. | z-nile/.tracker/issues/active/c0492/c0492.md:27 | z-nile/.tracker/issues/active/c0492/acceptance/agy-config.spec.luau:27 :: AC1: [clis.agy].xlight is gemini-4-hydrogen-medium and [clis.agy.review].heavy is gemini-4-carbon-medium while other agy entries stay unchanged | .models.toml:141, .models.toml:147 |
| c0492:AC1: `[clis.agy].xlight` is `gemini-4-hydrogen-medium` and `[clis.agy.review].heavy` is `gemini-4-carbon-medium` in root `.models.toml`, no other agy or non-agy entry changes, and root `.models.toml` stays `xhigh`-free | z-nile/.tracker/issues/active/c0492/c0492.md:146 | z-nile/.tracker/issues/active/c0492/acceptance/agy-config.spec.luau:27 :: AC1: [clis.agy].xlight is gemini-4-hydrogen-medium and [clis.agy.review].heavy is gemini-4-carbon-medium while other agy entries stay unchanged | .models.toml:141, .models.toml:147 |
| c0492:AC2: `./zn model` resolves `agy` `xlight` to `gemini-4-hydrogen-medium` and `review.heavy` to `gemini-4-carbon-medium`, preserves unchanged `agy` and non-`agy` resolutions, and rejects retired `flash-high` and `argon-high` | z-nile/.tracker/issues/active/c0492/c0492.md:147 | z-nile/.tracker/issues/active/c0492/acceptance/agy-model-cli.spec.luau:76 :: AC2: ./zn model resolves agy xlight to gemini-4-hydrogen-medium and review.heavy to gemini-4-carbon-medium | .models.toml:141, .models.toml:147 |
| c0492:AC3: root `.models.toml` header comment and `zz-rules/SKILL.md` state the updated `agy` lineup and drop retired `Gemini 3.8 Flash` and `Gemini 4 Argon` wording | z-nile/.tracker/issues/active/c0492/c0492.md:148 | z-nile/.tracker/issues/active/c0492/acceptance/docs-wording.spec.luau:24 :: AC3: root .models.toml header comment describes the updated agy lineup and drops retired model names | .models.toml:126 |
| c0492:AC4: `models-pin-agy-ultra.expected.txt` reflects the new `agy` lineup while frozen pins stay untouched, and all updated tooling and overridden promoted specs pass | z-nile/.tracker/issues/active/c0492/c0492.md:149 | z-nile/.tracker/issues/active/c0492/acceptance/pin-fixture.spec.luau:20 :: AC4: root-5e8f5eaa4.models.toml and models-pin.expected.txt stay frozen while models-pin-agy-ultra.expected.txt holds the new agy lineup | z-nile/tests/fixtures/models/models-pin-agy-ultra.expected.txt:789 |
| c0492:AC5: None. | z-nile/.tracker/issues/active/c0492/c0492.md:151 | z-nile/.tracker/issues/active/c0492/check.sh:12 | .models.toml:141 |
| c0492:AC6: None. | z-nile/.tracker/issues/active/c0492/c0492.md:154 | z-nile/.tracker/issues/active/c0492/check.sh:12 | .models.toml:141 |

## Source files

| file | claims |
|---|---|
| .models.toml | c0492:P1, c0492:S1, c0492:AC1, c0492:AC2, c0492:AC3 |
| z-nile/tests/fixtures/models/models-pin-agy-ultra.expected.txt | c0492:AC4 |
