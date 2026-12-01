# Set up teams and owners

Grafana teams run health models: each model has one owner team, other teams act on some of its entities, and any team
can follow a model. This page is for Grafana Admins and team admins who decide who gets which card.

## Understand the three roles

A team has one role for each card it gets:

| Role         | The team gets the card because                    | What its people can do                          |
| ------------ | ------------------------------------------------- | ----------------------------------------------- |
| **Owner**    | It owns the model. It gets every card of the model | **Mute**, **Resolve** and **Acknowledge**       |
| **Acts on**  | The owner chose it for the entity                  | **Mute**, **Resolve** and **Acknowledge**       |
| **Follows**  | It follows the model                               | Read the card. A followed card is a read-only copy |

For example, the online shop has three teams:

| Team             | Setup                                          | Gets                                                                   |
| ---------------- | ---------------------------------------------- | ---------------------------------------------------------------------- |
| Application team | Owns `online-shop`                             | A card for every alerting entity                                       |
| Platform team    | Acts on Storage account, Order queue and Cache | Its own card when one of those entities alerts, next to the owner's    |
| Payments team    | Follows `online-shop`                          | A copy of every card, in its own channel, headed **Following · read-only** |

A team that's both the owner and acting on an entity gets one card. A copy never takes a card from anyone, and it
closes with the card it copies. When nobody can receive an alert's card, nothing is posted and the
[Diagnostics](../administration/diagnostics.md) page names the entity.

Each team mutes its own card. A mute by one team leaves the other teams' cards as they are.

## Create the teams

A Grafana Admin creates the teams in Grafana:

1. Open **Administration** > **Users and access** > **Teams** and create the team.
2. Add its people.
3. Make at least one of them a team admin. A team without a team admin can only be set up by a Grafana Admin.

To fill a team from an Entra ID group, see [Sync team members from Entra ID groups](../administration/entra-groups.md).

## Give a team a channel

A team needs at least one way to be reached before it gets cards or joins a model.

1. Open **AzX Health Models** > **Settings**. The **Teams** tab lists every Grafana team with its channel, what it
   owns and what it acts on or follows.
2. Select the team's row. The team's drawer opens.
3. In the **Notifications** box, fill in one or more rows, then select **Save**.

![A team's drawer with the Notifications box: email, Teams channel, Workflow link, Slack channel, contact point and default models](../images/notifications/team-settings.jpg)

| Row                   | What to enter                                                                                                                         |
| --------------------- | ------------------------------------------------------------------------------------------------------------------------------------- |
| **Email the members** | On by default: the team's emails also go to each member's Grafana email address. See [Email](email.md).                               |
| **Email**             | Addresses, separated by commas.                                                                                                       |
| **Teams channel**     | Where the Teams bot posts. Paste the channel's link from Teams (**…** > **Copy link**). See [Microsoft Teams](ms-teams.md).           |
| **Workflow link**     | The team's own Teams Workflow link, used in place of the bot. The page only says that it's set.                                      |
| **Slack channel**     | Where the Slack app posts. See [Slack](slack.md).                                                                                     |
| **Contact point**     | A Grafana contact point. The team's cards also go there as Grafana alerts. See [Contact points](contact-points.md).                 |
| **Default models**    | The models the team's dashboards list first. The first is the one they open on.                                                      |

A badge next to each destination says **Working** or **Failing**. Hover over it for the details. To try the
destinations, select **Send test card**. It posts a card marked TEST.

## Take a model

A team admin takes a model that has no owner. The first team to take it gets it.

1. Open **Models**, and under **Team**, select **No owner**.
2. Select the model's row, then the **Settings** tab.
3. In the **Notifications** box, under **Owner**, select your team.
4. Select **Save**.

![A model's Settings tab: the Notifications box with the owner and Post alert cards, and the Teams box](../images/notifications/model-settings.jpg)

Taking a model changes nothing else: **Post alert cards** stays as it was. A team admin can choose the teams they
admin. A Grafana Admin can choose any team, and can give a model to another team directly.

To release a model, clear **Owner**, select **Save** and confirm. The model is listed under **No owner** again. Its
other teams and **Post alert cards** stay as they were. Deleting the owner team in Grafana does the same.

## Add a team that acts on some entities

The owner's team admins choose which teams act on which entities.

1. On the model's **Settings** tab, in the **Teams** box, select **Add a team**.
2. Under **Team**, select the team.
3. Under **Role**, select **Acts on**.
4. Under **Entities**, select **Choose…** and select the entities in the model's graph.
5. Select **Save**.

![The Add a team dialog with the team, its role, its entities and its channel](../images/notifications/relation-dialog.jpg)

The team gets the cards of exactly those entities, in its own channel, besides the owner's card. Nothing passes down
the graph: when Storage account turns Unhealthy, Checkout rolls up to Unhealthy, so the team that acts on Checkout
gets the Checkout card. Choose Storage account for the team too if it should get that card as well.

Several teams can act on the same entity. Each gets a card of its own. Entities added to the model later go to the
owner until you pick them.

## Follow a model

A team follows a model to watch its health without taking part, for example an operations team. Nobody has to approve
it, and either side can end it.

1. Open **Settings** > **Teams** and select the team. Its channel must be set.
2. In the **Models** box, select **Add a model**, then select the model.
3. Under **Role**, select **Follows**.
4. Select the **Entities** and the **Filter**: **All**, **Unhealthy only** or **Commitments only**.
5. Select **Save**.

The owner's team admins can add a follower from the model's **Teams** box the same way.

The filter decides only whether a copy starts. An open copy gets every update and its end, whatever the state. For
example, with **Unhealthy only**, a Degraded alert starts nothing, an Unhealthy one starts a copy, and a drop back to
Degraded updates it.

To change or end a role, select **Edit** or **Remove** on its row.

## Send a model's cards to another channel

Any row, **Acts on** or **Follows**, can have its own channel for the model. The model's cards then go there instead
of the team's channel.

1. On the team's row in the model's **Teams** box, select **Edit**.
2. Under **Channel**, select **Another**.
3. Paste the Teams channel's link or ID.
4. Select **Save**.

Another channel needs the Teams bot. To go back to the team's channel, select **Team's channel**.

## Know who may change what

| Who                    | May                                                                                                                       |
| ---------------------- | ------------------------------------------------------------------------------------------------------------------------- |
| Everyone               | See every page and the maintenance windows                                                                                |
| Team members           | Mute their team's cards. Schedule maintenance on the entities their team acts on. Acknowledge an Azure alert of a model their team acts on. |
| An owner's members     | Schedule maintenance on the model. Acknowledge any of its Azure alerts.                                                  |
| A team's admins        | Change the team's destinations and default models. Take a model that has no owner. Make the team follow a model.        |
| An owner's team admins | Change the model's settings and its teams. Release the model.                                                             |
| Editors                | Acknowledge any Azure alert the datasource reads, and schedule maintenance anywhere                                       |
| Grafana Admins         | Everything, including naming any team as owner                                                                            |

The pages hide what you may not change.

## When a model moves or is recreated

A model moved to another resource group or subscription is a new model: it has no owner or teams until you set them.
A model created again with the same name in the same group keeps its settings. See
[Move or recreate a model](../health-models/azure.md#move-or-recreate-a-model).

A model that no source lists any more shows in the team's **Models** box with a gray **Not found** mark. Nothing is
removed automatically. Select **Remove** on its row to end the team's role.
