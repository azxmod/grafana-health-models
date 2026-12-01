# A test health model for the Grafana app: "Online shop", with three commitments (entities with a health objective; one
# linked to another), a shared child, a suppressed entity and every signal kind:
#   - Storage account: an Azure resource metric (Transactions), Resource Health and a Log Analytics query (failed
#     blob reads from the account's diagnostic logs). signals.sh storage-requests triggers both.
#   - Catalog API: a Prometheus query on an Azure Monitor workspace that needs no data: a schedule from PromQL time
#     functions (Unhealthy daily 03:00-03:10 UTC, Degraded Mondays 14:00-14:30 UTC), or var.catalog_latency_ms.
#   - Web, Orders API, Order queue, Cache: a simulated Log Analytics signal (a `print` query, no data needed) that
#     turns Degraded or Unhealthy at random for 30-minute blocks, so history builds up by itself; plus external
#     signals for manual tests, set by signals.sh report (health reports expire).
# Azure alerts are configured on every commitment without action groups, so they only show in Azure Monitor.

locals {
  api = "2026-11-01"
  # The group's ID, with a dependency on the group when this workspace creates it
  rg_id = try(azapi_resource.rg[0].id, "/subscriptions/${data.azapi_client_config.current.subscription_id}/resourceGroups/${var.resource_group_name}")


  # Where the portal's Graph view draws each entity (it doesn't lay out the model itself)
  positions = {
    root          = { x = 0, y = 0 }
    checkout      = { x = -350, y = 250 }
    search        = { x = 0, y = 250 }
    reporting     = { x = 350, y = 250 }
    "orders-api"  = { x = -350, y = 500 }
    web           = { x = 0, y = 500 }
    "catalog-api" = { x = 350, y = 500 }
    queue         = { x = -525, y = 750 }
    storage       = { x = 0, y = 750 }
    cache         = { x = 525, y = 750 }
  }

  # Simulated incidents: each entity's score (0-999) is a hash of its name and the current 30-minute block, so
  # every block is Healthy, Degraded (score > 975, ~1.8 %) or Unhealthy (> 993, ~0.6 %), independently per entity.
  # Over a day that's about one incident per commitment.
  simulated = { for e in ["web", "orders-api", "queue", "cache"] : e => {
    azureLogAnalytics = {
      authenticationSetting           = azapi_resource.auth.name
      logAnalyticsWorkspaceResourceId = azapi_resource.workspace.id
      signals = [{
        name            = "simulated-incidents"
        displayName     = "Simulated incidents"
        signalKind      = "LogAnalyticsQuery"
        queryText       = "print score = hash(strcat(\"${e}\", tostring(bin(now(), 30m))), 1000)"
        timeGrain       = "PT30M"
        valueColumnName = "score"
        refreshInterval = "PT5M"
        dataUnit        = "Count"
        evaluationRules = {
          degradedRule  = { operator = "GreaterThan", threshold = 975 }
          unhealthyRule = { operator = "GreaterThan", threshold = 993 }
        }
      }]
    }
  } }

  # Entities without Azure resources of their own. The root entity is created with the model.
  entities = {
    checkout = {
      displayName     = "Checkout"
      icon            = { iconName = "UserFlow" }
      healthObjective = 99.5
      alerts = {
        degraded  = { severity = "Sev2", description = "Checkout is slow or failing for some customers." }
        unhealthy = { severity = "Sev1", description = "Customers can't complete their orders." }
      }
    }
    search = {
      displayName     = "Product search"
      icon            = { iconName = "UserFlow" }
      healthObjective = 99
      alerts = {
        unhealthy = { severity = "Sev2", description = "Customers can't search for products." }
      }
    }
    reporting = {
      displayName     = "Sales reporting"
      icon            = { iconName = "UserFlow" }
      impact          = "Limited"
      healthObjective = 95
      alerts = {
        unhealthy = { severity = "Sev3", description = "Sales reports are unavailable." }
      }
    }
    web          = { displayName = "Web frontend", icon = { iconName = "SystemComponent" } }
    "orders-api" = { displayName = "Orders API", icon = { iconName = "SystemComponent" } }
    queue        = { displayName = "Order queue", icon = { iconName = "Resource" } }
    cache        = { displayName = "Cache", icon = { iconName = "Resource" }, impact = "Suppressed" }
  }

  # parent -> children; "" is the root
  relationships = merge([for parent, children in {
    ""            = ["checkout", "search", "reporting"]
    checkout      = ["web", "orders-api"]
    search        = ["web", "catalog-api"]
    reporting     = ["search", "storage"] # commitment -> commitment
    "orders-api"  = ["storage", "queue"]
    "catalog-api" = ["storage", "cache"] # storage is shared
    } : {
    for child in children : "${parent == "" ? "root" : parent}-${child}" => {
      parent = parent == "" ? var.model_name : parent
      child  = child
    }
  }]...)

  # p95 latency in ms: 120, or 3000 daily 03:00-03:10 UTC, or 900 Mondays 14:00-14:30 UTC
  catalog_schedule = "120 + 2880 * (hour() == bool 3) * (minute() < bool 10) + 780 * (day_of_week() == bool 1) * (hour() == bool 14) * (minute() < bool 30)"

  roles = {
    reader              = "acdd72a7-3385-48ef-bd42-f606fba81ae7" # Reader: resources, metrics, Resource Health
    monitoring_reader   = "43d0d8ad-25c7-4714-9337-8ba259a9fe05" # Monitoring Reader: Log Analytics queries
    monitoring_data     = "b0d8363b-8ddd-447d-831f-62ca05bff136" # Monitoring Data Reader: Prometheus queries
    storage_blob_reader = "2a2b9908-6ea1-4ae2-8e65-a410df84e7d1" # Storage Blob Data Reader, for whoever runs signals.sh
  }
}

