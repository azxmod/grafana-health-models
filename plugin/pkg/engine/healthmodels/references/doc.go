// Package references works out which models are referenced by which: a reference is an entity of one model that
// nests another model's root or one of its entities (healthmodels.Nester; across sources too). A MAIN model is one
// no other model references and a SHARED model one that two or more distinct models reference; a model that exactly
// one other references is "nested in 1". A model referencing itself is no reference, and a model that references
// another through several entities counts once.
//
// Start here: index.go (Build, Index: UsedBy, Referrers, Count, Main, Complete), cache.go (Cache: one Index per
// datasource, built again when a poll read a model again, the models changed or the custom files did).
//
// Invariants: Build never reads a source live. A polled source (healthmodels.Polled) is read from its snapshots
// (healthmodels.SnapshotReader: entities and read time in one call, never the source itself); a model the poll hasn't
// stored is not read at all, and a custom model is read from its definition (healthmodels.DefinitionReader), not its
// states. A custom entity that nests a model of another source by name (nests: source and model, whose ID the evaluator
// fills in only when it serves the entity) is resolved here against the listed models of that source, whatever the case:
// one match is a reference, none (or a source that isn't there or didn't list it) or several (as the evaluator,
// ambiguous) is not. What can't be read makes the index incomplete: a listed model that couldn't be read, a source that
// can nest other sources' models (healthmodels.NestsOtherSources: custom) that failed to list or left a definition out,
// any definition left out. A source that nests only its own models and cannot list has no model in the list to be read
// or shown, so it leaves nothing unknown. An incomplete index claims no model to be main, while the references it did
// find still count. The cache keys on the sources' stamps alone (healthmodels.Stamper; the bucket of ten seconds for a
// source that can't say), so a hit lists nothing and reads no snapshot but each stamp's; a build uses the caller's own
// listing (Listed) when it has one, and an incomplete index is kept under its key like any other, so one model the poll
// never reads costs one build per stamp. The index is per datasource: a reference counts when the referencing model and
// the referenced one are both listed by the sources of the same datasource (custom models are served by every datasource
// alike); a reference from another datasource's model is not seen.
package references
