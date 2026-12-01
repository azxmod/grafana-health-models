# The graph images

Design for how the cards' graph images are drawn and delivered. For users: [Graph images](../../notifications/graph-images.md).
How the card uses them: [teams-card.md](teams-card.md) ("The card"); the open steps are on the
[project board](https://github.com/orgs/azxmod/projects/2).

## How an image is made

The app draws the image itself, in Go (`pkg/engine/healthmodels/graphlayout`, `pkg/engine/notify/graphdraw`), from the graph the datasource
answers. No browser and no image renderer are involved: the app needs no container besides Grafana.

1. `images.Renderer.Of` reads the graph query with `expandNested` over the last 24 hours (`graph.ReadImage`: the
   nested entities opened along the failing path below the alerted entity, up to the `nestingDepth` setting), as the
   graph panel's image did; a model nested in several places opens once, the other places are one closed card with a
   **Nested** mark (the frame's `sharedWith` column; the full copy's `sharedBy` column gives it **Shared**). The query's frames carry everything a card shows: state, impact, alert counts, failing
   signals, objective and achieved figures, resource type and icon, maintenance.
   For an alert on an entity that is neither a commitment (`GraphNode.Commitment` of the alerted card) nor the model's root, the query also has
   `dependents`: the datasource adds cards of kind `parent` for who is affected in the other models that nest the entity,
   an entity above it or the model: for each nesting entity the commitments of its model that depend on it (itself
   when it is one), else that model's root, never the nesting entity, which is named for what it nests, and only models of the alerted model's tenant (a card goes to a chat channel, so no other tenant's names or states) (`graph/parents.go`
   `dependentsOf`: the references index and the stored entities and relationships of at most 200 models, every card of them returned so the fold's count is right,
   `healthmodels.AsStored`, so the fresh read of the alerted model costs no fresh read of the models above; none for a
   commitment). `graph.EntityView` then cuts the graph to what the image shows: the failing path below (at most
   `MaxFailingEnds` = 4 ends, the worst and deepest first), the chain of ancestors above (the `MaxAncestorRows` = 3
   nearest rows; a card of the models above whose root is cut hangs from the highest row kept) and one row of the
   models above, a row of more than `MaxRowCards` = 5 cards keeping the commitments, then the worst states, and
   ending with one folded card, "and N more, K unhealthy" (`GraphNode.Folded`: a count in neutral colors with no state
   badge, ordered last in its row by its sort title). Every card kept is lit and the alerted entity has the ring of a
   picked card (`graphdraw.Options.View`).
   The same image is the Timeline's, drawn once. The layout is unchanged: the rows come from the shortest path from a
   root, so an ancestor that is also reached by a shorter path can sit in the row of the entity.
2. `graphlayout.Graph` places the cards and routes the links. It is the layout of the graph panel too (the datasource's
   `layout` resource answers it): there is one layout, in Go, tested on the graphs in
   `pkg/engine/healthmodels/graphlayout/testdata` (`layout_test.go`; `UPDATE_LAYOUT_FIXTURES=1 go test` writes the files again).
3. `graphlayout.Fit` is the panel's frame math (the panel's viewBox in `HealthGraphPanel.tsx`): the graph's box (the graph and 12 units of padding, `PAD`) is scaled to
   fit the image minus the panel's 9 px border and padding, centered, never beyond it.
   A graph unit takes at most `MaxScale` (2) pixels.
   The frame is 2000 px wide and `ShapeHeight` tall (1000 to 1400).
   `graphdraw` then cuts the image to the graph's box plus a margin (`crop.go`).
   The cut image is at most 2000 px wide, at least 1000 for the caption and the badge, and no taller than the graph needs.
   Teams keeps an embedded one at 800 px.
   So a small graph is a small image with readable cards, not a few huge ones on an empty canvas.
   The email shows an attached image at half its pixels and makes it a link.
   When a card of the top row would reach under the badge in the top right corner (`BadgeLeft`, `BadgeBottom`), `Fit` scales the graph into the image below the badge instead.
   A card under the badge or the caption of the cut image gets a strip above it.
   The drawing's `Version` is part of the image cache key, so a change here redraws the images of open cards.