data "azapi_client_config" "current" {}

# The group and its lock (manage_resource_group = false when the group exists already).
moved {
  from = azapi_resource.rg
  to   = azapi_resource.rg[0]
}

moved {
  from = azapi_resource.lock
  to   = azapi_resource.lock[0]
}

resource "azapi_resource" "rg" {
  count    = var.manage_resource_group ? 1 : 0
  type     = "Microsoft.Resources/resourceGroups@2024-03-01"
  name     = var.resource_group_name
  location = var.location
  body     = {}
  tags     = { purpose = "grafana-health-models-test" }
}

# Keeps the subscription's clean-up from deleting the group. It blocks every delete inside it too (an entity or
# relationship removed from this file, terraform destroy): remove it first with
# terraform destroy -target=azapi_resource.lock[0], then run the change.
resource "azapi_resource" "lock" {
  count     = var.manage_resource_group ? 1 : 0
  type      = "Microsoft.Authorization/locks@2020-05-01"
  name      = "no-delete"
  parent_id = azapi_resource.rg[0].id
  body = {
    properties = {
      level = "CanNotDelete"
      notes = "Test health model for the Grafana app; see test-model/README.md"
    }
  }
}

# Monitored resources --------------------------------------------------------------------------------------------

resource "azapi_resource" "workspace" {
  type      = "Microsoft.OperationalInsights/workspaces@2023-09-01"
  name      = "log-${var.model_name}"
  parent_id = local.rg_id
  location  = var.location
  body = {
    properties = {
      sku             = { name = "PerGB2018" }
      retentionInDays = 30
      workspaceCapping = {
        dailyQuotaGb = 0.1 # keeps the cost at cents, whatever happens
      }
    }
  }
}

resource "azapi_resource" "monitor_workspace" {
  type      = "Microsoft.Monitor/accounts@2023-04-03"
  name      = "amw-${var.model_name}"
  parent_id = local.rg_id
  location  = var.location
  body      = {}
}

resource "azapi_resource" "storage" {
  type      = "Microsoft.Storage/storageAccounts@2023-05-01"
  name      = var.storage_account_name
  parent_id = local.rg_id
  location  = var.location
  body = {
    kind = "StorageV2"
    sku  = { name = "Standard_LRS" }
    properties = {
      accessTier            = "Hot"
      allowBlobPublicAccess = false
      allowSharedKeyAccess  = false
      minimumTlsVersion     = "TLS1_2"
    }
  }
}

resource "azapi_resource" "blob_diagnostics" {
  type      = "Microsoft.Insights/diagnosticSettings@2021-05-01-preview"
  name      = "to-log-analytics"
  parent_id = "${azapi_resource.storage.id}/blobServices/default"
  body = {
    properties = {
      workspaceId = azapi_resource.workspace.id
      # Every category, in the shape Azure returns, so Terraform sees no drift. Only reads are needed.
      logs = [for c in ["StorageRead", "StorageWrite", "StorageDelete"] : {
        category        = c
        categoryGroup   = null
        enabled         = c == "StorageRead"
        retentionPolicy = { days = 0, enabled = false }
      }]
    }
  }
}

# Health model ---------------------------------------------------------------------------------------------------

resource "azapi_resource" "model" {
  type                      = "Microsoft.CloudHealth/healthmodels@${local.api}"
  name                      = var.model_name
  parent_id                 = local.rg_id
  location                  = var.location
  schema_validation_enabled = false
  identity {
    type = "SystemAssigned"
  }
  body                   = { properties = {} }
  tags                   = var.model_tags
  response_export_values = ["identity.principalId"]
}

