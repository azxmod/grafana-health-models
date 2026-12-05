import { DataSourceJsonData } from '@grafana/data';
import { DataQuery } from '@grafana/schema';

export type QueryType =
  | 'signalHistory'
  | 'signalData'
  | 'entityHistory'
  | 'entityTimeline'
  | 'signalTrends'
  | 'graph'
  | 'entities'
  | 'entity'
  | 'entityHeader'
  | 'incidentCounts'
  | 'incidentRegions'
  | 'modelFeatures'
  | 'signals'
  | 'dependencies'
  | 'alerts'
  | 'alertCount'
  | 'commitments'
  | 'firedAlerts'
  | 'modelTimeline'
  | 'dailyStatus'
  | 'annotations'
  | 'maintenanceWindows'
  | 'resourceHealthEvents'
  | 'modelStatus'
  | 'modelSources'
  | 'modelObjectives'
  | 'openCards'
  | 'modelList'
  | 'viewAsList'
  | 'entityList'
  | 'signalList'
  | 'dependencyList';

/** Which fields each query type uses; entity is optional for alerts (all entities when empty). */
export const QUERY_TYPES: Record<
  QueryType,
  { label: string; description: string; model: boolean; entity: 'required' | 'optional' | 'none'; signal: boolean }
> = {
  graph: {
    label: 'Model graph',
    description: 'Entities and relationships (nodes and edges frames) for the Health Graph panel',
    model: true,
    entity: 'none',
    signal: false,
  },
  entities: {
    label: 'Entities',
    description: 'All entities with state, impact and signal count',
    model: true,
    entity: 'none',
    signal: false,
  },
  entity: {
    label: 'Entity',
    description:
      "One entity, like the portal's Entity details: state, impact, roll-up rule, health objective, resource links",
    model: true,
    entity: 'required',
    signal: false,
  },
  entityHeader: {
    label: 'Entity header',
    description:
      "One row: an entity's name, state and since when, type, health objective and how it did in the time range, incidents",
    model: true,
    entity: 'required',
    signal: false,
  },
  incidentCounts: {
    label: 'Incidents per day',
    description: 'The incidents raised per day and severity in the time range, for the model or one entity',
    model: true,
    entity: 'optional',
    signal: false,
  },
  modelFeatures: {
    label: 'Model features',
    description: "What the model's source has beyond the common views (resourceHealth), as variable options",
    model: true,
    entity: 'none',
    signal: false,
  },
  incidentRegions: {
    label: 'Incident regions',
    description: "The incidents of the time range as annotation regions, from firing to ending, on the entity's row",
    model: true,
    entity: 'optional',
    signal: false,
  },
  signals: {
    label: 'Signals',
    description: "An entity's signals with thresholds and current values",
    model: true,
    entity: 'required',
    signal: false,
  },
  dependencies: {
    label: 'Dependencies',
    description: "An entity's child entities with their current state",
    model: true,
    entity: 'required',
    signal: false,
  },
  entityHistory: {
    label: 'Entity history',
    description: 'State changes over the time range (step series)',
    model: true,
    entity: 'required',
    signal: false,
  },
  entityTimeline: {
    label: 'Entity timeline',
    description: "The entity's state and each signal's state over the time range, one row each (state timeline)",
    model: true,
    entity: 'required',
    signal: false,
  },
  signalTrends: {
    label: 'Signal trends',
    description: 'One value series per signal, labeled with the signal name (sparklines in the signals table)',
    model: true,
    entity: 'required',
    signal: false,
  },
  signalData: {
    label: 'Signal data',
    description: "The signal's own query on its own datasource, with its thresholds (run by the browser)",
    model: true,
    entity: 'required',
    signal: true,
  },
  signalHistory: {
    label: 'Signal history',
    description: 'Complete signal values and states over the time range',
    model: true,
    entity: 'required',
    signal: true,
  },
  alerts: {
    label: 'Alerts',
    description: 'Azure Monitor alerts raised by the model in the time range',
    model: true,
    entity: 'optional',
    signal: false,
  },
  alertCount: {
    label: 'Alert count',
    description:
      'One row: the alerts firing now (Active) and the alerts raised in the time range (Raised), 0 when none',
    model: true,
    entity: 'optional',
    signal: false,
  },
  commitments: {
    label: 'Commitments',
    description:
      'The commitments (entities with a health objective): state, health objective and the share of the time range healthy',
    model: true,
    entity: 'none',
    signal: false,
  },
  firedAlerts: {
    label: 'Fired Azure alerts (alerting)',
    description:
      'Azure Monitor alerts currently fired by every visible health model (except those whose notifications are off), one per alert, for an alert rule',
    model: false,
    entity: 'none',
    signal: false,
  },
  modelTimeline: {
    label: 'Model timeline',
    description: "Every entity's state over time, in graph order and indented by depth",
    model: true,
    entity: 'none',
    signal: false,
  },
  dailyStatus: {
    label: 'Daily status',
    description:
      'Per entity and day: the worst state and the time in each state and in maintenance (the commitments, or the chosen entities)',
    model: true,
    entity: 'none',
    signal: false,
  },
  annotations: {
    label: 'Annotations',
    description:
      "Notes on the model's entities (Azure data annotations; custom models: Grafana annotations tagged azx-model and azx-entity), for a dashboard's annotation settings or a table",
    model: true,
    entity: 'optional',
    signal: false,
  },
  maintenanceWindows: {
    label: 'Maintenance windows',
    description: "The model's maintenance windows (active, upcoming and the last 30 days' past ones), for a table",
    model: true,
    entity: 'none',
    signal: false,
  },
  resourceHealthEvents: {
    label: 'Resource Health events',
    description: "Availability changes and impacting events of the entity's Azure resource",
    model: true,
    entity: 'required',
    signal: false,
  },
  modelStatus: {
    label: 'Model status',
    description: 'Every visible model with its Azure alert counts and settings',
    model: false,
    entity: 'none',
    signal: false,
  },
  modelSources: {
    label: 'Model sources',
    description: "The datasource's sources of models (key and name), read without any call to them",
    model: false,
    entity: 'none',
    signal: false,
  },
  modelObjectives: {
    label: 'Model commitments (objectives)',
    description: 'Per visible model, its commitments that met, missed or could not measure their health objective',
    model: false,
    entity: 'none',
    signal: false,
  },
  openCards: {
    label: 'Open alert cards (plugin)',
    description:
      "A team's open alert cards (its routed cards and the copies it follows), one per card, for the team's enriched alerts' rule (labels hold the card's text and links)",
    model: false,
    entity: 'none',
    signal: false,
  },
  modelList: {
    label: 'Variable: models',
    description: 'Health models visible to the identity (Resource Graph)',
    model: false,
    entity: 'none',
    signal: false,
  },
  viewAsList: {
    label: 'Variable: View as',
    description: "The teams whose default models the dashboard's Health model list puts first",
    model: false,
    entity: 'none',
    signal: false,
  },
  entityList: {
    label: 'Variable: entities',
    description: 'Entity names of the model',
    model: true,
    entity: 'none',
    signal: false,
  },
  signalList: {
    label: 'Variable: signals',
    description: 'Signal names of an entity',
    model: true,
    entity: 'required',
    signal: false,
  },
  dependencyList: {
    label: 'Variable: dependencies',
    description: 'Child entity names of an entity',
    model: true,
    entity: 'required',
    signal: false,
  },
};
export type Aggregation = 'avg' | 'min' | 'max' | 'last';
export type Format = 'value' | 'state' | 'both';

