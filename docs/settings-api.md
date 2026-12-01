# Settings API

Set your teams' and models' operations from Terraform or a script. The API takes the same fields as the [settings file](settings-file.md), by name, and answers with the same JSON.

An object is a team or a model. You call the plugin's resources through Grafana with a service account token. Create and update are one request, `PUT`, so you can repeat it safely.

## Make a service account and a token

1. In Grafana, open **Administration** > **Users and access** > **Service accounts** and select **Add service account**.
2. Give it a name, such as `terraform`, and the role **Admin**.
3. Select **Add service account token** and copy the token.

Only Grafana Admins can call the API, and a service account with the Admin role counts. Any other role gets `403`. The changes show the service account's login as the person who made them.

## Endpoints

All paths start with `/api/plugins/azxmod-healthmodels-app/resources/settings`. Send `Authorization: Bearer <token>`.

| Request                  | What it does                                                                       |
| ------------------------ | ---------------------------------------------------------------------------------- |
| `PUT /teams/{name}`      | Sets the settings the body names for the team. Creates and updates.                |
| `GET /teams/{name}`      | Returns those settings as they are now.                                            |
| `DELETE /teams/{name}`   | Stops managing the team. Its values stay.                                          |
| `GET /teams`             | Lists the teams the API manages.                                                   |
| `PUT /models/{name}`     | Sets the settings the body names for the model.                                    |
| `GET /models/{name}`     | Returns those settings as they are now.                                            |
| `DELETE /models/{name}`  | Stops managing the model. Its values stay.                                         |
| `GET /models`            | Lists the models the API manages.                                                  |

Names ignore case. Put a space in a name as `%20`. A team must exist in Grafana; the API doesn't create one (use `grafana_team`).

