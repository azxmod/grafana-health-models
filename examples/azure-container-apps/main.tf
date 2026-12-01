# Grafana with the AzX Health Models app on Azure Container Apps:
#   - One container app with var.replicas replicas (default 1): Grafana (our image, from an existing container registry).
#     Ingress is HTTPS and allows only var.allowed_ip_ranges. Always on by default, since alert rules only run while a
#     replica is up; with var.min_replicas = 0 it scales to zero after ~5 minutes without requests, nearly free. From
#     two replicas Grafana's alerting HA runs over Redis (var.create_alerting_redis or var.alerting_redis).
#   - Grafana's database is an Azure Database for MySQL Flexible Server (Burstable B1ms, 20 GiB), or PostgreSQL
#     Flexible Server B1ms with var.database_type = "postgresql". Reachable from Azure services only (no VNet:
#     Container Apps on the consumption plan has no fixed outbound address), TLS required, a generated password.
#   - A user-assigned identity pulls the image and is the datasource's managed identity (Reader and Health Models
#     History Reader on var.health_model_scopes).
#   - A Key Vault (or the one in var.key_vault_id) holds every secret: Terraform writes the generated ones, the operator
#     the rest (var.secrets_in_vault), and the container apps read them through Key Vault references with the identity.
#   - Log Analytics for the containers' logs, and optional heartbeat log alerts by email.
#   - The plugin's own data (operations and records) is in the database `healthmodels` on the same server.

locals {
  sub        = "/subscriptions/${data.azapi_client_config.current.subscription_id}"
  plugin_ids = "azxmod-healthmodels-app,azxmod-healthmodels-datasource,azxmod-healthmodels-panel"
  image      = var.image_tag == null ? "docker.io/grafana/grafana:13.3.1" : "${local.registry}/${local.repository}:${var.image_tag}"
  registry   = data.azapi_resource.registry.output.properties.loginServer
  repository = "grafana-health-models/grafana"
  app_name   = "ca-${var.name}"
  root_url   = "https://${local.app_name}.${azapi_resource.environment.output.properties.defaultDomain}/"

  mysql = var.database_type == "mysql"
  # Grafana's [database] settings for the server var.database_type picks
  db = {
    type = local.mysql ? "mysql" : "postgres"
    # The server's name, which Grafana checks the MySQL certificate against (ssl_mode true needs server_cert_name)
    cert_name = local.mysql ? azapi_resource.mysql[0].output.properties.fullyQualifiedDomainName : ""
    host      = local.mysql ? "${azapi_resource.mysql[0].output.properties.fullyQualifiedDomainName}:3306" : "${azapi_resource.postgresql[0].output.properties.fullyQualifiedDomainName}:5432"
    name      = local.mysql ? azapi_resource.mysql_db[0].name : azapi_resource.postgresql_db[0].name
    # Grafana's ssl_mode: MySQL "true" encrypts and verifies the server certificate, PostgreSQL "require" encrypts only
    ssl = local.mysql ? "true" : "require"
    # The plugin's own database (var.plugin_database_name) on the same server: the same engine, administrator and TLS as Grafana's
    plugin_name = local.mysql ? azapi_resource.mysql_plugin_db[0].name : azapi_resource.postgresql_plugin_db[0].name
    server      = local.mysql ? azapi_resource.mysql[0].output.properties.fullyQualifiedDomainName : azapi_resource.postgresql[0].output.properties.fullyQualifiedDomainName
    port        = local.mysql ? "3306" : "5432"
  }
  bot_app_id    = try(var.teams_bot.app_id, "")
  bot_tenant_id = try(var.teams_bot.tenant_id, "")

  history_reader_role_id     = var.create_custom_roles ? azapi_resource.history_reader[0].id : var.history_reader_role_id
  alert_acknowledger_role_id = var.create_custom_roles ? try(azapi_resource.alert_acknowledger[0].id, "") : var.alert_acknowledger_role_id

  roles = {
    reader   = "acdd72a7-3385-48ef-bd42-f606fba81ae7" # Reader
    acr_pull = "7f951dda-4ed3-4680-a7ca-43fe172d538d" # AcrPull
    kv_user  = "4633458b-17de-408a-b874-0445c86b69e6" # Key Vault Secrets User
    kv_admin = "b86a8fe4-44ce-4948-aee5-eccb2c155cd7" # Key Vault Secrets Officer
  }

  # Key Vault: the one in var.key_vault_id, or the one this configuration creates
  vault_name = var.key_vault_id != null ? element(split("/", var.key_vault_id), length(split("/", var.key_vault_id)) - 1) : coalesce(var.key_vault_name, "kv-${var.name}")
  vault_id   = var.key_vault_id != null ? var.key_vault_id : azapi_resource.vault[0].id
  vault_uri  = "https://${local.vault_name}.vault.azure.net/"

  # The secrets Terraform generates and writes into the vault (below), and the ones the operator writes
  # (var.secrets_in_vault)
  generated_secrets = concat(["admin-password", "metrics-password", "db-password", "state-encryption-key", "grafana-secret-key"],
    var.create_alert_images ? ["alert-images-account-key"] : [],
  var.create_alerting_redis ? ["alerting-redis-password"] : [])
  operator_secrets = concat(["teams-bot-app-secret", "slack-bot-token"], var.create_alert_images ? [] : ["alert-images-account-key"],
  !var.create_alerting_redis && var.alerting_redis != null ? ["alerting-redis-password"] : [])

  # Grafana's alerting HA over Redis: the one this configuration creates, or var.alerting_redis
  redis_address = var.create_alerting_redis ? "${azapi_resource.redis[0].output.properties.hostName}:${azapi_resource.redis[0].output.properties.sslPort}" : try(var.alerting_redis.address, "")
  redis_tls     = var.create_alerting_redis ? true : try(var.alerting_redis.tls, true)

  # The cards' images account: the one this configuration creates (create_alert_images) or var.alert_images
  images_account   = var.create_alert_images ? azapi_resource.images[0].name : try(var.alert_images.account, "")
  images_container = var.create_alert_images ? "grafana-alert-images" : try(var.alert_images.container, "")
}

