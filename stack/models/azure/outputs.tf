output "model_id" {
  description = "Health model resource ID."
  value       = azapi_resource.model.id
}

output "storage_account_name" {
  value = azapi_resource.storage.name
}

output "nested_model_id" {
  description = "The nested Payments health model's resource ID."
  value       = azapi_resource.nested_model.id
}
