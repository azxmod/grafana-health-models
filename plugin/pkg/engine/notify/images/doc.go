// Package images draws the graph images of the alert cards and keeps them as links: it reads a model's graph through
// the datasource, draws it focused on the alerted entity, with the nested models opened along its failing path
// (notify/graphdraw), uploads the PNGs to the images storage account, and turns the blob names a card record keeps back
// into signed links.
//
// Start here: renderer.go (Renderer: Of draws a notification's image and reads its cause line (GraphImage.Cause),
// Image draws it again, the key that tells whether the graph changed), store.go (Store: what the records keep of the
// images, blob names without signatures; Restore: the links signed again), upload.go (ImageStore, the Uploader that
// stores a PNG in the private container and signs a read-only link).
//
// Must not import: notify (the notifier holds a Renderer), pkg/engine/notify/card's channels, or any channel's package. It reads
// the graphs through notify/graph and stores through notify/records' types only.
//
// Invariants:
//   - The records hold no signed link, only the blob name and its expiry (records.BlobRef); Restore signs the link
//     where the card is drawn, until the expiry kept with it. An expired image has no link, and a graph whose
//     images have all expired says "image expired" on the card.
//   - The Teams bot's cards embed the image unless the Teams images setting is Linked: Renderer.Embeds says so, and the
//     drawn PNGs are kept in those cards' records in the images table (`hm_images`, by the hash of the PNG; records.Images.DarkPic, LightPic hold the ids) beside the blob names; every drawing's first-theme PNG is kept too (GraphImage.MomentPNG, records.Images.Moment), for the alert timeline; a card's
//     redraws use them. A stored image without them isn't reused for a card that embeds. The images are uploaded
//     only while a destination shows a link (Renderer.Uploads); the enriched alert's stable image is uploaded either way.
//     With the PNGs kept, an upload that failed leaves no Problem (the card shows the image); GraphImage.LinkProblem
//     says why there is no link, for the cards that show links.
//   - A image is drawn when the Image rendering setting is on, the service account is there, and there is a storage
//     account or a channel that attaches (a team's email address) or embeds the image from memory.
//   - Two notifications of a graph that hasn't changed have the same key (the entities, their states, the edges, the
//     nested models, the expanded graph and the Image theme setting), so the open card's images are reused (Reuse) and not drawn again.
//     A failed drawing has no key and is drawn again by the next notification.
//   - A graph that can't be read, or has no entities, gives the problem "the graph couldn't be read", a drawing that
//     fails "drawing the graph failed"; the card says so, as it does for a failed upload.
//   - One graph's images take at most two minutes, the uploads included.
//   - The graph is read over the last 24 hours (graph.ReadImage): the alert counts and achieved figures a card shows.
//   - The image of an alert on an entity that is not a commitment or the model's root is its view (graph.EntityView, limits there): the failing
//     path below, its ancestors and who is affected in other models (the commitments above an entity that nests it, else that model's root) above, from the stored states (the
//     read has `dependents`; no fresh read for the models above); a commitment's image is the whole graph, the rest dimmed.
//     The graph key covers the cut graph.
//   - A firing alert's image shows its entity in the state the alert says (graph.AlignEntity), not the state the read
//     gives by then: the read may not have caught up with the alert. A recovered notification's image is as read. Every
//     timeline event keeps the image of its own drawing (records.Images.Moment), so the recovery never replaces the fired one.
//     AlignEntity changes the alerted card only: its parent's card and the objective value stay as read.
//   - A firing alert's image (Of, and Image for the watcher's redraw of a firing card) reads the graph with `fresh`
//     (the source's own current states; graph.ReadImage), and reads again from the stored states when that fails.
package images