The [OpenAPI 3.1 description](https://github.com/azxmod/grafana-health-models/blob/main/plugin/schemas/settings-api-v1.json) `settings-api-v1.json` is published with each release.

## Name a model

A name must fit exactly one model. If it fits several, the answer is `400` and lists them. Add query parameters to say which:

| Parameter       | Fits                                                    |
| --------------- | ------------------------------------------------------- |
| `tenant`        | The tenant's key, or the name you gave it.              |
| `subscription`  | The Azure subscription ID.                              |
| `resourceGroup` | The Azure resource group.                               |
| `source`        | `azure` or `custom`.                                    |

While a source that lists models is down, a name that fits one model can't be told to be the only one yet. The answer is `503`. Add `source` to apply it now. A model no source lists is `404` with "No source lists a model named X yet; apply again once it exists." The API doesn't wait for the model: call it again when the model exists.

## Write the settings

The body has the fields of the settings file, as JSON.

```json
{
  "emailMembers": false,
  "email": ["oncall@example.com"],
  "slackChannel": "C0123456789",
  "group": "11111111-2222-3333-4444-555555555555",
  "defaultModels": ["online-shop", "payments"],
  "follows": [{ "model": "online-shop", "entities": ["Cache"], "filter": "commitments" }],
  "mentions": [{ "tag": "Product and Delivery", "models": ["prod-commitments"], "unhealthy": "once", "degraded": "once" }]
}
```

```json
{
  "owner": "Application team",
  "notifications": true,
  "teams": [
    { "team": "Platform team", "actsOn": ["Cache", "Order queue"] },
    { "team": "Application team", "follows": "all", "filter": "unhealthy" }
  ]
}
```

- The keys the body names are the settings the API manages. A key you leave out is no longer managed, and its value stays as it is.
- A key with an empty value, such as `"slackChannel": ""`, clears the setting.
- The same body again changes nothing.
- A request that can't be applied changes nothing. An unknown key, a team or entity that doesn't exist, or a name that fits several models gives `400` and says why.
- A team that follows or acts on a model needs somewhere to send cards: a channel, a Workflow link or email.
- A request that names a team's `follows` is one change with the team's own settings: if a follow is refused, nothing of the request is applied.
- Removing a team from a model's `teams`, or a model from a team's `follows`, stops managing it. The subscription stays, so Terraform shows nothing. Remove it on the page.
- List a team's `defaultModels`, its `follows` and a model's `teams` in the order you want them back.

### Mentions

`mentions` has the fields of the settings file's [mentions](settings-file.md#mentions).

- `tag` is the tag's name, looked up among the tags of the channel's Teams team, case ignored. For a Slack user group add `"chat": "slack"`; the name is then looked up among the workspace's user groups, with the Slack channel the same request sets (`slackChannel`) or the team has.
- `unhealthy` and `degraded` are the rules.
- `models` names the models the tag applies to, and `match` gives a name pattern. A model is a name, or `{ "name": …, "tenant": … }` when the name fits several.
- Without a scope the tag is mentioned on every card of the team.
- `[]` clears the mentions.

- A name that fits no tag answers `400` with the name; one that fits several answers `400` with their IDs, and `tagId` says which. Nothing is changed.
- The tags can't be read (the channel isn't a link, the bot can't list them) answers `502` and says why. Send the channel's link in `teamsChannel` in the same request when the team has none: the lookup uses it.
- `GET` answers the mentions as you sent them, so a provider's plan shows no change while the tag and the models are the same.
- `lock=true` locks the team's **Mentions** box.

### The Entra ID group

`group` is the object ID of an Entra ID group. The plugin makes the group's users the team's members: [Sync team members from Entra ID groups](hosting/entra-groups.md). It needs the plugin's **Directory** settings; without them **Diagnostics** shows a Critical line. A team admin who isn't in the group stays while the tenant still has them. In Terraform, leave `members` out of `grafana_team`. `GET` answers the ID while the API declares it, and `DELETE` ends the sync and leaves the members.

### The Workflow link

Send the Workflow link in `workflow`. The plugin stores it encrypted, like the page does. `GET` never returns it. It answers `workflow` with the link's host and first path segment, such as `prod-12.westeurope.logic.azure.com/workflows`, and leaves the key out when the team has no link.

The answer never matches the link you sent. In Terraform, list it in `ignore_changes_to` so the provider doesn't see a difference at every plan. A changed link in your configuration still updates the team.

## Read back and check for drift

`GET` returns only the settings the last `PUT` named, with their values now. Each key comes back in the form you sent it (a filter you left out, a pasted channel link, another casing of an entity name) for as long as the value is what that form made. A change someone made on a page shows up as a difference, so a provider's plan finds it and puts the value back.

`DELETE` removes the object from the API's care. The values stay and the pages can change them.

## Lock what the API sets

By default the pages can still change what the API set. Add `?lock=true` to a `PUT` to lock what it names, as the settings file does. The pages show **Provisioned** with a lock named for the API, and a save of a locked setting answers `423`. The API's own `PUT` still works. The next `PUT` without the flag unlocks.

The settings file wins. If the file sets a setting, a `PUT` that names it answers `423` and says to change it in the file.

## Use it from Terraform

Grafana's provider makes the teams. The `Mastercard/restapi` provider declares their settings and the model's owner and teams. The example in [`examples/terraform-settings`](https://github.com/azxmod/grafana-health-models/tree/main/examples/terraform-settings) has both.

1. Copy the folder and set `grafana_url` and `grafana_token`.
2. Run `terraform init` and `terraform apply`.
3. Run `terraform plan`. It shows no changes until someone changes a value on a page.

The key settings of a `restapi_object`:

| Setting                  | Value                                              |
| ------------------------ | -------------------------------------------------- |
| `object_id`              | The name, with spaces as `%20`.                    |
| `create_path`, `update_path`, `read_path`, `destroy_path` | `/teams/{id}` or `/models/{id}`. |
| `query_string`           | `source=custom`, `tenant=…` or `lock=true`.        |
| `ignore_changes_to`      | `["workflow"]` for a team with a Workflow link.    |

The provider sets `create_method` and `update_method` to `PUT` and `destroy_method` to `DELETE`.

For developers: `go doc ./pkg/features/settingsapi` and [the design](design/settings-file.md).
