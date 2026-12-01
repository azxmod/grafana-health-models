// Package teams is the Microsoft Teams channel (docs/contributing/design/teams-card.md): the bot, which posts, updates the
// card in place and replies in its thread, and the Workflow link, which only posts. Both send card.AdaptiveMessage.
//
// Start here: teams.go (BotChannel and Workflow: card.Updater and card.Poster), teamsbot.go (Bot, the Bot Connector REST API client: send-only, so Grafana
// stays unreachable from outside; 429 and 503 retried as Retry-After says), link.go (ParseLink: a Teams message link to the
// card's reference, card.Linker).
//
// The bot signs in with its app ID, tenant and secret (NewBot). explain.go gives a refused post its reason in words and the team's next step
// (card.Failure), which notify keeps as the team's last delivery. BotChannel.Check (card.Checker) asks whether a
// channel would take a card without posting: the channel's members, read through the Bot Connector.
//
// tags.go reads the tags of a Teams team from Microsoft Graph with the bot's own token (Bot.ListTags; the Teams app's RSC permission
// TeamworkTag.Read.Group, teams-app/manifest.json); BotChannel is a card.Mentioner, and a post, reply or update with a tag
// Teams refuses (400) is sent again without its mentions (Ref.Dropped says so).
//
// messagelink.go builds the Teams deep link of a post (Ref.Link: the channel, the thread's first message, the tenant and,
// when the team's group ID is known, the group), which the alert timeline's Posted row opens; the Workflow link has none.
//
// connector holds the Bot Connector's paths and JSON bodies, shared with teamsfake, a fake Bot Connector that records
// what the bot sends (Go tests through httptest; the fakechat service for a local Grafana, see NewFakeBot and
// pkg/app/channels.go: local testing only).
//
// Must not import: pkg/engine/notify, pkg/platform/grafana.
package teams
