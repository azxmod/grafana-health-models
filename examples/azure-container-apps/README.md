# Grafana on Azure Container Apps

A self-contained Terraform root (azapi) that runs Grafana with the AzX Health Models app on Azure Container Apps, with
the alert cards' graph images, which the plugin draws itself. Copy the directory and change it; there are no modules. The
other example, [`../azure-app-service`](../azure-app-service/README.md), runs the same Grafana on one App Service plan.

## What it deploys

Region `uksouth` (`location`).

| Resource | What for |
| --- | --- |
| Resource group with a `no-delete` lock | Everything below. The lock blocks every delete inside it too, see "Removing resources". |
| Container app `ca-<name>` | Grafana, 0.75 vCPU / 1.5 GiB (`grafana_size`), one replica (`replicas`; [more than one](../../docs/install/replicas.md), which needs Redis for Grafana's alerting), always on (`min_replicas = 1`: alert rules only run while a replica is up). HTTPS ingress allowing only `allowed_ip_ranges`. |
| Container Apps environment `cae-<name>` | Peer-to-peer encryption on (TLS between apps in the environment). |
| Log Analytics workspace `log-<name>` | The containers' logs, 0.2 GB daily cap. |
| Action group `ag-<name>` and log alerts | Only with `alert_emails`: the heartbeat, see below. |
| Database server | PostgreSQL Flexible Server 17, Burstable B1ms, 32 GiB (`database_storage_gb`, the minimum), 7-day backups, TLS required, public access limited to Azure services (rule `0.0.0.0`: Container Apps on the consumption plan has no fixed outbound address). `database_type = "mysql"` creates MySQL 8.0 B1ms instead (20 GiB or more). Grafana gets `GF_DATABASE_TYPE`, `GF_DATABASE_SSL_MODE` (`true` for MySQL: encrypted and the certificate verified; `require` for PostgreSQL) and a generated password. |
| Plugin database | A second database `healthmodels` (`plugin_database_name`) on the same server, with the same administrator, engine and TLS, for the plugin's own data: its operations (teams, owners, settings), its records (cards, mutes, maintenance windows) and its history. It costs nothing extra. The app reads `GRAFANA_DB_*` from the environment. |
| Azure Cache for Redis `redis-<name>` | Only with `create_alerting_redis = true`: Grafana's alerting HA, needed from `replicas = 2` (Standard C0, TLS only, about $40 a month; `alerting_redis_sku = "Basic"` about $16). Its key is the Key Vault secret `alerting-redis-password`. `alerting_redis` uses a Redis you have instead. |
| Key Vault `kv-<name>` | Every secret of the two apps, see "Secrets". Soft delete (7 days) and purge protection on. |
| User-assigned identity `id-<name>` | Pulls the image (AcrPull on your registry), reads the secrets (Key Vault Secrets User on the vault) and is the datasource's managed identity: Reader and **Health Models History Reader** (a custom role) on `health_model_scopes`; with `allow_acknowledge = true` also **Health Models Alert Acknowledger** (only `alerts/changestate`), for the card's Acknowledge button, which is an Azure write. |
| (not created) Container registry | You give `registry_name` and `registry_resource_group`. The image goes to `grafana-health-models/grafana`, tagged with the commit. |

**Removing the state share from an earlier deployment.** An earlier version mounted an Azure Files share for Grafana's
state. The resource group's `no-delete` lock blocks deleting it, and the container app still mounts it until it's
updated. Run the steps in this order:

1. Copy the state out if you want to keep it: `scripts/dev/state-copy.sh --from <this Grafana> --to <a new or the same
   Grafana after the update>`. Otherwise the operations start from their defaults (enter each team's Workflow link
   again).
2. Update the app, so no revision mounts the share: `terraform apply -target=azapi_resource.grafana`.
3. Lift the lock: `terraform destroy -target=azapi_resource.lock`.
4. Delete the old storage, each with `-target` (`terraform state list | grep -i -e storage -e share` shows the
   addresses): `terraform apply -target=<environment storage> -target=<file share> -target=<storage account>`.
5. `terraform apply` restores the lock.

**Removing the image renderer from an earlier deployment.** An earlier version ran the renderer as a second container app (`ca-<name>-renderer`). The plugin draws the images itself now, so the configuration no longer has it, its token or its secret. The resource group's `no-delete` lock blocks deleting it, and Azure has no delete for a Key Vault secret, so Terraform must forget that one (Terraform 1.6 has no `removed` block). Run the steps in this order:

1. Make Terraform forget the token's vault secret: `terraform state rm 'azapi_resource.vault_secret["renderer-token"]'`. The secret stays in the vault, unused; delete it there manually if you want it gone.
2. Lift the lock: `terraform destroy -target=azapi_resource.lock`.
3. `terraform apply` deletes the renderer app and `random_password.renderer_token`, and updates Grafana's settings.
4. `terraform apply` again restores the lock (it says no changes if the first one already did).

**Custom roles are subscription-wide** (their names derive from the subscription). To run both examples in one
subscription, let the first create them and give the second `create_custom_roles = false` with
`history_reader_role_id` (and `alert_acknowledger_role_id`): the full resource IDs of the existing role definitions.

## Secrets

No secret is in `terraform.tfvars`. They're in a **Key Vault** (RBAC authorization, soft delete and purge protection on,
public network access on like the database's: the app's outbound addresses aren't fixed). `key_vault_id` uses an
existing vault in the subscription instead of creating `kv-<name>` (`key_vault_name`). The container apps' secrets are
Key Vault references (`keyVaultUrl` with the identity), not values.

| Secret name | Who writes it | What it's |
| --- | --- | --- |
| `db-password` | Terraform | The database administrator's password. |
| `admin-password` | Terraform | Grafana's `admin` password (`terraform output -raw admin_password`). |
| `metrics-password` | Terraform | Basic auth for `/metrics` (`terraform output -raw metrics_password`). |
| `grafana-secret-key` | Terraform, once | Grafana's `secret_key`. |
| `state-encryption-key` | Terraform, once | Seals the teams' Workflow links in the plugin's state. |
| `teams-bot-app-secret` | You | The Teams bot's client secret (`teams-app/README.md`). |
| `slack-bot-token` | You | The Slack app's bot token (`slack-app/README.md`). |
| `alert-images-account-key` | Terraform (with `create_alert_images`), else you | The alert images storage account's key. |
| `alerting-redis-password` | Terraform (with `create_alerting_redis`), else you (with `alerting_redis`) | The key of the Redis for Grafana's alerting HA ([replicas](../../docs/install/replicas.md)). |

**Terraform's secrets.** Whoever runs Terraform gets **Key Vault Secrets Officer** on the vault from the configuration,
and the app's identity gets **Key Vault Secrets User**. A new role assignment takes a minute or two: if the first apply
stops with a 403 on a secret, run it again. The values are also in Terraform's state (they come from `random_*`
resources), so protect the state as before. To make Terraform write a new value, replace its source (`terraform apply
-replace=random_password.metrics`; not `db-password`, which the database server has: change it there first). `grafana-secret-key` and `state-encryption-key` are written once: put a key
of your own in as a new version and Terraform keeps it.

