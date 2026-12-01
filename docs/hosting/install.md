# Install on your own Grafana

This page adds the AzX Health Models app plugin to a self-hosted Grafana that you already run. It reads Azure Monitor
health models and posts alert cards to Microsoft Teams through the bot. For a ready-made setup in Azure, see
[Hosting](README.md). To try the plugin on your machine, see [Get started](../getting-started.md).

## What you need

| Need                                                  | Why                                                                                                  |
| ----------------------------------------------------- | ---------------------------------------------------------------------------------------------------- |
| Grafana 13.3 or later                                 | The plugin's `plugin.json` files require `>=13.3.0`. `GET /api/health` shows the version.            |
| One organization                                      | The plugin works in a single organization. **Administration** > **Organizations** lists them.        |
| Grafana running all the time                          | The alert rules and the card updates run only while Grafana runs.                                    |
| Access to Grafana's `grafana.ini` and its environment | Two settings take effect only from the ini file, and the plugin's variables go in the environment.   |
| A database for the plugin                             | SQLite (a file on a local disk) or a PostgreSQL or MySQL server. See [step 5](#5-set-up-the-plugins-database). |
| A key for the plugin's state                          | It seals the Workflow links. See [step 6](#6-create-the-state-encryption-key).                       |
| An Azure identity                                     | It reads the health models. See [step 7](#7-give-grafana-an-azure-identity).                         |

Set Grafana's own `secret_key` on a new database, and never change it on an existing one:
[What a deployment needs](README.md#what-a-deployment-needs).

## 1. Download and check the plugin

1. Download `azxmod-healthmodels-app-<version>.zip` and its `.sha256` file from the
   [releases](https://github.com/azxmod/grafana-health-models/releases).
2. Check the ZIP against the checksum, for example with `sha256sum -c azxmod-healthmodels-app-<version>.zip.sha256`.

## 2. Change Grafana's configuration

Put these settings in `grafana.ini`. Restart Grafana after step 3.

```ini
[plugins]
; The plugin is not signed: allow its three plugin IDs
allow_loading_unsigned_plugins = azxmod-healthmodels-app,azxmod-healthmodels-datasource,azxmod-healthmodels-panel

[feature_toggles]
; Lets the app have a service account that Grafana manages for it
externalServiceAccounts = true

[auth]
managed_service_accounts_enabled = true

[annotations]
; The plugin's alerts have more labels than 500 characters of annotation tags hold
tags_length = 4096

[navigation.app_sections]
; Puts the plugin in the Observability section of the menu
azxmod-healthmodels-app = observability 100
```

Use the ini file for `externalServiceAccounts`: as an environment variable it didn't take effect on Grafana 13.2. The
other settings also work as environment variables, such as `GF_PLUGINS_ALLOW_LOADING_UNSIGNED_PLUGINS` and
`GF_ANNOTATIONS_TAGS_LENGTH`. Why each is needed: [Prepare Grafana](../settings.md#prepare-grafana).

A signed ZIP needs no `allow_loading_unsigned_plugins` when Grafana's `root_url` is one of the URLs it is signed for.

## 3. Put the plugin in Grafana's plugins folder

Choose one:

- **Package or virtual machine.** Install with Grafana's CLI, or unzip the file into Grafana's plugins folder, so that
  `azxmod-healthmodels-app/plugin.json` is in it:

  ```sh
  grafana cli --pluginUrl https://github.com/azxmod/grafana-health-models/releases/download/v<version>/azxmod-healthmodels-app-<version>.zip plugins install azxmod-healthmodels-app
  ```

- **Container.** Put the unzipped folder in the image, as the [examples' image](../../examples/image/Dockerfile) does,
  or mount it, in the folder `GF_PATHS_PLUGINS` names. Grafana's user must be able to read it.

Restart Grafana. The datasource and the panel are nested in the app and load with it. The log has no signature error for
the three plugin IDs.

## 4. Enable the app

Choose one:

- **Without provisioning.** Open **Administration** > **Plugins and data** > **Plugins** and select **AzX Health
  Models**. Select **Enable**. An Admin then edits the plugin's settings on the same page, on the **Configuration** tabs.
- **With provisioning.** Copy the repository's
  [`stack/grafana/provisioning/plugins/health-models-app.yaml`](../../stack/grafana/provisioning/plugins/health-models-app.yaml)
  into Grafana's `provisioning/plugins` folder. It enables the app and sets `managed: true`. The settings page is then
  read-only, and Grafana writes the values from its environment at each start. A setting whose variable isn't set stays
  empty, and its feature is off.

After the restart, open any page of the app once. The plugin then makes its dashboard, library panels and alert rules
in the folder **AzX Health Models** ([what it installs](../settings.md#what-the-plugin-installs)). Don't provision
them yourself.

## 5. Set up the plugin's database

The plugin keeps its operations, cards, mutes and maintenance windows in a database of its own. Without one it posts
nothing and saves nothing. The settings are in [Database](../settings.md#database).

- **SQLite** is one file on a local disk that outlives the container: `GRAFANA_DB_PATH`, writable by Grafana's user.
  There is no default path.
- **PostgreSQL or MySQL 8.0 or later** is for a data folder on a network share, or for more than one Grafana. Create a
  database and a user, then set `GRAFANA_DB_ENGINE` (`postgres` or `mysql`), `GRAFANA_DB_HOST`, `GRAFANA_DB_PORT`,
  `GRAFANA_DB_NAME`, `GRAFANA_DB_USER`, `GRAFANA_DB_PASSWORD` and `GRAFANA_DB_SSL_MODE`.

Where the values go depends on step 4:

- **With provisioning,** the `GRAFANA_DB_*` variables must be in **Grafana's own environment**: the container's
  variables, or the environment of the service that runs Grafana. Grafana expands them in the provisioning YAML and
  writes them to the app's settings. The plugin's backend doesn't read them, and no `[plugin.…]` section of the ini file
  holds them.
- **Without provisioning,** the variables do nothing. Enter the engine and its connection on the **Database** tab of the
  plugin's page.

Step 11 checks it: the **Database** tab says **Connected**, with a schema version.

## 6. Create the state encryption key

The key seals each team's Workflow link in the plugin's state, and signs the Resolve links on the cards. It is 32
random bytes in base64:

```sh
openssl rand -base64 32
```

Provision it as `GRAFANA_STATE_ENCRYPTION_KEY`, or paste it into **State encryption key** on the **Teams** tab
(**Generate** makes one). Keep a copy with the database's backups. Without the key, a Workflow link can't be saved,
and a lost key means entering the links again.

## 7. Give Grafana an Azure identity

The datasource signs in to Azure and reads the models. Managed identity (`msi`) is the sign-in we tested, on Azure
Container Apps and Azure App Service. Workload identity and an app registration with a client secret are implemented
but untested. The options are in [Sign in to Azure](../settings.md#sign-in-to-azure).

For a managed identity, add this to `grafana.ini` and restart Grafana:

```ini
[azure]
managed_identity_enabled = true
managed_identity_client_id = <the user-assigned identity's client ID>
forward_settings_to_plugins = azxmod-healthmodels-datasource,azxmod-healthmodels-app
```

The environment names are `GF_AZURE_MANAGED_IDENTITY_ENABLED`, `GF_AZURE_MANAGED_IDENTITY_CLIENT_ID` and
`GF_AZURE_FORWARD_SETTINGS_TO_PLUGINS`. Grafana passes its `[azure]` settings only to the plugins listed in
`forward_settings_to_plugins`. The datasource needs them to sign in. Both examples list the app as well.

Give the identity its roles at a scope that contains your models: [Azure permissions](../permissions.md). They are
Reader and the custom role **Health Models History Reader**. Without the custom role the graph and the current states
work, and the history doesn't.

## 8. Add the datasource

Provision the datasource, as [the examples' file](../../examples/image/provisioning/datasources/health-models.yaml) does.
This is its core:

```yaml
apiVersion: 1
datasources:
  - name: AzX Health Models
    type: azxmod-healthmodels-datasource
    uid: azxmod-healthmodels-datasource
    isDefault: true
    jsonData:
      azureCredentials:
        authType: msi
      checkInterval: 30s
```

Or add it under **Connections** > **Data sources** with the UID `azxmod-healthmodels-datasource`. Keep that UID. The
plugin treats the datasource with it as the primary one: it reads the alert rules' check interval from it, and it routes
a model to it when no datasource lists the model. A datasource with another UID is an additional one
([More than one datasource](../settings.md#more-than-one-datasource)). Select **Save & test** to check that it reaches
Azure.

Set `GRAFANA_INTERNAL_URL` only when Grafana can't reach its own `root_url`, for example behind a proxy or an IP allow
list: [Tell the plugin Grafana's address](../settings.md#tell-the-plugin-grafanas-address).

## 9. Let Grafana reach the services

Allow outbound HTTPS from the Grafana host to these hosts. They are the public clouds' addresses of Azure and
Microsoft 365.

| Host                                                                            | What for                                                                      |
| ------------------------------------------------------------------------------- | ----------------------------------------------------------------------------- |
| `login.microsoftonline.com`                                                     | Sign-in for the datasource and the Teams bot                                  |
| `management.azure.com`                                                          | Azure Resource Manager and Resource Graph: models, entities, history, alerts  |
| `api.loganalytics.io`                                                           | A signal's chart, for a Log Analytics signal                                  |
| `smba.trafficmanager.net`                                                       | The Teams bot's Bot Connector: posts and updates the cards                    |
| `graph.microsoft.com`                                                           | The Teams tags that cards mention                                             |
| `<account>.blob.core.windows.net`                                               | The images storage, for **Linked** images and a Workflow link                 |
| A Workflow link's host (`logic.azure.com`, `environment.api.powerplatform.com`) | A team's Workflow link, if it has one                                         |

The datasource takes the addresses of Azure Resource Manager and Log Analytics from Grafana's Azure cloud setting. The
addresses of Teams, Graph and the storage are the public cloud's. We haven't tested another cloud.

The people who click a card's buttons need to reach Grafana's `root_url` from their browser. Teams never calls Grafana.

## 10. Set up Teams and the teams

1. Register the bot, build the Teams app and have a Teams admin publish it: [the Teams app](../../teams-app/README.md).
   Set `GRAFANA_TEAMS_BOT_APP_ID`, `GRAFANA_TEAMS_BOT_TENANT_ID` and `GRAFANA_TEAMS_BOT_APP_SECRET`, or enter them on
   the **Teams** tab.
2. Embedded images, the default, need no storage. For **Linked** images or a Workflow link, set up the storage:
   [Graph images](rendering.md).
3. Create the Grafana teams, give each a channel and give each model an owner:
   [Teams and owners](../notifications/owners.md).

## 11. Check that it works

1. Open **Observability** > **AzX Health Models** > **Diagnostics**. The area **Plugin** has no Critical line.
2. Open the plugin's page under **Administration** > **Plugins and data** > **Plugins**, on **Configuration**. The
   **Teams bot** box says **Signed in** and the **Database** box says **Connected**. If you use the storage, **Image
   storage** says **Configured**.
3. Open **Models**. Your Azure Monitor health models are listed. Open one: its **Graph** shows, and its **Timeline** shows
   history.
4. On **Settings** > **Teams**, select a team and select **Send test card**. A card titled "TEST · Test card" appears in
   its channel.

## Back it up

- Back up the plugin's database with Grafana's. A SQLite database runs in WAL mode: copy `healthmodels.db` with its
  `-wal` and `-shm` files, or use SQLite's `.backup`.
- Keep the state encryption key and Grafana's `secret_key` with the backups.

## Settings for development only

Don't set these in production. They belong to the repository's local stack.

| Setting                                                                 | What it does                                                   |
| ----------------------------------------------------------------------- | -------------------------------------------------------------- |
| `app_mode = development`                                                | Turns off Grafana's caching of the plugin's files.             |
| `dev_seed`, in the app's section                                        | Lets a development tool write past data.                       |
| `msimock_endpoint`, `msimock_secret_file`, in the datasource's section  | Stand in for a managed identity endpoint on a laptop.          |
| `custom_max_interval`                                                   | Shortens the custom models' signal interval.                   |
| `teams_fake_service_url`, `GRAFANA_TEAMS_FAKE`                          | Send the cards to a fake chat channel, not to Teams or Slack.  |

## Not covered

- More than one organization.
- More than one Grafana replica: [Replicas](replicas.md).
- Grafana Cloud, which loads no unsigned plugin.
