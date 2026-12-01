#!/usr/bin/env bash
# Carries the operations of one Grafana over to another, through the plugin's own save resources (no file is copied):
# the teams' settings (channel, contact point, default model), the models' owners, settings and subscriptions
# (Act and Follow), the resource type catalog changes and the names of tenants. Records (cards, mutes, maintenance windows) are not
# carried. Safe to run again: every step sets a value.
#
#   state-copy.sh --from <url|file.json> --to <url> [--from-auth user:pass] [--to-auth user:pass] [--from-teams <url>] [-n]
#
#   --from   a Grafana's URL (GET operations), or a file holding that answer (saved from the old layout before an
#            upgrade: curl -u admin:admin <url>/api/plugins/azxmod-healthmodels-app/resources/operations)
#   --to     the Grafana to fill; it needs the plugin of the new layout, and its Grafana teams (teams.sh)
#   --*-auth basic auth of a Grafana Admin (default admin:admin)
#   --from-teams  with a file as the source: the Grafana whose teams the file's team IDs are from, to map them by name
#            (without it the IDs are taken as they are: the same Grafana before and after an upgrade)
#   -n       say what would be sent, send nothing
#
# Teams are matched by name, so the target's teams are the source's namesakes (scripts/dev/teams.sh makes the test
# model's). A team without a namesake is skipped with its models' rows and listed at the end.
#
# A team's Workflow link is a secret that the plugin never returns and that is sealed with the state encryption key of
# the Grafana that holds it; it is not carried. The teams that have one are listed at the end: enter the link again on
# the team settings.
set -euo pipefail

FROM="" TO="" FROM_AUTH="admin:admin" TO_AUTH="admin:admin" FROM_TEAMS="" DRY=0
while [ $# -gt 0 ]; do
  case "$1" in
  --from) FROM="$2"; shift 2 ;;
  --to) TO="$2"; shift 2 ;;
  --from-auth) FROM_AUTH="$2"; shift 2 ;;
  --to-auth) TO_AUTH="$2"; shift 2 ;;
  --from-teams) FROM_TEAMS="$2"; shift 2 ;;
  -n) DRY=1; shift ;;
  *) sed -n '2,22p' "$0" | sed 's/^# \{0,1\}//'; exit 1 ;;
  esac
done
[ -n "$FROM" ] && [ -n "$TO" ] || { sed -n '2,22p' "$0" | sed 's/^# \{0,1\}//'; exit 1; }
command -v jq >/dev/null || { echo "jq is needed" >&2; exit 1; }

APP=/api/plugins/azxmod-healthmodels-app/resources

case "$FROM" in
http*) ops="$(curl -fsS -u "$FROM_AUTH" "$FROM$APP/operations")" ;;
*) ops="$(cat "$FROM")" ;;
esac
ops="$(jq '.operations // .' <<<"$ops")"

teams_of() { curl -fsS -u "$2" "$1/api/teams/search?perpage=1000" | jq -c '[.teams[] | {id: (.id | tostring), name}]'; }

target_teams="$(teams_of "$TO" "$TO_AUTH")"
case "$FROM" in
http*) source_teams="$(teams_of "$FROM" "$FROM_AUTH")" ;;
*) if [ -n "$FROM_TEAMS" ]; then source_teams="$(teams_of "$FROM_TEAMS" "$FROM_AUTH")"; else source_teams=""; fi ;;
esac

