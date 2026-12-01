// Package graph reads the models' graphs as the app sees them: the rows of the datasource's graph query (GraphNode,
// GraphEdge), a reader that asks it as the app's service account (ModelGraph, GraphReader), and what
// an expanded graph says about a card's entity (ReadFailing asks the graph query with the nested models opened along
// the failing path; Failing names the cause: the deepest failing entity the card's entity depends on, through
// relationships and nesting, or its own failing signal; and the failing ends and the states below it, card.Path).
//
// EntityView (entityview.go) cuts an expanded graph to the view of an alert on an entity that is not a commitment or the model's root: the
// failing path below it, its ancestors above and the entities of other models that depend on it (the query's `dependents`),
// with the alerted entity ringed and the limits MaxAncestorRows, MaxRowCards and MaxFailingEnds.
//
// Start here: graph.go (the types and the readers), failing.go (the cause and the path), entityview.go (the image's view).
//
// It imports pkg/engine/notify/card and pkg/engine/frames only, never pkg/engine/notify (a Querier answers the frames): notify uses it
// (through notify's aliases).
//
// Invariants: a graph with a cycle is read once per entity;
// the cause and the ends name entities, never the model they are in.
package graph
