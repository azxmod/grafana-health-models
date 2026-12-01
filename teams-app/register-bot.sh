#!/usr/bin/env bash
# Registers the Teams bot: an Entra app registration with a client secret, the secret stored where Grafana reads it.
#   teams-app/register-bot.sh [--name "AzX Health Models"] [--multi-tenant] [--new-secret]
#                             (--vault <key vault name> | --env <path to .env>)
# Needs `az login` in the tenant that owns the bot, with the right to create app registrations (Application
# Developer) and, for --vault, Key Vault Secrets Officer on the vault.
# An app registration of that name is reused. It gets a secret only when it is new or with --new-secret
# (--env writes the app and tenant IDs either way).
# The secret goes straight into the vault as `teams-bot-app-secret` (through stdin), or into the .env file as
# GRAFANA_TEAMS_BOT_APP_SECRET (mode 600), and is never printed. The output is the app ID and the tenant ID.
set -euo pipefail

name="AzX Health Models"
audience=AzureADMyOrg
new_secret=0
vault=""
envfile=""
usage() { sed -n '2,10p' "$0" | sed 's/^# \{0,1\}//'; }
while [ $# -gt 0 ]; do
  case "$1" in
    --name) name=${2:?--name needs a text}; shift 2 ;;
    --multi-tenant) audience=AzureADMultipleOrgs; shift ;;
    --new-secret) new_secret=1; shift ;;
    --vault) vault=${2:?--vault needs a Key Vault name}; shift 2 ;;
    --env) envfile=${2:?--env needs a file}; shift 2 ;;
    -h|--help) usage; exit 0 ;;
    *) echo "unknown option $1 (-h lists them)" >&2; exit 1 ;;
  esac
done
if { [ -n "$vault" ] && [ -n "$envfile" ]; } || { [ -z "$vault" ] && [ -z "$envfile" ]; }; then
  echo "give exactly one of --vault and --env (-h lists the options)" >&2
  exit 1
fi

tenant=$(az account show --query tenantId -o tsv)

# 1. The app registration: the one of that name, else a new one (and its service principal, which sign-in needs)
app=$(az ad app list --display-name "$name" -o json | jq -r --arg n "$name" '[.[] | select(.displayName == $n) | .appId][0] // empty')
if [ -z "$app" ]; then
  app=$(az ad app create --display-name "$name" --sign-in-audience "$audience" --query appId -o tsv)
  new_secret=1
  echo "created the app registration \"$name\"" >&2
else
  echo "reusing the app registration \"$name\"" >&2
fi
if [ -z "$(az ad sp list --filter "appId eq '$app'" --query '[0].id' -o tsv)" ]; then
  az ad sp create --id "$app" -o none
fi

# 2. The client secret: made here, held in a variable and handed over through stdin
set_env() { # replaces the KEY= line of the file, or adds it (the file is mode 600)
  local tmp
  umask 077
  tmp=$(mktemp)
  { grep -v "^$1=" "$envfile" 2>/dev/null || true; } >"$tmp"
  printf '%s=%s\n' "$1" "$2" >>"$tmp"
  mv "$tmp" "$envfile"
}
if [ -n "$envfile" ]; then
  set_env GRAFANA_TEAMS_BOT_APP_ID "$app"
  set_env GRAFANA_TEAMS_BOT_TENANT_ID "$tenant"
fi
if [ "$new_secret" = 1 ]; then
  secret=$(az ad app credential reset --id "$app" --append --display-name "azx-health-models" --years 2 \
    --query password -o tsv)
  if [ -n "$vault" ]; then
    printf '%s' "$secret" | az keyvault secret set --vault-name "$vault" --name teams-bot-app-secret \
      --file /dev/stdin --encoding utf-8 -o none
    echo "secret stored in the vault $vault as teams-bot-app-secret" >&2
  else
    set_env GRAFANA_TEAMS_BOT_APP_SECRET "$secret"
    echo "secret written to $envfile" >&2
  fi
  unset secret
else
  echo "kept the existing secret (--new-secret makes another)" >&2
fi

echo "app ID:    $app"
echo "tenant ID: $tenant"
