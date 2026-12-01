// Package mentions is the Teams tags a team's cards mention (docs/notifications/ms-teams.md, Mentions): the resource
// that lists the tags of the team's Teams team, GET teams/{id}/tags, for the Mentions box of the team settings.
//
// Start here: mentions.go (API, HandleTags; the reading is pkg/platform/tagread). What a team saved (card.Mention: the tag, its rule per state and its model scope) is part
// of the team's settings (pkg/features/teamsettings, checked there); when a card or a thread reply mentions is decided by
// the notifier (pkg/engine/notify/mentions.go) and rendered by the channel (card.Mentioner, pkg/engine/channels/teams).
//
// The tags are read live from Microsoft Graph (List teamworkTags) with the bot's own token, for the Teams team of the
// channel: its ID is the groupId of the channel's link, saved with the channel (operations.Team.TeamsTeam). The Teams
// app asks for TeamworkTag.Read.Group in its manifest; the team grants it when the app is added.
//
// GET teams/{id}/tags?chat=slack lists the Slack workspace's user groups instead (the app hands Groups in), for a team with a
// Slack channel; a saved mention says its chat (card.Mention.Chat), so a team with both channels has two lists.
//
// A mention can be limited to models (card.Mention.Models by ID, Match a name pattern): the Mentions box has a model picker
// per tag, and the notifier mentions a tag only on the cards of those models. The settings file and API declare mentions
// too (docs/administration/settings-file.md), the tag by name, looked up by pkg/platform/tagread.
//
// Must not import: another feature, pkg/engine/channels/teams (the app hands the reader in).
//
// Invariants:
//   - Only the team's admins and org Admins list the tags.
//   - A list that can't be had is a 200 with the reason (Problem), never an error status: the box says why where the tags
//     would be. A team on a Workflow link, without a channel or without its Teams team has none, and says so.
package mentions
