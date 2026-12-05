#!/usr/bin/env bash
# The full build of plugin/dist: the frontend (webpack) and the backends of every OS (mage).
#   ./scripts/dev/build.sh          both
#   ./scripts/dev/build.sh front    only the frontend
#   ./scripts/dev/build.sh back     only the backends (mage -v)
# Webpack's cache doesn't see a changed src/plugin.json (the copy into dist/plugin.json is cached): when the source is
# newer than the copy, the cache is dropped first. reload.sh front builds through this too.
set -euo pipefail
cd "$(dirname "$0")/../../plugin"
WHAT=${1:-all}

front() {
  if [ -f dist/plugin.json ] && [ src/plugin.json -nt dist/plugin.json ]; then
    echo "src/plugin.json changed: dropping webpack's cache"
    rm -rf node_modules/.cache/webpack
  fi
  npm run build
}

case "$WHAT" in
  all) front; mage -v ;;
  front) front ;;
  back) mage -v ;;
  *) echo "usage: $0 [front|back]" >&2; exit 2 ;;
esac
