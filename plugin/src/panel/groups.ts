/**
 * The groups of cards the layout reply carries (`reply.groups`, `pkg/engine/healthmodels/graphlayout` Group): the model's
 * own cards, the cards of each opened nested model and the models above. Which group a card is in, what its group is
 * called and which entity opened it are read here, from the reply, never by scanning the cards or reading an ID. An
 * outline is tied to its group by key.
 */

/** One group of cards, as the layout says it. */
export interface LayoutGroup {
  /** The outline's key: '' for the model's own, the id of the entity that opened a nested model, the key the models above share. */
  key: string;
  kind: 'own' | 'nested' | 'parent';
  /** The entities that open the group (a nested model's nesting entity); none for the model's own and the models above. */
  openers?: string[];
  /** The cards in it, those of the groups inside it too. */
  members: string[];
  /** The key of the group the opener is in; none for an opener of the model itself. */
  parent?: string;
  /** How many groups deep it is: 1 for a nested model of an entity of the model itself, 2 for a model above; the model's own is 0. */
  depth: number;
}

/**
 * Each card's innermost group: the group its own origin names (the last of the groups that hold it): the model's own
 * group for an own card, else the group of its `parentKey`. Never chosen by depth, which two groups may share.
 */
export function groupIndex(
  groups: LayoutGroup[],
  cards: Array<{ id: string; kind?: string; parentKey?: string }>
): Map<string, LayoutGroup> {
  const byKey = new Map(groups.map((g) => [g.key, g]));
  const index = new Map<string, LayoutGroup>();
  for (const c of cards) {
    const g = byKey.get(!c.kind || c.kind === 'own' ? '' : (c.parentKey ?? ''));
    if (g?.members.includes(c.id)) {
      index.set(c.id, g);
    }
  }
  return index;
}

/** The cards a name is read from: what a card says of its model and itself. */
interface Named {
  id: string;
  title: string;
  parentKey?: string;
  model?: string;
}

/**
 * The name of a group's model, for the hovers: the model's own is `ownName`; a nested model's or a model above's is that
 * MODEL's name (its cards carry it, from the datasource), else the title of the entity that opened it.
 */
export function groupName(group: LayoutGroup, ownName: string | undefined, cards: Map<string, Named>): string {
  if (group.kind === 'own') {
    return ownName ?? '';
  }
  const fromCards = group.members.map((id) => cards.get(id)).find((c) => c?.parentKey === group.key)?.model;
  const opener = group.openers?.[0] ?? group.key;
  return fromCards || cards.get(opener)?.title || '';
}
