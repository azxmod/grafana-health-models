#!/usr/bin/env bash
# Checks the docs' style with Vale (https://vale.sh): the Microsoft style and our own rules (.vale.ini, .vale/styles/).
# check.sh runs it as its step `docs-style`. Errors fail; warnings and suggestions print.
#
#   ./scripts/dev/check-docs-style.sh [file.md ...]   default: every page the docs-style skill covers
#
# Vale runs in Docker (jdkato/vale); without Docker (the CI runners) it uses `vale` on the PATH, else the release
# binary of the same version, downloaded once into ~/.cache/azxmod-vale.
set -euo pipefail
cd "$(dirname "$0")/../.."
VERSION=3.12.0

if [ $# -gt 0 ]; then
  files=("$@")
else
  files=()
  while IFS= read -r f; do files+=("$f"); done < <(
    git ls-files --cached --others --exclude-standard -- README.md CONTRIBUTING.md 'docs/*.md' 'plugin/src/README.md' 'plugin/src/*/README.md' \
      'examples/*/README.md' teams-app/README.md slack-app/README.md |
      grep -v '^docs/contributing/design/' | grep -v '^docs/reference/custom-model-fields.md$'
  )
fi

if docker info >/dev/null 2>&1; then
  run() { docker run --rm -v "$PWD":/w -w /w "jdkato/vale:v$VERSION" "$@"; }
elif command -v vale >/dev/null 2>&1; then
  run() { vale "$@"; }
else
  cache=$HOME/.cache/azxmod-vale/$VERSION
  if [ ! -x "$cache/vale" ]; then
    os=$(uname -s) arch=$(uname -m)
    case "$os" in Linux) os=Linux ;; Darwin) os=macOS ;; *) echo "no Vale for $os" >&2; exit 1 ;; esac
    case "$arch" in x86_64 | amd64) arch=64-bit ;; aarch64 | arm64) arch=arm64 ;; esac
    mkdir -p "$cache"
    curl -fsSL "https://github.com/errata-ai/vale/releases/download/v$VERSION/vale_${VERSION}_${os}_${arch}.tar.gz" |
      tar -xz -C "$cache" vale
  fi
  run() { "$cache/vale" "$@"; }
fi

# The warnings, counted per page (VALE_WARNINGS=1 prints them all)
warnings=$(run --no-wrap --output=line --minAlertLevel=warning "${files[@]}" 2>/dev/null || true)
if [ -n "$warnings" ]; then
  if [ "${VALE_WARNINGS:-}" = 1 ]; then echo "$warnings"; fi
  echo "docs style warnings per page (VALE_WARNINGS=1 lists them):"
  cut -d: -f1 <<<"$warnings" | sort | uniq -c | sort -rn | sed 's/^/  /'
fi
# The errors fail
if ! run --no-wrap --output=line --minAlertLevel=error "${files[@]}"; then
  echo "docs style: fix the errors above (the rules: .vale/styles/AzX, the docs-style skill)" >&2
  exit 1
fi
echo "docs style: no errors"
