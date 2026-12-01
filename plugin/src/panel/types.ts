export type HealthState = 'Healthy' | 'Degraded' | 'Unhealthy' | 'Unknown';

export interface GraphNode {
  id: string;
  title: string;
  state: HealthState;
  subtitle?: string;
  /** Health model icon name (`icon.iconName`): Resource, UserFlow, SystemComponent, … */
  icon?: string;
  /** Alerts fired in the time range, and how many of them are still active (not resolved). */
  alerts?: number;
  activeAlerts?: number;
  /** Entity tags (`properties.tags`). */
  tags?: Record<string, string>;
  /** A commitment (an entity with a health objective, decided by the datasource). */
  commitment?: boolean;
  /** Health objective (%), and the share of the time range the entity was healthy (%). */
  objective?: number;
  achieved?: number;
  /** The entity's Degraded/Unhealthy signals ("name: result (thresholds)"), and the worst of their states. */
  issues?: string[];
  issueState?: HealthState;
  /** The first error text among the entity's signals and Resource Health, as its source gave it; none without one. */
  signalError?: string;
  /** The health model this entity nests (its Azure resource is another health model), from the datasource. */
  nestedModel?: string;
  /** The nested model's name, from its source (the frontend never takes a model ID apart). */
  nestedModelName?: string;
  /** The entity's Azure resource type as a name ("Storage account"), shown on its card; none for other entities. */
  resourceType?: string;
  /** The Grafana icon its resource type's catalog gives it ("database"); none: the kind's icon. */
  typeIcon?: string;
  /** The nested model's entity the entity points at, when not its root. */
  nestedEntity?: string;
  /** The model's root entity: its Schedule maintenance covers the model (set by the panels, not the datasource). */
  root?: boolean;
  /** When the maintenance window the entity is in ends (ms): a badge on its card; none: not in maintenance. */
  maintenance?: number;
  /** Seconds of the time range that maintenance windows left out of the entity's health objective (custom models). */
  leftOut?: number;
  /** An entity of an expanded graph (expandNested): the nested model it belongs to, its name and ID; none for the model asked for. */
  model?: string;
  modelId?: string;
  /**
   * Where the card comes from (the datasource says; an id is never read): an entity of the model itself, of a nested model
   * opened below one of its entities, or of a model above that nests it.
   */
  kind?: 'own' | 'nested' | 'parent';
  /** A nested card's: the id of the card that opened its model; a model above's: the key its cards share. */
  parentKey?: string;
  /** The entity's own name in its model (none for a "+N more" card). */
  name?: string;
  /**
   * The card whose nested model is the full copy of the one this card nests: the same model is nested in several places
   * of an expanded graph and opened once; this card stays closed and a click moves to that card. None otherwise.
   */
  sharedWith?: string;
  /** The title of the sharedWith card, for the closed card's hint. */
  sharedWithTitle?: string;
  /**
   * On the card that holds the full copy of a model several entities nest: the titles of the closed cards that nest the
   * same model (they carry sharedWith). None otherwise.
   */
  sharedBy?: string[];
  /**
   * The key the nested entity has in an expanded graph, when this card stands for it: a nesting entity with nothing of its
   * own is drawn as one card with the entity it nests (the card shows that entity's name and resource), which is of another
   * model: a click opens it, a pick says this key. None otherwise.
   */
  folds?: string;
  /** The nesting entity's own title, when this card is a folded one and its title differs. */
  shows?: string;
}

export interface GraphEdge {
  source: string;
  target: string;
}

export interface HealthGraphOptions {
  /** graph (default): the graph of cards; timeline: every entity's states over time, indented like the graph. */
  view?: 'graph' | 'timeline' | 'entity' | 'objectives';
  /** The timeline view's display: continuous (default), every entity's states over time, or per day, a cell per day and entity. */
  display?: 'continuous' | 'dailyStatus';
  /** Daily status: the rows are the commitments (default) or the chosen entities (`entities`). */
  rows?: 'commitments' | 'entities';
  /** Daily status, Rows Chosen entities: entity names, comma or line separated (dashboard variables are interpolated). */
  entities?: string;
  /** Graph view's starting zoom: 0 (default) fits the graph to the panel, up to 150 %; otherwise a fixed scale, 1 = 100 %. */
  zoom?: number;
  /** Graph view: open the nested models below the focus entity: `all`, `failing` (the failing path), or off (empty). A dashboard variable gives the text. */
  expandNested?: string;
  /** Graph view, zoom Fit: how far a small graph is enlarged to fill the panel (1, the default: never; the dashboard's graph, whose panel fills the window, uses more). */
  fitMax?: number;
  /** A click on a card picks the entity in the dashboard's Entity variable (a nested model's entity by its path id; the Model variable stays), instead of opening the drawer or the card link. */
  pickEntity?: boolean;
  /** With Expand nested models: how many levels of nested models open (1 to 10); empty: the app's Nesting depth setting. */
  nestingDepth?: string;
  /** A click on a card opens the entity's drawer (details, signals, timeline) instead of the card link (default off). */
  drawer?: boolean;
  /** Opened on card click (with the drawer: its "Open in dashboard" button). `${__entity}` is replaced with the node id, then dashboard variables are interpolated. */
  linkUrl: string;
  /** Opened on a click on a nested model's card. `${__model}` is replaced with the nested model's ID, then dashboard variables are interpolated. Empty: the card link. */
  nestedLinkUrl?: string;
  /** Entity to focus on (dashboard variables are interpolated): it, what it depends on and its path to the root stay at full strength, the rest is dimmed. Empty shows everything. */
  focusEntity?: string;
  /** With a focus entity: dim the rest of the graph (default on). */
  focusDim?: boolean;
  /** With a focus entity: start the view on the focused part instead of the whole graph (default on). */
  focusZoom?: boolean;
}
