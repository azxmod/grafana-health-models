# Scripts

Helper scripts for developing and testing the plugin. Run them from the repo root. `scripts/check.sh` and
`scripts/start.sh` are short wrappers for the two most used scripts in `dev/`.

`lib.sh` holds what the scripts share, sourced from the repo root: `load_env`, `env_value`, `slug`, `free_port`, `wait_up`, `wake_app` and `list_models`.

## dev/: run and check the plugin

| Script | What it does | Example |
| --- | --- | --- |
| `start.sh` | Builds the plugin if needed, starts the managed identity endpoint and starts the local Grafana on :3000. | `./scripts/start.sh` |
| `build.sh` | The full build of `plugin/dist`: the frontend and the backends of every OS (`mage -v`); `front` or `back` for one part. Drops webpack's cache first when `src/plugin.json` is newer than `dist/plugin.json`, which the cache doesn't see. | `./scripts/dev/build.sh` |
| `reload.sh` | Rebuilds AzX Health Models and reloads it in seconds, without restarting Grafana. `app`, `ds` or `front` for one part (`front` builds through `build.sh`). | `./scripts/dev/reload.sh app` |
| `msimock.sh` | Starts or stops the local managed identity endpoint backed by your `az login` (the datasource's `msi` sign-in). It hands out tokens for Azure Resource Manager and Log Analytics in the public cloud only, what our datasource and Grafana's Azure Monitor datasource need; others (the Azure Monitor workspace's Prometheus, `https://prometheus.monitor.azure.com`, is next) are added with `tools/msimock -allow`. | `./scripts/dev/msimock.sh start` |
| `teams.sh` | Creates the test model's teams (Application, Platform and Payments team, and the Customers team that follows example-shop and online-shop) with a channel each, and the owners of the models (Application: example-shop, online-shop, testdata-demo; Payments: example-shop-payments), with the Platform team subscribed (Act) to storage, queue and cache, when a model has no owner yet. `start.sh` runs it; `GRAFANA_AUTH` signs it in to another Grafana, and `CHANNELS_FROM` takes each team's channel from a second one. | `./scripts/dev/teams.sh http://localhost:3001` |
| `state-copy.sh` | Carries the operations of one Grafana (its URL, or a file with its `GET operations` answer) over to another through the plugin's save resources: the teams' channels, contact points and default models, the models' owners, settings and subscriptions, the resource type changes. Teams are matched by name. Workflow links and records are not carried. | `./scripts/dev/state-copy.sh --from http://localhost:3000 --to http://localhost:3001` |
| `check.sh` | Runs every check a change must pass: typecheck, lint, tests, generated files. `--changed` runs only the steps for what changed, `--only a,b` the named ones. | `./scripts/check.sh --changed` |

## test/: try it against a Grafana

| Script | What it does | Example |
| --- | --- | --- |
| `custom-demo.sh` | Changes the custom example model's data (`set`, `show`, `reset`, `values`). | `./scripts/test/custom-demo.sh set checkout degraded` |
| `replicas.sh` | Two Grafana replicas on one PostgreSQL with Redis and a load balancer, in a second clone with its own `.env` (`up`, `status`, `holder`, `stop-holder`, `start`, `down`): the second replica reads the custom models' states from the database, a killed holder is taken over, a card is posted once. See [Run more than one replica](../docs/install/replicas.md). | `./scripts/test/replicas.sh up` |
| `ci-e2e.sh` | Runs the Playwright tests (`plugin/tests`) against a Grafana started as the CI job does: Grafana and the fake chat channel (built with Go, or the compose `fakechat`), an empty secrets folder, a fresh database, no teams or custom demo. With Docker the compose `grafana` service; without it (the CI runners) or with `E2E_GRAFANA=archive`, Grafana from its release archive (the compose image's version, cached in `~/.cache/azxmod-e2e`; `plugin/dist` built for this OS: `mage -v`). Its own port (3300 and up); `KEEP=1` leaves it running, `down` removes the compose one. It stops when a source under `plugin/pkg` or `plugin/src` is newer than the `dist` build it would copy (`E2E_STALE_OK=1` runs anyway); `./scripts/dev/build.sh` rebuilds. CI calls the same script. | `./scripts/test/ci-e2e.sh` |

## plugin/tools/: Go programs that share the product's code

Run them in `plugin/` with `go run ./tools/<name> -h`. They import the plugin's packages, so a change in Go can't leave a
copy behind. They use the standard `flag` package, print JSON with `-json` where there is a result, never ask anything,
and fail with one line saying what to set. They read `.env` and `terraform output` like the scripts did.

| Program | What it does | Example |
| --- | --- | --- |
| `card` | Posts a test alert card, or walks one card through its states, for the custom demo model (no Azure). `-azure` posts through the Grafana in Azure for the test model `example-shop` (its address and password from `terraform output` in `AZURE_TF_DIR`, or `AZURE_GRAFANA_URL` and `AZURE_GRAFANA_PASSWORD`). | `cd plugin && go run ./tools/card firing -entity checkout` |
| `seed` | Fills a Grafana with activity on the custom models, never Azure: maintenance windows (running, upcoming, repeating, and two short ones made during the incidents so they end in the run; matched by name, so a second run adds none) and incidents played on the custom demo (checkout, search, payment gateway muted until it recovers, orders API resolved manually, the queue flapping) that raise real alerts. Its cards post to the Grafana's channels: the fake chat channel when the Grafana has `GRAFANA_TEAMS_FAKE=1`, else real Teams. `-only`, `-duration`, `-dry-run`, `-json`. `-fast [-days 7] [-tag fast] [-clear]` writes past data instead, in seconds: twelve incidents over the last days (escalation, held by a maintenance window, muted with Unmuted, resolved manually, flapping, a recovery noticed late, a paused rule, back after Notifications off) with their timelines and numbers, the health and signal history they made and three past maintenance windows, through the app's `seed/fast` resource, which only a Grafana whose ini has `dev_seed = true` serves (`stack/grafana/grafana.ini`: the local stack, never a deployment; Admins); nothing is posted. It writes only past dates and takes only what it wrote: an incident that meets a real one, or the history of an entity or signal that already has rows in its span, is left out and listed, so on a Grafana whose evaluator has already recorded history inside the days seeded, the health history of those entities is not seeded (the incidents and windows still are). A run again with the same tag replaces its data, `-fast -clear` takes back every fast run (or the `-tag` one). | `cd plugin && go run ./tools/seed -dry-run` |

## release/: cut a release

| Script | What it does | Example |
| --- | --- | --- |
| `bump.sh` | Sets a version in `plugin/package.json` and the Teams manifest and moves CHANGELOG.md's Unreleased under it; `--teams-app` notes that the Teams app changed. | `scripts/release/bump.sh 1.0.0` |
| `check.sh` | Checks that the version agrees everywhere and writes the release notes (the workflow runs it first). | `scripts/release/check.sh 1.0.0` |
| `package.sh` | Packages a built `plugin/dist` into the plugin ZIP, the Teams kit and the schemas. | `scripts/release/package.sh 1.0.0 out` |

How to cut a release: [docs/contributing/release.md](../docs/contributing/release.md).

## The notifier's restart scenarios

`cd plugin && go test -tags e2e -v -count=1 -timeout 15m ./e2e/` runs the notifier's end-to-end scenarios in Go (`plugin/e2e`, build tag `e2e`): a card, a settings save, a maintenance window and a mute across Grafana restarts, against this checkout's Grafana and its fake chat channel (`GRAFANA_TEAMS_FAKE=1` in `.env`). It takes under a minute; `-run Mute` picks one.
