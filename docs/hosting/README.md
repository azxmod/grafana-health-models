# Hosting

This section is about running Grafana with the AzX Health Models app plugin for your team, in Azure. To add the plugin to a Grafana you
already run, see [Install on your own Grafana](install.md). To try it on your own machine, see
[Get started](../getting-started.md).

## What a deployment needs

| Part                                    | Why                                                                                                                |
| --------------------------------------- | ------------------------------------------------------------------------------------------------------------------ |
| Grafana with the plugin, always running | The alert rules and the card updates only run while Grafana runs.                                                  |
| A database: MySQL or PostgreSQL         | Grafana's own data. SQLite isn't for production, and it fails on network file shares.                              |
| An Azure identity for the datasource    | To read the Azure Monitor health models. See [Permissions](../health-models/azure.md#permissions).                 |
| A storage account (optional)            | Holds the images that cards link to: needed for **Linked** images and for a Workflow link. **Embedded** images, the default, need none. See [Graph images](rendering.md). |
| A database for the plugin               | Keeps the plugin's operations and records across restarts. See [Keep the plugin's state](#keep-the-plugins-state). |

Set Grafana's own `secret_key` (`GF_SECURITY_SECRET_KEY`, `openssl rand -base64 32`) for a new database. Grafana
encrypts the secrets in its database with it. Without one it uses a default key, `SW2YcwTIb9zpOOhoPsMm`, which is
public. Both examples generate a key for a new deployment.

Never change the key of a database that exists. The secrets stored in it, such as data source passwords, become
unreadable. A database made without a key keeps working when you set the default key explicitly. The examples keep the key in their
Key Vault (the secret `grafana-secret-key`: put the default in as a new version before the app is updated), and
`scripts/dev/start.sh` writes it to `.env` for a local database that exists.

The plugin isn't signed. Allow it in Grafana's configuration, or sign it privately for your Grafana's address.

## Teams from Entra ID groups

The plugin can make the members of a Grafana team the users of an Entra ID group, with Grafana's managed identity, a federated
app registration or an app with a secret: [Sync team members from Entra ID groups](entra-groups.md).

## Sizes

Grafana draws the cards' images itself, so it needs no extra part. The Container Apps example runs it at 0.75 vCPU and
1.5 GiB. On 0.5 vCPU and 1 GiB a burst of 57 cards drew in about two minutes, with Grafana at 554 MiB at most and no image
failing: [what drawing costs](rendering.md#what-drawing-costs). A bigger Grafana (1 vCPU, 2 GiB) leaves more room for
many users and dashboards.

## Choose a host

Both examples are complete Terraform setups. Copy one and change it.

| Host                 | What runs                                      | Cost a month | Read                                            |
| -------------------- | ---------------------------------------------- | ------------ | ----------------------------------------------- |
| Azure Container Apps | Grafana as one container app                   | about £45    | [Azure Container Apps](azure-container-apps.md) |
| Azure App Service    | Grafana in one web app                         | about £53    | [Azure App Service](azure-app-service.md)       |

Both use the same Grafana image, with the plugin and its settings built in. Both let you pick MySQL or PostgreSQL.

## Keep the plugin's state

The plugin keeps a state, in its own database ([Database](../settings.md#database)): SQLite, a file on a volume that
outlives the container, or a PostgreSQL or MySQL server. Both examples create the database `healthmodels` on Grafana's
server and set `GRAFANA_DB_*`, so the state needs no volume.

| In the state                  | What it is                                                                                                                                                                                                                                                                         |
| ----------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Operations                    | Each team's settings (channel, Workflow link, default model), each model's owner, teams and settings (alerts source, **Post alert cards**) and the changes to the resource type catalogs. You change them on the Teams, Model and **Resource types** pages. |
| Maintenance windows and mutes | What you schedule on the **Maintenance** page and set with a card's **Mute** button.                                                                                                                                                                                               |
| Cards                         | Which card each commitment is on, so the next notification updates it. Held notifications are kept by their keys only, and a card's images by their blob names in the images container, not by links: the state holds no signatures.                                             |

The plugin may stop at any moment, for a restart, a deploy or a saved setting. It records what it's about to do
before it does it, and it works out what's due from the stored state.

Only one Grafana writes the state at a time ([more than one replica](replicas.md)). It holds a lease, a row in the database, and renews it every 10
seconds. Another Grafana waits, and takes over once the lease is 30 seconds old. So after a crash, cards and the
watcher pause for up to 30 seconds (a Grafana that starts after the crash takes over at once when the lease is more than 30 seconds old). If a Grafana loses its lease anyway, it stops posting and says so on the home and
**Configuration** pages. Restart it when no other one runs.

At start the plugin logs how long it took to read the state and how many models, teams, cards and other documents it
found ("Read the plugin's state"). Check that line after a deploy.

When two people change the same setting at once, the second save is refused and the page shows what the first person
saved and who changed it. Changes to different settings both stay.

To fill a new Grafana with the operations of another, run `scripts/dev/state-copy.sh --from <url> --to <url>`. It sets
the teams' channels, the models' owners, settings and teams and the resource type changes through the plugin's
own pages' resources, matching teams by name. Enter each team's Workflow link again: it is sealed with the key of the
Grafana that holds it.

The state holds each team's Workflow link, sealed with the **state encryption key**: the plugin's `stateEncryptionKey`
secret, 32 random bytes in base64 (`openssl rand -base64 32`). Both examples make one, keep it in their Key Vault and set `GRAFANA_STATE_ENCRYPTION_KEY` from it;
elsewhere set it the same way, or on the **Teams** tab. Keep a copy with the database's backups. Without the key a
link can't be saved; one sealed with another key can't be read, and the team's settings ask for it again. A plain link
(saved while no key was set) works, and is sealed at the next start once the key is set.

Any backup of the database made before that still holds plain links. Delete it once the key is set.

Back the database up: the examples' PostgreSQL or MySQL keep 7 days of backups of the whole server, the `healthmodels`
database included.

The database is required. Without one (not set, or it can't be opened) the plugin posts no cards and saves nothing:
every app page shows a banner with the reason and a link to the **Database** tab, saving answers 503, and
**Diagnostics** has a Critical line. It starts again by itself once the database opens.
