# Settings and ownership

Where configuration lives, the read-only provisioned settings, the pages people change operations on, the model and
team settings, and each viewer's own default model are built. Who owns a model, who is subscribed to its entities,
who gets a card and who may change what is in [model-ownership.md](model-ownership.md); this page is the map of the
settings. Built on Grafana OSS: its org roles (Viewer, Editor, Admin) and its teams (members and team admins).

## Where configuration lives

One rule per layer, by who changes it and how often.

| Layer | Holds | Who, when |
| --- | --- | --- |
| Deployment (ini, environment) | What depends on the host: file paths, dev and test switches | Whoever deploys Grafana, at install |
| Plugin settings (`jsonData`, secrets in `secureJsonData`) | Connections and credentials: how the plugin reaches other systems | Grafana Admins, rarely; the plugin's configuration page or provisioning |
| Operations (state) | What people decide while running it, per health model and per team | Admins, team admins, team members, any time |
| Records (state) | What the plugin keeps for itself: cards, intents, held notifications | The plugin |
| User storage (Grafana, per user) | Each viewer's own choices | Each user |

Provisioning fills plugin settings and secrets from the environment (`GRAFANA_TEAMS_*`, `GF_EXTERNAL_IMAGE_STORAGE_AZURE_BLOB_*`, `GRAFANA_RENDERING_*`, `GRAFANA_AZURE_MONITOR_DATASOURCE`), so a deployment's IaC passes the same variables
as today; Grafana rewrites provisioned settings at each start.

### Each setting

| Setting | Layer |
| --- | --- |
| `custom_models_dir`, `msimock_endpoint`, `msimock_secret_file` | Deployment |
| Grafana's internal address (`grafanaUrl`, `GRAFANA_INTERNAL_URL`) | App plugin settings and datasource settings |
| History kept (`historyRetention`, `GRAFANA_HISTORY_RETENTION`: how long the health history of every model is kept) | App plugin settings |
| Flapping limit (`flappingChanges`, `GRAFANA_FLAPPING_CHANGES`: state changes in an hour that make an entity flapping on Diagnostics) | App plugin settings |
| Flap cooldown (`reopenWithin`, `GRAFANA_REOPEN_WITHIN`: minutes after its card recovered that an alert firing again continues the card) | App plugin settings |
| `custom_max_interval`, `teams_fake_service_url` (`GRAFANA_TEAMS_FAKE`) | Deployment (dev and test) |
| Teams bot app ID and tenant; images storage account and container | App plugin settings |
| Teams bot secret, images storage key | App plugin secure settings |
| Image rendering: on or off (replaces Graph images) | App plugin settings |
| A team's contact point (its enriched alerts) | Operations (`teams.<id>.contactPoint`) |
| Azure sign-in, check interval, nested entity interval | Datasource settings |
| Azure Monitor datasource (Explore links) | Datasource settings |
| Custom models' default signal interval (the app's evaluator reads it) | App plugin settings |
| Azure client secret | Datasource secure settings |
| Model settings and ownership, team settings, maintenance windows, mutes, the changes to the resource type catalogs | Operations |
| Cards, threads, intents, held notifications | Records |
| A viewer's own default model | User storage |

Each team's channel takes the place of a default channel (below).

### Provisioned settings are read-only

