/**
 * The app plugin's settings and operations as the frontend reads them, once per page load. Settings are the app
 * plugin's jsonData: rendering (enabled, default on; imageTheme: dark (default), light or both), customDefaultInterval (how often custom models' signals without their own interval run, default 1m), the
 * connections (teamsBotAppId, teamsBotTenantId, imagesAccount, imagesContainer; their secrets are in secureJsonData
 * and never come back, only whether they are set) and managed (the settings come from provisioning: the page shows
 * them read-only, the backend's admission check refuses a save). The Azure Monitor datasource is the datasource's own
 * setting. Operations (OPERATION_KEYS: what people decide and
 * change while running the plugin) are in the plugin's state, read and saved through the app plugin's resource
 * GET /operations: models (each model's settings and ownership by model ID in lower case, src/models.ts: the
 * alerts source, notifications (default on; off stops posting, the watcher and
 * thread replies), the owner and the subscriptions; saved in the model's settings), teams (the team settings by Grafana
 * team ID, src/teams.ts; saved on the owner page). getAppSettings merges both. The resource type catalogs
 * are on their own resource (src/resourceTypes.ts). Nested plugins don't
 * get them: the datasource's backend reads them through Grafana's API (pkg/datasource/appdata appsettings.go), the app's backend
 * from its instance settings and the state (pkg/app). The Configuration page (components/AppConfig) edits them.
 */
import { appResource, getResource } from './resource';

import pluginJson from './plugin.json';
import type { ModelSettings } from './models';
import { type TeamSettings } from './teams';

/** The app's settings (jsonData) and operations (the state): readable by every viewer, so nothing secret goes here. */
export interface AppSettings {
  /** The health graph images on the cards (docs/contributing/design/rendering.md). */
  rendering?: RenderingSettings;
  /** How the Teams cards carry the graph image: embedded (default) or linked (a link into the images storage). */
  teamsImages?: string;
  /** How the emails carry the graph image: embedded (default) or linked. */
  emailImages?: string;
  /** How the Slack cards carry the graph image: embedded (uploaded to Slack, default) or linked. */
  slackImages?: string;
  /** Provisioning owns the settings above and below (jsonData and secureJsonData): the page can't change them. */
  managed?: boolean;
  /** The Teams bot's Entra app ID and tenant (its secret and the Workflow link are secrets). */
  teamsBotAppId?: string;
  teamsBotTenantId?: string;
  /** The tenant of the Teams channels when it is not the bot's. */
  teamsTenantId?: string;
  /** The address the plugin calls Grafana at, when its public address doesn't answer from Grafana's host. Empty: Grafana's own. */
  grafanaUrl?: string;
  /** Where the people and groups are, for syncing teams' members from Entra ID groups (its secret is a secret). */
  directory?: DirectorySettings;
  /** The plugin's own database (empty engine: SQLite at sqlitePath); its password is a secret. */
  database?: DatabaseSettings;
  /** How long the health history is kept, as a duration ("400d", "12M", "0": forever). Default 400d. */
  historyRetention?: string;
  /** The plugin's own email server (its password is a secret); smtpTls: none, starttls (default) or tls. */
  smtpHost?: string;
  smtpPort?: string | number;
  smtpFrom?: string;
  smtpFromName?: string;
  smtpUser?: string;
  smtpTls?: string;
  /** How long closed cards, ended mutes and old deliveries are kept, in the same forms. Default 90d. */
  recordsRetention?: string;
  /** How long the alert timeline (its events and images) is kept, in the same forms. Default 400d. */
  timelineRetention?: string;
  /** State changes in an hour that make an entity flapping; provisioning sends it as text. */
  flappingChanges?: string | number;
  /** Minutes after its card recovered that an alert firing again is the same incident and card (0: off); provisioning sends it as text. Default 10. */
  reopenWithin?: string | number;
  /** How many levels of nested models the card images and the graph panel open along the failing path (1 to 10); provisioning sends it as text. Default 4. */
  nestingDepth?: string | number;
  /** The images storage account and its container (its key is a secret). */
  imagesAccount?: string;
  imagesContainer?: string;
  /** The models' settings by model ID in lower case (src/models.ts; saved in the model's settings). */
  models?: Record<string, ModelSettings>;
  /** How often the custom models' signals without a refreshInterval run, as a duration ("30s", "5m"). Default: 1m. */
  customDefaultInterval?: string;
  /** The teams' settings by Grafana team ID, without their Workflow links (src/teams.ts; saved on the owner page). */
  teams?: Record<string, TeamSettings>;
}

