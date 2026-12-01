# Get started

In about 10 minutes you run Grafana with the plugin on your machine and see a health model. You don't need Azure:
the local Grafana comes with two custom health models and a simulated web shop that feeds them.

## Before you begin

You need:

- Docker with Docker Compose.
- Node.js 22 or later.
- Go 1.27.2 or later and [mage](https://magefile.org/), to build the plugin's backend.
- Optional: the Azure CLI, signed in with `az login`, to see your Azure Monitor health models too.

## Build the plugin

1. Clone the repository and open its `plugin/` folder.
2. Install the frontend packages: `npm ci`.
3. Build the frontend: `npm run build`.
4. Build the backend: `mage -v`. On a Mac with Apple silicon, `mage -v build:linuxARM64` is enough.

## Start Grafana

Choose one:

- **Without Azure:** run `docker compose up -d` in the repository's root folder.
- **With Azure:** run `az login`, then `./scripts/dev/start.sh`. The script also builds the plugin if it isn't built
  yet. It gives the plugin your Azure sign-in and keeps it fresh.

Grafana starts at http://localhost:3000. You're signed in as an admin. If Grafana asks you to sign in, use `admin`
and `admin`, and skip the password change.

## See your first model

1. Open http://localhost:3000/a/azxmod-healthmodels-app. The Commitments page lists the models; pick **All** under **Team**.
2. Find **Online shop**. It's a custom health model of a small web shop.
3. Select its name. The overview opens with the model in the **Graph** view.
4. Wait about a minute. The states appear once every signal has a result. Until then, entities show Unknown.

Without Azure, the Commitments page also has a row named **Azure health models**. It says "Can't read the model",
because the plugin finds no Azure sign-in. That's expected, and the custom models work anyway.

## Make something unhealthy

The simulated web shop lets you change how a service behaves.

1. In the repository's root folder, run:

   ```sh
   ./scripts/test/custom-demo.sh set checkout unhealthy --minutes 10
   ```

2. Wait about a minute, then refresh the overview. **Checkout** turns red, and so does the root entity above it.
3. Select **Checkout** in the graph. The entity's details open with its signals and their history.
4. Switch to the **Timeline** view to see when the state changed.
5. Put it back with `./scripts/test/custom-demo.sh reset`.

`./scripts/test/custom-demo.sh show` lists the services and their current settings.

## Stop Grafana

Run `docker compose down`. Your dashboards and settings stay in a Docker volume for the next start.

## Next steps

- Learn the terms in [Concepts](concepts.md).
- Learn to read the [views](views.md).
- [Write your own model](health-models/custom/write-a-model.md).
- [Connect Azure](health-models/azure.md) to see your Azure Monitor health models.
