#!/usr/bin/env bash
# Everything a change must pass before it's committed or merged: the plugin's checks and tests, dashboards generated
# from plugin/dashboards/main.go, and the custom models' schema and field reference.
#
#   ./scripts/dev/check.sh                   every step
#   ./scripts/dev/check.sh --changed [base]  only the steps for what changed since base (default main: commits, working
#                                            graph, new files). Before a merge: the full run.
#   ./scripts/dev/check.sh --changed-jobs <base|all>
#                                            prints which CI jobs the diff base...HEAD needs, as `job=true|false` lines
#                                            (all: every job; the first job of ci.yml writes them to its outputs)
#   ./scripts/dev/check.sh --only a,b        only the named steps (CI runs each job's steps this way): typecheck, lint,
#                                            prettier, jest, go-vet, go-test, backend-build, custom-demo, dashboards, schema, links,
#                                            docs-style.
set -uo pipefail
cd "$(dirname "$0")/../.."
CHANGED=0
ONLY=""
JOBS=""
while [ $# -gt 0 ]; do
  case "$1" in
    --changed) CHANGED=1 ;;
    --changed-jobs) JOBS=1; CHANGED=1 ;;
    --only) shift; ONLY=",${1:-}," ;;
    *) break ;;
  esac
  shift
done
BASE="${1:-main}"
failed=()
changes=""
if [ $CHANGED = 1 ] && [ "$BASE" != all ]; then
  changes="$({ git diff --name-only "$(git merge-base "$BASE" HEAD)"; git ls-files --others --exclude-standard; } | sort -u)"
fi

# wants <regex>: whether a step is due (always in a full run)
wants() { [ $CHANGED = 0 ] || grep -qE "$1" <<<"$changes"; }
FRONT='^plugin/(src|tests)/|^plugin/(package(-lock)?\.json|tsconfig\.json|jest\.config|\.eslintrc|eslint\.config|\.prettierrc)'
GO='^plugin/(pkg/|tools/|go\.(mod|sum)$)'
SCHEMA='^plugin/pkg/(sources/custom|healthmodels|engine/settingsfile|features/settingsapi)/|^plugin/package(-lock)?\.json$|^plugin/src/panel/iconPaths\.gen\.ts$|^plugin/schemas/|^docs/reference/custom-model-fields\.md$'