data "azapi_client_config" "current" {}

resource "azapi_resource" "rg" {
  type     = "Microsoft.Resources/resourceGroups@2024-03-01"
  name     = var.resource_group_name
  location = var.location
  body     = {}
  tags     = { purpose = "grafana-health-models" }
}

# Keeps the subscription's clean-up from deleting the group. It blocks every delete inside it too: remove it first
# with terraform destroy -target=azapi_resource.lock, then make the change; the next apply puts it back.
resource "azapi_resource" "lock" {
  type      = "Microsoft.Authorization/locks@2020-05-01"
  name      = "no-delete"
  parent_id = azapi_resource.rg.id
  body = {
    properties = {
      level = "CanNotDelete"
      notes = "Grafana for Azure health models; see README.md"
    }
  }
  # Created last, so an apply that recreates it (after terraform destroy -target=azapi_resource.lock) makes its
  # deletes first
  depends_on = [azapi_resource.grafana, azapi_resource.mysql_db, azapi_resource.mysql_azure_services,
    azapi_resource.postgresql_db, azapi_resource.postgresql_azure_services, azapi_resource.model_access,
  azapi_resource.heartbeat, azapi_resource.vault_secret, azapi_resource.vault_secret_kept, azapi_resource.vault_user]
}

# Identity -------------------------------------------------------------------------------------------------------

resource "azapi_resource" "identity" {
  type                   = "Microsoft.ManagedIdentity/userAssignedIdentities@2023-01-31"
  name                   = "id-${var.name}"
  parent_id              = azapi_resource.rg.id
  location               = var.location
  body                   = {}
  response_export_values = ["properties.principalId", "properties.clientId"]
}

# Role definitions are subscription-wide: a second deployment in the subscription sets create_custom_roles = false and
# gives the existing roles' IDs. Reader can't read history or annotations (getHistory, getSignalHistory and getDataAnnotations are actions), see plugin/src/README.md
resource "azapi_resource" "history_reader" {
  count     = var.create_custom_roles ? 1 : 0
  type      = "Microsoft.Authorization/roleDefinitions@2022-04-01"
  name      = uuidv5("url", "${local.sub}/health-models-history-reader")
  parent_id = local.sub
  body = {
    properties = {
      roleName    = "Health Models History Reader"
      description = "Read the state and signal history and the data annotations of Azure Monitor health model entities."
      type        = "CustomRole"
      permissions = [{
        actions = [
          "Microsoft.CloudHealth/healthmodels/entities/getHistory/action",
          "Microsoft.CloudHealth/healthmodels/entities/getSignalHistory/action",
          "Microsoft.CloudHealth/healthmodels/entities/getDataAnnotations/action",
        ]
        notActions = []
      }]
      assignableScopes = [local.sub]
    }
  }
}

# Acknowledging alerts from the Teams card (var.allow_acknowledge): only the alerts' state, see plugin/src/README.md
resource "azapi_resource" "alert_acknowledger" {
  count     = var.create_custom_roles && var.allow_acknowledge ? 1 : 0
  type      = "Microsoft.Authorization/roleDefinitions@2022-04-01"
  name      = uuidv5("url", "${local.sub}/health-models-alert-acknowledger")
  parent_id = local.sub
  body = {
    properties = {
      roleName    = "Health Models Alert Acknowledger"
      description = "Acknowledge the Azure Monitor alerts raised by health models (change their state)."
      type        = "CustomRole"
      permissions = [{
        actions    = ["Microsoft.AlertsManagement/alerts/changestate/action"]
        notActions = []
      }]
      assignableScopes = [local.sub]
    }
  }
}