4. `graphdraw.Draw` paints the cards (`NodeCard.tsx`, without the subtle bell of resolved alerts, which only the panel shows; the red bell of firing
   alerts, the failing-signals badge and the maintenance pill stay), the links (`HealthGraphPanel.tsx`: failing ones on top, healthy
   at 65 %, dashed to an Unknown entity and across models (the nesting entity to the root of its nested model, not inside one model or from a folded card), long dashes with a label (`graphdraw/impact.go`, `src/panel/impact.ts`) for a Limited child and the same faded for a Suppressed one, jump arcs at crossings) and dims what is
   outside the focused entity's part of the graph (`focus.ts`). It uses `golang.org/x/image` only (`vector` fills the paths, `font/opentype` draws the text) with our own stroking
   (dashes, round joins and caps), SVG path parsing and rounded boxes. Inter Regular, Medium and SemiBold are embedded
   as OTF (the SemiBold stands in for the 700 of the Unknown state's "?", as the browser did). The palette is one table per theme (`palette.go`: the values of Grafana's dark and light theme and
   `STATE_COLORS`). Icons are the paths `cmd/icons` writes into `resourcetypes.IconPaths`. The badge in the top right
   corner (`badge.go`) is the logo of `src/img/logo.svg` (its tile, "AzX" and the pulse line with its red to green
   gradient, drawn with the same painter) and the words "Powered by AzX" in the text color toned down, in pixels.
5. `encode` (`quantize.go`) writes the image as a PNG with a palette: median cut over the image's own colors, weighted
   by pixel count, 256 entries, each pixel to the nearest entry, no dithering. The flat fills stay exact and the
   anti-aliased edges move by a few levels, which is invisible; a full-width image is about 45 KB instead of about 137 KB. The
   same graph gives the same bytes.
6. The app uploads the PNG to the alert images storage and puts its link on the card (`images.Renderer`), or hands
   the bytes to a channel that attaches them (email).

The outline of a group of entities is computed once, in Go (`graphlayout.Outlines`), as one closed polygon: the corner points of the union of its rectangles, clockwise, snapped to 0.5, no seam or hole. The layout reply carries it on each outline (`polygon`); the panel (`outlinePath.ts`) and the image (`graphdraw`) both draw that polygon with the same corner radius (`graphlayout.RoundedPath`, `CornerRadius` 10), so a group looks the same in both.

Opened nested entities are laid out as boxes (`graphlayout/boxes.go`, `contour.go`). The cards of a group stay together in every row, at each level of nesting (`groupedOrder`). The whole group is placed as a unit under the entity that opens it (`placeGroups`). Two neighbors that open groups keep apart by the groups' contours. A contour is the reach of each group to either side in every row both have cards in (`measureContours`), not the widest row, so a narrow group tucks under a wide one's missing corner. The cards are placed again until the contours settle. Then the empty bands between groups are closed (`closeGaps`: each band keeps the room the cards facing it need, `sep` less a card in each row, and never less than a card gap and two group gaps). An outline is one plain rectangle only when that rectangle meets four conditions (`outlinefit.go`, outermost first). It keeps `plainClearance` from the outline of every unrelated group. It lies inside the final shape of the group it is in. It cuts no card of another group. It crosses no outline. Otherwise it keeps the row shape (an L or a T), which lets a neighbor sit in the free corner. Two rows of an outline that meet in x by less than `minBridge`, or not at all, are joined by a bridge. It reaches `bridgeReach` into each row and is never a sliver, which would split the polygon. What stays open: a group whose rows do not overlap in x (a diagonal chain) has a bridge that can still come near a neighbor. A nested outline can still reach past its parent's. The random-graph test (`stress_test.go`) holds both to a ceiling, for trees and for graphs with second parents, shallow and ten levels deep.

