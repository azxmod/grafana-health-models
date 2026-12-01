# Teams app

The Teams app **AzX Health Models** is a notification-only bot. It posts the alert cards into a channel and updates
them in place (🔴 → 🟢). It's optional: a team can also post through a Teams Workflow link or a Grafana contact point.
What a card shows and does: [Microsoft Teams cards](../docs/notifications/ms-teams.md). Problems and limits:
[Teams cards: reference](../docs/reference/teams-limits.md).

## Choose how to post

Each team picks its destination in its team settings: a Teams channel for the bot or its own Workflow link, and a contact
point if it wants one. See [Teams and owners](../docs/notifications/owners.md).

|                                | Workflow link                     | Teams bot                                                    |
| ------------------------------ | --------------------------------- | ------------------------------------------------------------ |
| Messages                       | A new post for every change       | One card per incident, updated in place until it recovers    |
| Thread                         | No                                | Each change gets a line in the card's thread                 |
| What the commitment depends on | Not followed                      | Checked every check interval, with a line in the thread      |
| Nested entities' graphs           | No                                | Behind a **Graphs** toggle on the card                        |
| Set up in Teams                | A Workflow in the channel         | The Teams app package in the team                            |
| Your tenant must allow         | Workflows in Teams                | A Teams admin publishing the app to the teams that get cards |
| Secret                         | The link: anyone with it can post | A client secret (in Key Vault for the Azure examples)        |
| Posted as                      | The Workflow                      | The Teams app, **AzX Health Models**                         |

## Before you start

- **Grafana must be reachable by the people who select the cards.** Grafana posts the cards and Teams never calls it,
  but the card's buttons are links that open Grafana in the browser of whoever selects them. Their browser needs
  Grafana's address: on the network, the VPN or the IP allow list.
