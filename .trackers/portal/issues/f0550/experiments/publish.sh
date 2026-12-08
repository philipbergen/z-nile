#!/usr/bin/env bash
# f0550's Beta experiment: builds the two throwaway probe places and publishes them over Beta's two places, the game
# place first, then the start place (each told the other's id). It changes Beta until Beta's own builds are
# published again: from the main checkout's pickman/ folder, with the same four variables set,
#   ../zn run --time 900 -- lune run scripts/deploy-beta
# which must print `version=` and `lobby_version=` lines (a "skipped" warning means a variable was missing and
# nothing was restored). Run by the lead, never by a check or a spec (f0550.md, the Beta experiment).
#   ROBLOX_API_KEY (universe-places write on Pickman (Beta)), ROBLOX_BETA_UNIVERSE_ID, ROBLOX_BETA_PLACE_ID (the
#   start place) and ROBLOX_BETA_GAME_PLACE_ID (the game place) must be set, as for pickman/scripts/deploy-beta.
# Usage: ./zn run --time 600 -- bash <this file>
set -euo pipefail
here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
for v in ROBLOX_API_KEY ROBLOX_BETA_UNIVERSE_ID ROBLOX_BETA_PLACE_ID ROBLOX_BETA_GAME_PLACE_ID; do
  if [[ -z ${!v:-} ]]; then
    echo "publish.sh: set $v" >&2
    exit 2
  fi
done
for v in ROBLOX_BETA_UNIVERSE_ID ROBLOX_BETA_PLACE_ID ROBLOX_BETA_GAME_PLACE_ID; do
  if [[ ! ${!v} =~ ^[1-9][0-9]*$ ]]; then
    echo "publish.sh: $v must be digits" >&2
    exit 2
  fi
done
if [[ $ROBLOX_BETA_PLACE_ID == "$ROBLOX_BETA_GAME_PLACE_ID" ]]; then
  echo "publish.sh: the start place and the game place must differ" >&2
  exit 2
fi
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
# copies built outside the checkout: absolute script paths, and the other place's id written in
jq --arg dir "$here" --argjson id "$ROBLOX_BETA_GAME_PLACE_ID" \
  '.tree.ServerScriptService.Probe["$path"] = ($dir + "/" + .tree.ServerScriptService.Probe["$path"])
   | .tree.ServerScriptService["$attributes"].GamesPlaceId = $id' \
  "$here/probe-start.project.json" >"$tmp/start.project.json"
jq --arg dir "$here" --argjson id "$ROBLOX_BETA_PLACE_ID" \
  '.tree.ServerScriptService.Probe["$path"] = ($dir + "/" + .tree.ServerScriptService.Probe["$path"])
   | .tree.ServerScriptService["$attributes"].PortalPlaceId = $id' \
  "$here/probe-games.project.json" >"$tmp/games.project.json"
rojo build "$tmp/start.project.json" -o "$tmp/start.rbxl"
rojo build "$tmp/games.project.json" -o "$tmp/games.rbxl"
# the key goes in a header file only this user can read, never on a command line
umask 077
printf 'x-api-key: %s\n' "$ROBLOX_API_KEY" >"$tmp/key.header"
publish() {
  local place=$1 file=$2
  curl -sS --fail-with-body -X POST \
    "https://apis.roblox.com/universes/v1/$ROBLOX_BETA_UNIVERSE_ID/places/$place/versions?versionType=Published" \
    -H @"$tmp/key.header" -H "Content-Type: application/octet-stream" --data-binary @"$file"
  echo
}
echo "publishing the probe's game place to $ROBLOX_BETA_GAME_PLACE_ID"
publish "$ROBLOX_BETA_GAME_PLACE_ID" "$tmp/games.rbxl"
echo "publishing the probe's start place to $ROBLOX_BETA_PLACE_ID"
publish "$ROBLOX_BETA_PLACE_ID" "$tmp/start.rbxl"
echo "published. Join Pickman (Beta) once from the Roblox app and wait for the summary (about 5 minutes)."
