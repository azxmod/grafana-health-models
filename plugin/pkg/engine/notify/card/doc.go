// Package card is what an alert card says, independent of the chat it goes to (docs/contributing/design/chat-platforms.md),
// the contract a channel implements, and the renderers.
//
// Start here: payload.go (Payload, Grafana's webhook notification, and its Lead alert; GroupKey, TeamGroup (a team's
// card of the group) and MuteKey; what a
// card is given: GraphImage, Muted), state.go (cardState, what a card says: state, heading, text, time,
// mute), links.go (the card's links: Health model, Acknowledge, Mute, the alert in Azure or Grafana), readerror.go (the
// "can't read Azure" card's cause sentence and error text), thread.go
// (Phase and PhaseLine, the card's entity's thread line), timeline.go (Timeline, kept on the card's record: the failing
// ends the thread said, the path last drawn, the last reply and the flapping windows; Step turns a Path into the
// thread's lines; the thread names entities only, Azure's words), channel.go (Poster and Updater, the
// channels' contract; Notice, what a card shows; Ref), resolve.go (the Resolve link's signed token, Signer, and Closed, a card closed with it; the Linker and Locator a channel may add), adaptive.go and adaptiveparts.go (the Teams Adaptive Card 1.5
// renderer, AdaptiveMessage and AdaptiveThread; the adaptive-cards skill has its rules), blockkit.go (the Slack Block
// Kit renderer, SlackMessageOf and SlackThread, from the same cardState and ThreadLine). enriched.go is the same
// content as the labels of the enriched alerts' rule (EnrichedAlert, and StableImageName for the image's link).
// email.go is the email's content (EmailMessage, EmailReply: HTML with a dark version, plain text, the image as
// cid:, a link to the model; EmailThreadID, the card's stable Message-ID part). emailreply.go is the reply: the lines, or for a card that ended (recovered, resolved manually, closed) the alert
// email's card again in the healthy color (recoveryView); pkg/engine/channels/email sends it.
//
// mentions.go is who to notify: Tag, Mention (a team's tag and its rule per state) and Due (which tags a card in a state mentions, the
// Once ones told on the Timeline), Mentioner (a channel that mentions in a reply) and the Teams mention entities; Notice.Notify is the
// tags a first post mentions, and a ThreadLine marked Quiet (what a person did) never mentions.
//
// cardtest builds the test notifications that tools/card and the end-to-end tests post (test=true or demo=<run> labels,
// "TEST · " titles, the card key); change a label the rule sets and cardtest in the same commit.
//
// Must not import: pkg/engine/notify, pkg/engine/channels/teams, pkg/engine/channels/slack, pkg/platform/grafana (the IDs its links need are in pkg/engine/ids).
//
// A Following copy (Notice.Follow, Following) is the same cardState with follow set: the same content, the same meta
// line and a Following word in the header, the Health model, Timeline and alert links, no menu; links.go leaves out Acknowledge, Mute and Resolve for it.
// Its group is TeamGroup(FollowTeam(team), group).
//
// GraphImage.PNG is the image's bytes, in memory only, for a channel that attaches it (email); Notice.SignResolve
// lets a channel that knows its reference before it posts put the Resolve link in its first message.
//
// A Teams bot card has Notice.EmbedImages unless the Teams images setting is Linked: its image is the data URI of
// GraphImage.DarkPNG and LightPNG (embed.go), the PNGs as drawn, which the card's record keeps (by id in the images table); together they stay under
// MaxEmbeddedURI (1 MB: the light image is left out first, then the image, with a line on the card; the notifier
// warns on the delivery, MissingImage). A card without the PNGs keeps its links. A Workflow link's card
// (Notice.LinkOnlyImages) never embeds (Teams Workflows take 28 KB at most): it shows the link, or says it can't
// carry the image and why (GraphImage.LinkProblem).
//
// The card has two variants of its header mode, cause row and Details row, picked by Teams' targetWidth: from standard up one row, at
// narrow and below stacked lines with the Details toggle, a chevron at the right end of the header at every width (causeRows, toggleColumns). The header is the title (and the Details chevron); from the standard width the mode (Assigned, Following; the owner's card has none) and the badges follow it in the header, below it they are one row directly under the title (metaRows), above the cause (the mode is its icon only at very narrow; a card that no longer fires keeps its one row down to narrow, with the mode as its icon, and has the row at very narrow). The mentions are one wrapped line at narrow and one line per tag at very narrow (mentionLines). No column may squeeze a text below a word.
//
// Invariants: new card content goes into cardState (and ThreadLine for the thread), not into one renderer only.
// The Resolve link carries a Signer token of the card's key and the channel's message reference (also one opaque parameter).
// The Mute link carries MuteKey(TeamGroup(n.Team, GroupKey(p))), an opaque key of the team's card: Teams drops links
// with both encoded slashes and "&".
// The card JSON is checked by the tests and teams-app/samples (UPDATE_CARD_SAMPLES=1 go test ./pkg/engine/notify/card).
package card