resource "azapi_resource" "model_access" {
  for_each = { for p in setproduct(var.health_model_scopes, concat(["reader", "history"], var.allow_acknowledge ? ["acknowledge"] : [])) : "${p[1]} ${p[0]}" => {
    scope = p[0]
    role = {
      reader      = "${local.sub}/providers/Microsoft.Authorization/roleDefinitions/${local.roles.reader}"
      history     = local.history_reader_role_id
      acknowledge = local.alert_acknowledger_role_id
    }[p[1]]
  } }
  type      = "Microsoft.Authorization/roleAssignments@2022-04-01"
  name      = uuidv5("url", "${each.key}/${azapi_resource.identity.id}")
  parent_id = each.value.scope
  body = {
    properties = {
      roleDefinitionId = each.value.role
      principalId      = azapi_resource.identity.output.properties.principalId
      principalType    = "ServicePrincipal"
    }
  }
}

# Registry: shared between projects, created outside this configuration (az acr create) -------------------------

data "azapi_resource" "registry" {
  type                   = "Microsoft.ContainerRegistry/registries@2023-07-01"
  resource_id            = "${local.sub}/resourceGroups/${var.registry_resource_group}/providers/Microsoft.ContainerRegistry/registries/${var.registry_name}"
  response_export_values = ["properties.loginServer"]
}

resource "azapi_resource" "acr_pull" {
  type      = "Microsoft.Authorization/roleAssignments@2022-04-01"
  name      = uuidv5("url", "acr-pull/${azapi_resource.identity.id}")
  parent_id = data.azapi_resource.registry.id
  body = {
    properties = {
      roleDefinitionId = "${local.sub}/providers/Microsoft.Authorization/roleDefinitions/${local.roles.acr_pull}"
      principalId      = azapi_resource.identity.output.properties.principalId
      principalType    = "ServicePrincipal"
    }
  }
}

# Database ---------------------------------------------------------------------------------------------------------
# 0.0.0.0 is Azure's "allow Azure services" firewall rule: the apps' outbound addresses aren't fixed.

resource "random_password" "db" {
  length  = 32
  special = false
}

resource "azapi_resource" "mysql" {
  count     = local.mysql ? 1 : 0
  type      = "Microsoft.DBforMySQL/flexibleServers@2023-12-30"
  name      = var.database_server_name
  parent_id = azapi_resource.rg.id
  location  = var.location
  body = {
    sku = { name = "Standard_B1ms", tier = "Burstable" }
    properties = {
      version                    = "8.0.21"
      administratorLogin         = "grafana"
      administratorLoginPassword = random_password.db.result
      storage                    = { storageSizeGB = var.database_storage_gb, autoGrow = "Disabled" }
      backup                     = { backupRetentionDays = 7, geoRedundantBackup = "Disabled" }
      highAvailability           = { mode = "Disabled" }
      network                    = { publicNetworkAccess = "Enabled" }
    }
  }
  response_export_values = ["properties.fullyQualifiedDomainName"]
  lifecycle {
    ignore_changes = [body.properties.administratorLoginPassword] # write-only: Azure never returns it
  }
  timeouts {
    create = "60m"
  }
}

resource "azapi_resource" "mysql_azure_services" {
  count     = local.mysql ? 1 : 0
  type      = "Microsoft.DBforMySQL/flexibleServers/firewallRules@2023-12-30"
  name      = "AllowAllAzureServicesAndResourcesWithinAzureIps"
  parent_id = azapi_resource.mysql[0].id
  body      = { properties = { startIpAddress = "0.0.0.0", endIpAddress = "0.0.0.0" } }
}

resource "azapi_resource" "mysql_db" {
  count     = local.mysql ? 1 : 0
  type      = "Microsoft.DBforMySQL/flexibleServers/databases@2023-12-30"
  name      = "grafana"
  parent_id = azapi_resource.mysql[0].id
  body      = { properties = { charset = "utf8mb4", collation = "utf8mb4_unicode_ci" } }
}

# The plugin's own database (history the app records), beside Grafana's on the same server: no extra cost
resource "azapi_resource" "mysql_plugin_db" {
  count     = local.mysql ? 1 : 0
  type      = "Microsoft.DBforMySQL/flexibleServers/databases@2023-12-30"
  name      = var.plugin_database_name
  parent_id = azapi_resource.mysql[0].id
  body      = { properties = { charset = "utf8mb4", collation = "utf8mb4_bin" } }
}

