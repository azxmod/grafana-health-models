output "url" {
  value = local.root_url
}

output "image" {
  value = local.image
}

output "resource_group" {
  value = azapi_resource.rg.name
}

output "app" {
  description = "The web app (Grafana)"
  value       = azapi_resource.site.name
}

output "admin_password" {
  description = "Password of the Grafana user admin: terraform output -raw admin_password"
  value       = random_password.admin.result
  sensitive   = true
}

output "key_vault" {
  description = "The Key Vault with the secrets (the ones you put in: README.md)"
  value       = local.vault_name
}

output "metrics_username" {
  description = "User name for Grafana's /metrics endpoints"
  value       = var.metrics_username
}

output "metrics_password" {
  description = "Password for Grafana's /metrics endpoints: terraform output -raw metrics_password"
  value       = random_password.metrics.result
  sensitive   = true
}

output "alert_images" {
  description = "The cards images storage account and container: the one create_alert_images made, else alert_images"
  value       = { account = local.images_account, container = local.images_container }
}