/**
 * Who raises a model's alerts: `azure`, Azure's alert rules on the model (read through Resource Graph), or `grafana`,
 * the plugin, when an entity turns Degraded or Unhealthy. Custom models are always `grafana` and are not listed.
 */
export type AlertsSource = 'azure' | 'grafana';

export const ALERTS_SOURCES: Array<{ value: AlertsSource; label: string; description: string }> = [
  { value: 'azure', label: 'Azure alerts', description: 'Defined in Azure, on the entities; every alert is delivered' },
  {
    value: 'grafana',
    label: 'Grafana alerts',
    description: 'Defined here: raised from the health states, for the entities that define alerts',
  },
];

/** A saved source as the page edits it: anything but `grafana` is Azure's, as the backend reads it. */
export function normalizeAlertsSource(v: string | undefined): AlertsSource {
  return v?.trim().toLowerCase() === 'grafana' ? 'grafana' : 'azure';
}

/** Where the plugin keeps its own history: engine `sqlite` (default), `postgres` or `mysql`. */
export interface DatabaseSettings {
  engine?: string;
  host?: string;
  /** A number or text (provisioning passes the environment's text). */
  port?: string | number;
  name?: string;
  user?: string;
  /** PostgreSQL's sslmode (disable, require, verify-ca, verify-full) or MySQL's tls (true, false, skip-verify, preferred). */
  sslMode?: string;
  /** The SQLite file (GRAFANA_DB_PATH). */
  sqlitePath?: string;
}

/** The Entra ID directory: the tenant of the groups and how the plugin signs in to Microsoft Graph there. */
export interface DirectorySettings {
  tenantId?: string;
  /** The app registration (federated, secret). */
  clientId?: string;
  /** The user-assigned managed identity (managedIdentity, federated); none: the system-assigned one. */
  identityClientId?: string;
  /** managedIdentity, federated or secret; none: no directory. */
  auth?: string;
}

export interface RenderingSettings {
  /** Images on the cards: off renders and uploads nothing. Default: on. */
  enabled?: boolean;
  /** The theme of the card images: dark (default), light, or both (follows each person's Teams theme). */
  imageTheme?: string;
}

export type ImageTheme = 'dark' | 'light' | 'both';

/** How a destination carries the graph image: inside the card or email, or as a link into the images storage. */
export type ImagesChoice = 'embedded' | 'linked';

/** The Teams images or Email images setting as the backend reads it: linked when written so (any case), else embedded. */
export function imagesOf(v: unknown): ImagesChoice {
  return String(v ?? '')
    .trim()
    .toLowerCase() === 'linked'
    ? 'linked'
    : 'embedded';
}

/** The Image theme setting as the backend reads it: light or both when written so (any case), else dark. */
export function imageThemeOf(s: Pick<AppSettings, 'rendering'>): ImageTheme {
  const t = String(s.rendering?.imageTheme ?? '')
    .trim()
    .toLowerCase();
  return t === 'light' || t === 'both' ? t : 'dark';
}

export const CUSTOM_INTERVAL_DEFAULT = '1m';

/** Seconds in a duration written "30s", "5m" or "1h" (a whole number and one unit); NaN for anything else. */
function intervalSeconds(value: string): number {
  const m = /^(\d+)([smh])$/.exec(value.trim());
  return m ? Number(m[1]) * { s: 1, m: 60, h: 3600 }[m[2] as 's' | 'm' | 'h'] : NaN;
}

/** Why the custom models' evaluation interval can't be saved, or "" when it can (10 seconds to 1 hour). */
export function customIntervalError(value: string): string {
  const n = intervalSeconds(value);
  return n >= 10 && n <= 3600 ? '' : 'A duration from 10s to 1h, such as 30s, 1m or 5m';
}

/**
 * A boolean setting as provisioning may have written it: a boolean, or the text of an environment variable ("true",
 * "false", or "" when it isn't set); undefined when it has no value.
 */
export function settingBool(v: unknown): boolean | undefined {
  if (typeof v === 'boolean') {
    return v;
  }
  const t = typeof v === 'string' ? v.trim().toLowerCase() : '';
  return t === 'true' ? true : t === 'false' ? false : undefined;
}

/** A whole-number setting as provisioning may have written it (a number or its text); undefined when it has none. */
export function settingInt(v: unknown): number | undefined {
  const n = typeof v === 'string' && v.trim() !== '' ? Number(v) : v;
  return typeof n === 'number' && Number.isInteger(n) ? n : undefined;
}