# The source team ID -> the target team ID of the same name (null: none), for every team the operations name
map="$(jq -n --argjson ops "$ops" --argjson target "$target_teams" --argjson source "${source_teams:-null}" '
  ($target | map({key: .name, value: .id}) | from_entries) as $byname |
  ($source // ($target | map({id, name}))) as $names |
  ($ops.teams // {} | keys) + ($ops.models // {} | [.[] | .owner, (.subscriptions // {} | keys[])] | map(select(. != null and . != ""))) | unique |
  map(. as $id | {key: $id, value: (if $source == null then (if ($target | map(.id) | index($id)) then $id else null end)
                                     else ($names | map(select(.id == $id)) | .[0].name | if . == null then null else $byname[.] end) end)}) |
  from_entries')"

fail=0
skipped=0
# send <method> <path> <json body>: one save through the plugin's resources
send() {
  local method="$1" path="$2" body="$3" out code
  if [ "$DRY" = 1 ]; then
    echo "  would $method $path $body"
    return 0
  fi
  out="$(mktemp)"
  code="$(curl -sS -o "$out" -w '%{http_code}' -u "$TO_AUTH" -X "$method" -H 'Content-Type: application/json' \
    --data "$body" "$TO$APP/$path" || echo 000)"
  case "$code" in
  2*) echo "  ok $method $path" ;;
  423) echo "  skipped (the settings file manages it) $method $path"; skipped=$((skipped + 1)) ;;
  *) echo "  FAILED ($code) $method $path: $(jq -r '.message // .' "$out" 2>/dev/null | head -c 200)"; fail=$((fail + 1)) ;;
  esac
  rm -f "$out"
}

echo "Teams"
while IFS=$'\t' read -r id body; do
  [ -n "$id" ] && send PUT "teams/$id" "$body"
done < <(jq -r --argjson map "$map" '
  .teams // {} | to_entries[] | select($map[.key] != null) |
  [$map[.key], (.value | {channel, contactPoint, defaultModels} | with_entries(select(.value != null)) | tojson)] | @tsv' <<<"$ops")

linkonly="$(jq -c '[.teams // {} | to_entries[] | select(.value.workflowSet == true and ((.value.channel // "") == "") and ((.value.contactPoint // "") == "")) | .key]' <<<"$ops")"
echo "Models"
while IFS=$'\t' read -r key method path body; do
  [ -n "$key" ] || continue
  send "$method" "$path?id=$(jq -rn --arg k "$key" '$k | @uri')" "$body"
done < <(jq -r --argjson map "$map" --argjson linkonly "$linkonly" '
  .models // {} | to_entries[] | .key as $k | .value as $m |
  ( if ($m.owner // "") != "" and $map[$m.owner] != null
    then [$k, "POST", "model/owner", ({action: "set", team: $map[$m.owner]} | tojson)] | @tsv else empty end ),
  ( ({alertsSource: $m.alertsSource, notifications: $m.notifications}
      | with_entries(select(.value != null))) as $s |
    if $s != {} then [$k, "PUT", "model", ($s | tojson)] | @tsv else empty end ),
  ( ($m.subscriptions // {}) | to_entries[] | .key as $t | select($map[$t] != null and ($linkonly | index($t)) == null) |
    [$k, "PUT", "model", ({subscription: {team: $map[.key], value: (.value | del(.at) | with_entries(select(.value != null))), expect: null}} | tojson)] | @tsv )
' <<<"$ops")

echo "Resource types"
while IFS=$'\t' read -r name body; do
  [ -n "$name" ] && send PUT "resource-types/$name" "$body"
done < <(jq -r '.catalogs // {} | to_entries[] | select((.value.types // []) | length > 0) | [.key, ({types: .value.types} | tojson)] | @tsv' <<<"$ops")

echo "Tenant names"
while IFS=$'\t' read -r key body; do
  [ -n "$key" ] && send PUT "tenants?key=$key" "$body"
done < <(jq -r '.tenants // {} | to_entries[] | select((.value.name // "") != "") | [(.key | @uri), ({name: .value.name} | tojson)] | @tsv' <<<"$ops")

skipped="$(jq -r --argjson map "$map" 'to_entries[] | select(.value == null) | .key' <<<"$map" | tr '\n' ' ')"
[ -z "$skipped" ] || echo "Skipped (no team of that ID or name in the target): $skipped"
links="$(jq -r --argjson map "$map" '.teams // {} | to_entries[] | select(.value.workflowSet == true) | .key' <<<"$ops" | tr '\n' ' ')"
[ -z "$links" ] || echo "Workflow links not carried (enter them again in the team's settings, then subscribe the teams that have only a link), teams (source IDs): $links"
[ "$skipped" = 0 ] || echo "$skipped step(s) skipped: the settings file of the target manages them"
[ "$fail" = 0 ] || { echo "$fail step(s) failed"; exit 1; }
