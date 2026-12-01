# Try AzX Health Models in 10 minutes

In this tutorial you run Grafana with AzX Health Models on your machine and open your first health model. You need no
Azure account and build nothing: the plugin comes from a release, and two custom health models run on Grafana's
TestData datasource.

## Before you begin

You need:

- Docker with Docker Compose
- Git, to download the repository's sample setup

## Get the sample setup

1. Download the repository:

   ```sh
   git clone https://github.com/azxmod/grafana-health-models.git
   cd grafana-health-models/plugin
   ```

2. Open the [latest release](https://github.com/azxmod/grafana-health-models/releases/latest) and download the
   plugin's ZIP file, `azxmod-healthmodels-app-<version>.zip`, into the `plugin` folder.
3. Unpack it as `dist`:

   ```sh
   unzip azxmod-healthmodels-app-*.zip
   mv azxmod-healthmodels-app dist
   ```

The `plugin` folder holds a Docker Compose file, Grafana's settings for the plugin and two sample custom health models.

## Start Grafana

1. Start Grafana:

   ```sh
   docker compose up -d
   ```

2. Open http://localhost:3000. Grafana signs you in as an admin. If it asks, enter `admin` as the user name and the
   password, and skip the password change.

To use another port, set it first, for example `GRAFANA_PORT=3005 docker compose up -d`.

## Open your first model

1. In Grafana's menu, open **Observability** > **AzX Health Models**.
   The **Commitments** page lists the models with a commitment.
2. Under **Team**, select **All**.
3. Select **testdata-demo**. The model's page opens on its graph.
4. Wait about a minute. The states appear once every signal has a result. Until then, the entities are Unknown.

![The Commitments page: a row per health model with its state and its state over the last 24 hours](../images/get-started/commitments.jpg)

**testdata-demo** follows a random walk, so its state changes now and then. **testdata-states** has one entity in
each health state, so you see every color at once. A row for Azure Monitor health models says that it can't read
them: the sample setup has no Azure sign-in.

## Look around

1. On the model's page, select an entity's card. The box under the graph shows its timeline and its signals.
2. Select **Open in dashboard** to open the same model on the **Health model** dashboard.
3. On the **Alerts** page, select **History** to see the alerts the random walk raised.

## Stop Grafana

To stop Grafana, run `docker compose down` in the `plugin` folder. To remove its data too, run
`docker compose down -v`.

## Next steps

- Learn the words of health models in [Concepts](concepts.md).
- [Write your own model](../health-models/custom/write-a-model.md) on any datasource of your Grafana.
- [Install the plugin on your own Grafana](../install/your-own-grafana.md).
- To build the plugin from source and run the full local stack with a simulated web shop, see
  [CONTRIBUTING.md](../../CONTRIBUTING.md).
