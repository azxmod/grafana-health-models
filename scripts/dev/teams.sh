#!/usr/bin/env bash
# The test model's owners, the Grafana teams below, created if missing (the user who creates a team, admin here, is
# its first member and team admin), each with a Teams channel, and the models they own, taken and set up when the
# model has no owner yet:
#
#   Application team  owns example-shop (its default model) and online-shop, switching their notifications on
#   Platform team     assigned, in example-shop and online-shop, for the infrastructure: Storage account, Order queue and
#                     Cache (the owner makes it so)
#   Payments team     owns example-shop-payments
#   Customers team    follows example-shop and online-shop (kind following, all entities): read-only copies in its channel
#   testdata-demo, testdata-states and testdata-cycle have no owner, so the boards show "No owner" and every health state
#
# --reset sets the owners and the subscriptions again, also on models that have an owner already (a team's
# channel stays). Models this Grafana doesn't list are left out.
#
#   ./scripts/dev/teams.sh [--reset] [GRAFANA_URL]   default: $GRAFANA_URL, else http://localhost:${GRAFANA_PORT:-3000}
#
# GRAFANA_AUTH (user:password, default admin:admin) signs in to that Grafana. A team without a channel gets the one of
# its namesake in CHANNELS_FROM (another Grafana's URL, signed in as admin:admin); FAKE_CHANNELS=1 gives the rest a made-up one,
# for a Grafana that posts to the fake chat channel.
#
# start.sh runs it. Grafana OSS has no teams in provisioning files, so its API it is (jq reads the
# answers).
set -euo pipefail
# shellcheck source=../lib.sh
. "$(dirname "$0")/../lib.sh"
reset=""
if [ "${1:-}" = --reset ]; then
  reset=1
  shift
fi
url="${1:-${GRAFANA_URL:-http://localhost:${GRAFANA_PORT:-3000}}}"
app="$url/api/plugins/azxmod-healthmodels-app/resources"
# A connection reset (curl 56) while the app starts again is tried again
api() { curl -fs --retry 4 --retry-all-errors --retry-delay 2 -u "${GRAFANA_AUTH:-admin:admin}" -H 'Content-Type: application/json' "$@"; }
from="${CHANNELS_FROM:-}"
# from_channel <team name>: the channel of the team with that name in CHANNELS_FROM's Grafana
from_channel() {
  [ -n "$from" ] || return 0
  local fid
  fid="$(curl -fs -u admin:admin "$from/api/teams/search?name=$(jq -rn --arg n "$1" '$n|@uri')" | jq -r --arg n "$1" '.teams[] | select(.name == $n) | .id' | head -1)" || return 0
  [ -n "$fid" ] || return 0
  curl -fs -u admin:admin "$from/api/plugins/azxmod-healthmodels-app/resources/teams/$fid" | jq -r '.settings.channel // ""' || true
}
wait_up "$url" || true
# wait_holding: the app takes saves, and answers with what is stored, once its database is open and it holds the state's
# lock (until then it answers read-only, with defaults). Called before every read or write of settings: the app starts
# again when its settings are saved.
wait_holding() {
  local _
  for _ in $(seq 1 60); do
    [ "$(api "$app/operations" | jq -r '.state.holding // false' 2>/dev/null)" = true ] && return 0
    sleep 2
  done
  echo "The app doesn't hold its state at $url" >&2
  return 1
}
wait_holding

# The models by name (the datasource's modelList query)
models="$( (list_models "$url" || true) | jq -Rnc '[inputs | split("\t") | {key: .[0], value: .[1]}] | from_entries')"
model() { jq -r --arg n "$1" '.[$n] // empty' <<<"$models"; }
team_id() { api "$url/api/teams/search?name=$(jq -rn --arg n "$1" '$n|@uri')" | jq -r --arg n "$1" '.teams[] | select(.name == $n) | .id' | head -1; }
uri() { jq -rn --arg s "$1" '$s|@uri'; }

