import { useMemo } from 'react';
import { HealthState } from '../types';
import { Layout } from '../graphLayout';
import { groupIndex } from '../groups';

/** What the graph looks up by a card's id: its state, title, model and group, and the cards that nest or belong to a model. */
export function useNodeMaps(layout: Layout) {
  const stateOf = useMemo(() => new Map<string, HealthState>(layout.nodes.map((n) => [n.id, n.state])), [layout.nodes]);
  // The nested model by the title of the card that stands for it (the nesting entity: the nested model opens in its place)
  const titleOf = useMemo(() => new Map(layout.nodes.map((n) => [n.id, n.title])), [layout.nodes]);
  // Where a click on a card of another model goes: that model, by its name
  const groupOfCard = useMemo(() => groupIndex(layout.groups, layout.nodes), [layout.groups, layout.nodes]);
  const nestedName = (n: { id: string; model?: string }) =>
    n.model || titleOf.get(groupOfCard.get(n.id)?.openers?.[0] ?? '') || 'the model';
  const inNestedModel = useMemo(() => new Set(layout.nodes.filter((n) => n.modelId).map((n) => n.id)), [layout.nodes]);
  // A dashed connector marks where the model changes along an edge
  const modelOf = useMemo(() => new Map(layout.nodes.map((n) => [n.id, n.model])), [layout.nodes]);
  // A child's impact (its card's subtitle) decides how its link to the parent is drawn
  const impactOf = useMemo(() => new Map(layout.nodes.map((n) => [n.id, n.subtitle])), [layout.nodes]);
  const foldedIds = useMemo(() => new Set(layout.nodes.filter((n) => n.folds).map((n) => n.id)), [layout.nodes]);
  const nodeById = useMemo(() => new Map(layout.nodes.map((n) => [n.id, n])), [layout.nodes]);
  return { stateOf, titleOf, groupOfCard, nestedName, inNestedModel, modelOf, impactOf, foldedIds, nodeById };
}
