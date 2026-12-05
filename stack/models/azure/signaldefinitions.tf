# Signal definitions, one of each kind: the Storage account's metric and log signals and the Catalog API's Prometheus
# signal reference them by signalDefinitionName and take their query from them (the entities keep display name,
# unit and thresholds). The recordings (plugin/pkg/engine/sources/azure/testdata/recorded/) cover the definitions this way.

locals {
  signal_definitions = {
    storage-transactions = {
      signalKind      = "AzureResourceMetric"
      displayName     = "Transactions (5 min)"
      metricNamespace = "Microsoft.Storage/storageAccounts"
      metricName      = "Transactions"
      timeGrain       = "PT5M"
      aggregationType = "Total"
      refreshInterval = "PT1M"
      dataUnit        = "Count"
      evaluationRules = {
        degradedRule  = { operator = "GreaterThan", threshold = 100 }
        unhealthyRule = { operator = "GreaterThan", threshold = 500 }
      }
    }
    storage-failed-reads = {
      signalKind      = "LogAnalyticsQuery"
      displayName     = "Failed blob reads (5 min)"
      queryText       = "StorageBlobLogs | where StatusCode == 404 | summarize failed = count()"
      timeGrain       = "PT5M"
      valueColumnName = "failed"
      refreshInterval = "PT1M"
      dataUnit        = "Count"
      evaluationRules = {
        degradedRule  = { operator = "GreaterThan", threshold = 5 }
        unhealthyRule = { operator = "GreaterThan", threshold = 20 }
      }
    }
    catalog-p95-latency = {
      signalKind      = "PrometheusMetricsQuery"
      displayName     = "p95 latency"
      queryText       = var.catalog_latency_ms != null ? "vector(${var.catalog_latency_ms})" : local.catalog_schedule
      timeGrain       = "PT5M"
      refreshInterval = "PT1M"
      dataUnit        = "MilliSeconds"
      evaluationRules = {
        degradedRule  = { operator = "GreaterThan", threshold = 500 }
        unhealthyRule = { operator = "GreaterThan", threshold = 2000 }
      }
    }
  }
}

resource "azapi_resource" "signal_definition" {
  for_each                  = local.signal_definitions
  type                      = "Microsoft.CloudHealth/healthmodels/signaldefinitions@${local.api}"
  name                      = each.key
  parent_id                 = azapi_resource.model.id
  schema_validation_enabled = false
  body                      = { properties = each.value }
}

# An entity's signal that takes its query from a definition
locals {
  defined_signal = { for k, d in local.signal_definitions : k => {
    signalKind           = d.signalKind
    signalDefinitionName = k
    displayName          = d.displayName
    dataUnit             = d.dataUnit
    evaluationRules      = d.evaluationRules
  } }
}
