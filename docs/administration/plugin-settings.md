# Configure the plugin

AzX Health Models has two places for its configuration: Grafana's plugin page for the settings, and the app's
**Settings** page for the teams, tenants and resource types. This page is for Grafana Admins. Every setting with its
default and environment variable is in the [settings reference](../reference/settings.md).

## Open the plugin's settings

1. Open **Administration** > **Plugins and data** > **Plugins**.
2. Select **AzX Health Models**, then the **Configuration** tab.

![The plugin's Configuration page on its Images tab, provisioned: Draw images, Theme and Nesting depth with their environment variables](../images/administration/plugin-settings.jpg)

The page has tabs by task. The selected tab is in the address (`&tab=images`).

| Tab               | What it holds                                                                                                                      |
| ----------------- | ---------------------------------------------------------------------------------------------------------------------------------- |
| **Teams**         | The Teams bot (app ID, tenant, secret), how the cards carry the image, and the state encryption key                                |
| **Email**         | The SMTP server and how the emails carry the image                                                                                 |
| **Slack**         | The Slack app's bot token and how the cards carry the image                                                                        |
| **Directory**     | How the plugin signs in to Microsoft Graph to sync team members from groups. See [Entra ID groups](entra-groups.md).               |
| **Images**        | The **Draw images** switch, the theme, the nesting depth and the image storage. See [Graph images](../notifications/graph-images.md). |
| **Database**      | The plugin's database and how long it keeps history, records and the alert timeline                                               |
| **Custom models** | The models folder and **Evaluate signals every**. It shows when a models folder is set.                                           |
| **Advanced**      | Grafana's internal address and the flapping limits                                                                                 |

A box has at most one live check by its title, such as **Signed in** for the Teams bot or **Connected** for the
database. A check shows once the saved settings name what it checks.

To change a setting:

1. Select the tab and change the setting. A tab with an unsaved change shows a pencil.
2. Select **Save settings**.

Secrets show only as set. A deployment that provisions the settings shows them read-only, each with its environment
variable: change the variable and restart Grafana.

## Open the Settings page

Open **AzX Health Models** > **Settings**. Its tabs are:

| Tab                | What you change there                                                     | Who                       |
| ------------------ | ------------------------------------------------------------------------- | ------------------------- |
| **Teams**          | Each team's channels, mentions, default models and models. See [Teams and owners](../notifications/owners.md). | The team's admins, Grafana Admins |
| **Tenants**        | The names of the tenants your models are in. See [Name your tenants](tenants.md). | Grafana Admins            |
| **Resource types** | The names and icons of resource types. See [Name your resource types](resource-types.md). | Grafana Admins            |

![The Teams tab of the Settings page: a row per Grafana team with its channel, what it owns and its last change](../images/administration/teams-tab.jpg)

## Know what the plugin installs

After the first page load, the folder **AzX Health Models** has:

- the dashboard **Health model**;
- three library panels: **Health model graph**, **Health model timeline** and **Health model commitments**;
- the alert rules **Health model alert** (one for each source of health models) and **Health models unreadable**.

The dashboards are read-only, because the plugin updates them. To change one, save a copy (**Save as**) or build your
own dashboard from the library panels ([how](../monitor/build-your-own-dashboard.md)). Both dashboards have a
Datasource picker, so they work with any AzX Health Models datasource. The alert rules are locked: Grafana shows them
as Provisioned. They change only through the datasource's intervals (below) or a plugin update.

## Add more than one datasource

You can add more AzX Health Models datasources, for example one for each Azure tenant. The pages list the models of all
of them, each model once. The plugin reads each model through one datasource: the provisioned one if it lists the model,
otherwise the first by UID. Owners and teams per model (the plugin's operations, not settings) and the clean-up of the settings of models that are
gone use the models of all datasources together. While a datasource can't be read or lists no model, nothing is cleaned
up, and Diagnostics says which datasource it is. When you remove a datasource, its models' owners, subscriptions and
notification settings are removed after 30 days.

Each datasource has its own alert rules. The plugin makes them when you add the datasource. It removes them when you
remove it, within a minute. There is nothing to set up.

A rule asks only for the models its datasource reads. So an alert is raised once, even when two datasources list the
same model. Custom models belong to the provisioned datasource.

Each source of a datasource (Azure Monitor, custom models) has its own **Health model alert** rule, for example
**Health model alert: Custom health models**. A source that can't be read, say Azure without a sign-in, keeps its own alerts
as they were, and the other sources' rules go on. **Health models unreadable** is one rule for all sources: it alerts when
any of them can't be read. With several datasources, the other datasources' rules carry the datasource's name
(**Health model alert: Tenant B / Azure Monitor health models**). So does the "can't read Azure"
card of a datasource that fails. The rules of a datasource check as often as its **Check Azure every** says.

Grafana's own limits matter only with many datasources. Its alert rule quota is off by default. When you switch quotas
on (`[quota] enabled = true`), it allows 100 alert rules per organization (`org_alert_rule`). Each datasource takes one for each of its
sources and one for its errors, plus one rule per team with a contact point.

Every rule is evaluated on its own schedule. `min_interval`, 10 s by default, is the shortest. Many datasources with a
short **Check Azure every** make Grafana evaluate many rules every few seconds, and each evaluation reads Azure. Use
1 or 5 minutes for the datasources that don't need more.

The tenant of a model is the model's own, not the datasource's: an Azure Monitor health model's is the Azure tenant it lives
in, a custom model's is its `tenant` field. See [Name your tenants](tenants.md). The
dashboards' **Datasource** picker chooses the datasource.
