#!/usr/bin/env bash
# The Playwright tests (plugin/tests) against a Grafana started the way the CI job does: Grafana and the fake chat
# channel (plugin/pkg/engine/channels/teams/teamsfake: the specs that post a card read what it received), no Prometheus
# or managed identity endpoint, an empty secrets folder, a fresh database, no teams made by teams.sh.
# The checkout's .env is not read, so the run is the same on every machine.
#
#   ./scripts/test/ci-e2e.sh [playwright args]   starts it, runs `npm run e2e`, removes it and its data
#   KEEP=1 ./scripts/test/ci-e2e.sh              leaves Grafana running afterwards
#   E2E_SETUP='npm ci' ./scripts/test/ci-e2e.sh  runs that command in plugin/ while Grafana starts (CI: the installs)
#   ./scripts/test/ci-e2e.sh down                removes it (the compose way; a kept archive Grafana: kill its PID)
#
# Two ways to start Grafana, the same version (docker-compose.yml's image tag), grafana.ini, provisioning and plugin:
#   - compose: the compose `grafana` service, when Docker answers. plugin/dist must be built for Docker's platform
#     (npm run build; mage -v build:linuxARM64 or build:linux).
#   - archive: Grafana's release archive for this OS, run as a process, when there is no Docker (the CI runners) or
#     with E2E_GRAFANA=archive. Downloaded once to E2E_GRAFANA_CACHE (default ~/.cache/azxmod-e2e); plugin/dist must
#     be built for this OS (mage -v builds every one).
# Locally it runs on a port of its own (CI_E2E_PORT, default 3300 and up); in CI (CI is set) on 3000.
set -euo pipefail
cd "$(dirname "$0")/../.."
root="$PWD"
# shellcheck source=../lib.sh
. ./scripts/lib.sh

slug="$(slug)"
secrets="$(mktemp -d)"

port="${CI_E2E_PORT:-}"
if [ -z "$port" ]; then
  if [ -n "${CI:-}" ]; then
    port=3000
  else
    port="$(free_port 3300)"
  fi
fi

# The fake chat channel's port: locally the next free one from 9400, in CI 9199
fakeport="${CI_E2E_FAKECHAT_PORT:-}"
if [ -z "$fakeport" ]; then
  if [ -n "${CI:-}" ]; then
    fakeport=9199
  else
    fakeport="$(free_port 9400)"
  fi
fi

way="${E2E_GRAFANA:-}"
if [ -z "$way" ]; then
  if docker info >/dev/null 2>&1 && docker compose version >/dev/null 2>&1; then way=compose; else way=archive; fi
fi

# --- compose ---------------------------------------------------------------------------------------------------------
envfile=""
compose() { docker compose --env-file "$envfile" "$@"; }
compose_start() {
  envfile="$(mktemp)"
  # A file of its own for compose, so the checkout's .env does not leak in. No SMTP host, on purpose: the specs
  # don't test email sending, there is no mailbox here (Mailpit is not started), and where email is set up every team also
  # emails its members, so every card would try a mailbox that isn't there
  cat >"$envfile" <<ENV
COMPOSE_PROJECT_NAME=ghm-ci-$slug
GRAFANA_INSTANCE=-ci-$slug
GRAFANA_PORT=$port
GRAFANA_URL=http://localhost:$port
GRAFANA_VOLUMES_EXTERNAL=false
SECRETS_DIR=$secrets
GF_PLUGINS_PREINSTALL_DISABLED=true
GRAFANA_TEAMS_FAKE=1
FAKECHAT_PORT=$fakeport
GRAFANA_SMTP_HOST=
ENV
  compose down -v >/dev/null 2>&1 || true
  compose up -d --build --no-deps grafana fakechat
}
compose_log() { compose logs --no-color --timestamps grafana; }
compose_stop() {
  compose down -v >/dev/null 2>&1 || true
  rm -f "$envfile"
}

