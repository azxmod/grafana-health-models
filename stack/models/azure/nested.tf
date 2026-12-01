# A nested health model: "Payments", its own model in the same group, added to the Online shop model as an Azure
# resource entity (Microsoft's "Nested health models": the parent uses the nested model's root state for rollup).
# Checkout depends on it, so a failure in the nested model turns Checkout (a commitment) Unhealthy by itself. The
# nested model has one commitment of its own, Card payments (health objective, Azure alerts), above Payment gateway
# and Fraud check. Both leaves have a simulated-incidents signal like the main model's leaves (no data needed,
# Healthy between the random incidents) and take manual reports: signals.sh report gateway|fraud ...

locals {
  nested_name = "${var.model_name}-payments"
  nested_positions = {
    root    = { x = 0, y = 0 }
    card    = { x = 0, y = 250 }
    gateway = { x = -175, y = 500 }
    fraud   = { x = 175, y = 500 }
  }
  nested_entities = {
    gateway = { displayName = "Payment gateway", icon = { iconName = "SystemComponent" } }
    fraud   = { displayName = "Fraud check", icon = { iconName = "SystemComponent" } }
  }

  # The simulated incidents of main.tf, for the nested leaves (the score hashes the entity's name)
  nested_simulated = { for e in keys(local.nested_entities) : e => {
    azureLogAnalytics = {
      authenticationSetting           = azapi_resource.nested_auth.name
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
}

resource "azapi_resource" "nested_model" {
  type                      = "Microsoft.CloudHealth/healthmodels@${local.api}"
  name                      = local.nested_name
  parent_id                 = local.rg_id
  location                  = var.location
  schema_validation_enabled = false
  identity {
    type = "SystemAssigned"
  }
  body                   = { properties = {} }
  tags                   = merge(var.model_tags, { "azx-owner" = "platform" }) # the owner tag the app's fixtures show
  response_export_values = ["identity.principalId"]
}

# The nested model's own identity reads the Log Analytics workspace for the simulated signals.
resource "azapi_resource" "nested_role" {
  type      = "Microsoft.Authorization/roleAssignments@2022-04-01"
  name      = uuidv5("url", "${local.rg_id}/monitoring_reader/${local.nested_name}")
  parent_id = local.rg_id
  body = {
    properties = {
      roleDefinitionId = "/subscriptions/${data.azapi_client_config.current.subscription_id}/providers/Microsoft.Authorization/roleDefinitions/${local.roles.monitoring_reader}"
      principalId      = azapi_resource.nested_model.identity[0].principal_id
      principalType    = "ServicePrincipal"
    }
  }
}

resource "azapi_resource" "nested_auth" {
  type                      = "Microsoft.CloudHealth/healthmodels/authenticationsettings@${local.api}"
  name                      = "model-identity"
  parent_id                 = azapi_resource.nested_model.id
  schema_validation_enabled = false
  body = {
    properties = {
      displayName         = "Model identity"
      authenticationKind  = "ManagedIdentity"
      managedIdentityName = "SystemAssigned"
    }
  }
}

resource "azapi_update_resource" "nested_root" {
  type        = "Microsoft.CloudHealth/healthmodels/entities@${local.api}"
  resource_id = "${azapi_resource.nested_model.id}/entities/${local.nested_name}"
  body = { properties = {
    canvasPosition = local.nested_positions.root
    alerts         = { unhealthy = { severity = "Sev2", description = "Customers can't pay." } }
  } }
}

resource "azapi_resource" "nested_entity" {
  for_each                  = local.nested_entities
  type                      = "Microsoft.CloudHealth/healthmodels/entities@${local.api}"
  name                      = each.key
  parent_id                 = azapi_resource.nested_model.id
  schema_validation_enabled = false
  body = { properties = merge(each.value, {
    canvasPosition = local.nested_positions[each.key]
    signalGroups   = local.nested_simulated[each.key]
  }) }
  depends_on = [azapi_resource.nested_role]
}

# The nested model's commitment: Payment gateway and Fraud check are its children (and, as before, the root's).
resource "azapi_resource" "nested_card" {
  type                      = "Microsoft.CloudHealth/healthmodels/entities@${local.api}"
  name                      = "card-payments"
  parent_id                 = azapi_resource.nested_model.id
  schema_validation_enabled = false
  body = { properties = {
    displayName     = "Card payments"
    canvasPosition  = local.nested_positions.card
    icon            = { iconName = "UserFlow" }
    healthObjective = 99
    alerts = {
      degraded  = { severity = "Sev2", description = "Card payments are slow or failing for some customers." }
      unhealthy = { severity = "Sev1", description = "Customers can't pay by card." }
    }
  } }
}

resource "azapi_resource" "nested_card_relationship" {
  for_each                  = local.nested_entities
  type                      = "Microsoft.CloudHealth/healthmodels/relationships@${local.api}"
  name                      = "card-payments-${each.key}"
  parent_id                 = azapi_resource.nested_model.id
  schema_validation_enabled = false
  body = { properties = {
    parentEntityName = "card-payments"
    childEntityName  = each.key
  } }
  depends_on = [azapi_resource.nested_entity, azapi_resource.nested_card]
}

resource "azapi_resource" "nested_root_card" {
  type                      = "Microsoft.CloudHealth/healthmodels/relationships@${local.api}"
  name                      = "root-card-payments"
  parent_id                 = azapi_resource.nested_model.id
  schema_validation_enabled = false
  body = { properties = {
    parentEntityName = local.nested_name
    childEntityName  = "card-payments"
  } }
  depends_on = [azapi_resource.nested_card]
}

resource "azapi_resource" "nested_relationship" {
  for_each                  = local.nested_entities
  type                      = "Microsoft.CloudHealth/healthmodels/relationships@${local.api}"
  name                      = "root-${each.key}"
  parent_id                 = azapi_resource.nested_model.id
  schema_validation_enabled = false
  body = { properties = {
    parentEntityName = local.nested_name
    childEntityName  = each.key
  } }
  depends_on = [azapi_resource.nested_entity]
}

# In the Online shop model: the Payments model as an Azure resource entity, a child of Checkout. The model's
# identity reads it through its Reader role on the group.
resource "azapi_resource" "payments_entity" {
  type                      = "Microsoft.CloudHealth/healthmodels/entities@${local.api}"
  name                      = "payments"
  parent_id                 = azapi_resource.model.id
  schema_validation_enabled = false
  body = {
    properties = {
      displayName    = "Payments"
      canvasPosition = { x = -700, y = 500 }
      icon           = { iconName = "SystemComponent" }
      signalGroups = {
        azureResource = {
          authenticationSetting = azapi_resource.auth.name
          azureResourceId       = azapi_resource.nested_model.id
        }
      }
    }
  }
  depends_on = [azapi_resource.role]
}

resource "azapi_resource" "payments_relationship" {
  type                      = "Microsoft.CloudHealth/healthmodels/relationships@${local.api}"
  name                      = "checkout-payments"
  parent_id                 = azapi_resource.model.id
  schema_validation_enabled = false
  body = { properties = {
    parentEntityName = "checkout"
    childEntityName  = "payments"
  } }
  depends_on = [azapi_resource.payments_entity, azapi_resource.entity]
}
