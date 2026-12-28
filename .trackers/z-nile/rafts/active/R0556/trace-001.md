# Trace: R0556

Commit: ecbf9e7f70e220675bf407f320c10fcf78da062d

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0819:P1: Support arbitrary --since ranges (d, w, m, q, y) in zn dream | .trackers/z-nile/issues/active/f0819/f0819.md:36 | .trackers/z-nile/issues/active/f0819/check.sh:29 | z-nile/go/internal/dream/dream.go:32; z-nile/go/internal/cmd/dream/dream.go:102 |
| f0819:AC1: `zn dream --since` accepts positive integer values with `d` (1d), `w` (7d), `m` (30d), `q` (90d), and `y` (365d) up to the `time.Duration` ceiling (`106751d`, `15250w`, `3558m`, `1186q`, `292y`), exiting `0` and writing `.cache/dream/<YYYY-MM-DD>.md` with the converted `(<days>d)` on the `Window:` line. | .trackers/z-nile/issues/active/f0819/f0819.md:39 | .trackers/z-nile/issues/active/f0819/check.sh:29 | z-nile/go/internal/dream/dream.go:17; z-nile/go/internal/dream/dream_test.go:27 |
| f0819:AC2: `zn dream --since` rejects empty, zero, signed, whitespace, malformed, unknown/uppercase-unit, compound, fractional, and overflowing (`106752d`, `15251w`, `3559m`, `1187q`, `293y`, `99999999999999999999d`) values with exit code `2`, stderr mentioning `--since`, and no report written. | .trackers/z-nile/issues/active/f0819/f0819.md:57 | .trackers/z-nile/issues/active/f0819/check.sh:31 | z-nile/go/internal/dream/dream.go:27; z-nile/go/internal/cmd/dream/dream.go:106; z-nile/go/internal/dream/dream_test.go:61 |
| f0819:AC3: `zn dream` usage output (on unknown flag) contains `[--since <N><d/w/m/q/y>]` and omits `1d/7d`, and `z-nile/skills/zz-rules/SKILL.md`'s `/ dream /` row contains `` `zn dream [--since <N><d\/w\/m\/q\/y>] [--cli <name>]` `` and omits `1d\/7d`. | .trackers/z-nile/issues/active/f0819/f0819.md:67 | .trackers/z-nile/issues/active/f0819/check.sh:33 | z-nile/go/internal/cmd/dream/dream.go:102 |
| f0819:AC4: None. | .trackers/z-nile/issues/active/f0819/f0819.md:134 | .trackers/z-nile/issues/active/f0819/check.sh:29 | z-nile/go/internal/dream/dream.go:32 |
| f0819:AC5: None. | .trackers/z-nile/issues/active/f0819/f0819.md:137 | .trackers/z-nile/issues/active/f0819/check.sh:29 | z-nile/go/internal/dream/dream.go:32 |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/dream/dream.go | f0819:P1, f0819:AC2, f0819:AC3 |
| z-nile/go/internal/dream/dream.go | f0819:P1, f0819:AC1, f0819:AC2, f0819:AC4, f0819:AC5 |
| z-nile/go/internal/dream/dream_test.go | f0819:AC1, f0819:AC2 |
