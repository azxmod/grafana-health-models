import { PanelProps } from '@grafana/data';
import { HealthGraphOptions } from '../types';
import { GraphMode } from '../mode';
import type { NestedOpen } from '../clickAction';

/** The props of the graph panel: Grafana's, and what the pages that host it add (mode, picking, nested models, fade, context). */
export interface Props extends PanelProps<HealthGraphOptions> {
  /** Where the graph is hosted (mode.ts); a dashboard's, with the drawer when the panel's option asks for it, when not named. */
  mode?: GraphMode;
  /**
   * On the model page the host picks the entity: a click on a card reports it (the root: undefined; the picked card again
   * is reported again, to center it) instead of opening the drawer or a link; `focusEntity` says which is picked.
   */
  onPickEntity?: (id: string | undefined) => void;
  /**
   * The model page's graph draws the cards of other models (the nested models below, the models that use this one
   * above) dimmed, as context that the fitted view leaves out (the Context button): a click on one reports the model, the entity's name in
   * it (none for a "+N more" card) and the title of the card that leads to it (the nesting entity of this graph, or the card of the model above itself)
   * instead of picking it. An answer of `false` says the page did not change (a guard asked first and the viewer
   * stayed): the view and the cards come back as they were.
   */
  onOpenNested?: (to: NestedOpen) => void | boolean | Promise<void | boolean>;
  /** The view begins to leave for another model (the click): its page can start reading what it needs. */
  onLeaving?: (to: NestedOpen) => void;
  /**
   * Arriving from another model's page: the graph starts at its fitted view, invisible, and fades in once it is laid out
   * (FADE_IN_MS); `onFadedIn` says it is done. Without motion (prefers-reduced-motion) it is there at once.
   */
  fadeIn?: boolean;
  onFadedIn?: () => void;
  /** The model's name, as the label of the solid outline round its own cards (the model page's graph). */
  modelLabel?: string;
  /** The Context button of the toolbar (the model page's graph): whether the context is drawn, and how to change it. */
  context?: { on: boolean; onChange: (on: boolean) => void };
}
