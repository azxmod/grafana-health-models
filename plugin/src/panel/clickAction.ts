import { LayoutGroup } from './groups';
import { ModeConfig } from './mode';

/** What a click on a card of another model reports: where to go and how the view left. */
export interface NestedOpen {
  modelId: string;
  entity?: string;
  /** The title of the card of this graph that leads to it (none for a model above). */
  via?: string;
  /** The entity of this graph's model that led on (the card that opened the nested model); none for a model above. */
  fromEntity?: string;
}

/** The card a click is on. */
export interface ClickedCard {
  id: string;
  /** own, nested or parent: where the card comes from */
  kind?: string;
  /** The nested model an entity of an expanded graph belongs to (cards of other models only). */
  modelId?: string;
  /** The entity's name in its model. */
  name?: string;
  /** The model this entity nests (a card that opens one). */
  nestedModel?: string;
  /** The card that holds the full copy of the nested model this card shares (it is left closed). */
  sharedWith?: string;
}

/** What the host and the panel's options say about a click. */
export interface ClickContext {
  /** The host takes a click on a card of another model (`onOpenNested`). */
  hostOpensNested: boolean;
  /** The card is the model's root. */
  root: boolean;
  /** The picked entity, '' for none. */
  focusEntity: string;
  /** The panel's option: a click sets the dashboard's Entity variable. */
  pickEntity: boolean;
  /** The panel has the quick-look drawer on. */
  drawer: boolean;
  /** The panel has a link for a card of another model (`nestedLinkUrl`) and for an entity (`linkUrl`). */
  hasNestedLink: boolean;
  hasEntityLink: boolean;
  /** The group the card is in. */
  group?: LayoutGroup;
  /** The title of a card, by id. */
  titleOf: (id: string) => string | undefined;
  /** The links: a card of another model's, an entity's that nests a model, an entity's. */
  nestedLink: (card: { nestedModel?: string }) => string;
  entityLink: (card: { id: string }) => string;
}

/** What a click does. */
export type ClickAction =
  | { type: 'openNested'; to: NestedOpen }
  | { type: 'pick'; id: string | undefined }
  | { type: 'entityVariable'; id: string | undefined }
  | { type: 'go'; url: string }
  | { type: 'drawer'; id: string }
  | { type: 'none' };

/**
 * What a click on a card does, by where the graph is hosted (mode.ts), what the host takes and what the panel's options
 * say, in this order:
 *  0. a shared card (its nested model is open at another place), where the host picks or the panel sets the Entity
 *     variable: go to the card that holds the full copy;
 *  1. a card of another model, where the click opens the nested model and the host takes it: open that model;
 *  2. the host picks the entities (the model page): pick the entity (the picked card again picks it again: the view
 *     centers on it), the root clears the pick;
 *  3. the Entity variable (the panel's option): set it (the picked card again too), the root sets it back to All;
 *  4. a card of another model: go to its link, if the panel has one;
 *  5. the quick-look drawer: open the entity's drawer (a second click closes it);
 *  6. otherwise the link of the entity, or of the model it nests.
 * The root is the model itself, never the card of another model.
 */
export function clickAction(card: ClickedCard, mode: ModeConfig, ctx: ClickContext): ClickAction {
  if (card.sharedWith && (mode.hostPicks || ctx.pickEntity)) {
    return { type: mode.hostPicks ? 'pick' : 'entityVariable', id: card.sharedWith };
  }
  if (mode.opensNested && ctx.hostOpensNested && card.modelId) {
    const above = card.kind === 'parent';
    return {
      type: 'openNested',
      to: {
        modelId: card.modelId,
        entity: card.name || undefined,
        // a card of a model above is the entity itself; a nested model's card is led to by its nesting entity
        via: ctx.titleOf(above ? card.id : (ctx.group?.openers?.[0] ?? '')),
        fromEntity: above ? undefined : ctx.group?.openers?.[0],
      },
    };
  }
  const isRoot = !card.modelId && ctx.root;
  if (mode.hostPicks) {
    return { type: 'pick', id: isRoot ? undefined : card.id };
  }
  if (ctx.pickEntity) {
    return { type: 'entityVariable', id: isRoot ? undefined : card.id };
  }
  if (card.modelId) {
    const url = ctx.hasNestedLink ? ctx.nestedLink({ nestedModel: card.modelId }) : '';
    return url ? { type: 'go', url } : { type: 'none' };
  }
  if (mode.quickLook && ctx.drawer) {
    return { type: 'drawer', id: card.id };
  }
  const nested = card.nestedModel && ctx.hasNestedLink;
  if (!nested && !ctx.hasEntityLink) {
    return { type: 'none' };
  }
  const url = nested ? ctx.nestedLink(card) : ctx.entityLink(card);
  return url ? { type: 'go', url } : { type: 'none' };
}

/** The card the mark of a folded card is on: a nesting entity drawn with the entity it nests. */
export interface FoldedCard {
  id: string;
  title: string;
  /** The model it nests, and the entity of it (none: its root). */
  nestedModel?: string;
  nestedEntity?: string;
}

/**
 * What the mark on a folded card does (the card itself is picked like any card): open the nested model on the nested
 * entity where the host takes it (the trail names the nesting entity's card), else the panel's link to the nested
 * model, else nothing.
 */
export function foldedAction(card: FoldedCard, mode: ModeConfig, ctx: ClickContext): ClickAction {
  if (!card.nestedModel) {
    return { type: 'none' };
  }
  if (mode.opensNested && ctx.hostOpensNested) {
    return {
      type: 'openNested',
      to: { modelId: card.nestedModel, entity: card.nestedEntity || undefined, via: card.title, fromEntity: card.id },
    };
  }
  const url = ctx.hasNestedLink ? ctx.nestedLink({ nestedModel: card.nestedModel }) : '';
  return url ? { type: 'go', url } : { type: 'none' };
}
