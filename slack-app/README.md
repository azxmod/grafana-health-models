# Slack app

The Slack app **AzX Health Models** is a bot that posts the alert cards into a Slack channel, updates them in place
and replies in their thread. It's optional: a team can also use Teams, email, or both. What a card shows and does:
[Slack cards](../docs/notifications/slack.md).

The app needs no events, no interactivity and no public address: Grafana calls Slack, and the card's buttons are links
that open Grafana in the reader's browser. A Grafana on a laptop works.

## Create the app

You need a Slack workspace where you may add apps (or an admin who does it for you).

1. Open <https://api.slack.com/apps> and select **Create New App** > **From an app manifest**.
2. Pick the workspace.
3. Paste [`manifest.yaml`](manifest.yaml) as YAML and create the app.
4. Select **Install to Workspace** and allow it.
5. Under **Install App**, copy the **Bot User OAuth Token** (`xoxb-…`).

The scopes are in the manifest: `chat:write`, `files:write`, `usergroups:read`, `channels:read` and `groups:read`.

## Give Grafana the token

The token is a secret. Don't put it in a file in a repository.

| Where Grafana runs | Where the token goes |
| ------------------ | -------------------- |
| This repository's local Grafana | `GRAFANA_SLACK_BOT_TOKEN` in `.env`, then restart Grafana |
| The Azure Container Apps example | The Key Vault secret `slack-bot-token`, listed in `secrets_in_vault` ([the example's README](../examples/azure-container-apps/README.md)) |
| Another Grafana | The plugin's **Configuration** > **Slack** tab, **Bot token**, or the provisioned `secureJsonData.slackBotToken` |

On the **Configuration** > **Slack** tab the token's check shows **Signed in** when Slack accepts it.

## Add the app to a channel

The app posts only to channels it is in. In each channel a team uses, type `/invite` and pick **AzX Health Models**.
Then open **Settings** > **Teams**, select the team, and paste the channel's link (the channel's name > **Copy** >
**Copy link**) or its ID in **Slack channel**. **Send test card** posts a test card there.

## Change the scopes

Change the scopes in the app's **OAuth & Permissions** page, then **Reinstall to Workspace**, and give Grafana the
token Slack shows after it, the same way as the first.
