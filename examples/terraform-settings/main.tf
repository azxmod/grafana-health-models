# The settings of a team and of a model as code, through the settings API (docs/reference/settings-api.md). Grafana's own provider
# makes the teams; the generic REST provider declares the team's settings and the model's owner and acting teams.
# Copy this folder and change the names; nothing here is applied by the project.

terraform {
  required_version = ">= 1.6.0"

  required_providers {
    grafana = {
      source  = "grafana/grafana"
      version = "~> 3.0"
    }
    restapi = {
      source  = "Mastercard/restapi"
      version = "~> 2.0"
    }
  }
}

provider "grafana" {
  url  = var.grafana_url
  auth = var.grafana_token
}

# The plugin's resources, called through Grafana with the same token. Create and update are the same PUT.
provider "restapi" {
  uri                  = "${var.grafana_url}/api/plugins/azxmod-healthmodels-app/resources/settings"
  create_method        = "PUT"
  update_method        = "PUT"
  destroy_method       = "DELETE"
  write_returns_object = true

  headers = {
    Authorization  = "Bearer ${var.grafana_token}"
    "Content-Type" = "application/json"
  }
}

# The teams, with Grafana's provider (it also adds members).
resource "grafana_team" "platform" {
  name = var.platform_team
}

resource "grafana_team" "application" {
  name = var.application_team
}

# An object is addressed by its name: a space in it is %20 in the path.
locals {
  platform_name = replace(urlencode(grafana_team.platform.name), "+", "%20")
  shop_name     = "online-shop"
}

# The Platform team's settings. Only the keys named here are managed: the rest stays as people set it on the pages.
resource "restapi_object" "platform_settings" {
  path         = "/teams"
  object_id    = local.platform_name
  create_path  = "/teams/{id}"
  read_path    = "/teams/{id}"
  update_path  = "/teams/{id}"
  destroy_path = "/teams/{id}"

  # The Workflow link is a secret: GET answers only the link's host in `workflow`, so the provider must not compare it
  ignore_changes_to = ["workflow"]

  data = jsonencode(merge(
    {
      emailMembers = false
      email        = ["platform-oncall@contoso.com"]
      slackChannel = "https://contoso.slack.com/archives/C0123456789"
      follows      = [{ model = "portal", source = "custom" }]
    },
    # A tag of the channel's Teams team, by name, mentioned only for the cards of these models. The team's channel must
    # be a link (it names the Teams team the tags are read from); without a scope the tag is mentioned on every card.
    var.platform_mention_tag == "" ? {} : {
      teamsChannel = var.platform_teams_channel
      mentions = [{
        tag       = var.platform_mention_tag
        models    = [{ name = "portal", source = "custom" }]
        unhealthy = "once"
        degraded  = "once"
      }]
    },
    var.platform_workflow_url == "" ? {} : { workflow = var.platform_workflow_url },
    # An Entra ID group (its object ID): the plugin makes its users the team's members. The plugin's Directory settings
    # (Configuration > Directory) must be set; without them Diagnostics shows a Critical line. Members then come from
    # the group, not from Terraform (leave `members` out of grafana_team); team admins are kept while they exist in the
    # tenant.
    var.platform_group == "" ? {} : { group = var.platform_group },
  ))
}

# The Application team's settings: a team needs somewhere to send cards before it can be subscribed to a model.
resource "restapi_object" "application_settings" {
  path         = "/teams"
  object_id    = replace(urlencode(grafana_team.application.name), "+", "%20")
  create_path  = "/teams/{id}"
  read_path    = "/teams/{id}"
  update_path  = "/teams/{id}"
  destroy_path = "/teams/{id}"

  data = jsonencode({
    slackChannel = "C0123456780"
    contactPoint = ""
  })
}

# The model's owner and the teams that act on it. Add lock=true to the query string to lock them on the pages too.
resource "restapi_object" "shop" {
  path = "/models"
  # A name must fit one model. While a source is down its models are unknown, so name the source (also: tenant,
  # subscription, resourceGroup) to say which model this is.
  query_string = "source=custom"
  object_id    = local.shop_name
  create_path  = "/models/{id}"
  read_path    = "/models/{id}"
  update_path  = "/models/{id}"
  destroy_path = "/models/{id}"

  depends_on = [restapi_object.platform_settings, restapi_object.application_settings]

  data = jsonencode({
    owner         = grafana_team.application.name
    notifications = true
    teams = [
      { team = grafana_team.platform.name, actsOn = ["cache", "order queue"] },
      { team = grafana_team.application.name, follows = "all", filter = "unhealthy" },
    ]
  })
}