/** Whether the cards get images: rendering.enabled, else on. */
export function renderingOn(s: Pick<AppSettings, 'rendering'>): boolean {
  return settingBool(s.rendering?.enabled) ?? true;
}

export const APP_ID = pluginJson.id;

/** The operations: the keys of AppSettings kept in the state, not in jsonData. */
export const OPERATION_KEYS = ['models', 'teams'] as const;

export type Operations = Pick<AppSettings, (typeof OPERATION_KEYS)[number]>;

/** The app plugin's settings without the operations: what jsonData keeps. */
export function settingsOnly(jsonData: AppSettings | undefined): AppSettings {
  const out: Record<string, unknown> = { ...jsonData };
  for (const k of OPERATION_KEYS) {
    delete out[k];
  }
  return out as AppSettings;
}

/** The state as the backend reports it (pkg/app operations.go stateStatus). */
export interface StateStatus {
  holding: boolean;
  /** Why there is no usable database (not configured, can't be opened, still opening, failing); none: there is one. */
  noDatabase?: string;
  /** Why this instance stopped holding the state while it ran. */
  lost?: string;
  /** What's wrong, for the Configuration and Health models pages; none: nothing. */
  problem?: string;
}

/** GET /operations: the operations and the state's status. */
export interface OperationsReply {
  operations: Operations;
  state?: StateStatus;
}

/** Reads the operations from the app plugin's resource. */
export function readOperations(): Promise<OperationsReply> {
  return getResource<OperationsReply>(appResource('operations'));
}

let cached: Promise<AppSettings> | undefined;
let cachedState: Promise<StateStatus | undefined> | undefined;

/**
 * The app's settings and operations, read once per page load (the settings page reloads the page after saving). The
 * datasource and panel are nested plugins and can't see them otherwise. Errors give empty settings (or operations),
 * so a disabled or unreadable app only loses its defaults. Operations left in jsonData are not read.
 */
export function getAppSettings(): Promise<AppSettings> {
  if (!cached) {
    const ops = readOperations().catch((): OperationsReply => ({ operations: {} }));
    cachedState = ops.then((r) => r.state);
    cached = Promise.all([
      getResource<{ jsonData?: AppSettings }>(`/api/plugins/${APP_ID}/settings`)
        .then((s) => s.jsonData ?? {})
        .catch(() => ({})),
      ops,
    ]).then(([jsonData, reply]) => ({ ...settingsOnly(jsonData), ...reply.operations }));
  }
  return cached;
}

/** Drops what getAppSettings read, so the next call reads the operations again (after a save). */
export function forgetAppSettings() {
  cached = undefined;
  cachedState = undefined;
}

/** The title of the state's problem. */
export function stateTitle(s: StateStatus): string {
  if (s.noDatabase) {
    return 'No database';
  }
  return s.lost ? 'Waiting for the state' : "The state can't be used";
}

/** The state's status, read with the settings (getAppSettings). */
export async function getStateStatus(): Promise<StateStatus | undefined> {
  await getAppSettings();
  return cachedState;
}

/** What the app's backend did when installing its dashboards and library panels (resource GET /dashboards). */
export interface DashboardStatus {
  state: 'pending' | 'ok' | 'error';
  error?: string;
  folder: string;
  dashboards?: Array<{ uid: string; title: string; url: string; action: 'created' | 'updated' | 'unchanged' }>;
  libraryPanels?: Array<{ uid: string; name: string; action: 'created' | 'updated' | 'moved' | 'unchanged' }>;
  /** Why the library panels couldn't be installed (retried separately from the dashboards). */
  libraryPanelsError?: string;
  /** The folder's Library panels tab. */
  libraryPanelsUrl?: string;
  at?: string;
}

/**
 * The app's backend starts on its first request and then installs the dashboards, so the app's frontend (loaded
 * on every page, plugin.json preload) makes one request per page load. Errors are ignored here: the settings page
 * shows them. The answer is kept for the page load once the backend has finished (ok or error); while it's still
 * installing, or not answering, the next call asks again.
 */
export function getDashboardStatus(): Promise<DashboardStatus | undefined> {
  const status = (dashboardStatus ??= getResource<DashboardStatus>(appResource('dashboards')).catch(() => undefined));
  status.then((s) => {
    if ((!s || s.state === 'pending') && dashboardStatus === status) {
      dashboardStatus = undefined;
    }
  });
  return status;
}

let dashboardStatus: Promise<DashboardStatus | undefined> | undefined;
