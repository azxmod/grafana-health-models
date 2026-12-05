// Package layoutscore measures the graph layout (graphlayout) on a corpus of real graph shapes, so a change to the layout
// is judged by numbers: it must improve the score and make no shape worse. It changes nothing a user sees, and only the
// tests and tools/layoutcorpus import it.
//
// Start here: corpus.go (Fixture, Load, Profiles: a fixture as the page's, the dashboard's and the alert image's drawing, Lay),
// anonymize.go (a graph query's answer to a fixture with neutral names), metrics.go (Measure: every metric of Score and the
// weights of its total), outlinecheck.go (the outline metrics, by the group tree), fit.go (the fitted scale at the reference
// panels), svg.go (the gallery), corpus_test.go (the table and the baseline).
//
// The corpus is testdata/corpus (next to the layout's own fixtures): a file per shape and view, s01-page.json and
// s01-dash.json (the Azure model's graph with its nested models opened; the page's is what the model page sends: the nested models one
// level, cut to the one row below each nesting entity (graphData.ts firstRowBelow), the models above, ContextRows), h1... (the custom demo models). A page fixture is one drawing; a dashboard fixture is two: the dashboard
// panel's and the alert image's (the same graph with graphdraw's measures: no lane margins, no crossing gap).
// Names are neutral (root, e1 for the model's own cards, n1 for the nested models', p1 for the models above's, up1 for the
// key the models above share), titles and labels keep their length, and a title's first three letters give its rank in
// the root collation, so a row is ordered as the original's was. A fixture holds shape only: no real name, ID or text.
//
// Metrics (Score), per drawing, in graph units; lower is better but the scales:
//   - hard, a change must not make them worse (baseline.json): Crossings (links crossing, strictly inside both), ThroughCard
//     (link, card) pairs where a link runs through a card it is not attached to, and the four outline metrics below;
//   - the outlines, judged by the group tree (who is nested in whom, from the fixture's kinds and parent keys, never by
//     bounding boxes) on the real geometry, the union of an outline's rectangles: OutlineBroken (the outline is not one
//     connected, closed, simple region: pieces beyond the first, holes, corners that touch at a point, or its polygon, the one the panel and the image draw, is not closed and simple or not the union of the rectangles), SiblingOverlap
//     (two outlines of groups neither nested in the other overlap or come nearer than OutlineClearance; the model's own
//     outline and the groups below its cards count as siblings), NotNested (a nested group's outline is not strictly
//     inside its parent group's, NestMargin), CardsOffGroup (a member card not inside its outline, a card of an unrelated
//     group inside it); each violation is marked in the gallery;
//   - NearCard (a link within Clearance of a card it is not attached to), MinClearance, BendsAvg and BendsMax, ParallelRuns (3 or
//     more links within 10 units over more than 40), Collinear (unrelated links, with no end in common, on one line;
//     links of one parent or into one card share a bus on purpose), JogMax and JoggedGroups (how far a nested
//     group's center is off the card that nests it), Misplaced (a nested group whose center is under the column of another card, not the one that nests it), LinkLength;
//   - the size: the content's box and the fitted scale (the panel's fit: the whole box and Pad round it, at most 1) at the
//     reference panels 1200x434 and 1200x580 (the model page's graph at half and 72 % of a 1512x808 window) and 1400x650 (a
//     dashboard panel), with the context (nested rows and models above) and without it (the model's own cards only).
//     Scale is the headline one: the page's at 1200x434 with the context, the dashboard's at 1400x650, the
//     image's frame (graphlayout.Fit).
//
// Total is the weighted sum (Weights): 100 a card run through, 100 an outline violation, 30 a misplaced group, 20 a collinear
// pair, 10 a crossing, 8 a parallel run, 4 a near card, 3 a bend on average, 0.5 the most bends, 1 a
// tenth of the jog and a thousand units of links, and 50 for the scale below 1. It orders the shapes (worst first) and
// is not a gate; the hard metrics are.
//
// Must not import: anything of the app. Invariants: the same fixtures and layout give the same numbers (the layout is
// deterministic; maps are walked in order where it shows); baseline.json has every drawing of the corpus and
// numbers to three places.
package layoutscore