- **A database for the plugin**, which keeps which card each alert is on, and the operations, across restarts. See
  [Database](../docs/reference/settings.md#database).
- **Optional, the images storage**: Embedded images (the default) need none. Linked images and the Workflow link do:
  [Add the graph image](#add-the-graph-image).

## The path in short

| Step                                                                                        | Who                               | Where                             |
| ------------------------------------------------------------------------------------------- | --------------------------------- | --------------------------------- |
| [1. Register the bot](#1-register-the-bot)                                                  | You, or whoever may register apps | Teams Developer Portal, Grafana   |
| [2. Build the Teams app](#2-build-the-teams-app)                                            | You                               | `teams-app/build.sh`              |
| [3. Publish it and install it in the teams](#3-publish-the-app-and-install-it-in-the-teams) | A Teams admin                     | Teams admin center                |
| [4. Check the teams and add private channels](#4-check-the-teams-and-add-private-channels)  | Each team's owner                 | Teams                             |
| [5. Enter each channel in Grafana](#5-enter-each-channel-in-grafana)                        | Each team's admin                 | Grafana, **Settings** > **Teams** |

The bot posts only into the teams that have the app installed. Install it in the teams that receive cards, and don't
make it available to everyone.

### What to ask your Teams admin

Send them the zip from step 2 and this:

> Upload this Teams app to our organization's catalog (Teams admin center, **Teams apps** > **Manage apps** >
> **Actions** > **Upload new app**). Then install it in these teams (the app > **Add to team**): _<teams>_. That's
> what makes the bot work. Limit who else can add it: **Users and groups** > **Availability** > **Specific users or
> groups**, with the Microsoft 365 groups of those teams; not **Everyone**. When a team owner adds it, Teams asks them
> to let the app read the team's tags (`TeamworkTag.Read.Group`), for mentions in the cards.

## 1. Register the bot

The bot is registered once. Grafana signs in as the bot with its app ID, tenant and secret, so Grafana can run
anywhere: in Azure or not, in the Teams tenant or another one. You need the right to register apps in the tenant.

1. In the [Teams Developer Portal](https://dev.teams.microsoft.com), select **Tools** → **Bot management** → **+ New
   Bot**, name it _AzX Health Models_ and select **Add**. Copy the bot's **app ID**.
2. On the bot's page, select **Client secrets** → **Add a client secret**. Copy the secret at once; it's shown only
   then.
3. Give the secret to Grafana:
   - Azure examples: put it in the Key Vault as `teams-bot-app-secret` and list it in `secrets_in_vault`. See
     [Secrets](../examples/azure-container-apps/README.md#secrets).
   - Other deployments: set `GRAFANA_TEAMS_BOT_APP_ID`, `GRAFANA_TEAMS_BOT_TENANT_ID` and
     `GRAFANA_TEAMS_BOT_APP_SECRET`.
   - Or enter the app ID, the tenant ID and the secret in the **Teams bot** box on the **Teams** tab of the plugin's
     page (**Configuration**; not when the deployment provisions them).
4. Check that the **Teams bot** box says "Signed in". Otherwise it says "Can't sign in" and why.

The bot needs no messaging endpoint: it only sends. The tenant ID is the tenant you registered the bot in. When your
Teams tenant is another one, register the bot as multi-tenant and also enter the Teams tenant as **Teams tenant ID**
(provisioned: `GRAFANA_TEAMS_TENANT_ID`).

### Renew the secret

A bot can have two secrets at a time, so there's no gap:

1. Add a new client secret on the bot's page in the Teams Developer Portal.
2. Enter it in every Grafana that uses the bot.
3. Check that the **Teams** tab says "Signed in".
4. Delete the old secret in the Developer Portal.

## 2. Build the Teams app

Run `teams-app/build.sh <bot app ID>`, from the repository or from the release's
`azx-health-models-teams-kit-<version>.zip`. The package is `dist/azx-health-models-teams.zip`. You build it once for
a bot, not once for each Grafana. What it holds is under [The package](#the-package). The app asks for one optional
permission, for mentions; `-no-mentions` leaves it out ([Permission for mentions](#permission-for-mentions-optional)).

## 3. Publish the app and install it in the teams

A Teams admin does this in the [Teams admin center](https://admin.teams.microsoft.com). The app goes to your
organization's catalog; installing it in a team is what lets the bot post there.

1. Select **Teams apps** → **Manage apps** → **Actions** → **Upload new app**, and upload the zip. (A user can also
   upload it from Teams with **Submit an app to your org**; an admin approves it.)
2. Install it in the teams that receive cards: open the app, select **Add to team**, search for the team, select it
   and select **Apply** ([Preinstall apps](https://learn.microsoft.com/microsoftteams/install-teams-apps#install-apps-in-an-existing-team)).
   Repeat for each team. To script it, Microsoft Graph's
   [Add app to team](https://learn.microsoft.com/graph/api/team-post-installedapps) installs the app in one team a call.
3. Limit who else can add the app: open the app, select **Users and groups** → **Availability** → **Edit
   availability**. Under **Available to**, select **Specific users or groups**, search for the Microsoft 365 groups of
   those teams and select **Apply**. Don't select **Everyone**. Each team is backed by a Microsoft 365 group that holds
   its membership, so a team's group is its members
   ([Microsoft 365 Groups and Teams](https://learn.microsoft.com/microsoftteams/office-365-groups)).
4. Leave the app's **Status** on **Allowed**.

Availability takes up to 24 hours to reach every client
([app centric management](https://learn.microsoft.com/microsoftteams/app-centric-management#add-or-modify-app-availability-for-users)).
Guests can't use an app that's available to specific users or groups.

Set the availability right after the upload. An app you haven't set follows **Custom apps** → **Let users install and
use available apps by default** in **Org-wide app settings** (**Manage apps** → **Actions**). Turn that setting off to
keep every uploaded custom app from reaching everyone until you assign it.

**To check:** whether **No one** is enough, so that no user can add the app and the installs in the teams keep working.
Microsoft Learn doesn't say what happens to an app already installed in a team when its availability changes, nor
whether members of a team outside the availability see the bot's posts. Try it with one team before you rely on it.
Until then use the teams' groups as above.

The manifest's `defaultBlockUntilAdminAction` has no effect on an app built for your organization, so the package
doesn't set it.

## 4. Check the teams and add private channels

1. When the admin has installed the app in a team, it covers all of the team's standard channels and there's nothing
   more to do for them. Step 5's test card shows whether it is.
2. Alternative, when the availability includes you: a team owner opens **Apps** in Teams, finds **AzX Health Models**
   under **Built for your org**, and selects **Add to a team**.
3. Add the app to each private or shared channel manually: the channel's **⋯** → **Manage channel** → **Apps**, select
   the app and **Add**. First install the app in the channel's host team.

If the app isn't in a team or channel, Teams refuses the card. The team's settings say "The AzX Health Models app isn't
in this team or channel: add it in Teams, then post a test card".

## 5. Enter each channel in Grafana

1. In Teams, open the channel's **⋯** → **Get link to channel**.
2. In Grafana, open **Settings** → **Teams**, select the team, paste the link into **Channel** and select **Save**.
3. Select **Send test card**. A card titled "TEST · Test card" appears in the channel, and the team's settings show
   "Working since …".

Set the channel to the **Threads** layout, so each card's thread lines stay under the card. A team can also use a
Workflow link instead: [Use a Workflow link](#use-a-workflow-link).

The channel link's parts, and the problems the team's settings can show: [Teams cards: reference](../docs/reference/teams-limits.md).

## Use a Workflow link

A Workflow link must be a Teams Workflow's own address, on `logic.azure.com` or `environment.api.powerplatform.com`.
The plugin refuses any other address, doesn't follow redirects and doesn't connect to private addresses.

1. In the team's Teams channel, add a Workflow from the template **Send webhook alerts to a channel**.
2. Copy the Workflow's link.
3. Open **Teams**, select the team, paste the link into **Workflow link** and select **Save** under **Channel**.

The link lets anyone who has it post to the channel, so the plugin stores it encrypted, with the **State encryption
key** from the **Teams** tab (or `GRAFANA_STATE_ENCRYPTION_KEY`). Without the key, saving a link fails with "Set
the state encryption key on the plugin page first". If the key is lost or changed, the team's settings say "Workflow link
can't be read: enter it again", the **Teams** list flags it, and the team gets cards through its channel if it has one.
The plugin never shows a saved link again.

## Add the graph image

A Linked image needs a storage account for the images; so does a Workflow link, which always links its image. Enter the
account, container and key in **Image storage** on the **Images** tab. A provisioned deployment sets
`GF_EXTERNAL_IMAGE_STORAGE_AZURE_BLOB_ACCOUNT_NAME`, `…_CONTAINER_NAME` and `…_ACCOUNT_KEY`.

The storage container stays private. Each card links its images with a read-only link for 365 days, because Teams
only shows linked images. How the images are drawn: [Graph images](../docs/notifications/graph-images.md).

## One bot or several

A Grafana that has a bot's secret can post to every team that added that bot's app. Teams has no lock for one team
or one Grafana. So choose by who should be able to reach whom:

| Setup                     | How                                                  | Effect                                                                       |
| ------------------------- | ---------------------------------------------------- | ---------------------------------------------------------------------------- |
| Several Grafanas, one bot | Enter the same app ID, tenant and secret in each     | One Teams app. Every one of those Grafanas can reach every team that has it. |
| A bot for each Grafana    | Register another bot and build its own app, as below | A team that added only one app is reached only by that bot's Grafana.        |

A team chooses its Grafana by pasting its channel's link in its team settings in that Grafana.

### Two bots in one Teams tenant

Each bot needs its own Teams app. For example, the production Grafana uses one bot and the test Grafana another. Give
the second app its own app ID and name, so the first one doesn't change: `build.sh -id <GUID> -name-suffix "(Test)" <app
ID>`. Keep the GUID for the app's updates. The suffix follows the name after a space, so `(Test)` names the app
"AzX Health Models (Test)"; with the space, the short name takes up to 30 characters, so the suffix up to 12.

## Update the app

1. Build a new package. Keep the app ID (and the GUID, if you used `-id`) so Teams sees an update.
2. In the Teams admin center, open **Teams apps** → **Manage apps** → the app and select **Upload file**.

The policies and availability of the old version stay for the new one, and so do the bot and the channels. Teams
updates every team that has it. Only releases whose notes say the Teams app changed need this.

## Test with a custom app upload

To try the app in one team before the catalog, upload it from Teams: **Apps** → **Manage your apps** → **Upload an app**
→ **Upload a custom app**. It works when your Teams admin allows it:

- **Org-wide app settings** in the Teams admin center: **Custom apps** allowed.
- The app setup policy of your user has **Upload custom apps** on.
- The team's **Manage team** → **Settings** → **Member permissions** has **Allow members to upload custom apps** on.

Remove the test copy before the admin publishes the app, so the team has one.

Microsoft Learn pages this guide relies on:
[Manage apps](https://learn.microsoft.com/microsoftteams/manage-apps),
[app centric management](https://learn.microsoft.com/microsoftteams/app-centric-management),
[Manage custom apps](https://learn.microsoft.com/microsoftteams/teams-custom-app-policies-and-settings),
[Preinstall apps](https://learn.microsoft.com/microsoftteams/install-teams-apps) and
[`defaultBlockUntilAdminAction`](https://learn.microsoft.com/microsoftteams/platform/concepts/deploy-and-publish/add-default-install-scope#block-apps-by-default-for-users-until-an-admin-approves).

## Automating it

Optional, for whoever has the rights. `register-bot.sh` does step 1 with the Azure CLI; the rest stays with the admin
and the team owners.

```sh
teams-app/register-bot.sh --vault <key vault name>      # or --env .env; add --multi-tenant for another Teams tenant
```

It creates the app registration _AzX Health Models_ in Entra (an existing one is reused), makes a client secret and
writes it straight into the vault as `teams-bot-app-secret` (or into the `.env` file as
`GRAFANA_TEAMS_BOT_APP_SECRET`, mode 600). It prints the app ID and the tenant ID, never the secret. `--new-secret`
makes another secret for an existing registration.

A Teams admin who prefers PowerShell sets the availability of step 3 (the installs in the teams are the admin center's
**Add to team** or the Graph call above) with `Update-M365TeamsApp -Id <catalog app ID>
-AppAssignmentType UsersAndGroups -OperationType Add -Groups <group object IDs>`
([reference](https://learn.microsoft.com/powershell/module/microsoftteams/update-m365teamsapp)).

## Permission for mentions (optional)

The app asks for one permission, a resource-specific consent (RSC): `TeamworkTag.Read.Group` (application). The bot
uses it to list the tags of the teams it's in, so a team's settings can offer them for
[mentions](../docs/notifications/ms-teams.md#mention-teams-tags). It reads nothing else, and the bot's app registration needs no
permission or tenant-wide consent for it. Cards post the same with or without it.

A team owner grants it when they add or update the app in the team. Teams asks for an app's permissions all together
at that moment. Your tenant's team RSC setting decides who may grant it
([Microsoft's page](https://learn.microsoft.com/microsoftteams/platform/graph-api/rsc/preapproval-instruction-docs)):

| Team RSC setting                                    | What you do                                         |
| --------------------------------------------------- | --------------------------------------------------- |
| `ManagedByMicrosoft` (default), `EnabledForAllApps` | Nothing: the owner grants it when adding the app    |
| `EnabledForPreApprovedAppsOnly`                     | Ask your admin for a preapproval policy for the app |
| `DisabledForAllApps`                                | Build the package without the permission (below)    |

To leave mentions out, build with `-no-mentions`: `teams-app/build.sh -no-mentions <bot app ID>`. The package then
asks for no permission. The teams' settings say the tags can't be listed, and cards mention no one.

A team that installed a version before 1.1.0 grants the permission when it updates the app: **Update** under the app's
entry in **Manage your apps**, or the admin uploads the new package as in [Update the app](#update-the-app). Until then
the settings say the tags can't be read.

## The package

| File                                     | What                                                                                          |
| ---------------------------------------- | --------------------------------------------------------------------------------------------- |
| `manifest.json`                          | Schema 1.30, one bot, team scope, notification only, one resource-specific permission (above) |
| `color.png`, `outline.png`               | The icons: 192 × 192, and 32 × 32 white on transparent                                        |
| `color.svg`, `outline.svg` (this folder) | The icons' sources: AzX over a pulse line from Unhealthy to Healthy                           |

`./build.sh [-id GUID] [-name-suffix TEXT] [-no-mentions] [BOT_ID]` fills in the bot's app ID and builds the zip,
`dist/azx-health-models-teams.zip`. Without `BOT_ID` it reads `GRAFANA_TEAMS_BOT_APP_ID` from the environment or
`.env`. The manifest's `version` is the release's version (`scripts/release/bump.sh` sets both), without the
pre-release part: Teams accepts only `x.y.z`, from 1.0.0 up.
