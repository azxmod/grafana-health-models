#!/usr/bin/env bash
# Two Grafana replicas on one database, in a clone of the repository with its own .env, the way Container Apps runs two (docs/hosting/replicas.md): the
# plugin's database and Grafana's own in one PostgreSQL, Grafana's alerting HA over Redis, a load balancer in front.
# Needs docker, curl and jq. Local only; it changes nothing in Azure.
#
#   ./scripts/test/replicas.sh up            starts both replicas, the database, Redis and the load balancer (nginx)
#                                            on the .env's GRAFANA_PORT; replica A on port+100, replica B on port+200
#   ./scripts/test/replicas.sh status        which replica holds the plugin's state, and what each replica's datasource
#                                            reads for a custom model (entity states, the state's age) and how many
#                                            alert rules each sees
#   ./scripts/test/replicas.sh card a|b|lb  a test card (tools/card) posted to that replica's own /notify, or the load balancer's
#   ./scripts/test/replicas.sh holder        prints the replica that holds the state: a or b
#   ./scripts/test/replicas.sh stop-holder   kills the holder's container (a crash: it releases nothing)
#   ./scripts/test/replicas.sh start         starts the stopped replica again
#   ./scripts/test/replicas.sh down          removes everything this started (and the volumes: they belong to this .env's compose project)
#
# Run it in a clone of the repository whose .env names a compose project, port and volumes of its own, so it can't
# touch the Grafana of your main checkout (docs/hosting/replicas.md#try-it-on-your-machine lists the four lines), with
# the plugin built (./scripts/dev/build.sh).
set -euo pipefail
cd "$(dirname "$0")/../.."

[ -f .env ] && grep -q '^COMPOSE_PROJECT_NAME=.' .env && grep -q '^GRAFANA_VOLUMES_EXTERNAL=false' .env && grep -q '^GRAFANA_PORT=.' .env || {
  echo "Run this in a clone whose .env sets COMPOSE_PROJECT_NAME, GRAFANA_PORT and GRAFANA_VOLUMES_EXTERNAL=false (docs/hosting/replicas.md)" >&2
  exit 1
}
# shellcheck source=../lib.sh
. ./scripts/lib.sh
load_env
PORT="$GRAFANA_PORT"
REPLICA_A_PORT=$((PORT + 100))
REPLICA_B_PORT=$((PORT + 200))
export REPLICA_A_PORT REPLICA_B_PORT
A="http://localhost:$REPLICA_A_PORT"
B="http://localhost:$REPLICA_B_PORT"
LB="http://localhost:$PORT"
MODEL="${MODEL:-testdata-states}"
DS=azxmod-healthmodels-datasource

dc() { docker compose -f docker-compose.yml -f stack/replicas/docker-compose.yml "$@"; }

# A replica is up when /api/health answers (lib.sh's wait_up)
wait_replica() {
  wait_up "$1" 90 2 || {
    echo "No answer from $1: docker compose logs" >&2
    return 1
  }
}


# The running replica that logged "holds the state" last (docker's timestamps), a or b; none when no one does
holder() {
  local best="" best_at="" r c at
  for r in a b; do
    c="grafana-health-models${GRAFANA_INSTANCE:-}"
    [ "$r" = b ] && c="grafana-health-models-b${GRAFANA_INSTANCE:-}"
    [ "$(docker inspect -f '{{.State.Running}}' "$c" 2>/dev/null)" = true ] || continue
    at="$(docker logs --since "$(docker inspect -f "{{.State.StartedAt}}" "$c")" --timestamps "$c" 2>&1 | grep -E 'This instance of the plugin holds the state|ost the state' | tail -1 | grep 'plugin holds the state' | cut -d' ' -f1 || true)"
    if [ -n "$at" ] && [[ "$at" > "$best_at" ]]; then
      best="$r"
      best_at="$at"
    fi
  done
  echo "${best:-none}"
}

# What a replica's datasource says about the custom model: its entities' states and when they were read
states() {
  curl -fs -u admin:admin -H 'Content-Type: application/json' "$1/api/ds/query" \
    -d "{\"queries\":[{\"refId\":\"A\",\"datasource\":{\"uid\":\"$DS\"},\"queryType\":\"graph\",\"modelId\":\"custom/$MODEL\"}],\"from\":\"now-1h\",\"to\":\"now\"}" |
    jq -r '.results.A
      | if .error then "  error: " + .error else
          (.frames[] | select(any(.schema.fields[]; .name == "state") and any(.schema.fields[]; .name == "title"))
            | [.schema.fields[].name] as $n | .data.values as $v
            | [range(0; $v[0] | length) | {t: $v[$n | index("title")][.], s: $v[$n | index("state")][.]}]
            | sort_by(.t) | "  " + (map("\(.t)=\(.s)") | join(", ")))
        end'
}

case "${1:-}" in
up)
  # One at a time: two Grafanas migrating a new database together fail to get its lock
  dc up -d --force-recreate --remove-orphans grafana
  wait_replica "$A"
  dc up -d --force-recreate grafana2
  wait_replica "$B"
  dc up -d --force-recreate lb
  wait_replica "$LB"
  for u in "$A" "$B"; do wake_app "$u"; done
  echo "Replica A: $A  replica B: $B  through the load balancer: $LB (admin/admin)"
  ;;
status)
  echo "Holder of the plugin's state: $(holder)"
  for r in a b; do
    u="$A"
    [ "$r" = b ] && u="$B"
    echo "Replica $r ($u), model $MODEL:"
    states "$u" || echo "  no answer"
    echo "  alert rules: $(curl -fs -u admin:admin "$u/api/v1/provisioning/alert-rules" | jq length 2>/dev/null || echo '?')"
  done
  ;;
card)
  # A test card (plugin/tools/card, the arguments follow) posted to one replica's own /notify: a, b or lb
  case "${2:-}" in
  a) u="$A" ;;
  b) u="$B" ;;
  lb) u="$LB" ;;
  *) echo "usage: replicas.sh card a|b|lb [tools/card arguments, default: firing]" >&2; exit 1 ;;
  esac
  shift 2
  (cd plugin && GRAFANA_URL="$u" go run ./tools/card "${@:-firing}")
  ;;
holder)
  holder
  ;;
stop-holder)
  h="$(holder)"
  case "$h" in
  a) docker kill "grafana-health-models${GRAFANA_INSTANCE:-}" ;;
  b) docker kill "grafana-health-models-b${GRAFANA_INSTANCE:-}" ;;
  *) echo "No single holder to stop ($h)" >&2; exit 1 ;;
  esac
  echo "Stopped replica $h"
  ;;
start)
  dc start grafana grafana2
  ;;
down)
  dc down -v --remove-orphans
  ;;
*)
  sed -n '2,20p' "$0" | sed 's/^# \{0,1\}//'
  exit 1
  ;;
esac
