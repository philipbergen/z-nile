#!/usr/bin/env bash
# Screenshots of the prototype list in both themes, wide and narrow, through the stub daemon and headless Brave (Chromium).
set -u
S=/private/tmp/claude-501/s/657908912521/scratchpad/f0588
B="/Applications/Brave Browser.app/Contents/MacOS/Brave Browser"
node "$S/stub-daemon.mjs" 47391 &
srv=$!
for _ in $(seq 1 30); do curl -s -o /dev/null http://127.0.0.1:47391/ && break; perl -e 'select(undef,undef,undef,0.2)'; done
prof=$(mktemp -d "$S/brave.XXXXXX")
shot() { # <out> <page> <width> <height>
  perl -e 'alarm 40; exec @ARGV' "$B" --headless=new --disable-gpu --no-first-run --user-data-dir="$prof" --hide-scrollbars --timeout=8000 \
    --window-size="$3,$4" --screenshot="$S/$1" "http://127.0.0.1:47391/$2#/approvals" >/dev/null 2>&1
}
shot shot-light-1400.png "" 1400 1900
shot shot-dark-1400.png index-dark.html 1400 1900
shot shot-light-900.png "" 900 2200
kill "$srv"
wait "$srv" 2>/dev/null
rm -rf "$prof"
ls -la "$S"/shot-*.png
