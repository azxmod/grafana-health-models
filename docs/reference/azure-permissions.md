# Azure permissions

The datasource reads from Azure. Its one optional write is acknowledging alerts. Its identity is a service principal,
a managed identity or a workload identity. It needs the permissions below, at a scope that contains the health models:
the models, their resource groups or their subscriptions. To give Grafana the identity, see
[Connect Azure](../health-models/azure.md#connect-azure).

## What the datasource reads

| What the datasource reads                                                                   | Call                                                                     | Permission                                                                 | In the Reader role |
| ------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------ | -------------------------------------------------------------------------- | ------------------ |
| The list of health models, and their tags                                                   | Resource Graph                                                           | `Microsoft.CloudHealth/healthmodels/read`                                  | Yes                |
| Entities, relationships and signals                                                         | `GET …/entities`, `…/relationships`                                      | `Microsoft.CloudHealth/healthmodels/entities/read`, `…/relationships/read` | Yes                |
| Signal definitions (signal info, Explore links)                                             | `GET …/signaldefinitions/{name}`                                         | `Microsoft.CloudHealth/healthmodels/signaldefinitions/read`                | Yes                |
| Entity state history (timelines, Achieved %, when a Grafana alert began)                    | `POST …/entities/{name}/getHistory`                                      | `Microsoft.CloudHealth/healthmodels/entities/getHistory/action`            | **No**             |
| Signal value history (charts, sparklines)                                                   | `POST …/entities/{name}/getSignalHistory`                                | `Microsoft.CloudHealth/healthmodels/entities/getSignalHistory/action`      | **No**             |
| Notes on entities (annotations on the timelines)                                            | `POST …/entities/{name}/getDataAnnotations`                              | `Microsoft.CloudHealth/healthmodels/entities/getDataAnnotations/action`    | **No**             |
| A signal's data (the entity view's chart per signal), a metric signal                       | `GET {resource}/providers/Microsoft.Insights/metrics`                    | `Microsoft.Insights/metrics/read` on the entity's resource                 | Yes                |
| A signal's data, a Log Analytics (KQL) signal                                               | `POST https://api.loganalytics.io/v1{workspace}/query` (only reads)      | `Microsoft.OperationalInsights/workspaces/query/*/read` on the workspace   | Yes (`*/read`)     |
| A PromQL signal's chart: the workspace's query endpoint (to find its Prometheus datasource) | `GET {workspace}` (`Microsoft.Monitor/accounts`)                         | `Microsoft.Monitor/accounts/read` on the workspace                         | Yes                |
| Alerts the models raised (Azure alerts)                                                     | Resource Graph                                                           | `Microsoft.AlertsManagement/alerts/read`                                   | Yes                |
| Resource Health events of an entity's Azure resource                                        | `GET {resource}/providers/Microsoft.ResourceHealth/availabilityStatuses` | `Microsoft.ResourceHealth/availabilityStatuses/read` on that resource      | Yes                |
| The names of the tenants your models are in (best effort)                                   | `GET /tenants`                                                           | none beyond any role assignment; a tenant it doesn't list has no name      | Yes                |
| Connection test (Save & test)                                                               | `GET /subscriptions`                                                     | none beyond any role assignment                                            | Yes                |

## Resource Graph

Resource Graph needs no role of its own. It returns only what the identity can read, so a model or alert outside the
identity's scope is missing.

## Reader isn't enough for history

Reader grants `*/read`, and the history and annotation calls are actions. Without them, the graph and the current states
work, but timelines, signal charts, Achieved % and notes fail. No built-in role grants these three actions except broad
ones such as Contributor. So assign **Reader** plus a custom role. This follows from the provider's operation names and
the Reader role's definition. It hasn't been tested yet with a Reader-only identity.

```json
{
  "Name": "Health Models History Reader",
  "Description": "Read the state and signal history and the data annotations of Azure Monitor health model entities.",
  "Actions": [
    "Microsoft.CloudHealth/healthmodels/entities/getHistory/action",
    "Microsoft.CloudHealth/healthmodels/entities/getSignalHistory/action",
    "Microsoft.CloudHealth/healthmodels/entities/getDataAnnotations/action"
  ],
  "NotActions": [],
  "AssignableScopes": ["/subscriptions/<subscription-id>"]
}
```

## Charts of Log Analytics signals

The query goes to the Log Analytics query API, which takes a token for its own audience
(`https://api.loganalytics.io`). The datasource asks its sign-in for that token. When the sign-in can't get one, the
chart shows the values the health model recorded, which needs `getSignalHistory` from the table above.

Microsoft names the **Log Analytics Reader** role (or **Log Analytics Data Reader**) on the workspace for queries.
Reader's `*/read` includes `workspaces/query/*/read`; that hasn't been tested with a Reader-only identity. The chart
runs the signal's own query once per chart point (at most 48, with `set query_now`) on the workspace the signal's
entity names and nothing else.

## Charts and Explore of PromQL signals

A PromQL signal's query runs in the browser through a Grafana Prometheus datasource on the Azure Monitor workspace
(the datasource's own Azure sign-in, not AzX Health Models'). The identity that datasource signs in with needs
**Monitoring Data Reader** on the workspace (`Microsoft.Monitor/accounts/data/read`). AzX Health Models' own
identity only reads the workspace resource to learn its query endpoint (Reader), and finds the Prometheus datasource
whose address is that endpoint. Where none matches, set `prometheusDatasources` in the AzX Health Models datasource's
settings: a map from the workspace's resource ID to the Prometheus datasource's UID. Without a datasource the chart
shows the values the health model recorded, with a line saying how to add one.

