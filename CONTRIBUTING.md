# Contributing

Thank you for helping with AzX Health Models. This page shows how to build the plugin, run it on your machine, test a
change and write the docs. By contributing you agree that your work is licensed under the [Apache License 2.0](LICENSE).

## Find your way around

| Folder | What is in it |
| --- | --- |
| `plugin/` | The product: the app plugin `azxmod-healthmodels-app` with its nested datasource and panel. `src/` is the frontend (TypeScript, React), `pkg/` the Go backends, `tools/` Go programs for testing, `tests/` the Playwright tests, `dashboards/` the generator of the shipped dashboards. |
| `docs/` | The documentation. [docs/README.md](docs/README.md) is the index, [docs/architecture.md](docs/architecture.md) shows how the parts fit together, and [docs/design/](docs/design/README.md) holds the design notes for maintainers. |
| `stack/` | The local stack: Grafana's configuration, the custom example models, the simulated web shop that feeds them and the Terraform of the Azure test model. |
| `examples/` | Terraform for Grafana with the plugin on Azure Container Apps or Azure App Service, and the Docker image. |
| `teams-app/`, `slack-app/` | The kits that set up the Teams bot and the Slack app. |
| `scripts/` | The scripts for developing, testing and releasing. [scripts/README.md](scripts/README.md) lists them. |

The Go packages sit in layers, and a test fails when an import goes the wrong way. [docs/design/packages.md](docs/design/packages.md)
shows the layers and where new code goes. Each package describes what it owns in its `doc.go`; read it with
`go doc ./pkg/<package>` in `plugin/`.

## Build the plugin

