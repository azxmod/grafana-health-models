variable "subscription_id" {
  type        = string
  default     = null
  description = "Subscription to deploy into. Default: the az CLI's current subscription."
}

variable "resource_group_name" {
  type        = string
  description = "A new resource group used for nothing else: everything here goes in it, and deleting it removes it all."
}

variable "location" {
  type        = string
  default     = "northeurope"
  description = "Region of every resource. Health models are available in a limited set of regions."
}

variable "model_name" {
  type        = string
  default     = "example-shop"
  description = "Health model name; the root entity gets the same name."
}

variable "storage_account_name" {
  type        = string
  description = "Globally unique storage account name (3-24 lowercase letters and digits)."
}

variable "model_tags" {
  type        = map(string)
  default     = {}
  description = "Tags on the health model resource, e.g. { \"environment\" = \"test\" }."
}

variable "catalog_latency_ms" {
  type        = number
  default     = null
  description = "Fixed value for the Catalog API's Prometheus signal (vector(N)) instead of its schedule. Degraded above 500, Unhealthy above 2000."
}

variable "manage_resource_group" {
  type        = bool
  default     = true
  description = "Create the resource group and its lock. false when the group exists already."
}
