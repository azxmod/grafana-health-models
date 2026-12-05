# Plan a deployment

Run Grafana with AzX Health Models for your team, all the time, in Azure. This page is for the people who deploy it:
what a deployment needs, how big it's and which example to start from. To add the plugin to a Grafana you already
run, see [Install on your own Grafana](your-own-grafana.md). To try it on your own machine, see
[Get started](../get-started/quickstart.md).

## What a deployment needs

| Part                                    | Why                                                                                                                |
| --------------------------------------- | ------------------------------------------------------------------------------------------------------------------ |
| Grafana with the plugin, always running | The alert rules and the card updates only run while Grafana runs.                                                  |
| A database: MySQL or PostgreSQL         | Grafana's own data. SQLite isn't for production, and it fails on network file shares.                              |
| An Azure identity for the datasource    | To read the Azure Monitor health models. See [Permissions](../health-models/azure.md#permissions).                 |
| A storage account (optional)            | Holds the images that cards link to: needed for **Linked** images and for a Workflow link. **Embedded** images, the default, need none. See [Graph images](../notifications/graph-images.md). |
| A database for the plugin               | Keeps the plugin's operations and records across restarts. See [Back up the plugin's data](backup.md). |

Set Grafana's own `secret_key` (`GF_SECURITY_SECRET_KEY`, `openssl rand -base64 32`) for a new database. Grafana
encrypts the secrets in its database with it. Without one it uses a default key, `SW2YcwTIb9zpOOhoPsMm`, which is
public. Both examples generate a key for a new deployment.

Never change the key of a database that exists. The secrets stored in it, such as data source passwords, become
unreadable. A database made without a key keeps working when you set the default key explicitly. The examples keep the key in their
Key Vault (the secret `grafana-secret-key`: put the default in as a new version before the app is updated), and
`scripts/dev/start.sh` writes it to `.env` for a local database that exists.

The plugin isn't signed. Allow it in Grafana's configuration, or sign it privately for your Grafana's address.

## Fill teams from Entra ID groups

The plugin can make the members of a Grafana team the users of an Entra ID group, with Grafana's managed identity, a federated
app registration or an app with a secret: [Sync team members from Entra ID groups](../administration/entra-groups.md).

## Size Grafana

Grafana draws the cards' images itself, so it needs no extra part. The Container Apps example runs it at 0.75 vCPU and
1.5 GiB. On 0.5 vCPU and 1 GiB a burst of 57 cards drew in about two minutes, with Grafana at 554 MiB at most and no image
failing: [what drawing costs](../notifications/graph-images.md#what-drawing-costs). A bigger Grafana (1 vCPU, 2 GiB) leaves more room for
many users and dashboards.

## Choose a host

Both examples are complete Terraform setups. Copy one and change it.

| Host                 | What runs                                      | Cost a month | Read                                            |
| -------------------- | ---------------------------------------------- | ------------ | ----------------------------------------------- |
| Azure Container Apps | Grafana as one container app                   | about £45    | [Azure Container Apps](azure-container-apps.md) |
| Azure App Service    | Grafana in one web app                         | about £53    | [Azure App Service](azure-app-service.md)       |

Both use the same Grafana image, with the plugin and its settings built in. Both let you pick MySQL or PostgreSQL.