resource "azapi_resource" "role" {
  for_each  = { for k, v in local.roles : k => v if k != "storage_blob_reader" }
  type      = "Microsoft.Authorization/roleAssignments@2022-04-01"
  name      = uuidv5("url", "${local.rg_id}/${each.key}/${var.model_name}")
  parent_id = local.rg_id
  body = {
    properties = {
      roleDefinitionId = "/subscriptions/${data.azapi_client_config.current.subscription_id}/providers/Microsoft.Authorization/roleDefinitions/${each.value}"
      principalId      = azapi_resource.model.identity[0].principal_id
      principalType    = "ServicePrincipal"
    }
  }
}

# signals.sh storage-requests reads blobs as the signed-in user, so its requests show in the metric and the logs.
resource "azapi_resource" "blob_reader" {
  type      = "Microsoft.Authorization/roleAssignments@2022-04-01"
  name      = uuidv5("url", "${azapi_resource.storage.id}/blob-reader/${data.azapi_client_config.current.object_id}")
  parent_id = azapi_resource.storage.id
  body = {
    properties = {
      roleDefinitionId = "/subscriptions/${data.azapi_client_config.current.subscription_id}/providers/Microsoft.Authorization/roleDefinitions/${local.roles.storage_blob_reader}"
      principalId      = data.azapi_client_config.current.object_id
    }
  }
}

# The root entity comes with the model: only its position is ours (left in place on destroy)
resource "azapi_update_resource" "root_position" {
  type        = "Microsoft.CloudHealth/healthmodels/entities@${local.api}"
  resource_id = "${azapi_resource.model.id}/entities/${var.model_name}"
  body        = { properties = { canvasPosition = local.positions.root } }
}

resource "azapi_resource" "auth" {
  type                      = "Microsoft.CloudHealth/healthmodels/authenticationsettings@${local.api}"
  name                      = "model-identity"
  parent_id                 = azapi_resource.model.id
  schema_validation_enabled = false
  body = {
    properties = {
      displayName         = "Model identity"
      authenticationKind  = "ManagedIdentity"
      managedIdentityName = "SystemAssigned"
    }
  }
}

resource "azapi_resource" "entity" {
  for_each                  = local.entities
  type                      = "Microsoft.CloudHealth/healthmodels/entities@${local.api}"
  name                      = each.key
  parent_id                 = azapi_resource.model.id
  schema_validation_enabled = false
  body = { properties = merge(each.value, { canvasPosition = local.positions[each.key] },
  contains(keys(local.simulated), each.key) ? { signalGroups = local.simulated[each.key] } : {}) }
  depends_on = [azapi_resource.role]
}

resource "azapi_resource" "storage_entity" {
  type                      = "Microsoft.CloudHealth/healthmodels/entities@${local.api}"
  name                      = "storage"
  parent_id                 = azapi_resource.model.id
  schema_validation_enabled = false
  body = {
    properties = {
      displayName    = "Storage account"
      canvasPosition = local.positions.storage
      icon           = { iconName = "Resource" }
      signalGroups = {
        azureResource = {
          authenticationSetting = azapi_resource.auth.name
          azureResourceId       = azapi_resource.storage.id
          azureResourceKind     = "StorageV2"
          resourceHealth        = { enabled = "Enabled" }
          signals               = [merge(local.defined_signal["storage-transactions"], { name = "transactions" })]
        }
        azureLogAnalytics = {
          authenticationSetting           = azapi_resource.auth.name
          logAnalyticsWorkspaceResourceId = azapi_resource.workspace.id
          signals                         = [merge(local.defined_signal["storage-failed-reads"], { name = "failed-reads" })]
        }
      }
    }
  }
  depends_on = [azapi_resource.role, azapi_resource.signal_definition]
}

resource "azapi_resource" "catalog_entity" {
  type                      = "Microsoft.CloudHealth/healthmodels/entities@${local.api}"
  name                      = "catalog-api"
  parent_id                 = azapi_resource.model.id
  schema_validation_enabled = false
  body = {
    properties = {
      displayName    = "Catalog API"
      canvasPosition = local.positions["catalog-api"]
      icon           = { iconName = "SystemComponent" }
      signalGroups = {
        azureMonitorWorkspace = {
          authenticationSetting           = azapi_resource.auth.name
          azureMonitorWorkspaceResourceId = azapi_resource.monitor_workspace.id
          signals                         = [merge(local.defined_signal["catalog-p95-latency"], { name = "p95-latency" })]
        }
      }
    }
  }
  depends_on = [azapi_resource.role, azapi_resource.signal_definition]
}

resource "azapi_resource" "relationship" {
  for_each                  = local.relationships
  type                      = "Microsoft.CloudHealth/healthmodels/relationships@${local.api}"
  name                      = each.key
  parent_id                 = azapi_resource.model.id
  schema_validation_enabled = false
  body = {
    properties = {
      parentEntityName = each.value.parent
      childEntityName  = each.value.child
    }
  }
  depends_on = [azapi_resource.entity, azapi_resource.storage_entity, azapi_resource.catalog_entity]
}
