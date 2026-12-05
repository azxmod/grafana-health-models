# Teams' and models' settings with Terraform

Makes two Grafana teams, sets their settings and a model's owner and acting teams, through the plugin's [settings API](../../docs/reference/settings-api.md). It deploys nothing in Azure.

| File           | What                                                                                      |
| -------------- | ----------------------------------------------------------------------------------------- |
| `main.tf`      | The providers, the two teams (`grafana_team`) and three `restapi_object` resources.       |
| `variables.tf` | Grafana's address, the token, the team names and the Platform team's Workflow link.       |

## Use it

1. Make a service account with the role **Admin** and a token ([how](../../docs/reference/settings-api.md#make-a-service-account-and-a-token)).
2. Copy `terraform.tfvars.example` to `terraform.tfvars` and fill it in. Keep the token out of version control.
3. Run `terraform init`, then `terraform apply`.
4. Run `terraform plan`. It shows no changes. Change a setting on a page and run it again: it shows the difference, and `apply` puts the value back.

## What each resource does

- `restapi_object.platform_settings` and `application_settings` declare a team's settings. A key left out of `data` isn't managed.
- `restapi_object.shop` declares the model `online-shop`: its owner, notifications, and the teams that act on or follow it. `source=custom` says which model the name means. For an Azure model use `tenant`, `subscription` or `resourceGroup` instead, when the name fits several.
- `platform_mention_tag` (optional) adds a mention to the Platform team: a tag of its channel's Teams team, by name, mentioned only for the cards of the `portal` model. `platform_teams_channel` is the channel's link, which names the Teams team the tag is looked up in. [Mentions](../../docs/reference/settings-api.md#mentions).
- `platform_group` (optional) adds `group` to the Platform team: the object ID of an Entra ID group. The plugin then makes the group's users the team's members, so leave `members` out of `grafana_team`. It needs the plugin's **Directory** settings; team admins stay while they exist in the tenant. [Entra ID groups](../../docs/administration/entra-groups.md).
- Add `lock=true` to a `query_string` to lock what a resource sets on the pages.
- The Workflow link is a secret. The API never returns it, so `ignore_changes_to = ["workflow"]` keeps the provider from comparing it.

## Destroy

`terraform destroy` stops managing the objects and deletes the teams. The settings values the API set stay in the plugin.
