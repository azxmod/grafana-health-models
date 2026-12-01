# Settings as code

Keep your teams' and models' operations in YAML files instead of clicking them together. The plugin applies the files when it starts and again whenever a file changes, within about 10 seconds.

A file sets what the pages set: where a team's cards go, its default models, who owns a model, which teams act on or follow its entities, and whether the model posts cards. A setting a file sets is read-only on the pages and marked **Provisioned**. Everything else stays editable.

## Turn it on

1. Put your files in one folder, for example `/etc/grafana/settings`. Every `*.yaml` and `*.yml` file in it is read.
2. Set `settings_dir` in the plugin's section of Grafana's ini file:

   ```ini
   [plugin.azxmod-healthmodels-app]
   settings_dir = /etc/grafana/settings
   ```

3. Start Grafana. A team listed under `teams:` that Grafana doesn't have is created (see [Teams](#teams-are-created-never-deleted)). A team named only in a model's `owner:` or `teams:` must exist already.

   After an update that adds the permission `teams:create` to the plugin (`iam` in its `plugin.json`), restart Grafana once: Grafana gives the plugin's service account its permissions at start.

The JSON Schema `settings-v1.json` (published with each release) gives your editor completion and checks.

## Write a file

```yaml
teams:
  - name: Engineers # the Grafana team's name
    emailMembers: true
    email: [oncall@example.com]
    teamsChannel: 19:…@thread.tacv2
    workflow: $ENGINEERS_WORKFLOW_URL # a secret: read from the environment
    slackChannel: C0123456789
    group: 11111111-2222-3333-4444-555555555555 # an Entra ID group: its users are the team's members
    contactPoint: engineers-pager
    defaultModels: [online-shop] # in order: the first is what the team's dashboards open on
    follows:
      - model: online-shop
        filter: unhealthy # all | unhealthy | commitments
    mentions:
      - tag: Product and Delivery # a Teams tag, by name
        models: [online-shop] # only for this model's cards; left out: every card of the team
        unhealthy: once # off | once | every
        degraded: once

models:
  - name: online-shop
    owner: Engineers
    notifications: true
    alertsSource: grafana # azure | grafana
    teams:
      - team: Platform
        actsOn: [Order queue, Cache] # entities by name, or all
      - team: Support
        follows: all
        filter: commitments

  - match: "*-prod-*" # a name pattern for many models
    owner: Engineers
```

A field you leave out is not managed. Names are matched ignoring case.

## Name the model

A model is named by its name, never by its ID. When the name alone fits several models, add `tenant`, `subscription`, `resourceGroup` or `source` (`azure` or `custom`) until it fits one:

```yaml
models:
  - name: example-shop
    tenant: Contoso
    owner: Engineers
```

| Case | What happens |
| --- | --- |
| No model has the name yet | The entry waits and is applied when a model of that name appears. **Diagnostics** lists it. |
| A name in a list (`defaultModels`) is not listed yet | A name not listed yet is left out until its model appears; the others keep their order. The list is applied again within about 10 seconds once the model is listed. **Diagnostics** lists the name. |
| One model | The entry is applied. |
| Several models | The entry is applied to none. **Diagnostics** lists them and names the field to add. |
| A source did not answer (Azure without a login) | A name applies only when it says `source:` (`azure` or `custom`), because it may fit a model of the source that is missing. **Diagnostics** says so. |
| A model moves or is created again under a new ID | The new model gets the settings. |

## Patterns

`match` applies one entry to every model whose name fits a pattern (`*` and `?`). An entry with a `name` wins over a `match` entry for the same model, field by field. When two `match` entries set the same field differently, the first in file order wins, and **Diagnostics** says so. Files are read in name order.

## Entities

`actsOn` and `follows` name entities as the graph shows them, or take the word `all`. A team that acts on `all` gets every entity as it is now. A name the model doesn't have is left out, and **Diagnostics** says so.

Declare a team's subscription to a model in one place. When a team's `follows` and a model's `teams` both name the same pair, neither is applied.

## Mentions

`mentions` lists the tags a team's cards mention, by name, with the rule per state as in the **Mentions** box ([Teams](notifications/ms-teams.md#mentions), [Slack](notifications/slack.md#mention-user-groups)).

```yaml
mentions:
  - tag: Product and Delivery
    models: [prod-commitments, { name: example-shop, tenant: Contoso }]
    unhealthy: once
    degraded: once
  - tag: Oncall
    match: "prod-*"
    unhealthy: every
  - tag: SRE
    chat: slack # a Slack user group of the workspace; the default is teams
    degraded: every
```