resource "azapi_resource" "postgresql" {
  count     = local.mysql ? 0 : 1
  type      = "Microsoft.DBforPostgreSQL/flexibleServers@2024-08-01"
  name      = var.database_server_name
  parent_id = azapi_resource.rg.id
  location  = var.location
  body = {
    sku = { name = "Standard_B1ms", tier = "Burstable" }
    properties = {
      version                    = "17"
      administratorLogin         = "grafana"
      administratorLoginPassword = random_password.db.result
      authConfig                 = { passwordAuth = "Enabled", activeDirectoryAuth = "Disabled" }
      # PostgreSQL Flexible Server's storage starts at 32 GiB
      storage          = { storageSizeGB = max(32, var.database_storage_gb), autoGrow = "Disabled" }
      backup           = { backupRetentionDays = 7, geoRedundantBackup = "Disabled" }
      highAvailability = { mode = "Disabled" }
      network          = { publicNetworkAccess = "Enabled" }
    }
  }
  response_export_values = ["properties.fullyQualifiedDomainName"]
  lifecycle {
    ignore_changes = [body.properties.administratorLoginPassword]
  }
  timeouts {
    create = "60m"
  }
}

resource "azapi_resource" "postgresql_azure_services" {
  count     = local.mysql ? 0 : 1
  type      = "Microsoft.DBforPostgreSQL/flexibleServers/firewallRules@2024-08-01"
  name      = "AllowAllAzureServicesAndResourcesWithinAzureIps"
  parent_id = azapi_resource.postgresql[0].id
  body      = { properties = { startIpAddress = "0.0.0.0", endIpAddress = "0.0.0.0" } }
}

resource "azapi_resource" "postgresql_db" {
  count     = local.mysql ? 0 : 1
  type      = "Microsoft.DBforPostgreSQL/flexibleServers/databases@2024-08-01"
  name      = "grafana"
  parent_id = azapi_resource.postgresql[0].id
  body      = { properties = { charset = "UTF8", collation = "en_US.utf8" } }
}

resource "azapi_resource" "postgresql_plugin_db" {
  count     = local.mysql ? 0 : 1
  type      = "Microsoft.DBforPostgreSQL/flexibleServers/databases@2024-08-01"
  name      = var.plugin_database_name
  parent_id = azapi_resource.postgresql[0].id
  body      = { properties = { charset = "UTF8", collation = "en_US.utf8" } }
}

# Container Apps ---------------------------------------------------------------------------------------------------

resource "azapi_resource" "logs" {
  type      = "Microsoft.OperationalInsights/workspaces@2023-09-01"
  name      = "log-${var.name}"
  parent_id = azapi_resource.rg.id
  location  = var.location
  body = {
    properties = {
      sku              = { name = "PerGB2018" }
      retentionInDays  = 30
      workspaceCapping = { dailyQuotaGb = 0.2 }
    }
  }
  response_export_values = ["properties.customerId"]
}

resource "azapi_resource_action" "logs_keys" {
  type                             = "Microsoft.OperationalInsights/workspaces@2020-08-01"
  resource_id                      = azapi_resource.logs.id
  action                           = "sharedKeys"
  sensitive_response_export_values = ["primarySharedKey"]
}

resource "azapi_resource" "environment" {
  type      = "Microsoft.App/managedEnvironments@2024-03-01"
  name      = "cae-${var.name}"
  parent_id = azapi_resource.rg.id
  location  = var.location
  body = {
    properties = {
      # The apps' traffic inside the environment is encrypted with TLS by Container Apps
      peerTrafficConfiguration = { encryption = { enabled = true } }
      appLogsConfiguration = {
        destination = "log-analytics"
        logAnalyticsConfiguration = {
          customerId = azapi_resource.logs.output.properties.customerId
          sharedKey  = azapi_resource_action.logs_keys.sensitive_output.primarySharedKey
        }
      }
    }
  }
  response_export_values = ["properties.defaultDomain"]
}

# Alert images storage ----------------------------------------------------------------------------------------------
# The account for the cards' graph images when create_alert_images is set: private container, blobs deleted after
# 365 days, its key written into the vault (alert-images-account-key) like the generated secrets.

resource "azapi_resource" "images" {
  count     = var.create_alert_images ? 1 : 0
  type      = "Microsoft.Storage/storageAccounts@2023-05-01"
  name      = substr("st${replace(lower(var.name), "/[^a-z0-9]/", "")}${substr(sha1(azapi_resource.rg.id), 0, 6)}", 0, 24)
  parent_id = azapi_resource.rg.id
  location  = var.location
  body = {
    kind = "StorageV2"
    sku  = { name = "Standard_LRS" }
    properties = {
      supportsHttpsTrafficOnly = true
      minimumTlsVersion        = "TLS1_2"
      allowBlobPublicAccess    = false
    }
  }
}

