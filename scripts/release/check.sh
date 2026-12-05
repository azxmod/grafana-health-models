#!/usr/bin/env bash
# Checks that a release's version agrees everywhere and writes its release notes.
#   scripts/release/check.sh <version> [--dry-run] [-o notes.md]
# <version> is 1.0.0 or a pre-release such as 1.0.0-rc.1 (no leading v). It must be the version in plugin/package.json
# and in the plugin.json files (or their %VERSION% placeholder), the Teams manifest must have it without the pre-release
# part, and CHANGELOG.md needs the section "## [<version>]".
# A pre-release, and a dry run, fall back to "## [Unreleased]" when there is no section of their own.
# The release workflow runs this before it builds anything; scripts/release/bump.sh makes the files agree.
set -euo pipefail
cd "$(dirname "$0")/../.."

version="" dry=0 out=""
while [ $# -gt 0 ]; do
  case "$1" in
    --dry-run) dry=1 ;;
    -o) shift; out=${1:?-o needs a file} ;;
    -*) echo "unknown option $1" >&2; exit 1 ;;
    *) version=$1 ;;
  esac
  shift
done
[ -n "$version" ] || { echo "usage: check.sh <version> [--dry-run] [-o notes.md]" >&2; exit 1; }
semver='^[0-9]+\.[0-9]+\.[0-9]+(-(alpha|beta|rc)\.[0-9]+)?$'
[[ $version =~ $semver ]] || { echo "'$version' is not a version like 1.0.0 or 1.0.0-rc.1" >&2; exit 1; }

bad=0
have=$(jq -r .version plugin/package.json)
if [ "$have" != "$version" ]; then
  echo "plugin/package.json is at $have, not $version: run scripts/release/bump.sh $version" >&2
  bad=1
fi
for f in plugin/src/plugin.json plugin/src/*/plugin.json; do
  have=$(jq -r .info.version "$f")
  if [ "$have" != "%VERSION%" ] && [ "$have" != "$version" ]; then
    echo "$f is at $have, not $version: run scripts/release/bump.sh $version" >&2
    bad=1
  fi
done
have=$(jq -r .version teams-app/manifest.json)
if [ "$have" != "${version%%-*}" ]; then
  echo "teams-app/manifest.json is at $have, not ${version%%-*}: run scripts/release/bump.sh $version" >&2
  bad=1
fi

# The section's text: from its heading to the next "## "
section() { awk -v h="## [$1]" 'index($0, h) == 1 { on = 1; next } /^## / { on = 0 } on' CHANGELOG.md; }
notes=""
if grep -q "^## \[$version\]" CHANGELOG.md; then
  notes=$(section "$version")
elif [[ $version == *-* || $dry = 1 ]] && grep -q '^## \[Unreleased\]' CHANGELOG.md; then
  echo "CHANGELOG.md has no section for $version: using [Unreleased]" >&2
  notes=$(section Unreleased)
else
  echo "CHANGELOG.md has no section '## [$version]': run scripts/release/bump.sh $version" >&2
  bad=1
fi
if [ $bad = 0 ] && [ -z "$(tr -d '[:space:]' <<<"$notes")" ]; then
  echo "the CHANGELOG section for $version is empty" >&2
  bad=1
fi
[ $bad = 0 ] || exit 1
if [ -n "$out" ]; then printf '%s\n' "$notes" >"$out"; fi
echo "version $version agrees; release notes: $(wc -l <<<"$notes" | tr -d ' ') lines"
