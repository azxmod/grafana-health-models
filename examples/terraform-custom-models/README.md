# Custom health models with Terraform

Sends the custom health models kept as YAML in `models/` to the plugin's database, through the [custom models API](../../docs/reference/custom-models-api.md). It deploys nothing in Azure.

| File           | What                                                                                       |
| -------------- | ------------------------------------------------------------------------------------------ |
| `main.tf`      | The `Mastercard/restapi` provider and one `restapi_object` per file in `models/`.          |
| `variables.tf` | Grafana's address and the token.                                                           |
| `models/*.yaml` | The models, in the format of the models folder. Add a file to add a model.                |

## Use it

1. Make a service account with the role **Admin** and a token ([how](../../docs/reference/custom-models-api.md#make-a-service-account-and-a-token)).
2. Copy `terraform.tfvars.example` to `terraform.tfvars` and fill it in. Keep the token out of version control.
3. Run `terraform init`, then `terraform apply`. The model shows on the **Models** page within about 10 seconds.
4. Run `terraform plan`. It shows no changes. Change the model in the plugin, or its file, and run it again: it shows the difference, and `apply` puts the model back.

## Notes

- `yamldecode(file(...))` reads the YAML; `jsonencode` gives the API the same structure as JSON. The name in the file is the object's name.
- A model of the plugin's models folder is provisioned: the API answers `423`, so use another name.
- The plugin checks each model with the parser of the files. A model with errors fails the apply with the errors and their paths.

## Destroy

`terraform destroy` deletes the models from the plugin.
