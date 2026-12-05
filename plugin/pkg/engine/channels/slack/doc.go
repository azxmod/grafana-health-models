// Package slack is the Slack channel (docs/contributing/design/chat-platforms.md, user page docs/notifications/slack.md): a Slack
// app's bot posts the card as Block Kit, updates it in place and replies in its thread. It is send-only: the card's
// buttons are links to Grafana, so Slack never calls it and a local Grafana works.
//
// Start here: slack.go (Channel: card.Updater, card.Mentioner, card.Checker and card.Locator; the image upload and its
// memory), client.go (Client, the Web API calls: chat.postMessage, chat.update, chat.getPermalink, the files upload v2
// calls, files.delete, usergroups.list, conversations.info, auth.test; a 429 is retried once after a Retry-After of 5 s or less, a longer one fails the call at once), explain.go (a refused
// call as card.Failure: the reason in words and the team's next step).
//
// The card is card.SlackMessageOf and the thread line card.SlackThread (pkg/engine/notify/card/blockkit.go), both from
// cardState and ThreadLine like the Teams card. The reference is the channel and the message's ts; Ref.Link is its
// permalink. With Notice.EmbedImages the channel uploads the light PNG, else the dark one (GraphImage.LightPNG,
// DarkPNG) once per image and shows it as a slack_file block; Linked shows the storage link. A failed upload, or a message
// Slack refuses because of the file, goes without the image and says so on the card; a file no message shows any more is
// deleted (image.go). Mentions are user groups, <!subteam^ID> (Groups lists them); a team's own
// mentions are the ones with card.Mention.Chat == card.ChatSlack.
//
// slackfake is a fake Slack Web API that records what the channel sends (Go tests through httptest; the fakechat
// service for a local Grafana, under /slack/, on whenever the fake Teams channel is: pkg/app/channels.go).
//
// Must not import: pkg/engine/notify (only notify/card), pkg/engine/channels/teams, pkg/platform/grafana.
//
// Invariants:
//   - The bot token is never logged or returned in an error.
//   - An update of a message Slack no longer has (message_not_found, channel_not_found, not_in_channel, is_archived) is
//     card.ErrCardGone: the notifier posts a new card.
//   - Slack answers a refusal with HTTP 200 and {"ok": false, "error": …}: the error code, not the status, is what counts.
package slack
