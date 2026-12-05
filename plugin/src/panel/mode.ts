/**
 * Where the graph is hosted, which decides how it behaves; the callbacks that tie it to its host (a pick, a click on a
 * card of another model, the arrival) stay props of the panel.
 *
 * - dashboard: the graph panel of a dashboard. A pick dims the rest of the graph, zooms in to PICK_SCALE at least and is
 *   the Entity variable; Fit shows the whole graph.
 * - drawer: the dashboard's graph with the quick-look drawer (the panel's Drawer option): a click on a card opens the
 *   entity's details, signals and timeline.
 * - modelPage: the model page's Graph tab. It opens fitted (the whole graph, at a scale of at most 1) with room kept
 *   for the toolbar, label and legend, and a pick only pans, never dims; the layout carries the context's rows and the
 *   outlines (contextRows), the models around it are drawn dimmed (dimsContext), a click on one opens it (opensNested);
 *   the host picks the entity itself.
 */
export type GraphMode = 'dashboard' | 'drawer' | 'modelPage';

/** What a mode means for the graph. */
export interface ModeConfig {
  /** Opens fitted, the whole graph at a scale of at most 1; Fit shows it again. */
  natural: boolean;
  /** The layout is asked for the context's rows (the models above on top, the nested models in one row below) and the outline of the model's own cards. */
  contextRows: boolean;
  /** The cards of the models around this one, and the links to them, are drawn dimmed, as context. */
  dimsContext: boolean;
  /** A click on a card of another model opens that model (the host takes it). */
  opensNested: boolean;
  /** The host picks the entity: a click reports it, and a pick only pans. */
  hostPicks: boolean;
  /** A pick dims the rest of the graph. */
  dimsOnPick: boolean;
  /** The state legend in the bottom-right corner. */
  legend: boolean;
  /** A click on a card opens the quick-look drawer (when the panel has the option on). */
  quickLook: boolean;
}

const dashboard: ModeConfig = {
  natural: false,
  contextRows: false,
  dimsContext: false,
  opensNested: false,
  hostPicks: false,
  dimsOnPick: true,
  legend: false,
  quickLook: false,
};

const MODES: Record<GraphMode, ModeConfig> = {
  dashboard,
  drawer: { ...dashboard, quickLook: true },
  modelPage: {
    natural: true,
    contextRows: true,
    dimsContext: true,
    opensNested: true,
    hostPicks: true,
    dimsOnPick: false,
    legend: true,
    quickLook: false,
  },
};

export const modeConfig = (mode: GraphMode): ModeConfig => MODES[mode];

/** The mode of a panel its host did not name: a dashboard's, with the drawer when the panel's option asks for it. */
export const defaultMode = (drawerOption: boolean | undefined): GraphMode => (drawerOption ? 'drawer' : 'dashboard');
