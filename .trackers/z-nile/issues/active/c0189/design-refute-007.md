# Answers to design review 007 (c0189)

- F1: fixed: new Guess G5 (decided by the user 2026-11-17) with both orders and their costs; the Risks bullet names the chain R0078, R0070, this chore, c0123 and the unenforced "ahead of c0157"; consequences: none for specs; the order stays `depends_on: [c0194]`.
- F2: fixed: noted that R0070's note is harmless and this chore waits for c0194 (now done in `.trackers/z-nile/issues/done/c0194`); consequences: none.
- F3: fixed: the Go redesign (2026-12-25) supersedes the old `prototype.patch` apply instructions because `c0194` is already done and `z-nile/engine/` is retired; consequences: none.
- F4: fixed: the Go redesign uses `fsx.ReplaceFile` directly, retiring `replace-file.pl` and `replace-mode.spec.luau`; consequences: none.
- F5: fixed: 006 F2 harvested on `z-design/restated-rules-move-together`; the peers-scan proposal stays as the harvest of R0070 F2; consequences: none.
- F6: fixed: stated in Risks as prose-only; consequences: none.
