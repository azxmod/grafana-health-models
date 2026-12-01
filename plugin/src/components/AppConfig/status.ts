import { DataFrame } from '@grafana/data';
import { dsResource, getResource } from '../../resource';

import { queryDatasource } from '../../backend';
import { columns, custom } from '../../frames';

/** One row of the datasource's modelStatus query. */
export interface ModelStatus {
  name: string;
  id: string;
  /** The source's label for the model's kind ("Azure Monitor", "Custom"); '' for a row that isn't a model. */
  type: string;
  commitments: number;
  withAlerts: number;
  /** Set when the model's entities couldn't be read. */
  error: string;
  /** The model's state (its root entity's); '' when it couldn't be read. */
  state: string;
  /** Fired alerts not resolved; null when the model's source has no alerts or they couldn't be read. */
  activeAlerts: number | null;
  /** Signals with an error (a query that failed), whatever the state says. */
  failingSignals: number;
  /** Who raises the model's alerts: 'azure' or 'grafana'; '' for a source without alerts, or settings that weren't read. */
  alertsSource: string;
  /** Whether the model's source lets it choose its alerts source (Azure Monitor health models). */
  alertsChoice: boolean;
  /** Maintenance windows active now (the app's), when the last of them ends (ms; 0: none), and whether one is on the model. */
  maintenanceWindows: number;
  maintenanceUntil: number;
  maintenanceModel: boolean;
  /** The model's setting as the alert rule applies it; none: the app's settings couldn't be read. */
  notifications?: boolean;
  /** When the source's poll last read the model (ms); 0: the source has no poll, or has not read the model yet. */
  readAt?: number;
  /** The tenant the model lives in: its key, `default` for a model without one (src/tenants.ts); '' from an older backend. */
  tenant?: string;
  /** What the model's source says of where it lives, as a label and a value: "Subscription" and its ID for an Azure model; '' for any other. */
  scopeLabel?: string;
  scope?: string;
  /** Azure's name for the model's tenant, '' when not known (never for a custom model). */
  tenantName?: string;
  /** How many models reference it (an entity of theirs nests it); 0 from an older backend. */
  usedBy?: number;
  /** No other model references it, known only once every model was read (the backend's references index); false before. */
  main?: boolean;
  /** The models that reference it, with the entities that nest it. */
  usedByModels?: UsedByModel[];
}

/** A model that references another: its ID and name, and its entities that nest it. */
export interface UsedByModel {
  model: string;
  name: string;
  entities: string[];
}

/** The name a model has when its source gave none: the last part of its ID (an ID itself is never shown). */
export function lastSegment(id: string): string {
  return id.split('/').filter(Boolean).pop() ?? id;
}

/** The Nested in names column: JSON from the backend, none for a model nobody references. */
export function parseUsedBy(v: unknown): UsedByModel[] {
  try {
    const l = JSON.parse(String(v || '[]'));
    return Array.isArray(l) ? l.filter((m) => m && typeof m.model === 'string') : [];
  } catch {
    return [];
  }
}

/**
 * A model's settings the alert rule applies, as the modelStatus frame carries them (its column Notifications). A
 * missing value: the backend couldn't read the settings.
 */
export interface AlertSettings {
  /** The Notifications switch. */
  notifications?: boolean;
}

/** A source of the datasource's models: the key modelStatus takes as `source`, and the name shown while it is read. */
export interface ModelSource {
  key: string;
  name: string;
}

/** The datasource's modelSources query: its sources, with no call to any of them. */
export async function readModelSources(dsUid: string): Promise<ModelSource[]> {
  const frames = await queryDatasource(dsUid, { queryType: 'modelSources' }, { from: 'now-1h', to: 'now' });
  return frames.flatMap((f: DataFrame) => {
    const [key, name] = columns(f, 'key', 'name');
    return Array.from({ length: f.length }, (_, i) => ({ key: String(key[i]), name: String(name[i] ?? key[i]) }));
  });
}

/**
 * The datasource's modelStatus query: every visible model, or only the models of one source (its key from
 * readModelSources).
 */
