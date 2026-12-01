// Package graph is the datasource's view of a model's graph and its entities: the graph (nodes and edges for the graph
// panel), the entities table, one entity's details, its signals, its dependencies and its resource's Resource Health
// events.
//
// Start here: views.go (Views, Handlers), entities.go (the handlers), frames_graph.go (the
// graph's node and edge frames), frames_expand.go (the graph with the nested models opened along the failing path,
// query option expandNested and nestingDepth), parents.go (the query option parents: a card for each model that nests the model, from
// the datasource's reference index (core.Env.RefIndex), snapshots and files only; the option dependents, for an alert image: the entities of other models that depend on one entity, from stored states), frames_entity.go (the entity, signals and Resource Health frames).
//
// Must not import: the other views (history, alerts, status) or the datasource package, the app's layers (pkg/app, platform, notify, channels, features), any source.
//
// A card says where it comes from (kind own, nested or parent, parentKey, name): clients never read an entity ID.
//
// A model nested in several places of an expanded graph is opened once (healthmodels.ExpandNested: the shallowest
// place, then the order of the entities); the other nesting entities stay closed cards whose sharedWith column holds
// the key of the card that holds the full copy, and that card's sharedBy column the keys of the closed ones. The panel and the
// images mark the full copy "Shared" (its hint names the others) and each closed card "Nested" (its hint names the full
// copy); a click on a closed card moves to the full copy.
//
// A nesting entity with nothing of its own but what it nests (healthmodels.OnlyNests: no signal but the one carrying the
// nested model's state, no Log Analytics or Monitor workspace group, no resource type; no child entity in its model;
// not the model's root) and the entity it references, or the root of the nested model, are one card (frames_fold.go
// foldNested), and what that nests in turn folds in too. Only a graph that is expanded (expandNested) folds: a plain one
// has the entity's own cards and costs no read of another model. The card is the nesting entity's: its id, title, state,
// alerts, maintenance and objective stay, which is what everything that reads the graph by entity goes by (an alert's
// ring, a thread, the follow filters, the entity picker). It takes the nested entity's icon, resource type and failing
// signals and place (its children hang from the card; the nested group's outline is round them). The columns folds (the
// nested entity's key, which an old link says; the card's own for a nested model's root) and shows (the nested entity's
// title, when it differs: the card names itself by it and has the title under it) mark it. The state is the nesting
// entity's: in Azure it is the nested entity's by definition (the external signal), in a custom model the evaluator's
// read of it. A nested model that is left closed is read once for the query, from the stored states (modelReads). The
// cards of the models above (parents) are not folded.
//
// A card's alert bell counts incidents (core/incidents.Rows), as the Alerts page's History does, not the alerts Azure
// raised within them.
//
// Invariants: the graph's fields are read by name by the graph panel and the app's card images (pkg/engine/notify
// nested.go), so renaming one is a breaking change. What a source doesn't have (alerts, Resource Health, nested
// models, resources) is left out of a frame, not an error.
package graph
