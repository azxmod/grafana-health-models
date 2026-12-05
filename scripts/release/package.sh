#!/usr/bin/env bash
# Packages a release from a built plugin/dist (npm run build and mage -v, signed or not) into an output folder.
#   scripts/release/package.sh <version> <outdir>
# Writes: azxmod-healthmodels-app-<version>.zip (Grafana's layout: one folder named by the plugin ID) with its .sha256
# and .sha1, azx-health-models-teams-kit-<version>.zip, and the two JSON Schemas. Binaries get mode 0755.
set -euo pipefail
cd "$(dirname "$0")/../.."
version=${1:?usage: package.sh <version> <outdir>}
mkdir -p "${2:?usage: package.sh <version> <outdir>}"
out=$(cd "$2" && pwd)
id=$(jq -r .id plugin/src/plugin.json)
[ -f plugin/dist/plugin.json ] || { echo "plugin/dist is not built" >&2; exit 1; }
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

# 1. The plugin: dist renamed to the plugin ID (a copy, so dist stays for the image)
cp -R plugin/dist "$work/$id"
find "$work/$id" -type f -name 'gpx_*' -exec chmod 0755 {} +
(cd "$work" && zip -q -X -r "$out/$id-$version.zip" "$id")
(cd "$out" && shasum -a 256 "$id-$version.zip" >"$id-$version.zip.sha256" && shasum -a 1 "$id-$version.zip" >"$id-$version.zip.sha1")

# 2. The Teams app kit: what teams-app/build.sh needs, in the same layout
kit="$work/azx-health-models-teams-kit"
mkdir -p "$kit/teams-app"
cp teams-app/build.sh teams-app/README.md teams-app/manifest.json teams-app/color.png teams-app/outline.png \
  teams-app/color.svg teams-app/outline.svg "$kit/teams-app/"
(cd "$work" && zip -q -X -r "$out/azx-health-models-teams-kit-$version.zip" azx-health-models-teams-kit)

# 3. The schemas
cp plugin/schemas/healthmodel-v1.json plugin/schemas/resourcetypes-v1.json plugin/schemas/settings-v1.json plugin/schemas/settings-api-v1.json plugin/schemas/custom-models-api-v1.json "$out/"
ls -l "$out"