resource "azapi_resource" "images_container" {
  count     = var.create_alert_images ? 1 : 0
  type      = "Microsoft.Storage/storageAccounts/blobServices/containers@2023-05-01"
  name      = "grafana-alert-images"
  parent_id = "${azapi_resource.images[0].id}/blobServices/default"
  body      = { properties = { publicAccess = "None" } }
}

resource "azapi_resource" "images_lifecycle" {
  count     = var.create_alert_images ? 1 : 0
  type      = "Microsoft.Storage/storageAccounts/managementPolicies@2023-05-01"
  name      = "default"
  parent_id = azapi_resource.images[0].id
  body = {
    properties = {
      policy = {
        rules = [{
          name    = "delete-after-365-days"
          enabled = true
          type    = "Lifecycle"
          definition = {
            filters = { blobTypes = ["blockBlob"] }
            actions = { baseBlob = { delete = { daysAfterModificationGreaterThan = 365 } } }
          }
        }]
      }
    }
  }
}

resource "azapi_resource_action" "images_keys" {
  count                            = var.create_alert_images ? 1 : 0
  type                             = "Microsoft.Storage/storageAccounts@2023-05-01"
  resource_id                      = azapi_resource.images[0].id
  action                           = "listKeys"
  method                           = "POST"
  sensitive_response_export_values = ["keys"]
}

# Redis for Grafana's alerting HA -----------------------------------------------------------------------------------
# Replicas share Grafana's alert state (silences, the notification log) through Redis: Container Apps gives the
# replicas no addresses of their own for Grafana's gossip. TLS only (port 6380), reachable from the internet with its
# key: the apps' outbound addresses aren't fixed, as for the database. Its key is the secret alerting-redis-password.

resource "azapi_resource" "redis" {
  count                  = var.create_alerting_redis ? 1 : 0
  type                   = "Microsoft.Cache/redis@2023-08-01"
  name                   = "redis-${var.name}"
  parent_id              = azapi_resource.rg.id
  location               = var.location
  response_export_values = ["properties.hostName", "properties.sslPort"]
  body = {
    properties = {
      sku                 = { name = var.alerting_redis_sku, family = "C", capacity = 0 }
      enableNonSslPort    = false
      minimumTlsVersion   = "1.2"
      publicNetworkAccess = "Enabled"
    }
  }
}

resource "azapi_resource_action" "redis_keys" {
  count                            = var.create_alerting_redis ? 1 : 0
  type                             = "Microsoft.Cache/redis@2023-08-01"
  resource_id                      = azapi_resource.redis[0].id
  action                           = "listKeys"
  method                           = "POST"
  sensitive_response_export_values = ["primaryKey"]
}

# Key Vault ---------------------------------------------------------------------------------------------------------
# Every secret lives here, none in terraform.tfvars. Terraform writes the generated ones; the operator puts the others
# in (az keyvault secret set, README.md) and lists them in var.secrets_in_vault.

resource "azapi_resource" "vault" {
  count     = var.key_vault_id == null ? 1 : 0
  type      = "Microsoft.KeyVault/vaults@2023-07-01"
  name      = local.vault_name
  parent_id = azapi_resource.rg.id
  location  = var.location
  body = {
    properties = {
      tenantId                  = data.azapi_client_config.current.tenant_id
      sku                       = { family = "A", name = "standard" }
      enableRbacAuthorization   = true
      enableSoftDelete          = true
      softDeleteRetentionInDays = 7
      enablePurgeProtection     = true
      publicNetworkAccess       = "Enabled" # the apps' outbound addresses aren't fixed
      networkAcls               = { defaultAction = "Allow", bypass = "AzureServices" }
    }
  }
}

# The apps' identity reads the secrets through the references
resource "azapi_resource" "vault_user" {
  type      = "Microsoft.Authorization/roleAssignments@2022-04-01"
  name      = uuidv5("url", "kv-user/${local.vault_id}/${azapi_resource.identity.id}")
  parent_id = local.vault_id
  body = {
    properties = {
      roleDefinitionId = "${local.sub}/providers/Microsoft.Authorization/roleDefinitions/${local.roles.kv_user}"
      principalId      = azapi_resource.identity.output.properties.principalId
      principalType    = "ServicePrincipal"
    }
  }
}

# Whoever runs Terraform writes the generated secrets, and can put the operator's. A new assignment takes a minute or
# two to reach the vault: if an apply stops with 403 on a secret, run it again.
resource "azapi_resource" "vault_officer" {
  type      = "Microsoft.Authorization/roleAssignments@2022-04-01"
  name      = uuidv5("url", "kv-officer/${local.vault_id}/${data.azapi_client_config.current.object_id}")
  parent_id = local.vault_id
  body = {
    properties = {
      roleDefinitionId = "${local.sub}/providers/Microsoft.Authorization/roleDefinitions/${local.roles.kv_admin}"
      principalId      = data.azapi_client_config.current.object_id
    }
  }
}