A card is one image (the commitment's graph, with the nested entities opened along the failing path), in the **Image
theme** setting's theme (`rendering.imageTheme`: `dark` by default, `light`, or `both`, which draws dark and light so
that Teams picks the one that fits the viewer's theme). The enriched alert's stable copy is the drawn image (the light
one with `both`). The graph key (`graphKey`) includes the theme, so a change of the setting draws again. An image takes
about 60 ms and 30 MB allocated (`BenchmarkDraw`); drawings run one at a time (the text shaping isn't shared between goroutines).
On a Grafana limited to 0.5 vCPU and 1 GiB, 57 cards in three bursts took 554 MiB at the peak and 2.7 s at the 95th
percentile (user page: [Graph images](../../notifications/graph-images.md#what-drawing-costs)).

Golden images (`graphdraw/testdata`) are compared with a pixel tolerance; `go test ./pkg/engine/notify/graphdraw -update`
writes them again after a change of the drawing on purpose.

### What counts as an image

A graph that can't be read gives no image: the card is posted with "Graph not shown: the graph couldn't be read". A
drawing that fails or runs past the two minutes of a graph's budget gives "drawing the graph failed". Neither has a
stored key, so the next notification draws again.

### Fewer images

`images.Renderer.Of` reads the model's graph first and makes a key of it (the entities and states, what each card shows (the
impact, alert counts, failing signals, objective and achieved figures, maintenance and left-out time), the edges, the nested
models, the states below the commitment, the focused entity, the image theme). A card of the group stored with the same key
(`records.Images.Key`) and usable links is posted again with its images, which are not drawn again. The notification's times aren't
in the key: Grafana moves a firing alert's `endsAt` at every evaluation, so a repeat looked like a new notification.
The custom `testdata-demo` model's random walk changes state about once a minute, which is a real change and draws.

## Delivering a card while the image is made

Grafana's alert rule hands each notification to the app's `notify` endpoint through a webhook contact point, and
Grafana gives that call 30 s. The images are made in the background (`deliverRendered`, `pkg/engine/notify/delivery.go`):
`notify` starts the notification's drawings and waits for them (`callWait`: up to 20 s, or 5 s less than the check
interval when that's shorter, so the call answers before Grafana cuts it at the group interval). A drawing is done
within a second or two, so the card is posted in the first call; when the datasource is slow to answer, the call
answers **503** ("the card's images are still rendering", the text the Container Apps heartbeat alert leaves out) and Grafana's next flush posts the card. A failed post
answers 502 and keeps the images for the next flush. After `imageLimit` (2 minutes) the card is posted without the
graph. The state is kept in memory and dropped once the card is posted (or after 15 minutes without a call); a newer
notification of the same group replaces an older one still in progress, so a slow drawing never brings back an older
state. Saving the app's settings makes Grafana create a new app instance: the drawings in progress are lost, and the
next flush draws once more. Mute, the Notifications switch and the Image rendering setting work as they did (a
held-back notification isn't drawn). The same holds for every channel, including post-only ones and the enriched
alerts back to Grafana ([chat-platforms.md](chat-platforms.md)): the message is sent once, with its image.

## The graph panel's layout

The graph panel draws the layout `graphlayout` makes; there is no layout in the browser. The panel parses the graph frames
into entities and links (`data.ts`) and POSTs them to the datasource's `layout` resource (`pkg/datasource/layout.go`,
`graphlayout.Answer`; `src/panel/graphLayout.ts`). The reply has each card's center and row, each link's polyline and SVG
path (with the arcs over crossings), and the graph's width and height in graph units. The panel puts the places on its own
entity data and draws the paths as they are.

- **Width.** The request has no width or `targetWidth`. The layout is the same for every panel size: the cards are 180
  by 64 units and the gaps fixed, and the panel fits the graph's box into its size with the SVG viewBox (`panzoom.ts`), as
  the image does with `Fit`. There is no narrow layout.
- **Resize.** A resize changes only the viewBox: no request. Pan, zoom and Fit are the panel's own view state.
- **Focus.** The focus entity only dims the rest and sets where the view starts; the layout is the same, so focus
  makes no request.
- **Expand nested entities.** It changes the graph (the entities and links of the nested entities), so the panel's second query
  (`useExpanded`) is read as before and the layout is asked for that graph. The request is keyed on what shapes the
  layout (IDs, titles, states, links): a refresh with the same graph asks nothing, one with other states asks again
  (a failing link has other lanes than a healthy one) and meanwhile the panel keeps drawing the last layout with the
  latest entity data.
- **Size and time.** The layout is quadratic in places: 1000 entities took 5 s, 2000 over a minute. A graph over 1000
  entities or 3000 links is refused with 413 and the reason ("too large to lay out: 1200 entities and ..."), a layout
  stops after 10 s or when the request is canceled (it checks between the sweeps, the lanes of a gap, the channels and
  the links). The panel shows a warning, "Too large to lay out", with the reason, and asks no more for that graph. The
  card images use the same cap and a 10 s limit (`graphdraw.Draw` returns the error; the card is posted without the
  graph), so a huge model can't stall the notifier.
- **Failures.** A request that fails is asked again after 2 s, 4 s, ... up to 30 s and with every refresh of the
  panel's data. With a layout drawn (the last graph's), the panel keeps it and shows a small "Can't refresh the layout,
  trying again" line; without one, an error. The datasource to ask is our target of the panel's request (a mixed panel
  has others); none is an error.