| Field | What it says |
| --- | --- |
| `tag` | The tag's name (case ignored). The plugin looks it up among the tags of the Teams team the team's channel is in, as the **Mentions** box lists them, and stores its ID. With `chat: slack` it is the name of a user group. |
| `tagId` | The tag's ID, for two tags that share a name. |
| `models` | The models the tag is mentioned for, each by name, as everywhere in the file. When a name fits several, write an object with `tenant`, `subscription`, `resourceGroup` or `source`. |
| `match` | A name pattern (`*` and `?`) for the models: every model whose name fits it, also one that appears later. |
| `unhealthy`, `degraded` | `off`, `once` or `every`. At least one must be `once` or `every`. |

Without `models` and `match` the tag is mentioned on every card of the team. A card mentions a tag only when its model is in the tag's scope; the other rules stay as they are. A card without a model (the "can't read" card) has no scope to fit, so it mentions only the tags without one.

- A name that fits no tag, or several, applies nothing from that entry, and **Diagnostics** says which (add `tagId` for several). The mention the team already has under that name stays.
- A tag renamed in Teams keeps working by its stored ID until the next apply, which then reports that the name fits no tag. Change the name in the file.
- A team can't be told its tags while its channel isn't a link with the Teams team in it, or the bot can't read them: **Diagnostics** says why and the mentions stay as they are.
- A model named in `models` that no source lists yet waits, like any model name; the entry is not applied until it exists, so the tag is never mentioned for more cards than it names.
- The team's **Mentions** box is read-only while the file sets `mentions`.

## Secrets

Write a secret as a reference to an environment variable. The Workflow link is the one today:

```yaml
workflow: $ENGINEERS_WORKFLOW_URL
```

Grafana starts the plugin with a restricted environment. To hand the variable over, declare a key of the same name in lower case in the plugin's ini section and fill it from Grafana's environment:

```ini
[plugin.azxmod-healthmodels-app]
engineers_workflow_url = $__env{ENGINEERS_WORKFLOW_URL}
```

When the variable isn't set, the link isn't applied and **Diagnostics** says so.

The team's **Workflow link** box shows the link's host and first path segment, then dots, for example `prod-12.westeurope.logic.azure.com/workflows/…••••••`. The rest of the link is never shown. The lock's tooltip names the variable it came from. A link without a hint shows only that one is set.

## What the file wins over

At each apply the file wins: a value set on a page or through the API is refused for a managed field (the page shows the message), and a changed value is set back. Changes show in the **Last change** line as made by `settings file`.

Remove an entry and its settings stay as they are, editable again. Nothing is released or deleted because a line went away.

A file that doesn't parse or validate applies nothing from itself, and its errors are on **Diagnostics**. While any file has an error, no setting stops being managed. A model's settings stop being managed only when its source listed its models completely: while Azure is down, the locks on Azure models stay.

## Teams are created, never deleted

An entry under `teams:` whose name Grafana doesn't have makes the plugin create that team (as the plugin's service account), then apply the entry's settings. Names are compared without regard to case. Only a `teams:` entry creates a team: a team named in a model's `owner:` or `teams:` that Grafana lacks stays a line on **Diagnostics**, so a typo makes no stray team.

- A team is never renamed or deleted. Removing the entry leaves the team in Grafana, its settings editable.
- If a team can't be created (the service account lacks `teams:create`, or the name was taken meanwhile), **Diagnostics** says why and the rest of the file applies. The plugin tries again after a minute.
- A team deleted in Grafana is created again, within about a minute, while its entry stays in the file. Remove the entry to stop that.
- The plugin does not become a member of the teams it creates, and the new team has no members.
- Members are not in the file. Name an Entra ID group with `group:` and the plugin makes its users the team's members: [Sync team members from Entra ID groups](hosting/entra-groups.md). Without a group, add them in Grafana. With Terraform, use Grafana's own provider: `grafana_team` makes a team with its members, and the settings file then finds it by name.
- A team with a `group:` has its members synced: the plugin adds the group's users and removes the other members. A team admin who isn't in the group stays while the directory still has them. A team without `group:` keeps its members.

## What the files don't cover

Mutes, acknowledgements and maintenance windows are decisions made while running the plugin, not configuration.

Terraform and scripts use the [Settings API](settings-api.md), which takes the same fields.

For developers: `go doc ./pkg/features/settingsfile` and [the design](design/settings-file.md).
