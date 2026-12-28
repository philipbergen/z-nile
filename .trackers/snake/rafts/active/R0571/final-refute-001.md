# Refute 001: R0571

- F1: fixed da28257494: updated `.trackers/snake/issues/active/c0826/explainer.html` `<meta name="zn-contract">` (line 5) to `55316dfbc5a417795c5bc7f83f706d825d95919f0cb7d6136bc85132d6efdd84` and both visible hash references (lines 294 and 424) to `55316dfbc5a4`; verified `./zn explain c0826` exits 0 (`ok`); consequences: none — `explainer.html` is a post-finish display file excluded from the contract hash itself and does not invalidate the trace commit or touch any sequestered files.
