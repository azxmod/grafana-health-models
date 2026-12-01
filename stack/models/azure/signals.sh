#!/usr/bin/env bash
# Changes the test model's signals (after terraform apply here; uses the az CLI login).
#   ./signals.sh healthy [--minutes 1440]                 report every external signal Healthy
#   ./signals.sh report <entity> Healthy|Degraded|Unhealthy [--minutes 60]
#                                                         one external signal (web, orders-api, queue, cache;
#                                                         gateway, fraud: in the nested Payments model, below its
#                                                         commitment Card payments, which Checkout depends on)
#   ./signals.sh storage-requests [N]                     N reads of a missing blob (default 30): raises the Storage
#                                                         account's Transactions metric and failed-reads log signal
#                                                         (5-minute windows; logs arrive after ~5 min)
#   ./signals.sh show                                     entities and their states
# Health reports expire after --minutes, then the signal is Unknown. The Catalog API's Prometheus signal is changed
# with terraform apply -var catalog_latency_ms=3000.
set -euo pipefail
cd "$(dirname "$0")"
api=2026-11-01

# 1. The external signals: signal, unit, operator, degraded and unhealthy thresholds, the value reported per state
#    (Healthy Degraded Unhealthy), and whether it's in the nested Payments model (nested.tf)
external() {
  case "$1" in
    web)        echo "http-5xx-rate % GreaterThan 1 5 0.2 2.5 8 main" ;;
    orders-api) echo "p95-latency ms GreaterThan 500 2000 180 900 3000 main" ;;
    queue)      echo "backlog messages GreaterThan 500 2000 3 600 5000 main" ;;
    cache)      echo "hit-rate % LessThan 80 50 96 70 30 main" ;;
    gateway)    echo "error-rate % GreaterThan 1 5 0.1 2 12 nested" ;;
    fraud)      echo "p95-latency ms GreaterThan 800 3000 150 1200 6000 nested" ;;
    *) echo "unknown entity $1: web, orders-api, queue, cache, gateway, fraud" >&2; exit 1 ;;
  esac
}
entities="web orders-api queue cache gateway fraud"

# 2. The models' IDs and the storage account, from terraform output
output() {
  terraform output -raw "$1" 2>/dev/null || { echo "no terraform output $1: run terraform apply in stack/models/azure/ first" >&2; exit 1; }
}

# 3. One health report on an entity's external signal (ingestHealthReport), valid for some minutes
report() { # entity state minutes
  read -r signal unit op degraded unhealthy healthy_v degraded_v unhealthy_v where <<<"$(external "$1")"
  case "$2" in
    Healthy) value=$healthy_v ;; Degraded) value=$degraded_v ;; Unhealthy) value=$unhealthy_v ;;
    *) echo "state: Healthy, Degraded or Unhealthy" >&2; exit 1 ;;
  esac
  model=$(output model_id)
  [ "$where" = nested ] && model=$(output nested_model_id)
  az rest --method post --url "https://management.azure.com$model/entities/$1/ingestHealthReport?api-version=$api" \
    --body "{\"signalName\":\"$signal\",\"healthState\":\"$2\",\"value\":$value,\"expiresInMinutes\":$3,
      \"evaluationRules\":{\"degradedRule\":{\"operator\":\"$op\",\"threshold\":$degraded},
      \"unhealthyRule\":{\"operator\":\"$op\",\"threshold\":$unhealthy}},
      \"additionalContext\":\"Test report: $value $unit\"}" >/dev/null
  echo "$1: $signal $2 ($value $unit) for $3 min"
}

# --minutes N anywhere after the command, else the default
minutes() { # default args...
  local d=$1; shift
  while [ $# -gt 0 ]; do [ "$1" = --minutes ] && { echo "$2"; return; }; shift; done
  echo "$d"
}

cmd=${1:-}
shift || true
case "$cmd" in
  healthy)
    for e in $entities; do report "$e" Healthy "$(minutes 1440 "$@")"; done
    ;;
  report)
    [ $# -ge 2 ] || { echo "usage: $0 report <entity> Healthy|Degraded|Unhealthy [--minutes 60]" >&2; exit 1; }
    report "$1" "$2" "$(minutes 60 "$@")"
    ;;
  storage-requests)
    # Reads of a missing blob with the storage token: 404 is expected; 403 means the reader role isn't active yet
    n=${1:-30}
    url="https://$(output storage_account_name).blob.core.windows.net/missing"
    tok=$(az account get-access-token --resource https://storage.azure.com --query accessToken -o tsv)
    for i in $(seq 1 "$n"); do
      curl -s -o /dev/null -w '%{http_code}\n' -H "Authorization: Bearer $tok" -H "x-ms-version: 2023-11-03" "$url/blob-$i"
    done | sort | uniq -c | sed 's/^ */responses: /'
    ;;
  show)
    for id in model_id nested_model_id; do
      m=$(output "$id")
      echo "${m##*/}"
      az rest --method get --url "https://management.azure.com$m/entities?api-version=$api" \
        --query 'value[].[name, properties.healthState, properties.displayName]' -o tsv |
        awk -F'\t' '{printf "  %-14s %-10s %s\n", $1, $2, $3}'
    done
    ;;
  *)
    sed -n '2,13p' "$0" | sed 's/^# \{0,1\}//'
    exit 1
    ;;
esac