- **Why a resource.** The graph query would have to carry the layout in its frames, and every consumer of the frames
  (the images, the drawer, the timeline) would carry it too; the entities Expand nested entities opens would need a
  query per layout. The resource reads nothing from a source (a layout is milliseconds) and has no state, so any number
  of viewers cost the sources nothing.

## Judging a layout change: the corpus and the score

A change to the layout is judged on real shapes, not on the shape in view. `pkg/engine/healthmodels/graphlayout/layoutscore`
holds the measure; `graphlayout/testdata/corpus` holds the shapes: 11 graphs of a real tenant's models (`s01`...`s11`) and 4
of the custom demo models (`h1`...`h4`), each as a model page graph (`-page`: exactly what the model page sends: the graph with the nested entities one level (`nestingDepth` 1) and the
models above, cut to the one row below each nesting entity (`firstRowBelow`, `src/pages/Models/graphData.ts`), ContextRows) and a dashboard graph (`-dash`: nested entities of every depth opened inline, as the dashboard's graph always opens them; no view sends all depths with the context rows). A dashboard graph is also scored as the
alert card's image (`-image`: the image's measures). A fixture is the layout's input and nothing else: neutral names (`root`,
`e1`, `n1`, `p1`), titles and labels of the original's length and order. No real name, ID or text is in the repo.

`go test ./pkg/engine/healthmodels/graphlayout/layoutscore -run Corpus -v` lays every drawing out, prints the table (worst
first) and compares it with `testdata/corpus/baseline.json`. It fails when a drawing gets worse on a hard metric: crossings,
links through a card, and the four outline checks (an outline that is not one closed simple region, or whose polygon is not closed and simple, outlines of unrelated groups that overlap or come too near, a nested group not strictly inside its parent's, a card outside its own outline or inside an unrelated one), judged by the group tree on the outlines' real geometry. The other metrics (links near a card, bends, parallel runs,
unrelated links on one line, the jog of a nested group, link length, the fitted scale at the reference panels
1200x434, 1200x580 and 1400x650, with and without the context) and the weighted total are in the table and the baseline; a
change should improve them but they don't fail it. Metrics and weights are in the package's `doc.go`.

- **After a change on purpose**: `UPDATE_LAYOUT_BASELINE=1 go test ./pkg/engine/healthmodels/graphlayout/layoutscore`
  writes the baseline; the diff of `baseline.json` shows what each shape gained or lost, and goes in the commit. A drawing
  that got better makes the test log "update the baseline".
- **A gallery to look at**: `LAYOUT_GALLERY_DIR=<folder> go test ... -run Corpus` writes an SVG for each drawing (cards with
  neutral titles, links, outlines, each problem in red with its metric). Convert with
  `sips -s format png x.svg --out x.png` on macOS. Nothing is committed.
- **Adding a shape**: save the answer of the graph query (`POST /api/ds/query` with `queryType: graph`, `expandNested: all`,
  for the page also `parents: true` and `nestingDepth: 1`; the tool cuts the page's answer as the page does) and run `go run ./tools/layoutcorpus -in answer.json -name s12 -view page|dash
  [-label "<the model's name>"]`: it writes the anonymized fixture (the same answer gives the same file). Look at the file for
  anything real before committing, add the shape's baseline (`UPDATE_LAYOUT_BASELINE=1`), and check the folder with a
  search for the words of the source.