export interface HealthModelQuery extends DataQuery {
  queryType?: QueryType;
  /** Health model ID, as the source names it (an Azure health model: its resource ID). Opaque to the frontend. */
  modelId?: string;
  entity?: string;
  signal?: string;
  aggregation?: Aggregation;
  format?: Format;
  /** modelList: listed first (the viewer's own default). Set by the variable support, not saved in dashboards. */
  defaultModel?: string;
  /** dailyStatus: only the commitments (the default) when no entities are named; false: every entity. */
  onlyCommitments?: boolean;
  /** modelList: listed after it, in order (the default models of the teams looked as). Set by the variable support. */
  defaultModels?: string[];
  /** modelList: then these (the viewer's favorites, the own default first). Set by the variable support. */
  favorites?: string[];
  /** modelList: the View as variable's value (My teams or a team's ID); the variable support reads it. */
  viewAs?: string;
  /** dailyStatus: the entities to show, by name; none: the commitments. */
  entities?: string[];
  /** dailyStatus, incidentCounts: the dashboard's time zone (an IANA name), where a day starts; set by the datasource, not saved. */
  timezone?: string;
  /** alerts: only the alerts firing now, whatever the time range. */
  activeOnly?: boolean;
  /** graph: open the nested models below `entity` (or the whole model): `all`, or `failing` (the failing path). A dashboard variable gives it as text, Off or empty opens none. */
  expandNested?: string;
  /** graph with expandNested: how many levels of nested models open (1 to 10); empty: the app's Nesting depth setting. */
  nestingDepth?: number | string;
}

export const DEFAULT_VARIABLE_QUERY: Partial<HealthModelQuery> = { queryType: 'modelList' };

export const DEFAULT_QUERY: Partial<HealthModelQuery> = {
  queryType: 'signalHistory',
  aggregation: 'avg',
  format: 'value',
};

export interface HealthModelsOptions extends DataSourceJsonData {
  /** grafana-azure-sdk credentials: managed identity (msi), workload identity or app registration (clientsecret) */
  azureCredentials?: { authType: string; [key: string]: unknown };
  /**
   * How often the alert rules check Azure and the Teams bot checks its open cards (the app reads it; pkg/app). Default
   * 30s.
   */
  checkInterval?: CheckInterval;
  /** UID of Grafana's Azure Monitor datasource the signals link to (Explore); none: no links. */
  azureMonitorDatasource?: string;
  /**
   * The address the datasource calls Grafana at (the same as the app's grafanaUrl setting): optional, for when
   * Grafana's public address doesn't answer from Grafana's own host. Empty: Grafana's own address.
   */
  grafanaUrl?: string;
}

/** Grafana's Azure Monitor datasource, which the signals link to (pkg/datasource/core/explore.go). */
export const AZURE_MONITOR_ID = 'grafana-azure-monitor-datasource';

export const CHECK_INTERVALS = ['10s', '30s', '1m', '5m'] as const;
export type CheckInterval = (typeof CHECK_INTERVALS)[number];
export const DEFAULT_CHECK_INTERVAL: CheckInterval = '30s';

/** "30s" → "30 s", "1m" → "1 min" */
export function intervalLabel(i: string): string {
  return i.endsWith('s') ? `${i.slice(0, -1)} s` : `${i.slice(0, -1)} min`;
}

export interface HealthModelsSecureJsonData {
  azureClientSecret?: string;
}
