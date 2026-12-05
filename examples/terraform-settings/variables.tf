variable "platform_team" {
  description = "The name of the Platform team."
  type        = string
  default     = "Platform team"
}

variable "application_team" {
  description = "The name of the Application team, the owner of the model."
  type        = string
  default     = "Application team"
}

variable "grafana_url" {
  description = "Grafana's address, without a trailing slash."
  type        = string
  default     = "http://localhost:3000"
}

variable "grafana_token" {
  description = "A Grafana service account token whose role is Admin: it makes the teams in Grafana and calls the settings API."
  type        = string
  sensitive   = true
}

variable "platform_workflow_url" {
  description = "The Platform team's Teams Workflow link (a secret). Leave it empty to not manage it here."
  type        = string
  default     = ""
  sensitive   = true
}

variable "platform_group" {
  description = "The object ID of the Entra ID group whose users are the Platform team's members. The plugin's Directory settings must be set. Leave it empty to not manage it here."
  type        = string
  default     = ""
}

variable "platform_mention_tag" {
  description = "The name of a Teams tag of the Platform team's channel that its cards mention for the portal model only. Leave it empty to not manage mentions here."
  type        = string
  default     = ""
}

variable "platform_teams_channel" {
  description = "The link of the Platform team's Teams channel (Copy link in Teams): it names the Teams team the tag is looked up in. Used with platform_mention_tag."
  type        = string
  default     = ""
}
