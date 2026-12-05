# Settings reference

Every setting of AzX Health Models: where it lives, its default, the environment variable that provisions it and what
it does. Settings say how the plugin is set up. Operations are what people decide and change while running it.

## The plugin's settings

The plugin's settings are on Grafana's plugin page, **Configuration** tab. How to change them: [Configure the plugin](../administration/plugin-settings.md).

### The settings

| Setting                                            | Default  | What it does                                                                                                                                                                                                                                       |
| -------------------------------------------------- | -------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Draw images** (**Images** tab)                   | on       | Off: nothing is drawn or uploaded, and cards have no graph. Nested entities' states are still listed. See [Graph images](../notifications/graph-images.md).                                                                                                      |
| **Theme** (**Images** tab)                         | Dark     | **Dark** or **Light** draws each image once in that theme. **Both** draws every image twice, and Teams shows each person the one that matches their Teams theme.                                                                                   |
| **Nesting depth** (**Images** tab)                 | 4        | How many levels of nested entities open along the failing path in the image of a card and in a graph panel with **Expand nested entities**: 1 to 10. Past it, one "+N more" card. A panel's **Nested depth** option overrides it for that panel.   |
| **Images** (**Teams** tab)                         | Embedded | **Embedded**: the image is part of the Teams card (a Workflow link's card always links it). **Linked**: the card links the full-size image in the image storage, so the team's mailbox stays small. **Linked** is dimmed until the storage is set. |
| **Bot token** (**Slack** tab)                      | none     | The Slack app's Bot User OAuth Token (`xoxb-…`), a secret, `GRAFANA_SLACK_BOT_TOKEN`. Without it no card goes to Slack. [Slack app runbook](../../slack-app/README.md).                                                                               |
| **Sign in with**, **Tenant ID**, **App client ID**, **Identity client ID**, **Client secret**, **Certificate** (**Directory** tab) | Off | Where the people and groups are and how the plugin signs in to Microsoft Graph there: **Managed identity**, **Federated app**, **Client secret** or **Certificate** (PEM with the private key, a secret).  The box shows **Signed in** or why not. `GRAFANA_DIRECTORY_AUTH`, `GRAFANA_DIRECTORY_TENANT_ID`, `GRAFANA_DIRECTORY_CLIENT_ID`, `GRAFANA_DIRECTORY_IDENTITY_CLIENT_ID`, `GRAFANA_DIRECTORY_CLIENT_SECRET` and `GRAFANA_DIRECTORY_CLIENT_CERTIFICATE` (secrets). [Entra ID groups](../administration/entra-groups.md). |
| **Images** (**Slack** tab)                         | Embedded | **Embedded**: the app uploads the image to Slack with the card. **Linked**: the card shows the image from the image storage. `GRAFANA_SLACK_IMAGES`. **Linked** is dimmed until the storage is set.                                                |
| **Images** (**Email** tab)                         | Embedded | **Embedded**: attached to each email. **Linked**: the email links the image in the image storage; Outlook blocks linked images until the reader allows them.                                                                                       |
| **Evaluate signals every** (**Custom models** tab) | 1m       | How often custom model signals without their own `refreshInterval` run: 10s to 1h, such as `30s` or `5m`. A change applies once saved, and keeps every state.                                                                                      |

### Teams and storage settings

The Teams bot and the image storage are the plugin's settings, on the **Teams** and **Images** tabs. A deployment with
provisioning fills them from environment variables, and the page shows them read-only.

The state encryption key seals the teams' Workflow links in the state: 32 random bytes in base64
(`openssl rand -base64 32`, or **Generate** on the tab). Keep a copy, or the links have to be entered again. A link
can't be saved while no key is set.

| Setting                | Environment variable                                  | Where                         |
| ---------------------- | ----------------------------------------------------- | ----------------------------- |
| Teams bot app ID       | `GRAFANA_TEAMS_BOT_APP_ID`                            | `jsonData` `teamsBotAppId`    |
| Teams bot tenant       | `GRAFANA_TEAMS_BOT_TENANT_ID`                         | `jsonData` `teamsBotTenantId` |
| Teams tenant           | `GRAFANA_TEAMS_TENANT_ID`                             | `jsonData` `teamsTenantId`    |
| Teams bot secret       | `GRAFANA_TEAMS_BOT_APP_SECRET`                        | secure `teamsBotAppSecret`    |
| Images storage account | `GF_EXTERNAL_IMAGE_STORAGE_AZURE_BLOB_ACCOUNT_NAME`   | `jsonData` `imagesAccount`    |
| Images container       | `GF_EXTERNAL_IMAGE_STORAGE_AZURE_BLOB_CONTAINER_NAME` | `jsonData` `imagesContainer`  |
| Images storage key     | `GF_EXTERNAL_IMAGE_STORAGE_AZURE_BLOB_ACCOUNT_KEY`    | secure `imagesAccountKey`     |
| State encryption key   | `GRAFANA_STATE_ENCRYPTION_KEY`                        | secure `stateEncryptionKey`   |

The Teams bot signs in with its app ID, tenant and secret. The Teams tenant is optional: set it when the channels
are in another tenant than the bot. The Teams app itself isn't a Grafana setting: it's built once per bot with
`teams-app/build.sh`, see [the Teams app](../../teams-app/README.md).

How the Teams bot, the Workflow link and the images storage work: [Microsoft Teams cards](../notifications/ms-teams.md). Slack: [Slack cards](../notifications/slack.md).

### Email settings

The SMTP server the plugin sends its [email](../notifications/email.md) through is on the **Email** tab. Without a server no email is sent. `GRAFANA_SMTP_TLS` is `starttls` (default), `tls` or `none`; the port
defaults to 587, 465 or 25 by the TLS mode.

| Setting     | Environment variable     | Where                     |
| ----------- | ------------------------ | ------------------------- |
| Server      | `GRAFANA_SMTP_HOST`      | `jsonData` `smtpHost`     |
| Port        | `GRAFANA_SMTP_PORT`      | `jsonData` `smtpPort`     |
| Sender      | `GRAFANA_SMTP_FROM`      | `jsonData` `smtpFrom`     |
| Sender name | `GRAFANA_SMTP_FROM_NAME` | `jsonData` `smtpFromName` |
| User        | `GRAFANA_SMTP_USER`      | `jsonData` `smtpUser`     |
| TLS         | `GRAFANA_SMTP_TLS`       | `jsonData` `smtpTls`      |
| Password    | `GRAFANA_SMTP_PASSWORD`  | secure `smtpPassword`     |

### Database

The plugin keeps its data (the app's configuration and records) in a database of its own, on the **Database** tab. The default is SQLite, a file you name in `GRAFANA_DB_PATH` (`/var/lib/grafana/healthmodels.db` in the repository's compose file and the examples' image, in Grafana's data folder). Without a file or a server the plugin has no database and says so. The state and the custom models need it: without a database nothing is posted or saved (the pages say "No database" with the reason), the custom models stay not ready, and Diagnostics has a Critical Plugin line. The datasource's queries, the dashboards and the graph keep working for the models that need no history. A deployment whose data folder is on a network share, or that runs more than one Grafana, uses PostgreSQL or MySQL, for example a database of its own on the server of Grafana's database.

| Setting       | Environment variable                 | Where                                                                                                                                       |
| ------------- | ------------------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------- |
| Engine        | `GRAFANA_DB_ENGINE`                  | `jsonData.database.engine`: `sqlite` (empty), `postgres`, `mysql`                                                                           |
| SQLite file   | `GRAFANA_DB_PATH`                    | `jsonData.database.sqlitePath`                                                                                                              |
| Host and port | `GRAFANA_DB_HOST`, `GRAFANA_DB_PORT` | `jsonData.database.host`, `port` (empty: the engine's)                                                                                      |
| Database name | `GRAFANA_DB_NAME`                    | `jsonData.database.name`                                                                                                                    |
| User          | `GRAFANA_DB_USER`                    | `jsonData.database.user`                                                                                                                    |
| Password      | `GRAFANA_DB_PASSWORD`                | secure `databasePassword`                                                                                                                   |
| TLS           | `GRAFANA_DB_SSL_MODE`                | `jsonData.database.sslMode`: PostgreSQL's `sslmode` (`disable`, `require`, `verify-full`) or MySQL's `tls` (`true`, `false`, `skip-verify`) |

**History kept** is how long the plugin keeps the health history of every model, Azure Monitor and custom: Grafana's
duration form (`400d`, `2w`, `12M`, `1y`) or a Go duration (`8760h`), `0` for forever. Empty means 400 days. It's
`jsonData.historyRetention`, provisioned from `GRAFANA_HISTORY_RETENTION`. The history is pruned every hour; the last
state before the cut stays, so an entity that didn't change keeps its state. Past maintenance windows are kept as long
as the history.

**Records kept** is how long the plugin remembers the records that are over: closed cards (a group posts a new card
after that), ended mutes and old deliveries. It takes the same forms, `0` is forever, and empty means 90 days. It's
`jsonData.recordsRetention`, provisioned from `GRAFANA_RECORDS_RETENTION`. Open cards, mutes in force and the posts in
flight are never deleted. The records are checked on every save of them, by the instance that holds the state.

**Timeline kept** is how long the plugin keeps the [alert timeline](../alerts/alert-timeline.md): its events and
their tree images. It takes the same forms, `0` is forever, and empty means 400 days. It's
`jsonData.timelineRetention`, provisioned from `GRAFANA_TIMELINE_RETENTION`. It's at least as long as **Records
kept**: a shorter value is refused at start (the log says so) and the records' retention is used. An image goes when no
event and no card's record shows it any more. The events are pruned every hour, by the instance that holds the state.

**Flapping** > **Changes per hour** (**Advanced** tab) is how many state changes in an hour make an entity flapping on the [Diagnostics](../administration/diagnostics.md) page: 2 or more, default 6. It's `jsonData.flappingChanges`, provisioned from `GRAFANA_FLAPPING_CHANGES`.

**Nesting depth** is in the table above. It's `jsonData.nestingDepth`, provisioned from `GRAFANA_NESTING_DEPTH`.

The plugin creates its tables (prefixed `hm_`) when it starts. The box's check says whether the database answers, with its schema version. When the database can't be opened, the plugin logs the error, shows it here and runs without it.

### Flapping cooldown

**Reopen within** (**Advanced** tab, `reopenWithin`) is the flapping cooldown, in minutes: default 10, `0` turns it off. An alert that fires again within it
of its card recovering is the same incident and card, marked **Flapping**, not a new one. It's `jsonData.reopenWithin`,
provisioned from `GRAFANA_REOPEN_WITHIN`. It's not the **Flapping** limit above, which counts state changes for
Diagnostics. An "until it recovers" mute lasts that long after a recovery too. See
[When an alert flaps](../notifications/how-it-works.md#when-an-alert-flaps).

### Provision the settings

The repository's `stack/grafana/provisioning/plugins/health-models-app.yaml` provisions the settings from those variables,
and from `GRAFANA_RENDERING_ENABLED` and `GRAFANA_RENDERING_IMAGE_THEME` (`dark`, `light` or `both`; empty is dark), `GRAFANA_TEAMS_IMAGES`, `GRAFANA_SLACK_IMAGES` and `GRAFANA_EMAIL_IMAGES` (`embedded` or `linked`; empty is embedded) and the secret `GRAFANA_SLACK_BOT_TOKEN`. It sets `managed: true` in `jsonData`.

The plugin page then shows the settings read-only, each with its environment variable (a set secret as **Set**). The
Teams bot's check shows whether it signs in, so an expired secret shows here before a card fails.

Grafana writes the provisioned values at each start, so a change belongs in the file or the environment. A plugin
installed manually, without `managed`, has an editable page. The app's settings include `grafanaUrl`, from
`GRAFANA_INTERNAL_URL`.

The datasource's provisioning file (`stack/grafana/provisioning/datasources/health-models.yaml`) sets these from the
environment too:

| `jsonData`               | Variable                           | Setting                                                                                                                                                                                                                                                                                                     |
| ------------------------ | ---------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `azureMonitorDatasource` | `GRAFANA_AZURE_MONITOR_DATASOURCE` | The Azure Monitor datasource the signals link to                                                                                                                                                                                                                                                            |
| `grafanaUrl`             | `GRAFANA_INTERNAL_URL`             | Grafana's internal address, the same as the app's                                                                                                                                                                                                                                                           |
| `prometheusDatasources`  | none                               | A map from an Azure Monitor workspace's resource ID to the UID of the Prometheus datasource that charts its PromQL signals. Needed only when the datasource's URL isn't the workspace's query endpoint, or to choose one of several datasources on the same workspace (without it the first by name wins). |

## Operations

What you decide while running the plugin is on its own pages, and its state keeps it.

| Page                                                          | What you change there                                                                                        | Who                                                                 |
| ------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------ | ------------------------------------------------------------------- |
| **Model settings** (a model's row, then its **Settings** tab) | A model's alerts source, **Post alert cards**, its teams, and clearing the owner               | The owner team's admins, and Admins. An unowned model: Admins only. |
| Taking a model on its page                                    | An unowned model, for a team                                                                                 | That team's admins, and Admins                                      |
| **Settings** > **Teams** (a team's row)                       | A team's Teams channel or Workflow link, its contact point, its default models, and the models it **Follows** | The team's admins, and Admins                                       |
| **Mute** (the card's link) and **Resolve**                    | Mutes a card, ends a mute, or closes a card left open                                                        | The team's members, and Admins                                      |
| **Settings** > **Tenants**                                    | The names of the tenants your models are in                                                                  | Admins                                                              |
| **Settings** > **Resource types**                             | The names and icons of resource types, per catalog                                                           | Admins                                                              |
| **Maintenance**                                               | Maintenance windows                                                                                          | Owners of what the window covers, Editors and Admins                |
| The star and **Default** on **Health models**                 | Your favorite models and your own default model                                                              | Everyone                                                            |

A model's settings, with their defaults, are in [Change a model's settings](../notifications/how-it-works.md#know-a-models-notification-settings).

## The datasource's settings

### Sign in to Azure

The datasource's page offers the same sign-in options as Grafana's Azure Monitor datasource. A provisioned datasource
sets them in `jsonData.azureCredentials`. The identity needs the [Azure permissions](azure-permissions.md). "Current user"
sign-in isn't offered, because the alert rules, the Teams bot and the notifier read from Azure when nobody is signed
in.

| Option                               | `authType`         | What you set                                                                                                                                   |
| ------------------------------------ | ------------------ | ---------------------------------------------------------------------------------------------------------------------------------------------- |
| **Managed identity**                 | `msi`              | Nothing here. Turn on `managed_identity_enabled` in Grafana's `[azure]` settings; `managed_identity_client_id` picks a user-assigned identity. |
| **Workload identity**                | `workloadidentity` | Nothing here. Turn on `workload_identity_enabled` in Grafana's `[azure]` settings (and its tenant, client ID and token file).                  |
| **App registration (client secret)** | `clientsecret`     | The cloud, the directory (tenant) ID, the application (client) ID and the client secret.                                                       |

### Intervals

The interval is on the datasource's own page, for Admins only. A provisioned datasource takes it from its file, as
`jsonData` `checkInterval`.

| Setting               | Default | What it does                                                                                                      |
| --------------------- | ------- | ----------------------------------------------------------------------------------------------------------------- |
| **Check Azure every** | 30 s    | How often the alert rules read the alerts, and the bot what its open cards depend on: 10 s, 30 s, 1 min or 5 min. |

Azure's alerts reach Resource Graph about a minute after they fire. So a shorter interval mostly speeds up
acknowledgements and resolves. The plugin follows a change within a minute.

### Custom models

**Save & test** on the datasource says how many custom models are loaded and how many files are invalid. The folder
is set in [Deploy your models](../health-models/custom/deploy.md).

### Settings files

`settings_dir` in the plugin's section of Grafana's ini file names the folder of the settings files that set teams'
and models' operations as code. Unset, there are none. The files, the secrets they refer to and what the pages show are
in [Settings as code](../administration/settings-file.md).

```ini
[plugin.azxmod-healthmodels-app]
settings_dir = /etc/grafana/settings
```