# The key that encrypts the teams' Workflow links in the plugin's state (the plugin's stateEncryptionKey)
resource "random_id" "state_encryption_key" {
  byte_length = 32
}

# Grafana's own secret_key (GF_SECURITY_SECRET_KEY), which encrypts the secrets in its database; without one Grafana
# uses a built-in default that is public. A new deployment gets a generated key. Changing it on a database that exists
# makes the secrets stored in it unreadable: a deployment from before puts Grafana's default key into the vault as a
# new version of grafana-secret-key before its app is updated (README.md).
resource "random_password" "secret_key" {
  length  = 32
  special = false
}

resource "random_password" "admin" {
  length  = 24
  special = false
}

resource "random_password" "metrics" {
  length  = 24
  special = false
}

locals {
  # Written again whenever the generated value changes (terraform apply -replace=random_password.metrics)
  tracked_secrets = merge({
    admin-password   = random_password.admin.result
    metrics-password = random_password.metrics.result
    db-password      = random_password.db.result
    },
    # the images account's key, when this configuration creates the account
    var.create_alert_images ? { alert-images-account-key = azapi_resource_action.images_keys[0].sensitive_output.keys[0].value } : {},
    # the alerting Redis' key, when this configuration creates the cache
    var.create_alerting_redis ? { alerting-redis-password = azapi_resource_action.redis_keys[0].sensitive_output.primaryKey } : {}
  )
  # Written once: a later version put in manually stays (a key of your own, the key of a database that exists)
  kept_secrets = {
    state-encryption-key = random_id.state_encryption_key.b64_std
    grafana-secret-key   = random_password.secret_key.result
  }
}

resource "azapi_resource" "vault_secret" {
  for_each       = nonsensitive(toset(keys(local.tracked_secrets)))
  type           = "Microsoft.KeyVault/vaults/secrets@2023-07-01"
  name           = each.key
  parent_id      = local.vault_id
  body           = { properties = { contentType = "text/plain" } }
  sensitive_body = { properties = { value = local.tracked_secrets[each.key] } }
  depends_on     = [azapi_resource.vault_officer]
}

resource "azapi_resource" "vault_secret_kept" {
  for_each       = nonsensitive(toset(keys(local.kept_secrets)))
  type           = "Microsoft.KeyVault/vaults/secrets@2023-07-01"
  name           = each.key
  parent_id      = local.vault_id
  body           = { properties = { contentType = "text/plain" } }
  sensitive_body = { properties = { value = local.kept_secrets[each.key] } }
  depends_on     = [azapi_resource.vault_officer]
  lifecycle {
    ignore_changes = [sensitive_body]
  }
}

# The apps' secrets are references to the vault's secrets of the same name (no version: the latest; a new version
# reaches an app when its revision restarts). A reference to a secret that isn't in the vault fails the whole revision,
# so an operator's secret is a reference only once var.secrets_in_vault lists it, and "-" until then: the app starts and
# the plugin's Connections tab shows the setting as missing.
locals {
  app_secrets = concat(
    [for n in concat(local.generated_secrets, [for o in local.operator_secrets : o if contains(var.secrets_in_vault, o)]) : {
      name        = n
      keyVaultUrl = "${local.vault_uri}secrets/${n}"
      identity    = azapi_resource.identity.id
    }],
    [for o in local.operator_secrets : { name = o, value = "-" } if !contains(var.secrets_in_vault, o)],
  )
}