## Acknowledge alerts (optional)

The Teams card's **Acknowledge** button opens the plugin's Acknowledge page in Grafana. The page shows the alert and
acknowledges it in Azure, so the team doesn't have to find it in the portal. It's the datasource's only write.

| Who                       | Needs                                                                                                                                                                    |
| ------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| The datasource's identity | `Microsoft.AlertsManagement/alerts/changestate/action` (with `…/alerts/read`, in Reader) at a scope containing the health models, the resources the alerts are raised on |
| The person selecting       | The **Editor** or **Admin** role in Grafana, or membership of a team that owns the model or acts on one of its entities; and Grafana reachable from their browser    |

The plugin only acknowledges alerts raised by a health model the datasource can see. It only sets them to
_Acknowledged_, and never closes or reopens them. Without the permission the page says why, and the card keeps
working.

Least privilege is a custom role with that one action. The built-in **Monitoring Contributor** also has it, but it can
change alert rules, action groups and more. So prefer the custom role:

```json
{
  "Name": "Health Models Alert Acknowledger",
  "Description": "Acknowledge the Azure Monitor alerts raised by health models (change their state).",
  "Actions": ["Microsoft.AlertsManagement/alerts/changestate/action"],
  "NotActions": [],
  "AssignableScopes": ["/subscriptions/<subscription-id>"]
}
```

Assign it next to Reader and Health Models History Reader, on the same scopes. The examples in the repository do this
with `allow_acknowledge = true`.

## Entra ID groups (optional)

The sync of Grafana team members from Entra ID groups reads Microsoft Graph, in the tenant that holds the groups. It reads
only.

| What the plugin reads                                                    | Call                                                                               | Permission                                  |
| ------------------------------------------------------------------------ | ---------------------------------------------------------------------------------- | ------------------------------------------- |
| The users of a group, including nested groups (id, mail, sign-in name)   | `GET /groups/{id}/transitiveMembers/microsoft.graph.user?$select=id,mail,userPrincipalName` | Graph application permission `GroupMember.Read.All` |
| Whether a team admin who isn't in the group still exists in the tenant   | `GET /users?$filter=mail eq '…' or userPrincipalName eq '…'`                       | Graph application permission `User.Read.All` |
| The **Directory** check on the Configuration page                        | `GET /groups?$top=1&$select=id`                                                    | `GroupMember.Read.All`                      |

Grant it to the managed identity, or to an app registration, with admin consent in that tenant. The steps for each case
are in [Sync team members from Entra ID groups](../administration/entra-groups.md).

## Key Vault (the Azure examples)

The two Azure examples keep their secrets in a Key Vault with RBAC authorization. They assign:

| Who                                      | Role                                                                   | Scope     | What for                                                                                |
| ---------------------------------------- | ---------------------------------------------------------------------- | --------- | --------------------------------------------------------------------------------------- |
| The Grafana app's user-assigned identity | **Key Vault Secrets User** (`4633458b-17de-408a-b874-0445c86b69e6`)    | The vault | Reads the secrets its Key Vault references name (`get` on secrets, no list or write).   |
| Whoever runs Terraform                   | **Key Vault Secrets Officer** (`b86a8fe4-44ce-4948-aee5-eccb2c155cd7`) | The vault | Writes the generated secrets, and the secrets you put in with `az keyvault secret set`. |

With an existing vault (`key_vault_id`), the person who runs Terraform needs a role
that can assign roles on it (Owner or User Access Administrator).

## Grafana roles

| Role   | Can                                                                                                                                                  |
| ------ | ---------------------------------------------------------------------------------------------------------------------------------------------------- |
| Viewer | Use the dashboards and the graph, and open the card's links. As a team's member: also mute its cards and acknowledge the Azure alerts of its models. |
| Editor | Also acknowledge any Azure alert from the card (when the datasource's identity may), schedule maintenance, and silence alerts in Grafana.            |
| Admin  | Also mute any card, change the plugin's settings, every team's settings and the datasource's authentication.                                         |

## Other identities

The datasource reads only the model's results. It needs no access to the workspaces, metrics or resources behind the
signals. Other identities do:

| Identity                                       | What it does                                                                                                 | Needs                                                                                                                                                                                                                                |
| ---------------------------------------------- | ------------------------------------------------------------------------------------------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| The health model's managed identity (in Azure) | Evaluates the signals: queries Log Analytics and Azure Monitor workspaces, reads metrics and Resource Health | **Reader** on the represented resources and **Monitoring Reader** on the workspaces (see the health models FAQ in Microsoft's docs)                                                                                                  |
| Grafana's Azure Monitor datasource (optional)  | Runs a signal's own query, from the links from a signal to Explore                                           | Read access to the workspaces and resources it queries, for example Monitoring Reader or Log Analytics Reader                                                                                                                        |
| The plugin's service account (custom models)   | Runs the custom models' signal queries and writes their history and the maintenance windows as annotations   | Granted by the plugin's managed service account; nothing to set up                                                                                                                                                                   |
| The Teams bot (mentions, optional)             | Reads the tags of a team's Teams team (Microsoft Graph, List teamworkTags) so its settings can offer them    | The Teams app's resource-specific consent `TeamworkTag.Read.Group`, in its manifest; a team grants it when the app is added or updated there; `teams-app/build.sh -no-mentions` leaves it out. No permission on the app registration |
| The person viewing Grafana                     | Opens the Azure portal links (resources, alerts)                                                             | Their own Azure permissions                                                                                                                                                                                                          |
