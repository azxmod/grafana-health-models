#!/usr/bin/env bash
# The local managed identity endpoint (plugin/tools/msimock): answers Grafana's managed identity token requests with
# the current `az login`, so the datasource signs in locally the way it does in Azure (authType msi).
#
#   ./scripts/dev/msimock.sh start [port]   builds it and (re)starts it in the background (default MSIMOCK_PORT from
#                                           .env, else 9777); the secret in $SECRETS_DIR/msimock-<port>.secret is kept
#   ./scripts/dev/msimock.sh stop [port]    stops it
#
# Listens on 127.0.0.1 only (Docker Desktop reaches it from the container as host.docker.internal). The pid and log
# are .data/msimock-<port>.pid and .log. Development only.
set -euo pipefail
cd "$(dirname "$0")/../.."
# shellcheck source=../lib.sh
. ./scripts/lib.sh
port="${2:-${MSIMOCK_PORT:-$(env_value MSIMOCK_PORT)}}"
port="${port:-9777}"
secrets="${SECRETS_DIR:-$(env_value SECRETS_DIR)}"
secrets="${secrets:-.secrets}"
pidfile=".data/msimock-$port.pid"

stop() {
  if [ -f "$pidfile" ]; then kill "$(cat "$pidfile")" 2>/dev/null || true; rm -f "$pidfile"; fi
}

case "${1:-}" in
start)
  mkdir -p .data "$secrets"
  chmod 700 "$secrets"
  stop
  go -C plugin build -o "../.data/msimock" ./tools/msimock
  rm -f ".data/msimock-$port.log"
  nohup .data/msimock -port "$port" -secret-file "$secrets/msimock-$port.secret" >".data/msimock-$port.log" 2>&1 &
  echo $! >"$pidfile"
  for _ in $(seq 1 20); do
    grep -q listening ".data/msimock-$port.log" 2>/dev/null && break
    sleep 0.25
  done
  if ! kill -0 "$(cat "$pidfile")" 2>/dev/null || ! grep -q listening ".data/msimock-$port.log"; then
    echo "msimock did not start on 127.0.0.1:$port (port taken?):" >&2
    cat ".data/msimock-$port.log" >&2
    rm -f "$pidfile"
    exit 1
  fi
  echo "msimock: 127.0.0.1:$port (az login: $(az account show --query name -o tsv 2>/dev/null || echo 'not signed in'))"
  ;;
stop)
  stop
  ;;
*)
  sed -n '2,10p' "$0" | sed 's/^# \{0,1\}//'
  exit 1
  ;;
esac
