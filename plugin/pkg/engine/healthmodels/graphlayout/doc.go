// Package graphlayout is the one layout of a health model's graph: where each card goes, how each link runs, the line
// jumps at crossings and the image's frame (the graph's box fitted into the image). The graph panel (the datasource's
// layout resource, Answer) and the alert cards' images (graphdraw) draw from it.
//
// Start here: layout.go (Graph: the rows), order.go (the order of each row: crossings, barycenter sweeps, the title
// collation), place.go (the horizontal placement, the only-child pass, context.go the context row under its entities and the lanes of a gap), ports.go (the junctions,
// entry points and channels), routes.go (the lanes, the routes, the normalized result), jumps.go (Crossings, LinkPath), frame.go (ShapeHeight,
// Fit, FitOutlines: the image's frame, outlines included), groups.go (Groups: the one model of who is in which group, from the cards' origins), outlines.go (the outline round
// each group's cards), boxes.go and contour.go (opened nested entities as boxes placed by their contours), outlinefit.go (which outlines are plain rectangles), polygon.go (an outline's rectangles as one closed polygon, and its rounded path), wire.go (Request and Reply, the panel's JSON: the reply's Groups tie each outline to its group by key).
//
// layoutscore (a subpackage) scores the layout on a corpus of real shapes (testdata/corpus, baseline.json): a change must
// improve the score and make no shape worse (docs/contributing/design/rendering.md, "Judging a layout change").
//
// Must not import: anything of the app. It has no dependencies but the standard library and golang.org/x/text.
//
// Invariants:
//   - A graph over MaxNodes entities or MaxEdges links is refused (ErrTooLarge; the layout is quadratic in places: 1000
//     entities take seconds, 2000 over a minute). GraphContext and Answer stop with the context's error between the sweeps,
//     the lanes of a gap, the channels and the links; Graph is GraphContext without one.
//   - The layout depends on the graph only (an entity's ID, title and state, the links, and the cards' origins, never an ID's text), never on the size of the panel
//     or the image: the panel and the image fit the same graph into their own frame.
//   - All the links of a parent to the row below turn at one height: a junction (adjacent parents with the same
//     children) is one bus, whatever the states of the children. Lanes differ between parents, never within one.
//   - The entities of the models above (kind parent) are one row on top; with ContextRows the cards of nested models
//     (kind nested) are one row below the model's last row. A link that drops past rows (forward) is merged:
//     many sources into one target share a channel at the target, one source to many targets a lane at the source. A target
//     that also has links one row down (an entity of the model, below its root) gives each such group an entry point of its
//     own beside the stems of those links, spread over its top edge by where the sources are (ports.go forwardEntries), and a
//     lane of its own above the buses of the gap (lane key fin, never swapped below a bus: no stub under the bus); the
//     channel of a group from the models above is the free column nearest the entry, at least forwardClear from the cards
//     it passes. The
//     cards of nested models sit under the entity that nests them (context.go: centered on it, in the order of the
//     entities, spread only for their frames), and a link from that entity drops straight down through the rows between;
//     only where a card is in that column does it jog, in the gap under its own row, to the nearest free column. A gap
//     a link crosses a frame in is CrossGap tall, with CrossMargin for its lanes.
//   - Groups (groups.go) are the one place the origins' kind and parent key are read: the layout's spacing and rows
//     (Levels, Boundaries, Anchor), the outlines and the reply all ask them. A group has a Key, a Kind (own, nested, or
//     parent for the models above), its Openers, Members, Parent and Depth.
//   - The outlines come from the cards' origins (kind and parent key, as the graph query says), never from an ID: each
//     model's cards share a parent key, each outline is one rectangle unless that would cross another outline, come within plainClearance of an unrelated one,
//     reach out of the outline of the group it is in, or cut a card of another model (then it keeps the row shape), and the model's own is drawn with ContextRows.
//   - An outline is carried as one polygon (Outline.Polygon, polygon.go): the union of its rectangles as the ordered corner
//     points of one closed loop, clockwise on screen, starting at the top left, snapped to 0.5, no point on a straight
//     stretch, no seam, no hole. The rectangles stay on the server (the layout score reads them). Union keeps every piece
//     and hole as a loop of its own, Polygon takes the largest; the layout score reports an outline with more than one
//     (outlineBroken). The panel (src/panel/outlinePath.ts) and the image (notify/graphdraw) draw exactly this polygon, both
//     with RoundedPath and CornerRadius, so a group looks the same in both.
//   - Opened nested entities are boxes (boxes.go, contour.go): a group's cards are contiguous in every row, the group is placed
//     under the entity that opens it, and neighbors that open groups are spaced by the groups' contours per row, with the empty
//     bands between groups closed (closeGaps). Without nested groups, or with ContextRows, none of it runs and the layout is unchanged.
//   - A parent's only child, that has no other parent, is centered under it (a straight link) unless a card is in the way;
//     then it keeps the nearest free x between its neighbors.
//   - Equal keys keep their order (stable sorts), and map and set iteration where it shows is insertion order, so the same
//     graph always gives the same positions, routes and paths. The titles' order is the root collation.
//   - testdata holds graphs and the layout they get; layout_test.go asserts it, UPDATE_LAYOUT_FIXTURES=1 go test writes
//     the files again after a change on purpose (the diff shows what moved).
//   - A graph unit is at most MaxScale pixels. The image frame is ImageWidth wide, ShapeHeight tall (MinHeight to MaxHeight; graphdraw cuts the image to the graph's box, Box), and the graph's box (Pad around it) is
//     centered with PanelInset free on every side, below the corner of the "Powered by AzX" badge (BadgeLeft, BadgeBottom)
//     when a top row card would reach it.
package graphlayout
