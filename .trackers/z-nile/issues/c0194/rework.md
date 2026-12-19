# rework

## W1 (design, 2026-12-19T19:53:09Z)
- guess: none
- rejected: 17d784fa62aa123db7fc2c469976350f4ce7425ccea2acc8cc927ff989c4b19e
- owner: A: rework c0194 onto current main. Keep .cache/.tmp, ./zn tmp, the SessionStart hook and the jail. Move the implementation to Go so the cutover gate stays green, and rewrite the sequestered specs so they no longer require z-nile/lib Luau or replace-file.pl.
