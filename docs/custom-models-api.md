# Custom models API

Keep your [custom health models](health-models/custom/README.md) in the plugin's database and manage them from Terraform or a script, without files on the Grafana host.

You call the plugin's resources through Grafana with a service account token. The body is the model file's structure as JSON. Create and update are one request, `PUT`, so you can repeat it safely.

## Make a service account and a token

Use the same service account as for the [Settings API](settings-api.md#make-a-service-account-and-a-token). Only Grafana Admins can call the API, and a service account with the Admin role counts. Any other role gets `403`. The changes show the service account's login as the person who made them.

## Endpoints

All paths start with `/api/plugins/azxmod-healthmodels-app/resources/custom-models`. Send `Authorization: Bearer <token>`.

| Request                  | What it does                                                                      |
| ------------------------ | --------------------------------------------------------------------------------- |
| `PUT /{name}`            | Creates the model, or replaces it. The answer is the model as stored.             |
| `GET /{name}`            | Returns the model as JSON.                                                        |
| `GET /{name}.yaml`       | Returns the model as a YAML file, also a model of the folder (its file as it is). |
| `DELETE /{name}`         | Deletes the model. The answer is `204`.                                           |
| `GET /`                  | Lists every model, from the folder and from the API, with its source.             |

The [OpenAPI 3.1 description](https://github.com/azxmod/grafana-health-models/blob/main/plugin/schemas/custom-models-api-v1.json) `custom-models-api-v1.json` is published with each release. Its model is the [JSON Schema](https://github.com/azxmod/grafana-health-models/blob/main/plugin/schemas/healthmodel-v1.json) of the model files.

## Write a model

The body has the fields of a [model file](health-models/custom/reference.md), as JSON.

```json
{
  "apiVersion": "healthmodels.azxmod.github.io/v1",
  "kind": "HealthModel",
  "name": "shop",
  "entities": [
    { "name": "shop" },
    {
      "name": "web",
      "signals": [
        {
          "name": "latency",
          "datasource": { "uid": "prometheus" },
          "query": { "expr": "histogram_quantile(0.95, sum(rate(http_request_duration_seconds_bucket[5m])) by (le))" },
          "evaluationRules": { "unhealthyRule": { "operator": "GreaterThan", "threshold": 1 } }
        }
      ]
    }
  ],
  "relationships": [{ "parent": "shop", "child": "web" }]
}
```

- The name in the path is the model's name. You can leave `name` out of the body. A different name is `400`.
- The model's ID is `custom/<name>`, wherever the model is kept. Links, settings, owners and cards keep following it.
- The parser that reads the files checks the body. A model that doesn't validate answers `400` with every error and the path to it, such as `entities[1].signals[0].evaluationRules.unhealthyRule.operator`. Nothing is stored.
- The same model again changes nothing, whatever the order of its keys.
- A model can nest another model, also one that doesn't exist yet. A ring of models that nest each other is refused with `400` that names the ring, like a file's.
- A datasource that doesn't exist is not refused. The model is stored and shows its problem on **Diagnostics** and the **Health models** page, as a file would.
- The plugin picks up a saved model within about 10 seconds, on every Grafana replica that shares the database.

## Write a model as YAML

Send the model file's text with `Content-Type: application/yaml`, and the model is stored like the JSON one: `curl -X PUT -H 'Content-Type: application/yaml' --data-binary @shop.yaml …/custom-models/shop`.

- The `name:` in the file must be the name in the path.
- The parser reads your text as a file called `<name>.yaml`, so a model that doesn't validate answers `400` with every error, its line and its path, such as `shop.yaml:13: entities[1].signals[0].evaluationRules.unhealthyRule.operator`.
- `GET /{name}.yaml` writes a stored model as a file again. Comments and the order of your keys are not kept: the plugin stores the model's structure.

The Models page uses the same calls: see [Add a model in Grafana](health-models/custom/deploy.md#add-a-model-in-grafana).

## Models from the folder

A model in the `custom_models_dir` folder is provisioned. A `PUT` of its name answers `423` and names the file, so you can't create an API model with that name. `GET /{name}.yaml` returns the file. A `DELETE` or `GET` of it answers `423` or `404`: the model is not made through the API.

If you delete the file and `PUT` the model, or the other way round, the model keeps its ID. If a file takes the name of a model that is already stored, the file wins and the API's model shows as invalid on **Diagnostics**. The `GET` still returns the stored copy and the `DELETE` removes it, so Terraform can destroy it. `GET /{name}.yaml` returns the file, the model that is served. The model's **Definition** box says that the file defines it and offers **Download YAML** and **Delete the stored copy**. A `PUT` stays `423`.

## Stale saves

Every answer carries the model's revision in the `ETag` header. Add `?rev=<revision>` to a `PUT` or `DELETE` to say which revision you read. If the model was changed since, the answer is `409` with the model as it is now and who changed it, and nothing is stored. A save of what is already stored is not a conflict. Without `rev` the last write wins, which is what Terraform does.

## Create without replacing

Add `If-None-Match: *` to a `PUT` to say the model must not exist yet. If a model of that name is stored with another definition, the answer is `412` and nothing is written; the same model again is still `200`. The Models page sends it when you add a model, so two people who add the same name don't overwrite each other: the second is asked whether to replace the first one's model.

## Replicas

With several Grafana replicas, only the replica that holds the plugin's state writes. A `PUT` or `DELETE` that reaches another replica answers `503` with `Retry-After`, and a retry through the load balancer may reach the holder. Point Terraform at the holder, or at one replica and let it retry. A saved model shows on every replica within about 10 seconds. See [replicas](hosting/replicas.md).

## Use it from Terraform

The `Mastercard/restapi` provider sends the model. Keep the YAML in your repository and send it with `yamldecode`. The example in [`examples/terraform-custom-models`](https://github.com/azxmod/grafana-health-models/tree/main/examples/terraform-custom-models) does that.

1. Copy the folder and set `grafana_url` and `grafana_token`.
2. Run `terraform init` and `terraform apply`.
3. Run `terraform plan`. It shows no changes until someone changes the model in Grafana.

If the model is changed in place, `plan` shows the difference and `apply` puts the model back.

For developers: `go doc ./pkg/features/custommodels` and [the design](design/custom-health-models.md).
