import { useCallback, useEffect, useRef } from 'react';
import { locationService } from '@grafana/runtime';
import { HealthGraphOptions } from '../types';
import { PositionedNode } from '../graphLayout';
import { ModeConfig } from '../mode';
import { clickAction, ClickAction, ClickContext, foldedAction, NestedOpen } from '../clickAction';
import { reducedMotion } from '../useTween';
import type { LayoutGroup } from '../groups';

type Leave = (change: () => void | boolean | Promise<void | boolean>) => void;

const go = (url: string) => (url.startsWith('/') ? locationService.push(url) : window.open(url, '_blank'));

/**
 * What a click on a card does in the graph panel (`clickAction` says which: pick, set the Entity variable, open the
 * drawer, follow a link, or open a nested model, which fades the graph out first). The result is one function for every
 * card (the cards are memoized): it finds the card by its id and calls the latest handler.
 */
export function useCardClick({
  options,
  mode,
  nodeById,
  rootId,
  focusEntity,
  drawer,
  groupOfCard,
  titleOf,
  nestedLink,
  entityLink,
  leaving,
  leave,
  markPicked,
  setSelected,
  onPickEntity,
  onOpenNested,
  onLeaving,
}: {
  options: HealthGraphOptions;
  mode: ModeConfig;
  nodeById: Map<string, PositionedNode>;
  rootId: string | undefined;
  focusEntity: string;
  drawer: boolean;
  groupOfCard: Map<string, LayoutGroup>;
  titleOf: Map<string, string>;
  nestedLink: (n: { nestedModel?: string }) => string;
  entityLink: (n: { id: string }) => string;
  leaving: boolean;
  leave: Leave;
  markPicked: (id?: string) => void;
  setSelected: (next: string | undefined | ((s: string | undefined) => string | undefined)) => void;
  onPickEntity?: (id: string | undefined) => void;
  onOpenNested?: (to: NestedOpen) => void | boolean | Promise<void | boolean>;
  onLeaving?: (to: NestedOpen) => void;
}) {
  const contextOf = (n: PositionedNode): ClickContext => ({
    hostOpensNested: !!onOpenNested,
    root: n.id === rootId,
    focusEntity,
    pickEntity: !!options.pickEntity,
    drawer,
    hasNestedLink: !!options.nestedLinkUrl,
    hasEntityLink: !!options.linkUrl,
    group: groupOfCard.get(n.id),
    titleOf: (id) => titleOf.get(id),
    nestedLink,
    entityLink,
  });
  const run = (action: ClickAction) => {
    if (action.type === 'openNested') {
      const to = action.to;
      if (reducedMotion() || leaving) {
        void onOpenNested?.(to);
        return;
      }
      // The graph fades out (the view stays) while the next model is read; then the page changes, and a page that
      // did not change brings the graph back
      onLeaving?.(to);
      leave(() => onOpenNested?.(to));
      return;
    }
    switch (action.type) {
      case 'pick':
        markPicked(action.id);
        onPickEntity?.(action.id);
        break;
      case 'entityVariable':
        // The root is the model: its card sets Entity back to All; a nested model's entity is picked by its path id
        markPicked(action.id);
        locationService.partial({ 'var-entity': action.id ?? '$__all' }, false);
        break;
      case 'drawer':
        setSelected((s) => (s === action.id ? undefined : action.id));
        break;
      case 'go':
        go(action.url);
        break;
    }
  };

  const open = (n: PositionedNode) => run(clickAction(n, mode, contextOf(n)));
  // The mark on a folded card opens the nested model; the card itself is picked like any card
  const openFolded = (n: PositionedNode) => run(foldedAction(n, mode, contextOf(n)));

  const openRef = useRef({ open, openFolded });
  useEffect(() => {
    openRef.current = { open, openFolded };
  });
  const onClick = useCallback(
    (id: string) => {
      const n = nodeById.get(id);
      if (n) {
        openRef.current.open(n);
      }
    },
    [nodeById]
  );
  const onOpenFolded = useCallback(
    (id: string) => {
      const n = nodeById.get(id);
      if (n) {
        openRef.current.openFolded(n);
      }
    },
    [nodeById]
  );
  return { onClick, onOpenFolded };
}
