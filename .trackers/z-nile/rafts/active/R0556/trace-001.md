# Trace: R0556

Commit: ecbf9e7f70e220675bf407f320c10fcf78da062d

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0819:P1: Support arbitrary --since ranges (d, w, m, q, y) in zn dream |  |  |  |
| f0819:AC1: `zn dream --since` accepts positive integer values with `d` (1d), `w` (7d), `m` (30d), `q` (90d), and `y` (365d) up to the `time.Duration` ceiling (`106751d`, `15250w`, `3558m`, `1186q`, `292y`), exiting `0` and writing `.cache/dream/<YYYY-MM-DD>.md` with the converted `(<days>d)` on the `Window:` line. |  |  |  |
| f0819:AC2: `zn dream --since` rejects empty, zero, signed, whitespace, malformed, unknown/uppercase-unit, compound, fractional, and overflowing (`106752d`, `15251w`, `3559m`, `1187q`, `293y`, `99999999999999999999d`) values with exit code `2`, stderr mentioning `--since`, and no report written. |  |  |  |
| f0819:AC3: `zn dream` usage output (on unknown flag) contains `[--since <N><d/w/m/q/y>]` and omits `1d/7d`, and `z-nile/skills/zz-rules/SKILL.md`'s `/ dream /` row contains `` `zn dream [--since <N><d\/w\/m\/q\/y>] [--cli <name>]` `` and omits `1d\/7d`. |  |  |  |
| f0819:AC4: None. |  |  |  |
| f0819:AC5: None. |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/dream/dream.go |  |
| z-nile/go/internal/dream/dream.go |  |
| z-nile/go/internal/dream/dream_test.go |  |