**Your secrets.** They're not Terraform variables and never in the state. Put them in once the vault exists, then list
them in `secrets_in_vault` and apply:

```sh
VAULT=$(terraform output -raw key_vault)
az keyvault secret set --vault-name "$VAULT" --name teams-bot-app-secret --value '<the bot secret>' -o none
az keyvault secret set --vault-name "$VAULT" --name slack-bot-token --value '<the bot token>' -o none
az keyvault secret set --vault-name "$VAULT" --name alert-images-account-key \
  --value "$(az storage account keys list -n <alert images account> --query '[0].value' -o tsv)" -o none
```

```hcl
secrets_in_vault = ["teams-bot-app-secret", "slack-bot-token", "alert-images-account-key"]
```

You need Key Vault Secrets Officer for `az keyvault secret set`; the configuration gives it to whoever runs Terraform.
A secret that isn't in `secrets_in_vault` reaches the container app as the plain value `-`: a reference to a missing
secret would fail the whole revision. The app starts, and its Connections tab shows the setting as missing.

**Rotate a secret.** Set a new version (`az keyvault secret set` with the same name, or for a Terraform-written secret
the `-replace` above), then restart the revision: `az containerapp revision restart -g <resource group> -n ca-<name> --revision <revision>`
(`az containerapp revision list` names it). An app
reads the latest version when it starts.

## Monthly cost

