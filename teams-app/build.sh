#!/usr/bin/env bash
# Builds the Teams app package: teams-app/dist/azx-health-models-teams.zip with manifest.json and the icons.
#   teams-app/build.sh [-id APP_GUID] [-name-suffix "(Test)"] [-no-mentions] [BOT_ID]
# BOT_ID is the bot's app ID from the Teams Developer Portal (Tools, Bot management), or the managed identity's client
# ID. The Teams app's own ID is fixed in manifest.json, so a new package replaces the uploaded one (its "version" is the
# release's, set by scripts/release/bump.sh). -id and -name-suffix make a second app next to it (another bot,
# same Teams tenant): a different manifest ID, and the suffix added to the app's names after a space. -no-mentions
# leaves out the app's one permission (TeamworkTag.Read.Group, for listing a team's tags) for a tenant that blocks
# resource-specific consent: the cards post the same, the teams' settings can't offer tags.
set -euo pipefail
cd "$(dirname "$0")"
src=.

id=""
suffix=""
mentions=1
while [ $# -gt 0 ]; do
  case "$1" in
    -id) id=${2:?-id needs a GUID}; shift 2 ;;
    -name-suffix) suffix=${2:?-name-suffix needs a text}; shift 2 ;;
    -no-mentions) mentions=0; shift ;;
    -*) echo "unknown option $1" >&2; exit 1 ;;
    *) break ;;
  esac
done

# 1. The bot's app ID: the argument, else GRAFANA_TEAMS_BOT_APP_ID from the environment, else from ../.env
bot=${1:-${GRAFANA_TEAMS_BOT_APP_ID:-}}
if [ -z "$bot" ] && [ -f ../.env ]; then
  bot=$(sed -n 's/^GRAFANA_TEAMS_BOT_APP_ID=//p' ../.env | tr -d '"')
fi

# 2. Check the IDs: GUIDs, in lower case as Teams writes them
guid='^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$'
bot=$(echo "$bot" | tr 'A-F' 'a-f')
id=$(echo "$id" | tr 'A-F' 'a-f')
if [[ ! $bot =~ $guid ]]; then
  echo "the bot's app ID is missing or not a GUID: pass it, or set GRAFANA_TEAMS_BOT_APP_ID in .env" >&2
  exit 1
fi
if [ -n "$id" ] && [[ ! $id =~ $guid ]]; then
  echo "-id is not a GUID" >&2
  exit 1
fi

# The suffix is trimmed and joined with one space: a shell or a settings store may drop a leading space
suffix="${suffix#"${suffix%%[![:space:]]*}"}"
suffix="${suffix%"${suffix##*[![:space:]]}"}"
if [ -n "$suffix" ] && [ $((${#suffix} + 18)) -gt 30 ]; then
  echo "-name-suffix makes the app's short name longer than the 30 characters Teams takes" >&2
  exit 1
fi

# 3. Stage the files in a temporary folder (removed on exit): the manifest with the bot ID filled in, the icons
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
sed "s/{{BOT_ID}}/$bot/" "$src/manifest.json" >"$tmp/manifest.json"
if [ -n "$id" ]; then
  sed -i.bak "s/^  \"id\": \".*\",/  \"id\": \"$id\",/" "$tmp/manifest.json"
fi
if [ -n "$suffix" ]; then
  sed -i.bak -e "s/^\(    \"short\": \"AzX Health Models\)\"/\1 $suffix\"/" \
    -e "s/^\(    \"full\": \"AzX Health Models: [^\"]*\)\"/\1 $suffix\"/" "$tmp/manifest.json"
fi
if [ "$mentions" = 0 ]; then
  # From "webApplicationInfo" to the end of "authorization", both at two spaces' indent
  sed -i.bak '/^  "webApplicationInfo": {/,/^  },$/d; /^  "authorization": {/,/^  },$/d' "$tmp/manifest.json"
fi
rm -f "$tmp/manifest.json.bak"
cp "$src/color.png" "$src/outline.png" "$tmp/"

# 4. Zip them, at the zip's root as Teams expects (-X: no extra file attributes)
mkdir -p dist
out="$PWD/dist/azx-health-models-teams.zip"
rm -f "$out"
(cd "$tmp" && zip -q -X "$out" manifest.json color.png outline.png)
echo "teams-app/dist/azx-health-models-teams.zip"
