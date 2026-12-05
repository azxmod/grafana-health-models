// Package ownership is who answers for a model and which team gets which card (docs/contributing/design/model-ownership.md):
// one owner per model (a Grafana team, by its ID), the teams subscribed to entities (kind Assigned: they get the cards;
// Follow: they get read-only copies on top of the routing, with a filter and an optional channel per model), and the
// rules that change them. Model and entity IDs are opaque strings, so Azure Monitor health models and custom models
// work the same.
//
// Start here: model.go (Model: the owner, subscriptions and notifications, as the operations keep them),
// rules.go (take, release, set, switch notifications, set the subscriptions, a team deleted), route.go (Route: the
// teams that get a card, each with its destination; Copies: the Following teams that get a copy; the problems the pages
// flag).
//
// Must not import: pkg/engine/notify, pkg/engine/sources/*, Grafana's API (pkg/platform/grafana). Who may do a rule is
// pkg/platform/access's question; the rules here only say what a change does.
//
// Invariants: a model posts cards unless its notifications are switched off (Model.Posting), owner or not; no change
// of the owner (take, release, set, the owner team deleted) touches the switch. The owner gets every card of its model,
// and each team that acts on the entity gets it too; a team that is both gets one. A team with no channel, Workflow
// link or contact point never gets a card: Route skips it, so a model whose owner and acting teams can't receive posts
// nothing, which Diagnostics flags. Responsibility is exactly the ticked entities, nothing passes down the
// graph. A Following subscription never changes Route: a copy takes no card from anyone. A subscription's channel replaces the team's Teams channel for that model, for either kind. Team IDs
// are sorted numerically when they are numbers.
package ownership
