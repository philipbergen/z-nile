# guesses
- G1 (design, 2026-12-08): risk of c0559 Chose: normal Why: narrows promoted specs so they hold on two designs at once; small, but a wrong narrowing lets a regression through
- G2 (design, 2026-12-14): Exact edits for the three specs Chose: Apply the c0559 hunks already proven in f0550 experiments/c0559-narrowing.patch (destination helper via Games.LIST place-or-GamesPlaceId; f0205 games place checks only when named; f0205 server stub answers GamesPlaceId/GamesHosted) Why: Solution spells those edits; f0550 prep ran them 97/97 on prototype and on main; E1 here 88/88 on today
- G3 (design, 2026-12-14): How to lock the narrowed files Chose: Pin all three whole files by SHA-256 digests in acceptance/narrowed.spec.luau (c0182 / narrowing-pins-the-whole-file) Why: AC that runs edited specs must pin their text
- G4 (design, 2026-12-14): Leave owners check.sh prose alone? Chose: Yes; only narrow the three spec files Why: same as c0558 G4; executable checks still run the files
