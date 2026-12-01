# Who gets a card

Every card is in your channel for one of three reasons: your team owns the model, acts on the entity, or follows the
model. The owner gets every card of its model; a team that acts on an entity gets that entity's cards too. A copy says **Following · read-only** in its header; the other cards say nothing. This page explains the three
roles, what each can do, and how to set them up.

## The three roles

A team has one role for each card it gets.

| Role | The team gets the card because | What its people can do |
| --- | --- | --- |
| **Owner** | It owns the model. It gets every card of the model | **Mute**, **Resolve** and **Acknowledge** |
| **Acts on** | The owner chose it for the entity. It gets the card in its own channel, next to the owner's | **Mute**, **Resolve** and **Acknowledge** |
| **Follows** | It follows the model | Read the card. A followed card is a read-only copy |

Mute and Resolve need the right role too: members mute, team admins resolve. See
[Who may change what](owners.md#who-may-change-what).

```text
Alert on entity "Storage account"
        |
        +-- the model's owner ---------------------> gets the card (Owner)
        |
        +-- teams assigned the entity -------------> each gets its own card (Assigned)
        |
        +-- teams that follow the model -----------> each gets a copy (Following)
```

A team that is both the owner and assigned the entity gets one card. A model with no owner posts to the teams that act
on or follow its entities only. A copy never takes a card from anyone. It closes with the card it copies.

If nobody can receive the card of an alert, nothing is posted and the **Diagnostics** page names the entity.

## Example

The test model has three teams.

| Team | Setup | Gets |
| --- | --- | --- |
| Application team | Owns `example-shop` and `online-shop` | A card for every alerting entity, for example Checkout and Storage account |
| Platform team | Acts on Storage account, Order queue and Cache | Its own card when one of those entities alerts, next to the Application team's |
| Payments team | Follows `online-shop` | A copy of every card of `online-shop`, in its own channel |

When Storage account turns Unhealthy:

1. The Platform team gets a card in its channel. Its people can mute, resolve and acknowledge it.
2. The Application team gets a card in its channel too. Each team mutes only its own.
3. The Payments team gets a copy headed **Following · read-only**, without buttons.

When Checkout turns Unhealthy, the Application team gets a card, and the Payments team gets a copy.

## Set it up

You need a team with a channel, a Workflow link or a contact point. Set that up first. See
[Teams and owners](owners.md#set-up-a-team).

### Make a team the owner

A team admin takes a model that has no owner. A Grafana Admin can also set the owner. See
[Take a model](owners.md#take-a-model).

### Make a team act on some entities

The owner's team admins do this in the model's settings.

1. Open **Models**, select the model's row, then its **Settings** tab.
2. In the **Teams** box, select **Add a team**.
3. Choose the team and the **Role** **Acts on**.
4. Under **Entities**, choose **Choose…**, tick the entities in the model's graph, then select **Save**.

The team gets the cards of exactly those entities, in its own channel. The owner still gets them too.

### Follow a model

Any team's admins do this in the team's settings, and the owner's team admins can add a follower in the model's
settings. Nobody has to approve it.

1. Open **Settings** > **Teams** and select the team. Its channel must be set.
2. In the **Models** box, select **Add a model** and choose the model.
3. Choose the **Role** **Follows**, the **Entities** and the **Filter**, then select **Save**.

To end it, select **Remove** in its row. The details are in [Follow a model](owners.md#follow-a-model).

## Read the role on a card

A copy has a small eye and **Following · read-only** in its header and no buttons. The cards of the owner and of a team
that acts on the entity have no label: they are your team's to handle.

On the settings pages the roles read **Owner**, **Acts on** and **Follows**.

For developers: [`pkg/engine/ownership`](../../plugin/pkg/engine/ownership/doc.go) and
[the design](../design/model-ownership.md).