# The CI jobs a diff needs (ci.yml's job names): one rule per kind of path; a path no rule knows runs everything.
# Playwright needs the frontend and the backend build, so its rules turn those on too.
if [ -n "$JOBS" ]; then
  need_frontend=false need_backend=false need_build=false need_generated=false need_custom_demo=false need_e2e=false
  on() { for j in "$@"; do printf -v "need_$j" true; done; }
  all() { on frontend backend build generated custom_demo e2e; }
  if [ "$BASE" = all ]; then all; fi
  while IFS= read -r f; do
    [ -n "$f" ] || continue
    case "$f" in
      stack/models/demo/*) on custom_demo ;;
      docs/reference/custom-model-fields.md) on generated ;;
      docs/* | *.md | .vale.ini | .vale/*) on generated ;;
      LICENSE* | .gitignore | examples/* | stack/models/azure/* | teams-app/*) ;;
      plugin/pkg/* | plugin/go.mod | plugin/go.sum | plugin/Magefile.go) on backend build e2e generated ;;
      plugin/tools/* | plugin/e2e/*) on backend ;;
      plugin/src/panel/iconPaths.gen.ts) on frontend e2e generated ;;
      plugin/src/* | plugin/tests/* | plugin/package.json | plugin/package-lock.json | plugin/playwright.config.ts | plugin/tsconfig.json | plugin/jest.config.js | plugin/eslint.config.* | plugin/.eslintrc* | plugin/.prettierrc*) on frontend e2e ;;
      plugin/dashboards/* | plugin/schemas/* | stack/models/custom/*) on generated backend build e2e ;;
      *) all ;;
    esac
  done <<<"$changes"
  [ "$need_e2e" = true ] && on frontend build
  for j in frontend backend build generated custom_demo e2e; do n="need_$j"; echo "$j=${!n}"; done
  exit 0
fi

step() {
  local name="$1" re="$2"
  shift 2
  if [ -n "$ONLY" ] && [[ "$ONLY" != *",${name// /-},"* ]]; then return; fi
  if ! wants "$re"; then
    echo "── $name (unchanged, skipped)"
    return
  fi
  echo "── $name"
  if ! "$@"; then failed+=("$name"); fi
}

if [ -z "${GITHUB_ACTIONS:-}" ] && [ ! -d plugin/node_modules ]; then
  echo "plugin/node_modules is missing: npm ci in plugin/" >&2
  exit 1
fi
step typecheck "$FRONT" npm --prefix plugin run -s typecheck
step lint "$FRONT" npm --prefix plugin run -s lint -- --quiet
step prettier "$FRONT" bash -c 'cd plugin && npx prettier --check src tests >/dev/null || npx prettier --check src tests'
step jest "$FRONT" bash -c 'cd plugin && npx jest --ci --silent'
step "go vet" "$GO|^plugin/e2e/" bash -c 'cd plugin && go vet ./pkg/... ./tools/... && go vet -tags e2e ./e2e/...'
step "go test" "$GO" bash -c 'cd plugin && go test ./pkg/... ./tools/... && go test -count=1 ./pkg/layering'
# Both backends for linux (the CI runners' platform), into plugin/dist: what Playwright runs against. Only on request
# (--only), so a local run does not overwrite the backends built for Docker.
[[ "$ONLY" == *",backend-build,"* ]] && step "backend build" "$GO" bash -c 'cd plugin && go run github.com/magefile/mage -v build:linux'
step "custom demo" "^stack/models/demo/" python3 -B -m unittest discover -s stack/models/demo
# Generated dashboards match their source
step dashboards "^plugin/dashboards/|^plugin/pkg/features/install/dashboards/" bash -c 'tmp=$(mktemp -d); cp -R plugin/pkg/features/install/dashboards "$tmp/"; go -C plugin/dashboards run . >/dev/null || exit 1; diff -r -q -x "*.go" "$tmp/dashboards" plugin/pkg/features/install/dashboards && rm -rf "$tmp" || { echo "the dashboards were out of date (now regenerated from plugin/dashboards/main.go)"; rm -rf "$tmp"; exit 1; }'
# The custom model files' JSON Schema and its field reference are generated from the parser's types and the API spec
step schema "$SCHEMA" bash -c 'files="plugin/src/panel/iconPaths.gen.ts plugin/pkg/engine/healthmodels/resourcetypes/icons.gen.go plugin/pkg/engine/healthmodels/resourcetypes/iconpaths.gen.go plugin/schemas/healthmodel-v1.json plugin/schemas/resourcetypes-v1.json plugin/schemas/settings-v1.json plugin/schemas/settings-api-v1.json plugin/schemas/custom-models-api-v1.json docs/reference/custom-model-fields.md"; tmp=$(mktemp -d); for f in $files; do cp "$f" "$tmp/$(basename "$f")"; done; (cd plugin && go run ./pkg/engine/healthmodels/resourcetypes/cmd/icons && go run ./pkg/engine/sources/custom/cmd/schema -doc ../docs/reference/custom-model-fields.md && go run ./pkg/engine/healthmodels/resourcetypes/cmd/schema && go run ./pkg/engine/settingsfile/cmd/schema && go run ./pkg/engine/settingsfile/cmd/openapi) || exit 1; ok=0; for f in $files; do diff -q "$tmp/$(basename "$f")" "$f" >/dev/null || { echo "$f was out of date (now regenerated)"; ok=1; }; done; rm -rf "$tmp"; exit $ok'
# Every relative link and anchor in the docs resolves, and every absolute link into this repository
step links '\.md$|^plugin/src/|^plugin/pkg/' ./scripts/dev/check-links.sh
# The docs' style: Vale with the Microsoft style and our rules (errors fail, warnings print)
step docs-style '\.md$|^\.vale' ./scripts/dev/check-docs-style.sh

if [ ${#failed[@]} -gt 0 ]; then
  echo "FAILED: ${failed[*]}"
  exit 1
fi
echo "All checks passed"