resource "azapi_resource" "grafana" {
  type      = "Microsoft.App/containerApps@2024-03-01"
  name      = local.app_name
  parent_id = azapi_resource.rg.id
  location  = var.location
  identity {
    type         = "UserAssigned"
    identity_ids = [azapi_resource.identity.id]
  }
  body = {
    properties = {
      environmentId = azapi_resource.environment.id
      configuration = {
        activeRevisionsMode = "Single"
        ingress = {
          external      = true
          targetPort    = 3000
          transport     = "Auto"
          allowInsecure = false
          ipSecurityRestrictions = [for name, cidr in var.allowed_ip_ranges : {
            name           = name
            action         = "Allow"
            ipAddressRange = cidr
          }]
        }
        registries = [{ server = local.registry, identity = azapi_resource.identity.id }]
        secrets    = local.app_secrets
      }
      template = {
        scale = {
          minReplicas = var.min_replicas == 0 ? 0 : var.replicas
          maxReplicas = var.replicas
          rules       = [{ name = "http", http = { metadata = { concurrentRequests = "50" } } }]
        }
        containers = [
          {
            name      = "grafana"
            image     = local.image
            resources = { cpu = var.grafana_size.cpu, memory = "${var.grafana_size.memory_gib}Gi" }
            env = concat([
              { name = "GF_SERVER_ROOT_URL", value = local.root_url },
              { name = "GF_SECURITY_ADMIN_USER", value = "admin" },
              { name = "GF_SECURITY_ADMIN_PASSWORD", secretRef = "admin-password" },
              { name = "GF_SECURITY_COOKIE_SECURE", value = "true" },
              { name = "GF_METRICS_BASIC_AUTH_USERNAME", value = var.metrics_username },
              { name = "GF_METRICS_BASIC_AUTH_PASSWORD", secretRef = "metrics-password" },
              { name = "GF_DATABASE_TYPE", value = local.db.type },
              { name = "GF_DATABASE_HOST", value = local.db.host },
              { name = "GF_DATABASE_NAME", value = local.db.name },
              { name = "GF_DATABASE_USER", value = "grafana" },
              { name = "GF_DATABASE_PASSWORD", secretRef = "db-password" },
              { name = "GF_DATABASE_SSL_MODE", value = local.db.ssl },
              { name = "GF_DATABASE_CA_CERT_PATH", value = "/etc/ssl/certs/ca-certificates.crt" },
              { name = "GF_DATABASE_SERVER_CERT_NAME", value = local.db.cert_name },
              { name = "GF_USERS_ALLOW_SIGN_UP", value = "false" },
              { name = "GF_AUTH_ANONYMOUS_ENABLED", value = "false" },
              { name = "GF_ANALYTICS_REPORTING_ENABLED", value = "false" },
              { name = "GF_PLUGINS_ALLOW_LOADING_UNSIGNED_PLUGINS", value = local.plugin_ids },
              # The app's managed service account and its local Grafana URL: ../image/grafana.ini
              # The datasource's managed identity (authType msi), forwarded to the plugin
              { name = "GF_AZURE_MANAGED_IDENTITY_ENABLED", value = "true" },
              { name = "GF_AZURE_MANAGED_IDENTITY_CLIENT_ID", value = azapi_resource.identity.output.properties.clientId },
              { name = "GF_AZURE_FORWARD_SETTINGS_TO_PLUGINS", value = "azxmod-healthmodels-datasource,azxmod-healthmodels-app" },
              # The Teams Workflow link (provisioned into the app plugin's settings; used without the bot)
              # The Teams bot, when set (provisioned into the app plugin's settings; each team's channel is on its Team page)
              { name = "GRAFANA_TEAMS_BOT_APP_ID", value = local.bot_app_id },
              { name = "GRAFANA_TEAMS_BOT_TENANT_ID", value = local.bot_tenant_id },
              { name = "GRAFANA_TEAMS_TENANT_ID", value = var.teams_tenant_id == null ? "" : var.teams_tenant_id },
              { name = "GRAFANA_TEAMS_BOT_APP_SECRET", secretRef = "teams-bot-app-secret" },
              # The Slack app's bot token (slack-app/README.md), when set; each team's channel is on its Team page
              { name = "GRAFANA_SLACK_BOT_TOKEN", secretRef = "slack-bot-token" },
              { name = "GRAFANA_STATE_ENCRYPTION_KEY", secretRef = "state-encryption-key" },
              # The plugin's own database: healthmodels on Grafana's server
              { name = "GRAFANA_DB_ENGINE", value = local.db.type },
              { name = "GRAFANA_DB_HOST", value = local.db.server },
              { name = "GRAFANA_DB_PORT", value = local.db.port },
              { name = "GRAFANA_DB_NAME", value = local.db.plugin_name },
              { name = "GRAFANA_DB_USER", value = "grafana" },
              { name = "GRAFANA_DB_PASSWORD", secretRef = "db-password" },
              { name = "GRAFANA_DB_SSL_MODE", value = local.db.ssl },
              { name = "GF_SECURITY_SECRET_KEY", secretRef = "grafana-secret-key" },
              { name = "GRAFANA_ALERT_EMAILS", value = "alerts@example.invalid" },
              # The cards' graph images: where the app uploads them (provisioned into the app plugin's settings; none: no image)
              { name = "GF_EXTERNAL_IMAGE_STORAGE_AZURE_BLOB_ACCOUNT_NAME", value = local.images_account },
              { name = "GF_EXTERNAL_IMAGE_STORAGE_AZURE_BLOB_CONTAINER_NAME", value = local.images_container },
              { name = "GF_EXTERNAL_IMAGE_STORAGE_AZURE_BLOB_ACCOUNT_KEY", secretRef = "alert-images-account-key" },
              # Another provisioned setting: the Azure Monitor datasource the signals link to
              { name = "GRAFANA_AZURE_MONITOR_DATASOURCE", value = var.azure_monitor_datasource },
              { name = "GRAFANA_RENDERING_IMAGE_THEME", value = var.image_theme },
              { name = "GRAFANA_TEAMS_IMAGES", value = var.teams_images },
              { name = "GRAFANA_SLACK_IMAGES", value = var.slack_images },
              { name = "GRAFANA_EMAIL_IMAGES", value = var.email_images },
              ],
              # Alerting HA over Redis (unified_alerting.ha_redis_*): with it Grafana ignores ha_peers
              local.redis_address == "" ? [] : [
                { name = "GF_UNIFIED_ALERTING_HA_REDIS_ADDRESS", value = local.redis_address },
                { name = "GF_UNIFIED_ALERTING_HA_REDIS_PASSWORD", secretRef = "alerting-redis-password" },
                { name = "GF_UNIFIED_ALERTING_HA_REDIS_TLS_ENABLED", value = tostring(local.redis_tls) },
            ])
          },
        ]
      }
    }
  }
  depends_on = [azapi_resource.acr_pull, azapi_resource.mysql_azure_services, azapi_resource.postgresql_azure_services,
  azapi_resource.vault_user, azapi_resource.vault_secret, azapi_resource.vault_secret_kept]
  lifecycle {
    # Replicas that don't share their alert state each send every notification
    precondition {
      condition     = var.replicas == 1 || local.redis_address != ""
      error_message = "replicas above 1 need Redis for Grafana's alerting HA: create_alerting_redis = true, or alerting_redis for an existing one."
    }
    precondition {
      condition     = !(var.create_alerting_redis && var.alerting_redis != null)
      error_message = "create_alerting_redis and alerting_redis are alternatives."
    }
  }
}

