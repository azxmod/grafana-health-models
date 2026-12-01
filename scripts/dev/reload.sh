#!/usr/bin/env bash
# Rebuilds what changed and reloads only AzX Health Models, not Grafana: a few seconds instead of a restart.
#   ./scripts/dev/reload.sh            both backends and the frontend
#   ./scripts/dev/reload.sh app        only the AzX Health Models backend (pkg/app and the layers below it, pkg/cmd/app, …)
#   ./scripts/dev/reload.sh ds         only the AzX Health Models datasource's backend
#   ./scripts/dev/reload.sh front      only the frontend (no process to reload; reload the page)
# A backend is built for the container's platform with go build (no mage, no schema), then its process is stopped:
# Grafana starts it again on the next request, and the new instance takes over the state (pkg/engine/state).
# A changed plugin.json still needs a Grafana restart (docker restart). With a .env that names another Grafana's
# port it reloads that one. The full build is `./scripts/dev/build.sh` (`npm run build` and `mage -v`).
set -euo pipefail
ROOT=$(cd "$(dirname "$0")/../.." && pwd)
cd "$ROOT"
# shellcheck source=../lib.sh
. ./scripts/lib.sh
load_env
CONTAINER=grafana-health-models${GRAFANA_INSTANCE:-}
PORT=${GRAFANA_PORT:-3000}
WHAT=${1:-all}

case "$(docker inspect -f '{{.Platform}}' "$CONTAINER" 2>/dev/null)/$(docker info -f '{{.Architecture}}')" in
  */aarch64 | */arm64) ARCH=arm64 ;;
  *) ARCH=amd64 ;;
esac

backend() { # $1 plugin ID, $2 package, $3 output binary under plugin/
  local t0=$SECONDS
  (cd plugin && CGO_ENABLED=0 GOOS=linux GOARCH=$ARCH go build -tags arrow_json_stdlib \
    -ldflags "-w -s -X main.pluginID=$1 -X main.version=dev" -o "$3" "$2")
  docker exec "$CONTAINER" pkill -f "$(basename "$3")" || true
  echo "$1: built and stopped in $((SECONDS - t0)) s; Grafana starts it on the next request"
}

case "$WHAT" in
  all | app) backend azxmod-healthmodels-app ./pkg/cmd/app "dist/gpx_app_linux_$ARCH" ;;&
  all | ds) backend azxmod-healthmodels-datasource ./pkg/cmd/datasource "dist/datasource/gpx_health_models_linux_$ARCH" ;;&
  all | front) ./scripts/dev/build.sh front >/dev/null && echo "frontend: built; reload the page" ;;
  app | ds) ;;
  *) echo "usage: $0 [app|ds|front]" >&2; exit 2 ;;
esac

# Wake the app plugin so it takes over the state and installs its rules now, not on someone's first click
curl -sf -o /dev/null -u admin:admin "http://localhost:$PORT/api/plugins/azxmod-healthmodels-app/resources/operations" || true