export async function readModelStatus(
  dsUid: string,
  source?: string
): Promise<{ models: ModelStatus[]; alertsChoice?: boolean }> {
  const frames = await queryDatasource(
    dsUid,
    { queryType: 'modelStatus', ...(source ? { source } : {}) },
    { from: 'now-1h', to: 'now' }
  );
  return {
    models: frames.flatMap((f: DataFrame) => statusRows(f)),
    // Whether a configured source lets its models choose their alerts source
    alertsChoice: frames.map((f) => custom(f).alertsChoice).find((v) => typeof v === 'boolean'),
  };
}

export function statusRows(frame: DataFrame): ModelStatus[] {
  const [
    name,
    id,
    type,
    commitments,
    withAlerts,
    error,
    state,
    active,
    failing,
    alertsSource,
    alertsChoice,
    windows,
    windowUntil,
    windowModel,
    notificationsOn,
    readAt,
    tenant,
    scopeLabel,
    scope,
    tenantName,
    usedBy,
    main,
    usedByModels,
  ] = columns(
    frame,
    'Model',
    'id',
    'Type',
    'Commitments',
    'Entities with alerts',
    'Error',
    'State',
    'Active alerts',
    'Failing signals',
    'Alerts source',
    'Alerts choice',
    'Maintenance windows',
    'Maintenance until',
    'Maintenance model',
    'Notifications',
    'Read at',
    'Tenant',
    'Scope label',
    'Scope',
    'Tenant name',
    'Nested in',
    'Main',
    'Nested in names'
  );
  return Array.from({ length: frame.length }, (_, i) => ({
    name: String(name[i] ?? ''),
    id: String(id[i] ?? ''),
    type: String(type[i] ?? ''),
    commitments: Number(commitments[i]) || 0,
    withAlerts: Number(withAlerts[i]) || 0,
    error: String(error[i] ?? ''),
    state: String(state[i] ?? ''),
    failingSignals: Number(failing[i]) || 0,
    alertsSource: String(alertsSource[i] ?? ''),
    alertsChoice: alertsChoice[i] === true,
    maintenanceWindows: Number(windows[i]) || 0,
    maintenanceUntil: Number(windowUntil[i]) || 0,
    maintenanceModel: windowModel[i] === true,
    notifications: typeof notificationsOn[i] === 'boolean' ? notificationsOn[i] : undefined,
    readAt: Number(readAt[i]) || 0,
    tenant: String(tenant[i] || 'default'),
    scopeLabel: String(scopeLabel[i] ?? ''),
    scope: String(scope[i] ?? ''),
    tenantName: String(tenantName[i] ?? ''),
    usedBy: Number(usedBy[i]) || 0,
    main: main[i] === true,
    usedByModels: parseUsedBy(usedByModels[i]),
    activeAlerts: active[i] === null || active[i] === undefined ? null : Number(active[i]),
  }));
}

/** Whether the saved model is one of the listed models (IDs ignoring case). */
export function isListed(models: ModelStatus[] | undefined, saved: string): boolean {
  return !!models?.some((m) => m.id.toLowerCase() === saved.toLowerCase());
}

/**
 * The Default model picker's options: none, then the models by name (models is undefined while they load). The saved
 * model is kept when it isn't listed: "Loading…" until the list arrives, then the name its source gives it
 * (savedName, from readModelName), or its ID when no source owns it (model IDs are opaque here).
 */
export function defaultModelOptions(
  models: ModelStatus[] | undefined,
  saved: string,
  savedName: string | undefined,
  none: { value: string; label: string }
): Array<{ value: string; label: string }> {
  const list = [none, ...(models ?? []).filter((m) => m.id).map((m) => ({ value: m.id, label: m.name }))];
  if (saved && !isListed(models, saved)) {
    list.push({ value: saved, label: models ? `${savedName || saved} (not visible to this datasource)` : 'Loading…' });
  }
  return list;
}

/** The name the datasource's sources give a model ID (its model-name resource), "" when no source owns it. */
export async function readModelName(dsUid: string, id: string): Promise<string> {
  const r = await getResource<{ name?: string }>(dsResource(dsUid, 'model-name'), { id }, { quiet: false });
  return r?.name ?? '';
}
