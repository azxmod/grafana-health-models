variable "grafana_url" {
  description = "Grafana's address, without a trailing slash."
  type        = string
  default     = "http://localhost:3000"
}

variable "grafana_token" {
  description = "A Grafana service account token whose role is Admin: it calls the custom models API."
  type        = string
  sensitive   = true
}
