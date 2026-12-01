# Get cards in Slack

AzX Health Models posts its alert cards into Slack with a Slack app's bot: one message per incident, updated in place,
with each change in its thread. It works for Azure Monitor and custom health models, and the card has the same content as
the [Teams card](ms-teams.md).

The setup, once per Slack workspace, is in the [Slack app runbook](../../slack-app/README.md).

## What the card looks like

The card is a Slack message made of blocks:

- a header with the state's emoji and the heading ("Checkout is unhealthy");
- a line with **Following · read-only** on a copy (the other cards have none), Azure's alert state (**New** or **Ack**),
  the severity, the incident number (`#123`), **Flapping** when the alert fired again soon after it recovered, and the
  time in the reader's own zone;
- Azure's description of the problem, or the cause the graph shows, with the user groups the team mentions;
- a line when the commitment is muted or in maintenance;
- **Model:** and the model's name;
- the graph image ([how to read it](ms-teams.md#read-the-graph-image));
- the buttons **Health model**, **Timeline**, **Mute**, **Resolve** and the link of the alert itself (**Acknowledge**,
  **Alert in Azure** or **Alert in Grafana**). They're links that open Grafana: Slack never calls it, so a Grafana on
  a laptop works. A copy has no **Mute**, **Resolve** or **Acknowledge**.

A change to the state edits the card and adds a line to its thread ("Chat  Degraded → Unhealthy"). When the commitment
recovers, the card says so and the thread gets a last line.

## Give your team a Slack channel

1. Open **Settings** > **Teams** and select your team's row.
2. In **Notifications**, paste the channel's link (the channel's name > **Copy** > **Copy link**) or its ID in
   **Slack channel**.
3. In the channel, type `/invite` and pick **AzX Health Models**: the app posts only to channels it's in.
4. Select **Save**, then **Send test card** to check that the card arrives.

The badge under the label says **Working** or **Failing**; hover it for the reason and what to do ("The Slack app isn't
in the channel: type /invite"). Team admins and Grafana Admins change the channel. A team can receive in Slack alone.

A team can post to Teams, Slack and email at once; each is its own row and fails on its own. Slack follows the same
rules as a Teams channel: the owner and the teams that act on an entity get it, a copy goes to the teams that follow,
and **Post alert cards** off, **Mute** and maintenance windows hold it back.

## Mention user groups

A team's **Mentions** box lists the workspace's Slack user groups under **Slack user groups** once the team has a Slack
channel. Add a group and choose, for Unhealthy and Degraded, **Off**, **Once** or **Every change**, as for
[Teams tags](ms-teams.md#mention-teams-tags). A team with both channels has both lists, each with its own groups.
The card mentions its groups in the first post and in thread replies; copies and muted cards mention no one.
Each group can be limited to models, as for Teams tags, and the settings file and API set them with `chat: slack` ([settings file](../administration/settings-file.md#mentions)).

## Choose how the image comes

The **Images** setting (**Configuration** > **Slack** tab, [Settings](../reference/settings.md#the-settings)) sets how
every Slack card carries the graph image. Grafana Admins change it.

| Choice                 | What the card does                                                                                         |
| ---------------------- | ---------------------------------------------------------------------------------------------------------- |
| **Embedded** (default) | Uploads the image to Slack and shows it in the card; a file no card shows any more is deleted. The app needs `files:write`. No storage needed. |
| **Linked**             | Shows the image from the images storage, with the same signed link as the Teams card.                      |

## Limits

- Slack allows 50 blocks and 3,000 characters in a block; a longer description is cut.
- When Slack limits the app, AzX Health Models waits up to 5 seconds and sends again; a longer wait fails that card, which is tried again with the next change, so one throttled channel doesn't hold up the others.
- When Slack refuses the image, the card is posted without it and says "Graph not shown".
- A file uploaded before a restart of Grafana that a later image replaces stays in Slack: the plugin remembers the files of its current run only.
- A card Slack no longer has (deleted, or the app removed from the channel) is posted again as a new card.
- The buttons are links. Acknowledging, muting and resolving happen in Grafana, not inside Slack.
