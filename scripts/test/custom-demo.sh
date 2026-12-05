#!/usr/bin/env bash
# Changes the custom example model's data: the simulated web shop's metrics (stack/models/demo/generator.py), scraped by
# the compose file's Prometheus every 15 s, so a change shows in the signals' queries within ~30 s.
#
#   ./scripts/test/custom-demo.sh show                          every service's knobs (state, errors %, p95 ms, requests/s)
#   ./scripts/test/custom-demo.sh set <service> healthy|degraded|unhealthy [--minutes N]
#   ./scripts/test/custom-demo.sh set <service> errors=5 latency=900 rate=20 [--minutes N]
#                                                          knobs manually (errors in %, latency the p95 in ms)
#   ./scripts/test/custom-demo.sh reset                         every service healthy
#   ./scripts/test/custom-demo.sh values                        each service's error rate and p95 as Prometheus sees them
#
# Services (also the nested demo set's, see stack/models/custom/nested/): checkout, search, reporting (the user flows), web, orders-api, catalog-api, queue (also its backlog),
# storage, cache (also its hit ratio), payment-gateway, fraud-check. --minutes makes the service healthy again after
# N minutes. The ports come from .env (a second Grafana's own), else 9188 and 9090.
set -euo pipefail
cd "$(dirname "$0")/../.."
# shellcheck source=../lib.sh
. ./scripts/lib.sh
DEMO="http://localhost:$(env_value CUSTOM_DEMO_PORT | grep . || echo 9188)"
PROM="http://localhost:$(env_value PROMETHEUS_PORT | grep . || echo 9090)"

usage() {
  sed -n '2,14p' "$0" | sed 's/^# \{0,1\}//'
  exit 1
}

promql() {
  curl -fsS "$PROM/api/v1/query" --data-urlencode "query=$1" |
    python3 -c 'import json,sys
for r in sorted(json.load(sys.stdin)["data"]["result"], key=lambda r: str(r["metric"])):
    m = r["metric"]
    print("  %-16s %8.1f" % (m.get("service") or m.get("queue", ""), float(r["value"][1])))'
}

case "${1:-}" in
show)
  curl -fsS "$DEMO/services"
  ;;
reset)
  curl -fsS -X POST "$DEMO/reset"
  ;;
set)
  [ $# -ge 3 ] || usage
  service="$2"
  shift 2
  params=()
  while [ $# -gt 0 ]; do
    case "$1" in
    --minutes)
      params+=("minutes=${2:?--minutes needs a number}")
      shift
      ;;
    healthy | degraded | unhealthy) params+=("state=$1") ;;
    errors=* | latency=* | rate=*) params+=("$1") ;;
    *) usage ;;
    esac
    shift
  done
  query="$(
    IFS='&'
    echo "${params[*]}"
  )"
  curl -sS -X POST "$DEMO/services/$service?$query"
  ;;
values)
  echo "Error rate (%, 1 min):"
  promql 'sum by (service) (rate(shop_requests_total{code="500"}[1m])) / sum by (service) (rate(shop_requests_total[1m])) * 100'
  echo "p95 latency (ms, 1 min):"
  promql 'histogram_quantile(0.95, sum by (service, le) (rate(shop_request_duration_seconds_bucket[1m]))) * 1000'
  echo "Queue backlog, cache hit ratio (%):"
  promql 'shop_queue_messages or shop_cache_hit_ratio'
  ;;
*)
  usage
  ;;
esac
