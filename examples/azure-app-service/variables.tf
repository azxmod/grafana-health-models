variable "subscription_id" {
  type        = string
  default     = null
  description = "Subscription to deploy into. Default: the az CLI's current subscription."
}

variable "resource_group_name" {
  type        = string
  description = "A new resource group for Grafana alone. It gets a CanNotDelete lock."
}

variable "location" {
  type    = string
  default = "uksouth"
}

variable "name" {
  type        = string
  default     = "grafana-hm"
  description = "Base of the resource names: app-<name>, asp-<name>, vnet-<name>, id-<name>."
}

variable "registry_name" {
  type        = string
  description = "An existing container registry (this configuration doesn't create it): az acr create --sku Basic --admin-enabled false."
}

variable "registry_resource_group" {
  type        = string
  description = "Resource group of the registry."
}

variable "database_type" {
  type        = string
  default     = "postgresql"
  description = "Grafana's database: \"postgresql\" (Azure Database for PostgreSQL Flexible Server 17, Burstable B1ms) or \"mysql\" (MySQL Flexible Server 8.0, Burstable B1ms)."
  validation {
    condition     = contains(["mysql", "postgresql"], var.database_type)
    error_message = "mysql or postgresql."
  }
}

variable "database_server_name" {
  type        = string
  description = "Globally unique database server name (3-63 lowercase letters, digits and hyphens)."
}

variable "plugin_database_name" {
  type        = string
  default     = "healthmodels"
  description = "Name of the plugin's own database on Grafana's database server (same engine, administrator and TLS)."
}

variable "database_storage_gb" {
  type        = number
  default     = 32
  description = "Storage of the database server (GiB). It can't shrink. PostgreSQL's minimum is 32, which it uses when this is lower; MySQL takes 20 or more."
}

variable "image_tag" {
  type        = string
  default     = null
  description = "Tag of the Grafana image in the registry (deploy.sh sets it). Null: the stock Grafana image, before the first build."
}

variable "allowed_ip_ranges" {
  type        = map(string)
  description = "Who may reach Grafana: name => CIDR (for example { vpn = \"203.0.113.10/32\" }). Everything else is denied."
}

variable "health_model_scopes" {
  type        = list(string)
  default     = []
  description = "Scopes (subscriptions or resource groups) holding the health models Grafana may read. Its identity gets Reader and the Health Models History Reader role on each."
}

variable "create_custom_roles" {
  type        = bool
  default     = true
  description = "Create the custom roles (Health Models History Reader, and with allow_acknowledge the Alert Acknowledger). Role definitions are subscription-wide: if another deployment already created them, set false and give history_reader_role_id (and alert_acknowledger_role_id)."
}

variable "history_reader_role_id" {
  type        = string
  default     = ""
  description = "With create_custom_roles = false: the full resource ID of the existing Health Models History Reader role definition (/subscriptions/<id>/providers/Microsoft.Authorization/roleDefinitions/<guid>)."
}

variable "alert_acknowledger_role_id" {
  type        = string
  default     = ""
  description = "With create_custom_roles = false and allow_acknowledge: the full resource ID of the existing Health Models Alert Acknowledger role definition."
}

variable "teams_bot" {
  type = object({
    app_id     = string
    tenant_id  = string
    channel_id = optional(string) # not read: each team's channel is on its Team page
  })
  default     = null
  description = "The Teams bot that posts the alert cards and updates them in place (teams-app/README.md); null: only owners with their own Workflow link get cards. Its secret is the Key Vault secret teams-bot-app-secret."
}

variable "alert_images" {
  type = object({
    account   = string
    container = string
  })
  default     = null
  description = "The storage account and private container for the cards' graph images (Teams only shows images it can download: read-only SAS links); null: cards without the image. Its key is the Key Vault secret alert-images-account-key (yours to put in), unless create_alert_images creates the account, which then replaces this."
}

variable "create_alert_images" {
  type        = bool
  default     = false
  description = "Create the cards' images storage account here (StorageV2, LRS, HTTPS only, TLS 1.2, a private container grafana-alert-images, blobs deleted after 365 days) and write its key into the Key Vault as alert-images-account-key. Use it instead of alert_images."
}