# team <name> <default model name or ->: the team, with a channel and, when it has none, a default model
team() {
  local name="$1" default="$2" id settings channel slug body
  id="$(team_id "$name")"
  if [ -z "$id" ]; then
    id="$(api -X POST "$url/api/teams" -d "$(jq -cn --arg n "$name" '{name: $n}')" | jq -r '.teamId')" && echo "Team $name: created"
  fi
  wait_holding
  settings="$(api "$app/teams/$id")" || { echo "Team $name: settings not readable, left as they are" >&2; return 0; }
  channel="$(jq -r '.settings.channel // ""' <<<"$settings")"
  # Only what this run sets goes in the save: an absent field stays as stored, "" would clear it
  if [ -z "$channel" ] && ! jq -e '.settings.workflowSet // false' >/dev/null <<<"$settings"; then
    channel="$(from_channel "$name")"
    if [ -z "$channel" ] && [ -n "${FAKE_CHANNELS:-}" ]; then
      slug="$(tr -c 'a-z0-9\n' - <<<"$(tr 'A-Z' 'a-z' <<<"$name")")"
      channel="19:${slug%-}@thread.tacv2"
    fi
  else
    channel=""
  fi
  body="$(jq -cn --arg d "$(model "$default" || true)" --arg c "$channel" --argjson s "$settings" \
    '(if (($s.settings.defaultModels // []) | length) == 0 and $d != "" then {defaultModels: [$d]} else {} end) +
     (if $c != "" then {channel: $c} else {} end)')"
  if [ "$body" = '{}' ]; then
    echo "Team $name: unchanged"
    return 0
  fi
  api -X PUT "$app/teams/$id" -d "$body" -o /dev/null && echo "Team $name: set up"
}

# own <team name> <model name> [--quiet] [<team name>=<entity,…> …]: the team owns the model and switches its
# notifications on (--quiet: off, for a model that would only post noise);
# the other teams get Assigned subscriptions for their entities. Skipped when the model has an owner already, unless --reset.
own() {
  local owner="$1" mname="$2" mid oid current subs='{}' spec tname ents tid on=true
  shift 2
  if [ "${1:-}" = --quiet ]; then
    on=false
    shift
  fi
  mid="$(model "$mname")"
  [ -n "$mid" ] || return 0
  wait_holding
  oid="$(team_id "$owner")"
  current="$(api "$app/model?id=$(uri "$mid")" | jq -r '.owner // ""')"
  if [ -n "$current" ] && [ -z "$reset" ]; then
    return 0
  fi
  for spec in "$@"; do
    tname="${spec%%=*}" ents="${spec#*=}" tid="$(team_id "$tname")"
    subs="$(jq -c --arg t "$tid" --arg e "$ents" '. + {($t): {kind: "assigned", entities: ($e | split(","))}}' <<<"$subs")"
  done
  api -X POST "$app/model/owner?id=$(uri "$mid")" -d "$(jq -cn --arg t "$oid" '{action: "set", team: $t}')" -o /dev/null
  jq -cn --argjson on "$on" '{notifications: $on}' | api -X PUT "$app/model?id=$(uri "$mid")" --data @- -o /dev/null
  # The subscriptions are saved a team at a time: the rows that should not be there go, the others are set
  for tid in $(api "$app/model?id=$(uri "$mid")" | jq -r --argjson want "$subs" '.subscriptions // {} | keys[] | select($want[.] == null)'); do
    jq -cn --arg t "$tid" '{subscription: {team: $t, value: null}}' | api -X PUT "$app/model?id=$(uri "$mid")" --data @- -o /dev/null
  done
  for tid in $(jq -r 'keys[]' <<<"$subs"); do
    jq -cn --arg t "$tid" --argjson r "$subs" '{subscription: {team: $t, value: $r[$t]}}' |
      api -X PUT "$app/model?id=$(uri "$mid")" --data @- -o /dev/null
  done
  echo "Model $mname: owned by $owner, $(jq 'length' <<<"$subs") subscribed team(s), notifications $([ "$on" = true ] && echo on || echo off)"
}

team "Application team" example-shop
team "Platform team" -
team "Payments team" example-shop-payments

infra="storage,queue,cache"
own "Application team" example-shop "Platform team=$infra"
own "Application team" online-shop "Platform team=$infra"
own "Payments team" example-shop-payments

# follow <team name> <model name>: the team follows the model (kind following, everything) and gets read-only copies
# of its cards in its own channel. Run after own, which replaces a model's subscriptions on --reset.
follow() {
  local tid mid
  tid="$(team_id "$1")" mid="$(model "$2")"
  [ -n "$tid" ] && [ -n "$mid" ] || return 0
  wait_holding
  jq -cn --arg m "$mid" '{modelId: $m, subscription: {all: true, filter: "all"}}' |
    api -X PUT "$app/teams/$tid/follow" --data @- -o /dev/null && echo "Model $2: followed by $1"
}

team "Customers team" -
follow "Customers team" example-shop
follow "Customers team" online-shop