Plugin settings come from provisioning files, filled from the environment, wherever a deployment uses IaC (the
examples' image does).

| Plugin | Provisioning file | Read-only by |
| --- | --- | --- |
| Datasource | `provisioning/datasources/*.yaml` | Grafana: a provisioned datasource is read-only unless it sets `editable: true` |
| App plugin | `provisioning/plugins/*.yaml` (`jsonData`, `secureJsonData`) | The plugin: `jsonData.managed: true` makes the settings page show the values (secrets as set) in tabs by task (Teams, Email, Images, Database, Custom models, Advanced), each box with at most one live check (the Teams bot, the email server, the image storage, the database) and saves only the operations; provisioning writes the settings again at each start. Grafana's app provisioning has no `editable`, and Grafana 13 sends a plugin settings save to no plugin check |

An app plugin installed manually, without the flag, keeps an editable settings page.

## Team and model settings

A Grafana team is identified by its ID, so renaming a team changes nothing. The UI says "owner" for a model's
owner team and "subscribed team" for a team the owner chose; "Teams" always means Microsoft Teams. The roles,
the process and the routing are in [model-ownership.md](model-ownership.md).

### Team settings

In the operations' `teams`, by team ID. The team's admins change them in the team settings.

| Setting | What it does |
| --- | --- |
| Teams channel | Where the bot posts the team's cards (a channel ID) |
| Workflow link | The team's own Teams Workflow link, in place of the bot (a secret: only "set" is read back) |
| Default models | The models the team's dashboards list first, in order; the first is what they open on |
| Mutes | The team's mutes (the mute keeps its held notification) |

The team settings also shows what the team owns and is subscribed to, read-only.

### Model settings

In the operations' `models`, by model ID in lower case. A model without an entry has the defaults.

| Setting | Default | Changed by |
| --- | --- | --- |
| Owner (a team ID) | none | Taken or released by a team's admins; set or reset by Admins (`POST model/owner`) |
| Subscriptions (team ID to kind and entity IDs; Assigned) | none | The owner's team admins and Admins |
| Notifications | on; never changed by an owner change | The owner's team admins and Admins; without an owner, Admins |
| Alerts source | Azure alerts | The owner's team admins and Admins |
| Also owned (teams to tidy up) | none | Set by the move from the old owners; cleared when the owner saves the subscriptions |

The datasource reads the same entries (`GET operations`) to decide which alerts fire.

### Which model someone sees first

Their own default model (user storage), else the first default model of their first team that has any, else the first model that isn't nested.

## Pages

Operations are on the app's pages (`/a/azxmod-healthmodels-app/…`), in Grafana's **Observability** section
(`[navigation.app_sections]`; `docs/reference/settings.md` says how). The menu is Health models, Models, Maintenance and Settings;
the menu's pages are in `plugin.json` for their roles. A change to the pages in `plugin.json` needs a Grafana
restart.

| Page | Path | Shows |
| --- | --- | --- |
| Health models | `/a/azxmod-healthmodels-app` (the root) | A status board, one tile per model, worst state first: state, type (and tenant with several), the root entity's state over the last 24 h as a strip, active alerts, commitments met and missed over 24 h, teams (owner, teams that act on it, "+N following"), Model settings, the star (a favorite). A click on a tile opens the model's dashboard. Filters: **Team** (My teams, All, one team; kept per viewer in user storage; All for Admins and people in no team), Tenant, Type, State. A **Favorites** toggle (kept per viewer in user storage, `?favorites=1`) lists the starred tiles instead, each with a **Default** toggle for the viewer's own default model, a separate setting |
| Settings > Resource types | `settings?tab=resource-types` | The names and icons of the cards' resource types: the **Catalog** filter picks Azure, AWS, GCP or Custom (the table of types with name and icon, Save, Download, Upload YAML, Reset to shipped); the **Icons** button opens a drawer with Grafana's icons and a search (`?icons=1`). Everyone reads, Admins change |
| Plugin | `/plugins/azxmod-healthmodels-app` | The app plugin settings (Grafana Admins) |
| Settings > Teams | `settings` | Every Grafana team, in the model rows' look: channel (**No channel** is a warning), owns, subscriptions, last change; the cog opens its settings drawer, the name opens Models filtered to the team |
| Team settings | `settings?team=<team>` | A drawer over the list (half the window, resizable): channel (first), Notifications (channel, Workflow link, email, contact point, default model), Mentions, Models (owner, Acts on, Follows: the same rows and dialog as a model's Teams box), mutes; `&card=` shows the card's mute first (the card's Mute link) |
| Models | `models` | Every model in the root's rows, worst state first; the filters Team, Tenant, Type, State (Team shared with the root; **No owner** lists the models without one). A row's cog opens its settings drawer |
| Model page | `models/<model ID>` | The model's page, its tabs Graph, Commitments, Maintenance, Alerts and Settings (`?tab=`); Settings has Notifications (the owner picker, Post alert cards, the alerts source), Teams (the owner, then the teams that act on or follow, each with its channel) |
| Maintenance | `maintenance` | Every window across models, filtered to the viewer's by default |
| Acknowledge, Mute, Resolve | `acknowledge`, `mute`, `resolve` | Where the card's buttons land (not in the menu) |

The root reads `modelStatus` once per tenant (state, active alerts) and `modelObjectives` once per tenant over 24 h
(commitments met, missed, not measured). The tiles show as soon as the rows are known.

The strip is one `entityHistory` query per model over 24 h (the root entity is named like the model). Only tiles on
screen are read (an IntersectionObserver), at most four at a time across the page. A strip is read again on a reload once
its last good read is five minutes old. A failed read keeps the strip the tile had. A model with no history, or never
read, shows a gray strip with a tooltip, never an error. The part before the source's retention is hatched, "No history".

The tile shows its problems as a badge linking to the model's page. The model view on the dashboards links to
it too (**Model settings**).

### The model page

The model page (`pages/Models/ModelPage.tsx`) is the route `models/*`: `/a/<app>/models/<ID, URI-encoded>`, with
`?tab=commitments|maintenance|alerts|settings` (the Graph, the first tab, has none), `?entity=` for the picked entity and
`?from=<model ID>~<title>` (repeated, oldest first, at most three) for the way through the graph's context, which the
breadcrumb shows. Every link to a model (`modelUrl`, `openModelPage` in `src/models.ts`) is such an address; the list's
rows open it on the Graph (the Commitments page on Commitments). A modified click opens it in a new tab.

- The Settings tab keeps its boxes mounted while the viewer is on another tab, so an edit is still there on return.
  A box with unsaved changes (Settings, an open subscription or Channel editor, the owner picker) makes leaving the page
  ask first (`useLeaveGuard`: **Discard**, **Keep editing**); a change of tab or query is not leaving. A reload or closing
  the tab gets the browser's own question.
- A save re-reads the operations (owners, teams, settings; one cheap read), not the models' status, so the page shows the
  new owner, teams, notifications state and last change at once. Which cards are posted now still comes from the
  status, read at the next refresh.
- **Schedule maintenance** and **Edit** open the maintenance drawer over the page.
- Each box keeps its own Save, last change and revision check: a stale save answers 409 and the box shows the current data.

### The team settings drawer

The team drawer is a drawer, over the Settings page's Teams tab: `?team=<Grafana team ID>` carries it, opening from the list pushes the URL and closing goes Back,
a click on another team's row switches the drawer, and a box with unsaved changes (Channel, Contact point, a Following editor that differs from
the row, Default model) asks first (**Discard**, **Keep editing**). Every link to a team's settings (`teamSettingsUrl`)
is such a URL, from the Mute page, the issues list, the Database tab and the model page's owner line (which
switches to the Teams tab; Back returns to the model). There is no page of its own for a team. A save, Send test card or a mute change reads the
teams and the models' ownership again without the loading placeholder (and forgets the cached app settings), so the row
shows the channel, owned models, subscriptions and last change at once.

## Who may change what

The table is in [model-ownership.md](model-ownership.md#who-may-change-what). The rules are fixed on Grafana's org
roles and team membership; nothing to assign.

The backend checks each request against Grafana: the user's org role from the request, their teams and team admin
status read with the app's managed service account (`teams:read`, `teams.permissions:read`, `org.users:read` in the
app's `iam`), in `pkg/platform/access`. The frontend hides what the user may not change; the backend's check decides.

## Who may see what

Every viewer reads every page, with these limits on names and plugin facts:

| Fact | Who sees it by name | Everyone else |
| --- | --- | --- |
| A team's admins (`GET teams`, `GET teams/{id}`) | The team's members and Grafana Admins | The count ("2 team admins", or "Admins only" when none) |

The backend leaves the rest out of the reply; the pages only show what they get.

## Workflow

1. An Admin creates the Grafana teams. Grafana OSS provisions no teams from files: the local Grafana creates the test
   model's teams with Grafana's API and sets who owns what (`scripts/dev/teams.sh`, run by `start.sh`: the Application team takes the shop models and switches their notifications on, the owner subscribes the
   Platform team (Assigned) to their storage, queue and cache, the Payments team takes the Payments model); the
   examples are to create them with Terraform's Grafana provider (`grafana_team`, with members; planned). Team sync
   from Entra groups is Grafana Enterprise's.
2. Each team's admins set the team up: the Teams channel first, then the default model.
3. A team's admin takes a model listed under **No owner**; the owner sets it up; **Notifications** is on already.
4. Members work with the cards: mute, acknowledge, schedule maintenance.

## Later

- A channel per severity for a team (for example Sev0 and Sev1 to an on-call channel).
- The state in a database on the same PostgreSQL or MySQL server, for more than one Grafana replica.
