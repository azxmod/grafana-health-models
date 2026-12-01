#!/usr/bin/env bash
# Sets the version for a release.
#   scripts/release/bump.sh <version> [--teams-app]
# <version> is 1.0.0 or a pre-release such as 1.0.0-rc.1 (no leading v). It sets plugin/package.json (and the lock
# file), any plugin.json that carries a literal version instead of %VERSION%, and the Teams manifest, which takes the
# version without its pre-release part: Teams accepts only x.y.z, from 1.0.0 up. A final version also turns
# "## [Unreleased]" into "## [<version>] - <today>" with a new empty Unreleased above it, and refuses when Unreleased is
# empty; a pre-release leaves the changelog alone, its notes are the Unreleased ones. --teams-app says the Teams app
# changed (people must upload the new package then): it adds a line about it under "### Changed" in the notes' section.
# Commit, then tag v<version>.
set -euo pipefail
cd "$(dirname "$0")/../.."

version="" teams=0
for a in "$@"; do
  case "$a" in
    --teams-app) teams=1 ;;
    -*) echo "unknown option $a" >&2; exit 1 ;;
    *) version=$a ;;
  esac
done
[ -n "$version" ] || { echo "usage: bump.sh <version> [--teams-app]" >&2; exit 1; }
[[ $version =~ ^[0-9]+\.[0-9]+\.[0-9]+(-(alpha|beta|rc)\.[0-9]+)?$ ]] ||
  { echo "'$version' is not a version like 1.0.0 or 1.0.0-rc.1" >&2; exit 1; }
[ "${version%%.*}" -ge 1 ] || { echo "'$version' is below 1.0.0, which Teams refuses for the Teams app" >&2; exit 1; }
grep -q '^## \[Unreleased\]' CHANGELOG.md || { echo "CHANGELOG.md has no '## [Unreleased]' section" >&2; exit 1; }
if grep -q "^## \[$version\]" CHANGELOG.md; then echo "CHANGELOG.md already has $version" >&2; exit 1; fi

# A pre-release keeps using the Unreleased notes; a final release needs something in them
prerelease=0
if [[ $version == *-* ]]; then prerelease=1; fi
unreleased=$(awk '/^## \[Unreleased\]/ { on = 1; next } /^## / { on = 0 } on' CHANGELOG.md)
if [ $prerelease = 0 ] && [ -z "$(tr -d '[:space:]' <<<"$unreleased")" ]; then
  echo "CHANGELOG.md's Unreleased section is empty: nothing to release" >&2
  exit 1
fi

npm --prefix plugin version "$version" --no-git-tag-version --allow-same-version >/dev/null
for f in plugin/src/plugin.json plugin/src/*/plugin.json; do
  if [ "$(jq -r .info.version "$f")" != "%VERSION%" ]; then
    tmp=$(mktemp)
    jq --indent 2 --arg v "$version" '.info.version = $v' "$f" >"$tmp" && mv "$tmp" "$f"
  fi
done

m=teams-app/manifest.json
old=$(jq -r .version $m)
new=${version%%-*}
sed -i.bak "s/^  \"version\": \"$old\",/  \"version\": \"$new\",/" $m && rm -f $m.bak
line=""
if [ $teams = 1 ]; then
  line="- The Teams app changed: upload the new package, see [teams-app/README.md](teams-app/README.md#update-the-app)."
fi

# A final release moves Unreleased under its version
if [ $prerelease = 0 ]; then
  tmp=$(mktemp)
  awk -v v="$version" -v d="$(date +%Y-%m-%d)" '
    /^## \[Unreleased\]/ { print; print ""; print "## [" v "] - " d; next }
    { print }' CHANGELOG.md >"$tmp" && mv "$tmp" CHANGELOG.md
  target="## [$version]"
else
  target="## [Unreleased]"
fi

# The Teams line goes at the end of the target section's "### Changed", or in a new one last: never two
if [ -n "$line" ]; then
  tmp=$(mktemp)
  awk -v target="$target" -v extra="$line" '
    function flush() { while (pend > 0) { print ""; pend-- } }
    function endchanged() { if (ci && !done) { print extra; done = 1 } ci = 0 }
    function endsection() {
      endchanged()
      if (in_t && !done) { print ""; print "### Changed"; print ""; print extra; done = 1 }
      flush(); in_t = 0
    }
    index($0, target) == 1 { in_t = 1; print; next }
    /^## / { if (in_t) endsection(); print; next }
    in_t && /^### / { endchanged(); flush(); ci = ($0 ~ /^### Changed/); print; next }
    in_t && ci && $0 ~ /^[[:space:]]*$/ { pend++; next }
    in_t && ci { flush(); print; next }
    { print }
    END { if (in_t) endsection() }' CHANGELOG.md >"$tmp" && mv "$tmp" CHANGELOG.md
fi
echo "set $version in plugin/package.json and the plugin.json files, $new in the Teams manifest$([ $prerelease = 0 ] && echo ', CHANGELOG.md')"
