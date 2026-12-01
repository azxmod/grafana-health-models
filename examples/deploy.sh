#!/usr/bin/env bash
# Builds the plugin and the Grafana image, pushes it to the registry and deploys it with one of the examples.
#   examples/deploy.sh azure-container-apps             build and deploy the current commit (asks before applying)
#   examples/deploy.sh azure-app-service -auto-approve
# Run from anywhere; the maintainer's `make infra-deploy EXAMPLE=<example>` calls it.
set -euo pipefail
EXAMPLE=${1:?usage: examples/deploy.sh <example directory name> [terraform apply arguments]}
shift
HERE=$(cd "$(dirname "$0")" && pwd)
ROOT=$(cd "$HERE/.." && pwd)
cd "$HERE/$EXAMPLE"

# The value is the last line: Terraform prints its warnings (an undeclared variable in terraform.tfvars) before it
REGISTRY=$(echo var.registry_name | terraform console -no-color 2>/dev/null | tail -n 1 | tr -d '"')
if ! [[ "$REGISTRY" =~ ^[A-Za-z0-9]+$ ]]; then
  echo "registry_name in $EXAMPLE/terraform.tfvars isn't a registry name (letters and digits): $REGISTRY" >&2
  exit 1
fi
TAG=$(git -C "$ROOT" rev-parse --short HEAD)$(git -C "$ROOT" diff --quiet HEAD -- plugin || echo "-dirty-$(date +%s)")

# npm ci only when package-lock.json changed since the last install here (a clean install takes most of a build)
(
  cd "$ROOT/plugin"
  lock=$(shasum package-lock.json | cut -d" " -f1)
  if [ "$(cat node_modules/.azx-lock 2>/dev/null)" != "$lock" ]; then
    npm ci && echo "$lock" >node_modules/.azx-lock
  fi
  npm run build && mage -v build:linux
)
LOGIN_SERVER=$(az acr show -n "$REGISTRY" --query loginServer -o tsv)
az acr login -n "$REGISTRY"
docker buildx build --platform linux/amd64 -f "$HERE/image/Dockerfile" \
  -t "$LOGIN_SERVER/grafana-health-models/grafana:$TAG" --push "$ROOT"

# Every later terraform apply keeps this image
echo "image_tag = \"$TAG\"" > image.auto.tfvars
terraform apply "$@"
echo "Grafana: $(terraform output -raw url)  (admin password: terraform output -raw admin_password)"
