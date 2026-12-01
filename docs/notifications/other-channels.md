# Other channels

The AzX Health Models plugin posts its cards to Microsoft Teams and Slack, and sends them as [email](email.md) itself. To
get the same alerts in PagerDuty, a webhook or any other tool Grafana has a contact point for, give your team a contact
point.

## Enriched alerts

An enriched alert is a card as a Grafana alert. It carries a summary line, the model and the commitment, the state and
severity, a link to the graph image, and links to the health model and the commitment. It goes to your team's
contact point.

How it works:

- While a card is open, one enriched alert fires. It resolves when the card resolves.
- The alert follows the card. A change from Degraded to Unhealthy resolves the old alert and fires a new one.
- The alert shows up within one check interval of the card, 30 seconds by default.
- Muting a commitment resolves its enriched alert, so the contact point gets a resolved message. **Post alert cards** off
  does the same. Unmuting brings the alert back if the card is still open.
- When the plugin can't read its cards or Azure, nothing changes: open alerts stay open and no new ones appear.

### Give your team a contact point

1. Open **Settings** > **Teams** and select your team's row.
2. Under **Contact point**, pick a Grafana contact point.
3. Select **Save**.

Team admins and Grafana Admins can change it. A team can receive with a contact point alone, without a Teams channel.

The plugin adds the alert rule **AzX Health Models enriched: <your team>** to its folder and sends it to the
contact point. Clear the contact point and the rule goes away. If you had turned on the plugin-wide **Enriched alerts** setting before, set the contact point in each team's settings after the upgrade; nothing is moved for you. Each team with a contact point has its own rule.

If Grafana no longer has the contact point (someone deleted it), the team's settings say so and the rule goes away.
Pick another contact point, or clear it. If the contact point comes back, so does the rule.

Don't pick the contact point **AzX Health Models cards**. That contact point turns alerts into cards, and the plugin
refuses it.

### What your team gets

The contact point gets what the Teams channel would get:

- The cards of the entities your team acts on, or of the model when your team owns it and no other team acts on them.
- The copies of the models your team follows. The alert says it is a copy and names the teams that are Owner or Assigned. That is how a
  team follows a model by email.

A follow filter works the same way: it decides which copies start.

The contact point also hears when your team's cards don't reach Teams. See
[Get an email when your cards don't reach Teams](ms-teams-reference.md#get-an-email-when-your-cards-dont-reach-teams).

### Grouping and policies

The rule sends straight to the contact point, grouped by `alertname`, `model` and `commitment`, so each
commitment gets its own message. Grafana skips notification policies for a rule that has its own contact point, so
your notification policies don't apply to these alerts. Silences do. Every enriched alert has the label
`azxmod_enriched="true"`, which a silence can match.

### What an alert holds

| Label                 | What it is                                                                                                       |
| --------------------- | ---------------------------------------------------------------------------------------------------------------- |
| `azxmod_enriched`     | Always `true`. Match on it.                                                                                      |
| `team_id`             | The ID of the team the alert is for. It stays the same if the team is renamed.                                   |
| `model`, `commitment` | The names of the health model and the commitment.                                                                |
| `state`, `severity`   | The health state (Degraded or Unhealthy) and the severity.                                                       |
| `source`              | `azure` or `custom`.                                                                                             |
| `owner`               | The model's owner team's name; none for a model without one.                                                     |
| `summary`             | One line, such as "Checkout is unhealthy".                                                                       |
| `copy`                | On a copy only: `true`.                                                                                          |
| `image_url`           | The graph image. Without image storage there is none.                                                           |
| `model_url`           | The health model's dashboard (the chat cards' **Health model** button opens the model's page instead).          |
| `entity_url`          | The commitment's page on the dashboard.                                                                          |
| `problem`, `through`  | On "your alerts don't reach Teams" only: `unreached`, and the destination (`teams`, `workflow` or `email`).             |
| `reason`, `next_step` | On the same alert: why the cards don't arrive, and what to do. `next_step` is also the annotation `description`. |

The rule copies `summary`, `state`, `image_url`, `model_url` and `entity_url` into the annotations of the alert, and adds the team's name as `team`, where
contact point templates read them. A change to a label makes a new alert, so the text of the alert stays short and
fixed for as long as the state is.

### Webhook example

For a webhook, use the labels and annotations in the payload. Grafana's default webhook body has them all. To write
the message yourself, use a contact point template that reads the annotations `summary`, `state`, `image_url`,
`model_url` and `entity_url`.

## Email

AzX Health Models sends its own email, with the graph image attached and one thread per incident. See
[Email](email.md). A contact point is for other tools, such as PagerDuty or a webhook.

For developers: [Chat platforms](../design/chat-platforms.md).