variable "azure_monitor_datasource" {
  type        = string
  default     = ""
  description = "The UID of Grafana's Azure Monitor datasource that the signals link to in Explore (the AzX datasource's setting, provisioned); empty: no links."
}

variable "slack_images" {
  type        = string
  default     = "embedded"
  description = "How the Slack cards carry the graph image: embedded (the app uploads it to Slack) or linked (a link into the alert images storage)."
  validation {
    condition     = contains(["embedded", "linked"], var.slack_images)
    error_message = "slack_images must be embedded or linked."
  }
}

variable "teams_images" {
  type        = string
  default     = "embedded"
  description = "How the Teams cards carry the graph image: embedded (the image is part of the bot's card, 2000 pixels wide) or linked (a link into the alert images storage). A Workflow link's card always links it."
  validation {
    condition     = contains(["embedded", "linked"], var.teams_images)
    error_message = "teams_images must be embedded or linked."
  }
}

variable "email_images" {
  type        = string
  default     = "embedded"
  description = "How the emails carry the graph image: embedded (attached) or linked (a link into the alert images storage)."
  validation {
    condition     = contains(["embedded", "linked"], var.email_images)
    error_message = "email_images must be embedded or linked."
  }
}

variable "image_theme" {
  type        = string
  default     = "dark"
  description = "The theme of the cards' graph images: dark, light, or both (every image is drawn twice and Teams shows each person's theme). See docs/notifications/graph-images.md."
  validation {
    condition     = contains(["dark", "light", "both"], var.image_theme)
    error_message = "image_theme must be dark, light or both."
  }
}

variable "allow_acknowledge" {
  type        = bool
  default     = false
  description = "Let Grafana acknowledge the health models' Azure alerts from the Teams card (a custom role with only Microsoft.AlertsManagement/alerts/changestate/action on health_model_scopes). An Azure write: get the tenant owner's approval."
}

variable "app_service_sku" {
  type        = string
  default     = "B3"
  description = "The App Service plan's size: B3 is 4 vCPU / 7 GiB. The plan runs one instance, always on. Needs quota for the SKU in the region."
}

variable "teams_tenant_id" {
  type        = string
  default     = null
  description = "The tenant the Teams channels are in, when it is not the tenant of the Teams bot (teams_bot.tenant_id). null: the same tenant. Cross-tenant setups: teams-app/README.md."
}

variable "metrics_username" {
  type        = string
  default     = "metrics"
  description = "User name for Grafana's /metrics endpoints (GF_METRICS_BASIC_AUTH_USERNAME), which the generated password (the Key Vault secret metrics-password) protects."
}

variable "key_vault_id" {
  type        = string
  default     = null
  description = "The resource ID of an existing Key Vault in this subscription (RBAC authorization) to keep the secrets in. null: this configuration creates one (key_vault_name)."
}

variable "key_vault_name" {
  type        = string
  default     = null
  description = "Name of the Key Vault this configuration creates, globally unique, 3-24 letters, digits and hyphens. null: kv-<name>. Ignored with key_vault_id. A deleted vault's name stays reserved while its soft-deleted copy exists (7 days; purge protection is on)."
  validation {
    condition     = var.key_vault_name == null || can(regex("^[A-Za-z][A-Za-z0-9-]{1,22}[A-Za-z0-9]$", var.key_vault_name))
    error_message = "3-24 characters: letters, digits and hyphens, starting with a letter and not ending with a hyphen."
  }
}

variable "secrets_in_vault" {
  type        = list(string)
  default     = []
  description = "The secrets you have put into the Key Vault yourself (az keyvault secret set): teams-bot-app-secret (the Teams bot's client secret), slack-bot-token (the Slack app's bot token) and alert-images-account-key (the alert images storage account's key). Terraform doesn't write them. List one only once it is in the vault: a reference to a missing secret stops the app from starting. Until then the app gets \"-\" and shows the setting as missing."
  validation {
    condition     = alltrue([for n in var.secrets_in_vault : contains(["teams-bot-app-secret", "slack-bot-token", "alert-images-account-key"], n)])
    error_message = "teams-bot-app-secret, slack-bot-token and alert-images-account-key are the secrets you put in the vault."
  }
}
