// Package email is the channel that sends the alert cards as email through the app's own SMTP settings
// (docs/contributing/design/chat-platforms.md).
//
// Start here: email.go (Channel: Post, Update, Reply), message.go (the MIME message: text and HTML alternatives, the
// graph image inline as cid:), smtp.go (Settings, the connection, Check for the Configuration page). What the
// email says is card.EmailMessage and card.EmailReply (pkg/engine/notify/card), from the same cardState as the other channels.
//
// Must not import: pkg/engine/notify or the other channels' packages.
//
// Invariants:
//   - A card is a thread. The first notice is a new message whose Message-ID is stable per card (card.EmailThreadID);
//     its reference (card.Ref, kind email) keeps the Message-ID, the subject and the recipients, so a reply needs no
//     other record. Every later message is a reply (In-Reply-To, References) with the subject "Re: ...".
//   - Update sends nothing; it keeps the notice for the Reply the notifier sends right after when the state changed,
//     which then also has the image. A card closed or redrawn without a state change sends no email.
//   - The image is attached from memory (card.GraphImage.PNG): no storage account, no expiry. An image reused from
//     storage is not attached again. With the Email images setting Linked (Channel.LinkedImages) the email
//     gets the storage link in the HTML and nothing attached; a notice without a link still attaches the PNG.
//   - The recipients of a message are the team's listed addresses (the target for the first notice, Channel.Addresses
//     for a reply) and its members' (Channel.Members, read at each send): each once whatever its case, an invalid one
//     left out. The listed addresses are in To, the members in Bcc, and a message has at most 50 recipients: more are
//     further messages with the same Message-ID, subject and thread headers (a refused one is logged and doesn't stop the
//     others). No recipient is a failure of the first notice, except a team that only emails its members and none has
//     an address: card.ErrNothingToSend, no card. A reply with no recipient sends nothing.
//   - A failed send is a card.Failure with the reason in words; the SMTP password is never logged.
package email