# --- archive ---------------------------------------------------------------------------------------------------------
work=""
pid=""
fakepid=""
archive_start() {
  local version os arch home cache
  version="$(sed -n 's|^ *image: grafana/grafana:\(.*\)$|\1|p' docker-compose.yml | head -n 1)"
  os="$(uname -s | tr 'A-Z' 'a-z')"
  case "$(uname -m)" in x86_64 | amd64) arch=amd64 ;; arm64 | aarch64) arch=arm64 ;; *) arch="$(uname -m)" ;; esac
  cache="${E2E_GRAFANA_CACHE:-$HOME/.cache/azxmod-e2e}"
  home="$cache/grafana-$version.$os-$arch"
  if [ ! -x "$home/bin/grafana" ]; then
    mkdir -p "$cache"
    echo "Downloading Grafana $version ($os-$arch)"
    curl -fsSL "https://dl.grafana.com/oss/release/grafana-$version.$os-$arch.tar.gz" | tar -xz -C "$cache"
    # The archive's folder is grafana-<version> (some versions: grafana-v<version>)
    mv "$(find "$cache" -maxdepth 1 -type d -name "grafana-*$version" | head -n 1)" "$home"
  fi

  work="$(mktemp -d)"
  # The fake chat channel, built and run here (Go is on the runner, as for the backend build)
  go -C plugin build -o "$work/fakechat" ./pkg/cmd/fakechat
  "$work/fakechat" -addr "127.0.0.1:$fakeport" >"$work/fakechat.out" 2>&1 &
  fakepid=$!
  mkdir -p "$work/data" "$work/logs" "$work/plugins"
  cp -R plugin/dist "$work/plugins/azxmod-healthmodels-app"
  # grafana.ini with the container's paths and port turned into this run's
  sed -e "s|/etc/grafana/custom-models|$root/stack/models/custom|g" \
    -e "s|/etc/grafana/settings|$root/stack/settings|g" \
    -e "s|http://localhost:3000/|http://localhost:$port/|g" \
    stack/grafana/grafana.ini >"$work/grafana.ini"

  # The compose service's settings that apply without Docker (docker-compose.yml, the grafana service)
  (
    export GF_PATHS_DATA="$work/data" GF_PATHS_LOGS="$work/logs" GF_PATHS_PLUGINS="$work/plugins"
    export GF_PATHS_PROVISIONING="$root/stack/grafana/provisioning" GRAFANA_DB_PATH="$work/data/healthmodels.db"
    export GF_SERVER_HTTP_PORT="$port" GF_SERVER_ROOT_URL="http://localhost:$port/"
    export GF_AUTH_ANONYMOUS_ENABLED=true GF_AUTH_ANONYMOUS_ORG_ROLE=Admin GF_SECURITY_ADMIN_PASSWORD=admin
    export GF_PLUGINS_ALLOW_LOADING_UNSIGNED_PLUGINS=azxmod-healthmodels-app,azxmod-healthmodels-datasource,azxmod-healthmodels-panel
    export GF_PLUGINS_PREINSTALL_DISABLED=true
    export GRAFANA_TEAMS_FAKE_SERVICE_URL="http://127.0.0.1:$fakeport/teams/"
    export GF_SECURITY_SECRET_KEY=SW2YcwTIb9zpOOhoPsMm
    # The contact points' address (the provisioned email contact points need one; nothing is sent)
    export GRAFANA_ALERT_EMAILS=alerts@health-models.local
    # Azure sign-in fails at once, as in the container: the managed identity endpoint has no secret in the empty
    # secrets folder. Without it the datasource asks the host's managed identity address, which can take 30 s to fail.
    export GRAFANA_MSIMOCK_ENDPOINT=http://127.0.0.1:9/msi/token GRAFANA_MSIMOCK_SECRET_FILE="$secrets/msimock.secret"
    exec "$home/bin/grafana" server --homepath "$home" --config "$work/grafana.ini"
  ) >"$work/logs/grafana.out" 2>&1 &
  pid=$!
  echo "Grafana $version from the archive, PID $pid, data in $work"
}
archive_log() { cat "$work/logs/grafana.out" 2>/dev/null || true; }
archive_stop() {
  [ -n "$pid" ] && kill "$pid" 2>/dev/null && wait "$pid" 2>/dev/null || true
  [ -n "$fakepid" ] && kill "$fakepid" 2>/dev/null && wait "$fakepid" 2>/dev/null || true
  [ -n "$work" ] && rm -rf "$work"
}

