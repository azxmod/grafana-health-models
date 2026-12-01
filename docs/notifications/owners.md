# Teams and owners

Grafana teams run health models. Each model has one **owner** team. The owner makes other teams **act on** some
of its entities, and any team can **follow** a model. We say "owner", "acting team" and "following team", so
"Teams" always means Microsoft Teams. See [Who gets a card](who-gets-a-card.md) for how the three roles work.

| Role | Who | What it does |
| --- | --- | --- |
| Owner | One Grafana team per model | Sets up the model, chooses who gets its cards, switches **Post alert cards** off or on. Gets every card of the model. |
| Acts on | A team the owner chose for some entities | Gets those entities' cards in its own channel, mutes them, acknowledges them. |
| Follows | Any team that follows the model | Gets a read-only copy of the cards in its channel. Acts on nothing. |

A team's role in a model is one relationship, seen from both sides: the model's **Teams** box and the team's
**Models** box show the same rows and open the same dialog. **Acts on**: the team gets the card with
**Acknowledge**, **Mute** and **Resolve**, next to the owner's card. **Follows**: the team gets
a read-only **copy** of the card (see [Follow a model](#follow-a-model)). A copy never takes a card from anyone.

A model posts cards unless **Post alert cards** is off. It is on for every model, with or without an owner. A model with
no owner posts to the teams that act on or follow its entities only. Without an owner, only a Grafana Admin changes
the switch.

## Find the setup pages

Select **AzX Health Models** under **Observability** in Grafana's menu. The menu has **Health models**,
**Maintenance** and **Settings**. **Settings** has a tile for each group with an **Open** button: **Teams**,
**Models**, **Resource types** and, last, **Plugin**. Set up the plugin first, then the teams and the models.

## Create the teams

A Grafana Admin creates the teams in Grafana, under **Administration** > **Users and access** > **Teams**, adds
their people, and makes at least one a team admin. A team without a team admin can only be set up by an Admin. The
team's drawer on the **Teams** tab of **Settings** says **The team has no admins**.

The **Teams** tab of **Settings** lists every Grafana team with its channel (**No channel** when it has none), what it
owns, the models it acts on or follows, and its last change. Select a team's name to open its drawer.

## Set up a team

1. Open **Settings** > **Teams** and select the team's row. The line on top says who may change the team.
2. In the **Notifications** box, fill in the rows and select **Save**. Each way to reach the team works on its own, and a
   team needs at least one to get cards and to be added to a model.

   | Row | What to put |
   | --- | --- |
   | Email the members | On by default: the team's emails also go to each member's Grafana email address, besides the other ways. See [Email](email.md#give-your-team-email-addresses). |
   | Email | Addresses separated by commas. **Send test email** sends a test email. |
   | Teams channel | Where the Teams bot posts the team's cards. Paste the channel's link from Teams (… > **Copy link**) or its ID, such as `19:…@thread.tacv2`. **Send test card** posts a test card: an open alert on the team's model, marked TEST, with the graph image and without the buttons that act on an alert (see [Email](email.md#give-your-team-email-addresses)). |
   | Workflow link | The team's own Teams Workflow link, used in place of the bot. It posts each change as a new card. The page only says that it's set. |
   | Contact point | A Grafana contact point (email, pager, a webhook). The team's cards and copies also go there as Grafana alerts. See [Other channels](other-channels.md). |
   | Default model | The model the team's dashboards open on. |

   A badge next to each destination says **Working** or **Failing**; hover it for the details.
3. In the **Mentions** box, add the Teams tags the team's cards mention. See [Microsoft Teams](ms-teams.md).

The box shows the last change of its own settings: who made it and when.

## Take a model

A team admin takes a model that has no owner. First come, first served.

1. Open **Models** and choose **No owner** under **Team**. The list shows the models without an owner.
2. Select the model's row, then its **Settings** tab. In the **Notifications** box, choose the team under **Owner** and select **Save**. A team admin can choose the teams they admin. A Grafana Admin can choose any team.

Taking a model changes nothing else: **Post alert cards** stays as it was. The owner sets up the model next.

## Set up a model

The owner's team admins (and Admins) do this in the model's settings, a drawer: select the model's row, then its **Settings** tab.

1. In the **Notifications** box, choose the alerts source (Azure Monitor health models). Which entities alert is set on the entities, not here.
2. Leave **Post alert cards** on, or switch it off to stop the model's cards, and select **Save**.
3. In the **Teams** box, select **Add a team**. In the dialog, choose the team, its **Role** and its **Entities**, then select **Save**. To change a team later, select **Edit** on its row.

The **Teams** box lists the owner first, then a row per team: its name, "Acts on: Cache, Order queue, Storage account" or
"Follows: All entities · Unhealthy only", **Edit** and **Remove**. Under the name is the channel, when it is not the team's own.

A team gets the cards of exactly the entities you choose. Nothing passes down the graph: when Storage account goes
unhealthy, Checkout rolls up to unhealthy, so the team that acts on Checkout gets the Checkout card. Choose Storage
account for the team too if it should get that card as well.

Several teams may act on the same entity. Each gets a card of its own. An entity that the model no longer has is
flagged on its row: editing the team drops it, so pick the entity that replaced it. Entities added to the model later
go to its owner until you pick them.

### The dialog

| Field | What to choose |
| --- | --- |
| Team (or Model) | Who or what to add. Fixed when you edit. A team with no channel, Workflow link or contact point can't be chosen. |
| Role | **Acts on** or **Follows**. Fixed when you edit. **Acts on** is disabled unless you are a team admin of the model's owner or a Grafana Admin. |
| Entities | **All**, or **Choose…** to tick entities in the model's graph. A pick covers everything below it. |
| Filter | **Follows** only: **All**, **Unhealthy only** or **Commitments only**. |
| Channel | **Team's channel**, or **Another**: a Teams channel link or ID for this model. |

## Follow a model

A team follows a model to watch its health without taking part, for example an observability or operations team. Nobody
has to approve it, and either side can end it.

**The team's admins**, in the team's drawer:

1. Open **Settings** > **Teams** and select the team. Its channel must be set.
2. In the **Models** box, select **Add a model**, and choose the model.
3. Choose the **Role** **Follows**, the **Entities** and the **Filter**, and optionally another **Channel**.
4. Select **Save**. To change or end it, select **Edit** or **Remove** in its row.

**The owner's team admins**, in the model's **Teams** box: select **Add a team**, choose the role **Follows**, and
fill in the same fields. **Remove** ends it.

A model that no source lists any more, for example one moved to another resource group, shows in the team's **Models** box by its name (the last part of its ID, with the full ID on hover) and a grey **Not found** mark, after the models that exist.

- It is marked only when every source has answered with its models, so a source that is down marks nothing.
- Grafana Admins and the team's admins select **Remove** in its row to end the team's ownership or subscription.
- Nothing is removed automatically.
- An entry the settings file or API manages can't be removed here.

The filter decides only whether a copy **starts**. A copy that is open gets every update and its end, whatever the
state. For example, with **Unhealthy only**, a Degraded alert starts nothing, an Unhealthy one starts a copy, and a drop
back to Degraded updates it.

With **Commitments only**, a copy starts only for an entity the plugin finds to be a commitment in the model's graph. If
the graph can't be read within 3 seconds and the entity was never read before, no copy starts for that alert.

A team with no channel or Workflow link can't be added: the page says why. A team that loses its channel stays
added, gets no copies, unless its row has another channel for the model.

Any row, **Acts on** or **Follows**, can have another channel for the model. The cards or copies of that model then go
there, and **Resolve** works for cards in it. The channel counts as a destination: a team with no channel of its own
still gets that model's cards there, and the page doesn't flag it. It needs the Teams bot: a Workflow link posts to its
own channel only, so the page refuses another channel while the bot isn't set up.

To set it, select **Edit** on the team's row, choose **Another** under **Channel**, paste the channel's link from Teams
(… > **Copy link**) or its ID, and select **Save**. The dialog tells you when the paste is not a channel. **Team's
channel** removes it.

## Who gets a card

| The entity | Its cards go to |
| --- | --- |
| Entities with teams that act on them and have a channel or Workflow link | Each of those teams: a card of its own in its own channel, besides the owner's |
| Every entity | The model's owner, if it has a channel or Workflow link |
| Neither the owner nor an acting team can receive | Nobody. The **Diagnostics** page names the entity. |

A team that is the owner and acts on an entity gets one card. An acting team without a channel, a Workflow link or a
channel for the model doesn't count: it gets no card, and the **Diagnostics** page lists it. The "can't read
Azure" card goes to every owner.

Following teams get a copy on top of that, whatever the routing decided.

**No owner** under **Team** on **Models** lists the models without an owner.

Each team mutes its own card. A mute by one team leaves the other teams' cards as they are. A copy has no **Mute**: a
following team only reads it.

## Change or remove the owner

The owner's team admins clear **Owner** in the **Notifications** box, select **Save** and confirm. The model has no
owner again and is listed under **No owner** again. Its other teams and **Post alert cards** stay as they were.

Deleting the owner team in Grafana does the same. A Grafana Admin can also choose another team under **Owner** and
select **Save** to give the model to it directly, or clear the owner of any model. The new owner starts with
**Post alert cards** off. The box shows the last change: who, when and what.

## When a model moves or is recreated

A model moved to another resource group or subscription, or created again in another one, is a new model: it has no
owner or teams until you set them. A model created again with the same name in the same group keeps its settings. See [Move or recreate a model](../health-models/azure.md#move-or-recreate-a-model).

## Which model a person sees first

A dashboard opened without a model shows the person's own default model: the one they marked **Default** on the **Favorites** tab of **Health models**.
Else it shows the default model of their first team that has one, else the first model.

## Who may change what

| Who | May |
| --- | --- |
| Everyone | See every page, and the maintenance windows. |
| Team members | Mute their team's cards. Schedule maintenance on the entities their team acts on. Acknowledge any Azure alert of a model their team acts on something in (Azure's alert details don't say which entity raised it). |
| An owner's members | Schedule maintenance on the model. Acknowledge any of its Azure alerts. |
| A team's admins | Change the team's channel, Workflow link, contact point and default model. Take a model that has no owner for the team. Make the team follow any model, and end it. |
| An owner's team admins | Change the model's settings and its teams (**Acts on** and **Follows**), including each row's channel. Clear the owner. |
| Editors | Acknowledge any Azure alert the datasource can read, and schedule maintenance anywhere. |
| Admins | Everything, including naming any team as **Owner**. |

The plugin checks each change against Grafana's teams. The pages hide what you may not change.