You need Node.js (the version in `plugin/.nvmrc`), Go (the version in `plugin/go.mod`) and [mage](https://magefile.org/).

1. Open the `plugin/` folder.
2. Install the packages: `npm ci`.
3. Build the frontend: `npm run build`. `npm run dev` rebuilds when a file changes.
4. Build the backends: `mage -v`. On a Mac with Apple silicon, `mage -v build:linuxARM64` builds only what Docker needs.

The build writes to `plugin/dist/`.

## Run it on your machine

You need Docker with Docker Compose. [docs/getting-started.md](docs/getting-started.md) walks through it in about 10
minutes.

1. Build the plugin, as above.
2. In the repository's root folder, run `docker compose up -d`.
3. Open http://localhost:3000. Grafana signs you in as an admin; if it asks, use `admin` and `admin`.

The stack starts Grafana, the custom example models, a simulated web shop and the Prometheus that scrapes it, and
Mailpit for the emails. Change the shop's health with `./scripts/test/custom-demo.sh set checkout unhealthy`, and
put it back with `./scripts/test/custom-demo.sh reset`.

To read your Azure Monitor health models too, run `az login` and start the stack with `./scripts/dev/start.sh`. It
gives the plugin your Azure sign-in through a local managed identity endpoint, and prints the link to the dashboard.
The Azure test model of the tests is deployed from `stack/models/azure/`.

After a change to the code:

- **Backend:** `./scripts/dev/reload.sh app` (or `ds` for the datasource) builds that backend and reloads it in
  seconds, without restarting Grafana.
- **Frontend:** `npm run build` in `plugin/`, then reload the page.
- **A `plugin.json` or an ini file:** restart Grafana with `docker restart grafana-health-models`.

`.env.example` lists the settings you can put in `.env`. Keep `.env` out of your commits; it is ignored.

### Review the plugin alone

`plugin/docker-compose.yaml` starts a Grafana with only the plugin and two custom models on TestData: no secrets, no
Azure, no Teams. Build the plugin, then run `docker compose up -d` in `plugin/`.

## Test a change

| What | How |
| --- | --- |
| Frontend unit tests | `npx jest` in `plugin/`. One file: `npx jest src/panel/layout.test.ts`. |
| Types and style | `npm run typecheck`, `npm run lint` and `npx prettier --check src tests` in `plugin/`. |
| Go unit tests | `go test ./pkg/... ./tools/...` in `plugin/`, and `go vet ./pkg/...`. One test: `go test ./pkg/engine/sources/azure -run TestSignalHistoryPagesAcrossWindows`. |
| Everything a change must pass | `./scripts/dev/check.sh` runs the checks above, the generated dashboards, schemas and icons, and the demo generator's tests. `--changed` runs only the steps for what changed. |
| Playwright | `npm run e2e` in `plugin/` runs the tests in `plugin/tests/` against the Grafana at `GRAFANA_URL` (default http://localhost:3000). The first time, run `npx playwright install chromium`. |
| Playwright like CI | `./scripts/test/ci-e2e.sh` starts a fresh Grafana, runs the tests and removes it. |
| Cards | `go run ./tools/card firing` (in `plugin/`) posts a test card through the plugin; `-h` lists the other cards. The fake chat channel records what a Teams channel would get: set `GRAFANA_TEAMS_FAKE=1` in `.env`. |
| The notifier across restarts | `go test -tags e2e -count=1 ./e2e/` in `plugin/`, against a Grafana with the fake chat channel. |

The Playwright tests use the custom models only; `E2E_AZURE=1` adds the one test that reads the Azure test model.
They leave no data behind.

A change that fixes a bug or adds a feature comes with a test. Write it next to the code, in the style of the tests
around it.

### Generated files

Some files come from code. Change the source and run the generator; `check.sh` fails when a file is out of date.

| File | Source and generator |
| --- | --- |
| `plugin/pkg/features/install/dashboards/` | `plugin/dashboards/`: `go -C plugin/dashboards run .` |
| `plugin/schemas/`, `docs/health-models/custom/reference.md` | The parser's types and `plugin/pkg/engine/sources/custom/format/vocabulary.go`: the generators `check.sh` runs, in `plugin/pkg/engine/*/cmd/` |
| `plugin/src/panel/iconPaths.gen.ts`, `icons.gen.go` | `go run ./pkg/engine/healthmodels/resourcetypes/cmd/icons` in `plugin/` |

Don't edit `plugin/.config/`: it comes from Grafana's plugin tooling.

## Write the docs

The docs are for people who run the plugin. Keep them short and direct, in the tone of the
[Microsoft Writing Style Guide](https://learn.microsoft.com/style-guide/welcome/).

- Write short sentences, at most 30 words, with one idea each. Talk to the reader as "you", in the present tense and
  the active voice.
- Say what something does before how it works. Use common words, and explain a term the first time you use it, or
  link to [docs/concepts.md](docs/concepts.md).
- Use US English spelling (color, organization, favorite, catalog).
- A heading says what the reader wants to do or know, in sentence case, without a period.
- Number the steps of a task and start each with a verb. Use a table for options and settings, and an example where
  one helps.
- Put file names, settings, values and commands in `code`, and the names of buttons, pages and settings you see in
  Grafana in **bold**.
- Describe what the plugin does today. Leave out history ("we used to") and planned work.
- Use the terms of [Azure Monitor health models](https://learn.microsoft.com/azure/azure-monitor/health-models/overview)
  the same way everywhere: health model, entity, signal, relationship, health rollup, health objective, commitment,
  and the health states Healthy, Degraded, Unhealthy and Unknown. Say "Azure Monitor health model" for a model in
  Azure and "custom health model" for a model defined in Grafana.
- Keep code paths and file-by-file detail out of the user pages. They belong in a package's `doc.go` and in the design
  notes in `docs/design/`. A user page may end with one "For developers" line that links to the package.
- Check that every relative link and `#anchor` resolves when you move a file or rename a heading.

Every health state has the same color in every view: Healthy `#73BF69`, Degraded `#FFBF00`, Unhealthy `#F2495C`, Unknown
`#8E8E8E`.

The page Grafana shows on the plugin's Overview tab is `plugin/src/README.md`. It is a short overview for any source
and any host, with absolute GitHub links to the pages in `docs/`. The pages of the custom model fields are generated;
change the descriptions in `plugin/pkg/engine/sources/custom/cmd/schema/descriptions.go` and run the generator.

## Change a Go package

- A new feature is a folder under `plugin/pkg/features/` with `doc.go`, `types.go`, `store.go`, `resource.go` and its
  tests, and one registration line in `plugin/pkg/app`. A feature never imports another feature.
- `plugin/pkg/app` only wires things together. New handlers and logic go into their own package.
- A package has about 8 files and a file about 300 lines. When a change passes either, split by topic.
- Reads from Azure go into `plugin/pkg/engine/sources/azure`, behind the `healthmodels.Source` interface. A feature
  that only Azure has gets an optional interface. Frames and `meta.custom` stay source-neutral, and model IDs are
  opaque outside the sources.
- New card content goes into the card's state and the thread lines, and the notifier stays neutral about the chat
  platform.
- A new Azure call adds its permission to [docs/permissions.md](docs/permissions.md).
- The plugin can stop at any moment and picks up where it left off. Record the intent before acting; the instance that
  holds the state's lock is the one writer; what is due comes from stored state, not from timers in memory. See
  [docs/design/alerting.md](docs/design/alerting.md).
- Copy code only from projects under the Apache License 2.0, and credit it in
  [THIRD-PARTY-NOTICES.md](THIRD-PARTY-NOTICES.md). Grafana's own repository is AGPL-3.0: read it, don't copy it.

## No private data in the repository

Keep tenant, subscription and customer names and IDs, model IDs, tokens and passwords out of code, fixtures, docs and
commit messages. Local values go in `.env` and `terraform.tfvars`, which Git ignores. The tests use the names of the
example models, such as `example-shop`.

## Open a pull request

1. Make a branch, change the code and write the tests.
2. Run `./scripts/dev/check.sh`.
3. Add a line under `## [Unreleased]` in [CHANGELOG.md](CHANGELOG.md) for a change that people notice.
4. Open the pull request and say what changed and why. CI runs the same checks as `check.sh`.

How a release is made: [docs/release.md](docs/release.md).
