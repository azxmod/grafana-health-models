# Teams limits

The limits of the cards in Microsoft Teams, and how the plugin works within them. How a card looks:
[Microsoft Teams cards](../notifications/ms-teams.md).

## Message limits

| What | Limit |
| ---- | ----- |
| A Workflow link's message | 28 KB. |
| Teams answers 429 or 503 | The plugin sends again after `Retry-After`, 3 attempts; Grafana sends the notification again at its next flush. |
| The graph image | Drawn by the plugin; the images storage holds the linked image: [Graph images](../notifications/graph-images.md). |

## Lookup of the commitments filter

**Commitments only** looks the entity up in the model's graph, remembered for 15 seconds. The plugin waits at most 3
seconds for the graph, so a slow graph never holds up other teams' cards. If the entity can't be looked up in time and was
never looked up before, no copy starts for that notification; the next one tries again.