# Heartbeat --------------------------------------------------------------------------------------------------------
# Watches Grafana's alerting from outside it, by email: the datasource logs firedAlertsHeartbeat ("Fired Azure
# alerts read") each time the alert rule's query succeeds, once a minute. No such line for 15 minutes means Grafana
# is down, the rule isn't running or it can't read Azure. A second alert fires when Grafana gives up posting a
# notification (Teams unreachable, the Workflow link revoked).

locals {
  heartbeat = length(var.alert_emails) > 0
  heartbeat_rules = {
    "grafana-alerting-stopped" = {
      title       = "Grafana: health model alerting stopped"
      description = "No successful health model alert evaluation in Grafana for 15 minutes: Grafana is down, the rule isn't running, or Grafana can't read Azure. Teams gets no health model alerts meanwhile."
      severity    = 1
      search      = "Fired Azure alerts read"
      exclude     = ""
      operator    = "LessThan"
      threshold   = 1
      window      = "PT15M"
    }
    "grafana-notification-failed" = {
      title       = "Grafana: a notification couldn't be delivered"
      description = "Grafana gave up posting a health model alert (Teams or the Workflow link failing). See Grafana's console logs for \"Notify for alerts failed\"."
      severity    = 2
      search      = "Notify for alerts failed"
      # The app's 503 while a card's images are drawn and uploaded (pkg/engine/notify delivery.go notReady): Grafana logs it as a failure and
      # sends the notification again on its next flush, which posts the card
      exclude   = "the card's images are still rendering"
      operator  = "GreaterThan"
      threshold = 0
      window    = "PT5M"
    }
  }
}

resource "azapi_resource" "alert_emails" {
  count     = local.heartbeat ? 1 : 0
  type      = "Microsoft.Insights/actionGroups@2023-01-01"
  name      = "ag-${var.name}"
  parent_id = azapi_resource.rg.id
  location  = "Global"
  body = {
    properties = {
      groupShortName = substr(var.name, 0, 12)
      enabled        = true
      emailReceivers = [for i, e in var.alert_emails : {
        name                 = "email-${i}"
        emailAddress         = e
        useCommonAlertSchema = true
      }]
    }
  }
}

resource "azapi_resource" "heartbeat" {
  for_each  = local.heartbeat ? local.heartbeat_rules : {}
  type      = "Microsoft.Insights/scheduledQueryRules@2023-12-01"
  name      = each.key
  parent_id = azapi_resource.rg.id
  location  = var.location
  body = {
    kind = "LogAlert"
    properties = {
      displayName         = each.value.title
      description         = each.value.description
      severity            = each.value.severity
      enabled             = true
      scopes              = [azapi_resource.logs.id]
      evaluationFrequency = "PT5M"
      windowSize          = each.value.window
      autoMitigate        = true
      criteria = {
        allOf = [{
          query           = "ContainerAppConsoleLogs_CL | where ContainerAppName_s == \"${local.app_name}\" and Log_s has \"${each.value.search}\"${each.value.exclude == "" ? "" : " and Log_s !has \"${each.value.exclude}\""}"
          timeAggregation = "Count"
          operator        = each.value.operator
          threshold       = each.value.threshold
          failingPeriods  = { numberOfEvaluationPeriods = 1, minFailingPeriodsToAlert = 1 }
        }]
      }
      actions = { actionGroups = [azapi_resource.alert_emails[0].id] }
    }
  }
}
