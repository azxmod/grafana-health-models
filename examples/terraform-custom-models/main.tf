# Custom health models as code, through the plugin's custom models API (docs/reference/custom-models-api.md). The models stay as YAML
# files in this repository, the format of the models folder; yamldecode turns each into the JSON the API takes.
# Copy this folder and change the models; nothing here is applied by the project.

terraform {
  required_version = ">= 1.6.0"

  required_providers {
    restapi = {
      source  = "Mastercard/restapi"
      version = "~> 2.0"
    }
  }
}

# The plugin's resources, called through Grafana with a service account token of the role Admin. Create and update are the
# same PUT.
provider "restapi" {
  uri                  = "${var.grafana_url}/api/plugins/azxmod-healthmodels-app/resources/custom-models"
  create_method        = "PUT"
  update_method        = "PUT"
  destroy_method       = "DELETE"
  write_returns_object = true

  headers = {
    Authorization  = "Bearer ${var.grafana_token}"
    "Content-Type" = "application/json"
  }
}

locals {
  # One model per file; the model's name is its file's name unless the file says another
  files  = fileset("${path.module}/models", "*.yaml")
  models = { for f in local.files : yamldecode(file("${path.module}/models/${f}")).name => yamldecode(file("${path.module}/models/${f}")) }
}

# The models. The name is the object's id, in the path. A model that the folder (custom_models_dir) provisions can't be
# made here: the plugin answers 423.
resource "restapi_object" "model" {
  for_each = local.models

  path         = "/"
  object_id    = each.key
  create_path  = "/{id}"
  read_path    = "/{id}"
  update_path  = "/{id}"
  destroy_path = "/{id}"

  data = jsonencode(each.value)
}