# --- run -------------------------------------------------------------------------------------------------------------
cleanup() {
  local status=$?
  cd "$root"
  # The whole log goes next to Playwright's traces (CI keeps plugin/test-results of a failed run), the end of it here
  if [ "$status" -ne 0 ] && [ "${1:-}" != down ]; then
    mkdir -p plugin/test-results
    "${way}_log" >plugin/test-results/grafana.log 2>&1 || true
    tail -n 200 plugin/test-results/grafana.log
  fi
  if [ -n "${KEEP:-}" ] && [ "${1:-}" != down ]; then
    [ "$way" = archive ] && echo "Grafana keeps running: PID $pid, data in $work"
    return
  fi
  "${way}_stop"
  rmdir "$secrets" 2>/dev/null || true
}

if [ "${1:-}" = down ]; then
  way=compose
  envfile="$(mktemp)"
  printf 'COMPOSE_PROJECT_NAME=ghm-ci-%s\n' "$slug" >"$envfile"
  cleanup down
  exit 0
fi

if [ ! -d plugin/dist/datasource ]; then
  echo "plugin/dist is not built: cd plugin && npm run build && mage -v (or build:linux / build:linuxARM64 for Docker)" >&2
  exit 1
fi

# plugin/dist is copied as it is: stop when a source is newer than the build (a rebase or a pull since the last build
# leaves old binaries that fail the specs in ways that look like bugs). E2E_STALE_OK=1 runs anyway.
if [ "$way" = compose ]; then
  case "$(docker info -f '{{.Architecture}}' 2>/dev/null)" in aarch64 | arm64) goarch=arm64 ;; *) goarch=amd64 ;; esac
  goos=linux
else
  goos="$(uname -s | tr 'A-Z' 'a-z')"
  case "$(uname -m)" in x86_64 | amd64) goarch=amd64 ;; *) goarch=arm64 ;; esac
fi
stale=""
for built in "plugin/dist/gpx_app_${goos}_$goarch" "plugin/dist/datasource/gpx_health_models_${goos}_$goarch" plugin/dist/module.js plugin/dist/plugin.json; do
  if [ ! -f "$built" ]; then
    stale="$built is missing"
    break
  fi
  newer="$(find plugin/pkg plugin/src plugin/go.mod plugin/go.sum -type f -newer "$built" \
    ! -name '*_test.go' ! -name '*.test.ts' ! -name '*.test.tsx' -print -quit 2>/dev/null)"
  if [ -n "$newer" ]; then
    stale="$built is older than $newer"
    break
  fi
done
if [ -n "$stale" ] && [ -z "${E2E_STALE_OK:-}" ]; then
  echo "plugin/dist is stale: $stale" >&2
  echo "Rebuild it: ./scripts/dev/build.sh" >&2
  echo "(E2E_STALE_OK=1 runs it anyway)" >&2
  exit 1
fi

trap cleanup EXIT
"${way}_start"
if [ -n "${E2E_SETUP:-}" ]; then
  (cd plugin && bash -c "$E2E_SETUP")
fi
if ! wait_up "http://localhost:$port" 240 0.5; then
  echo "Grafana didn't answer on :$port" >&2
  exit 1
fi

cd plugin
GRAFANA_URL="http://localhost:$port" FAKECHAT_URL="http://localhost:$fakeport" CI=true npm run e2e -- "$@"
