#!/usr/bin/env bash
# Start (or restart) local Grafana, signed in to Azure through the current `az login` session (msimock.sh).
set -euo pipefail
cd "$(dirname "$0")/../.."
# shellcheck source=../lib.sh
. ./scripts/lib.sh
project=${COMPOSE_PROJECT_NAME:-grafana-health-models}
# Grafana's secret_key when none is set: the value it uses then, which encrypts the secrets of every database that was
# made without one
GRAFANA_DEFAULT_SECRET_KEY=SW2YcwTIb9zpOOhoPsMm
# Two keys, kept in .env. GRAFANA_STATE_ENCRYPTION_KEY encrypts the teams' Workflow links in the plugin's state: a new
# random one when missing. GF_SECURITY_SECRET_KEY is Grafana's own secret_key, which encrypts the secrets in its
# database: a new random one only for a new database. A database that exists (its volume) was made with Grafana's
# default key, and a different key would make its stored secrets unreadable, so it gets the default written down.
add_key() { # name value comment
  if grep -q "^$1=." .env 2>/dev/null; then return; fi
  if [ -f .env ]; then
    sed -i.bak "/^$1=\$/d" .env && rm -f .env.bak
    # A last line without its newline would swallow the key
    [ -z "$(tail -c1 .env)" ] || echo >>.env
  else
    (umask 077 && : >.env)
  fi
  [ -z "$3" ] || echo "# $3" >>.env
  echo "$1=$2" >>.env
  echo "Wrote $1 to .env (keep it with the state's backups)"
}
add_key GRAFANA_STATE_ENCRYPTION_KEY "$(openssl rand -base64 32)" ""
if docker volume inspect "${project}_grafana-data" >/dev/null 2>&1; then
  add_key GF_SECURITY_SECRET_KEY "$GRAFANA_DEFAULT_SECRET_KEY" "Grafana's default secret_key: the existing database was made with it. Do not change it."
else
  add_key GF_SECURITY_SECRET_KEY "$(openssl rand -base64 32)" ""
fi
# Local, customer-specific settings (gitignored); see .env.example
load_env
PLUGIN=plugin
if [ ! -f "$PLUGIN/dist/module.js" ] || ! ls "$PLUGIN"/dist/gpx_app_* "$PLUGIN"/dist/datasource/gpx_* >/dev/null 2>&1; then
  (cd "$PLUGIN" && npm ci && npm run build && mage -v)
fi
# The managed identity endpoint backed by az login (the datasource's authType msi); one instance
./scripts/dev/msimock.sh start
# The main checkout's volumes are external (docker-compose.yml): created here once, never deleted by compose
for v in grafana-data prometheus-data; do
  docker volume inspect "${project}_$v" >/dev/null 2>&1 || docker volume create "${project}_$v" >/dev/null
done
# Back up Grafana's database and the plugin's own database (healthmodels.db) before each start (Grafana stopped, so the copy is
# consistent; the plugin's is in WAL mode, so its -wal and -shm files are copied with it), keeping the last 10: .data/backup/<time>/ (gitignored). Restore: copy them back into the volume.
docker compose stop grafana >/dev/null 2>&1 || true
backup=".data/backup/$(date +%Y%m%d-%H%M%S)"
# Only the owner reads them: the databases hold secrets
(umask 077 && mkdir -p "$backup")
chmod 700 .data/backup
docker run --rm -v "${project}_grafana-data:/data:ro" -v "$PWD/$backup:/backup" alpine:3.20 \
  sh -c '[ -f /data/grafana.db ] && cp /data/grafana.db /backup/; for f in healthmodels.db healthmodels.db-wal healthmodels.db-shm; do [ -f /data/$f ] && cp /data/$f /backup/; done; true'
ls -1d .data/backup/*/ 2>/dev/null | sort -r | tail -n +11 | xargs rm -rf 2>/dev/null || true
echo "Backup: $backup ($(du -sh "$backup" | cut -f1))"
docker compose up -d --build --force-recreate --remove-orphans
# The test model's teams and owners (the Application, Platform and Payments teams), once Grafana answers
./scripts/dev/teams.sh "http://localhost:${GRAFANA_PORT:-3000}"
echo "Grafana: http://localhost:3000/d/azxmod-healthmodels-model"