Azure list prices, UK South, 730 hours, $1 = £0.755 (Grafana's price scales with its size, the free grant is deducted); check the Azure pricing calculator for your region and agreement.

| Item | £ a month |
| --- | --- |
| Grafana, 0.75 vCPU / 1.5 GiB always on (active rate, monthly free grant deducted) | ~41 |
| PostgreSQL Flexible B1ms with 32 GiB (MySQL B1ms with 20 GiB: ~13) | ~14 |
| Log Analytics (capped at 0.2 GB a day; the first 5 GB a month are free) | 0-2 |
| Heartbeat log alerts (optional) | ~2 |
| Key Vault (standard; a few thousand operations a month) | < 1 |
| **Total** | **~60** |

`min_replicas = 0` for Grafana is nearly free but stops alerting. Drawing the cards' images needs no container of its own: [what it costs Grafana](../../docs/notifications/graph-images.md#what-drawing-costs).

## Update an existing deployment

An earlier version took its secrets as variables. This one reads them from a Key Vault. Move them before the update
reaches the app:

1. Remove `teams_bot_app_secret`, `alert_images_account_key`, `grafana_secret_key`, `state_encryption_key` and
   `metrics_password` from `terraform.tfvars` (Terraform warns about variables it doesn't declare), after copying
   their values somewhere safe.
2. Create the vault and Terraform's secrets without touching the app:
   `terraform apply -target=azapi_resource.vault_secret -target=azapi_resource.vault_secret_kept
   -target=azapi_resource.vault_user`. (Run it again after a minute if a secret answers 403.)
3. Put your secrets in (see "Secrets") with the values you had in `terraform.tfvars`.
4. If `terraform.tfvars` had `grafana_secret_key` or `state_encryption_key` (a deployment that already has a database
   needs Grafana's default, `SW2YcwTIb9zpOOhoPsMm`), set each as a **new version** of the vault secret of its name
   (`grafana-secret-key`, `state-encryption-key`). Without it the app would use a generated key, and the secrets in
   Grafana's database or the sealed Workflow links become unreadable.
5. List your secrets in `secrets_in_vault`, then `terraform apply` (or `examples/deploy.sh`). The apps get a new
   revision that reads the vault.

The metrics password is new unless you kept the one before; nothing in this example scrapes `/metrics`.

## Deploy

Needs Terraform 1.6+, Docker with buildx, Node.js 22+, Go and mage, an existing container registry (`az acr create
--sku Basic --admin-enabled false`), the az CLI logged in with Owner (or Contributor and User Access Administrator) on
the subscription, and a storage account for the state with Storage Blob Data Contributor on it.

```sh
cd examples/azure-container-apps
cp backend.hcl.example backend.hcl            # the state's storage account (gitignored)
cp terraform.tfvars.example terraform.tfvars  # names, IP ranges, model scopes (gitignored)
terraform init -backend-config=backend.hcl
terraform apply -target=azapi_resource.vault_secret -target=azapi_resource.vault_secret_kept -target=azapi_resource.vault_user
# put your secrets into the vault and list them in secrets_in_vault (see "Secrets"), or leave that for later
cd ../.. && examples/deploy.sh azure-container-apps
```

The first apply creates the vault and writes Terraform's secrets; `deploy.sh` then builds the image and creates the
rest. Terraform's secrets can be written with the full apply too; the first command only makes the vault exist before
you put your own secrets in.

`examples/deploy.sh azure-container-apps` builds the plugin, builds the image
(`examples/image/Dockerfile`, for `linux/amd64`), pushes it tagged with the commit, writes the tag to
`image.auto.tfvars` (so a plain `terraform apply` keeps that image) and applies (it asks first; `-auto-approve` as a
second argument skips that). To run Terraform alone, use `terraform plan` and `terraform apply` in this folder, for
example `terraform apply -var 'grafana_size={cpu=1,memory_gib=2}'`.

The tfvars of a deployment next to an older one in the same subscription: `create_custom_roles = false` with the existing role IDs, and its own resource group, server name and state key. Alert rules run in every Grafana: turn the Notifications operation off in all but one (the Configuration page).

Then: `terraform output url`, and `terraform output -raw admin_password` (login `admin`). The plugin's settings come
from the environment (provisioned, read-only on its Configuration page); `image_theme` (default `dark`; `light` or `both`), `teams_images`, `slack_images` and `email_images` (default `embedded`; `linked` needs the alert images storage), and
`azure_monitor_datasource` are the optional ones. **Update:** pull, run `examples/deploy.sh azure-container-apps` again.

If Terraform says the state is locked after an interrupted run, break the lease on the state blob:
`az storage blob lease break --auth-mode login --lease-break-period 0 --account-name <account> -c <container> -b <key>`
(the values from `backend.hcl`).

The first start of a new deployment (image pull, Grafana creating its database) takes a few minutes.

## Notes

- **Database firewall:** the database server accepts connections from any Azure service (the rule 0.0.0.0, "allow
  Azure services"), because the container app's outbound addresses aren't fixed. It's protected by TLS and the
  generated password, but any Azure customer's resource can try to connect. To close this, put the database behind a
  private endpoint (or VNet integration) and the container app environment in the same VNet.
- **Grafana's secret key:** a new deployment gets a generated `GF_SECURITY_SECRET_KEY` (the vault's
  `grafana-secret-key`), so the secrets in Grafana's database aren't encrypted with Grafana's public default. A
  deployment that already has a database was made with that default, `SW2YcwTIb9zpOOhoPsMm`: put it into the vault as a
  new version of `grafana-secret-key` before the app is updated, or the secrets stored in the database become
  unreadable. Move to a key of your own only with a new database.
- **Metrics:** Grafana's `/metrics` and the plugin's `/metrics/plugins/azxmod-healthmodels-app` ask for basic auth.
  The user is `metrics_username` (default `metrics`), the password is generated (the vault's `metrics-password`).
  Read them with `curl -u "$(terraform output -raw metrics_username):$(terraform output -raw metrics_password)" "$(terraform output -raw url)/metrics"`.
  Without the password the endpoints answer 401. Nothing in this example scrapes them.
- **Alerting:** the image provisions the alert rule "Health model alert" and its Teams contact point, and the Teams bot
  (`teams_bot` and the vault's `teams-bot-app-secret`; see `teams-app/README.md`). Each owner sets its channel, or its own Workflow
  link, on its owner page. Use channels no other Grafana posts to. The cards' graph images need a storage account: `create_alert_images = true` makes one (private container `grafana-alert-images`, blobs deleted after 365 days, key written into the vault as `alert-images-account-key`, name in `terraform output alert_images`), or `alert_images` names an existing one and you put its key in the vault.
- **Alert images:** Teams limits the size of a message, and a card is sent again with every update, with up to four images, so the images can't travel inside the card. The card carries links instead: it stays small, and nobody's mailbox or chat stores each image. Set `create_alert_images = true` and Terraform makes the storage account (a private container `grafana-alert-images`, blobs deleted after 365 days) and puts its key into the vault.
- **State encryption key:** the teams' Workflow links are stored encrypted in the plugin's state. Terraform makes
  the key (32 random bytes, base64) into the vault's `state-encryption-key`, which Grafana reads as
  `GRAFANA_STATE_ENCRYPTION_KEY`; a new version of your own stays. Keep a copy: losing the key means entering the
  Workflow links again on the teams' pages; nothing else is lost.
- **Heartbeat** (with `alert_emails`): a log alert fires when "Fired Azure alerts read" is missing for 15 minutes, and
  another on "Notify for alerts failed" (except the 503 while a card's images are drawn). Expect the email 15-25
  minutes after Grafana stops.
- **Database:** MySQL with `GF_DATABASE_SSL_MODE=true` verifies the certificate against the image's CA bundle (`GF_DATABASE_CA_CERT_PATH`; Grafana also needs `GF_DATABASE_SERVER_CERT_NAME`, the server's name, or it refuses to start). SQLite
  on an Azure Files share doesn't work (SMB has no file locks). Private access (a VNet) needs a new server: the
  connectivity method can't be changed later.
- MySQL B1s (1 GiB) is refused for new servers; B1ms is the smallest.
- **Custom health models:** the image has `/etc/grafana/custom-models` (both plugin sections' `custom_models_dir`) with
  one sample model, `testdata-demo`, on Grafana's built-in TestData datasource, so a new deployment lists one custom
  model next to the Azure ones. For your own models, put their YAML files
  ([how to write one](../../docs/health-models/custom/write-a-model.md)) in `stack/models/custom/`, add a `COPY` line to
  `examples/image/Dockerfile` and deploy the rebuilt image, or mount a directory of your own (for example an Azure Files
  share) at that path. A model's signals query a Grafana
  datasource, so that datasource has to exist in this Grafana (provision it, or add it in the UI). Only the replica
  that holds the plugin's state evaluates them, so the example keeps one replica.

## Removing resources

The lock blocks deletes, and Terraform recreates it before it deletes resources removed from the configuration. So when
a change removes something:

```sh
terraform destroy -target=azapi_resource.lock
terraform apply -target=<each removed resource>
terraform apply      # everything else, and the lock again
```

A volume or storage still used by an old revision can't be deleted until that revision is deactivated (`az containerapp
revision deactivate`).
