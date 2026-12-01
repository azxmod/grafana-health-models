# Helpers the scripts share. Source it from the repo root (after the script's `cd`): `. ./scripts/lib.sh`.
# It sets no options and prints nothing on its own; each function says what it reads and what it prints.

# load_env [file]: exports every variable of the file (default .env), when there is one.
load_env() {
  local file="${1:-.env}"
  if [ -f "$file" ]; then
    set -a
    # shellcheck disable=SC1090
    . "$file"
    set +a
  fi
}

# env_value KEY [file]: the last value of KEY in the file (default .env) without sourcing it; nothing when absent.
env_value() {
  sed -n "s/^$1=//p" "${2:-.env}" 2>/dev/null | tail -1 || true
}

# slug [dir]: the directory's name (default the current one) as a compose project and container suffix: letters and
# digits, anything else a dash, lower case.
slug() {
  basename "${1:-$PWD}" | tr -c 'a-zA-Z0-9\n' '-' | tr 'A-Z' 'a-z'
}

# free_port START [TAKEN]: the first port from START that nothing listens on and that is not a line of TAKEN
# (a list of ports, one per line, e.g. the ports other worktrees' .env files name).
free_port() {
  local port="$1" taken="${2:-}"
  while echo "$taken" | grep -qx "$port" || lsof -iTCP:"$port" -sTCP:LISTEN >/dev/null 2>&1; do
    port=$((port + 1))
  done
  echo "$port"
}

# wait_up URL [TRIES] [PAUSE]: polls Grafana's /api/health until it answers (default 60 tries, 2 s apart); returns 1,
# silently, when it never does: the caller says what to look at.
wait_up() {
  local url="$1" tries="${2:-60}" pause="${3:-2}" _
  for _ in $(seq 1 "$tries"); do
    curl -fs -o /dev/null "$url/api/health" && return 0
    sleep "$pause"
  done
  return 1
}

# wake_app URL: one request to the app, which installs its dashboards on its first call (normally a page load); never
# fails.
wake_app() {
  curl -fs -u "${GRAFANA_AUTH:-admin:admin}" -o /dev/null "$1/api/plugins/azxmod-healthmodels-app/resources/dashboards" || true
}

# list_models URL: the models the datasource lists, a line each: name, a tab, ID (the IDs for /api/ds/query; never into
# the repo). Uses GRAFANA_AUTH (default admin:admin) and tries again while the app starts; fails when Grafana does.
list_models() {
  curl -fs --retry 4 --retry-all-errors --retry-delay 2 -u "${GRAFANA_AUTH:-admin:admin}" -H 'Content-Type: application/json' "$1/api/ds/query" \
    -d '{"queries":[{"refId":"A","datasource":{"uid":"azxmod-healthmodels-datasource"},"queryType":"modelList"}],"from":"now-1h","to":"now"}' |
    jq -r '.results.A.frames[0] | ([.schema.fields[].name] | index("name")) as $n | ([.schema.fields[].name] | index("value")) as $i | .data.values as $v | range(0; $v[$n] | length) | "\($v[$n][.])\t\($v[$i][.])"'
}
