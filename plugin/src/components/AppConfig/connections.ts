import { AppSettings, DatabaseSettings, DirectorySettings } from '../../settings';

/**
 * The secrets of the connections, in the app plugin's secureJsonData (Grafana never hands them back, only which are
 * set, as the plugin's `secureJsonFields`).
 */
export const SECRET_KEYS = [
  'teamsBotAppSecret',
  'imagesAccountKey',
  'stateEncryptionKey',
  'databasePassword',
  'smtpPassword',
  'slackBotToken',
  'directoryClientSecret',
  'directoryClientCertificate',
] as const;
export type SecretKey = (typeof SECRET_KEYS)[number];

/** The connections as the Configuration page edits them. */
export interface ConnectionsDraft {
  teamsBotAppId: string;
  teamsBotTenantId: string;
  /** The tenant of the Teams channels, when it is not the bot's (optional). */
  teamsTenantId: string;
  imagesAccount: string;
  imagesContainer: string;
  /** The address the plugin calls Grafana at (optional; empty: Grafana's own address). */
  grafanaUrl: string;
  /** The plugin's own email server (the password is a secret). */
  smtp: { host: string; port: string; from: string; fromName: string; user: string; tls: string };
  /** The Entra ID directory (the client secret is a secret). */
  directory: Required<DirectorySettings>;
  /** The plugin's own database (the password is a secret). */
  database: Required<DatabaseSettings>;
  /** How long the health history is kept (empty: the default, 400 days). */
  historyRetention: string;
  /** How long closed cards, ended mutes and old deliveries are kept (empty: the default, 90 days). */
  recordsRetention: string;
  /** How long the alert timeline is kept (empty: the default, 400 days). */
  timelineRetention: string;
  /** How many state changes in an hour make an entity flapping (empty: the default, 6). */
  flappingChanges: string;
  /** Minutes an alert firing again after its card recovered is the same incident (empty: the default, 10; 0: off). */
  reopenWithin: string;
  /** How many levels of nested models open along the failing path (empty: the default, 4). */
  nestingDepth: string;
  /** A secret typed or cleared here ('' clears it); a secret not in here is left as it is. */
  secrets: Partial<Record<SecretKey, string>>;
}

export function connectionsDraft(saved: AppSettings): ConnectionsDraft {
  return {
    teamsBotAppId: saved.teamsBotAppId ?? '',
    teamsBotTenantId: saved.teamsBotTenantId ?? '',
    teamsTenantId: saved.teamsTenantId ?? '',
    imagesAccount: saved.imagesAccount ?? '',
    imagesContainer: saved.imagesContainer ?? '',
    grafanaUrl: saved.grafanaUrl ?? '',
    smtp: {
      host: saved.smtpHost ?? '',
      port: String(saved.smtpPort ?? ''),
      from: saved.smtpFrom ?? '',
      fromName: saved.smtpFromName ?? '',
      user: saved.smtpUser ?? '',
      tls: saved.smtpTls ?? '',
    },
    directory: {
      tenantId: saved.directory?.tenantId ?? '',
      clientId: saved.directory?.clientId ?? '',
      identityClientId: saved.directory?.identityClientId ?? '',
      auth: saved.directory?.auth ?? '',
    },
    database: {
      engine: saved.database?.engine ?? '',
      host: saved.database?.host ?? '',
      port: String(saved.database?.port ?? ''),
      name: saved.database?.name ?? '',
      user: saved.database?.user ?? '',
      sslMode: saved.database?.sslMode ?? '',
      sqlitePath: saved.database?.sqlitePath ?? '',
    },
    historyRetention: saved.historyRetention ?? '',
    recordsRetention: saved.recordsRetention ?? '',
    timelineRetention: saved.timelineRetention ?? '',
    flappingChanges: saved.flappingChanges === undefined ? '' : String(saved.flappingChanges),
    reopenWithin: saved.reopenWithin === undefined ? '' : String(saved.reopenWithin),
    nestingDepth: saved.nestingDepth === undefined ? '' : String(saved.nestingDepth),
    secrets: {},
  };
}

/** A new state encryption key: 32 random bytes, base64 (what `openssl rand -base64 32` makes). */
export function generateStateKey(): string {
  const bytes = crypto.getRandomValues(new Uint8Array(32));
  return btoa(String.fromCharCode(...bytes));
}

/** The connection settings for jsonData (an empty one is left out). */
export function connectionsJson(
  d: ConnectionsDraft
): Pick<
  AppSettings,
  | 'teamsBotAppId'
  | 'teamsBotTenantId'
  | 'teamsTenantId'
  | 'imagesAccount'
  | 'imagesContainer'
  | 'grafanaUrl'
  | 'smtpHost'
  | 'smtpPort'
  | 'smtpFrom'
  | 'smtpFromName'
  | 'smtpUser'
  | 'smtpTls'
  | 'database'
  | 'directory'
  | 'historyRetention'
  | 'recordsRetention'
  | 'timelineRetention'
  | 'flappingChanges'
  | 'reopenWithin'
  | 'nestingDepth'
> {
  const v = (s: string) => s.trim() || undefined;
  return {
    teamsBotAppId: v(d.teamsBotAppId),
    teamsBotTenantId: v(d.teamsBotTenantId),
    teamsTenantId: v(d.teamsTenantId),
    imagesAccount: v(d.imagesAccount),
    imagesContainer: v(d.imagesContainer),
    grafanaUrl: v(d.grafanaUrl),
    smtpHost: v(d.smtp.host),
    smtpPort: v(d.smtp.port),
    smtpFrom: v(d.smtp.from),
    smtpFromName: v(d.smtp.fromName),
    smtpUser: v(d.smtp.user),
    smtpTls: v(d.smtp.tls),
    database: databaseJson(d.database),
    directory: directoryJson(d.directory),
    historyRetention: v(d.historyRetention),
    recordsRetention: v(d.recordsRetention),
    timelineRetention: v(d.timelineRetention),
    flappingChanges: v(d.flappingChanges),
    reopenWithin: v(d.reopenWithin),
    nestingDepth: v(d.nestingDepth),
  };
}

/** The secrets to send: only those typed or cleared here, trimmed. */
export function secretsToSend(d: ConnectionsDraft): Partial<Record<SecretKey, string>> {
  return Object.fromEntries(Object.entries(d.secrets).map(([k, v]) => [k, (v ?? '').trim()]));
}

/** Whether a secret is set once saved: typed here, or set before and not cleared here. */
export function secretIsSet(d: ConnectionsDraft, key: SecretKey, fields: Record<string, boolean> | undefined): boolean {
  const typed = d.secrets[key];
  return typed !== undefined ? typed.trim() !== '' : !!fields?.[key];
}

/** Whether the Teams bot is only half set up: its app ID, tenant and secret go together. */
export function botIncomplete(d: ConnectionsDraft, fields: Record<string, boolean> | undefined): string {
  const set = [d.teamsBotAppId.trim(), d.teamsBotTenantId.trim(), secretIsSet(d, 'teamsBotAppSecret', fields)];
  return set.some(Boolean) && !set.every(Boolean) ? 'The Teams bot needs its app ID, tenant and secret together' : '';
}

/** Why the email settings can't be saved ('' when they can): a server needs its sender, and the port is a number. */
export function smtpError(d: ConnectionsDraft['smtp']): string {
  if (!d.host.trim() && !d.from.trim()) {
    return '';
  }
  if (!d.host.trim() || !d.from.trim()) {
    return 'Email needs its server and the sender address together';
  }
  if (!/^[^\s@<>,;"()]+@[^\s@<>,;"()]+$/.test(d.from.trim())) {
    return 'The sender is an email address, such as health-models@example.com';
  }
  const port = d.port.trim();
  if (port && !(/^\d+$/.test(port) && Number(port) >= 1 && Number(port) <= 65535)) {
    return 'The port is a number from 1 to 65535';
  }
  return '';
}

/** The directory settings for jsonData: none at all without a way to sign in. */
export function directoryJson(d: Required<DirectorySettings>): DirectorySettings | undefined {
  const v = (s: string) => s.trim() || undefined;
  if (!d.auth.trim()) {
    return undefined;
  }
  return { auth: v(d.auth), tenantId: v(d.tenantId), clientId: v(d.clientId), identityClientId: v(d.identityClientId) };
}

/** Why the directory settings can't be saved ('' when they can): what each way to sign in needs. */
export function directoryError(d: Required<DirectorySettings>, secretSet: boolean, certificateSet = false): string {
  const lacks: string[] = [];
  const need = (ok: boolean, what: string) => ok || lacks.push(what);
  switch (d.auth) {
    case '':
    case 'managedIdentity':
      return '';
    case 'federated':
      need(!!d.tenantId.trim(), 'the tenant ID');
      need(!!d.clientId.trim(), "the app registration's client ID");
      break;
    case 'secret':
      need(!!d.tenantId.trim(), 'the tenant ID');
      need(!!d.clientId.trim(), "the app registration's client ID");
      need(secretSet, 'the client secret');
      break;
    case 'certificate':
      need(!!d.tenantId.trim(), 'the tenant ID');
      need(!!d.clientId.trim(), "the app registration's client ID");
      need(certificateSet, 'the certificate');
      break;
    default:
      return 'Choose how the plugin signs in';
  }
  return lacks.length ? `Needs ${lacks.join(', ')}` : '';
}

/** The database settings for jsonData: the engine's own fields only, none at all when it is the default SQLite. */
export function databaseJson(d: Required<DatabaseSettings>): DatabaseSettings | undefined {
  const v = (s: string) => s.trim() || undefined;
  const engine = v(d.engine)?.toLowerCase();
  if (!engine || engine === 'sqlite') {
    return v(d.sqlitePath) || engine ? { engine, sqlitePath: v(d.sqlitePath) } : undefined;
  }
  return {
    engine,
    host: v(d.host),
    port: v(String(d.port)),
    name: v(d.name),
    user: v(d.user),
    sslMode: v(d.sslMode),
  };
}

/** Why the database settings can't be saved ('' when they can). */
export function databaseError(d: Required<DatabaseSettings>): string {
  const engine = d.engine.trim().toLowerCase();
  if (!engine || engine === 'sqlite') {
    return '';
  }
  if (engine !== 'postgres' && engine !== 'mysql') {
    return 'The engine is sqlite, postgres or mysql';
  }
  if (!d.host.trim() || !d.name.trim() || !d.user.trim()) {
    return 'A server needs its host, database name and user';
  }
  const port = String(d.port).trim();
  if (port && !(/^\d+$/.test(port) && Number(port) >= 1 && Number(port) <= 65535)) {
    return 'The port is a number from 1 to 65535';
  }
  return '';
}

const GRAFANA_FORM = /^\d+[dwMy]$/;
const GO_DURATION = /^(\d+(\.\d+)?(ns|us|µs|μs|ms|s|m|h))+$|^0$/;

/**
 * What is wrong with the history retention, '' when it is fine (or empty). The forms the backend reads
 * (pkg/app/recording.go): a whole number with the unit d, w, M or y ("400d", "2w", "12M"), a Go duration ("8760h"), or
 * 0 for forever.
 */
export function historyRetentionError(value: string | undefined): string {
  return retentionError(value, 'the history');
}

/** What is wrong with the records retention (the same forms as the history's), '' when it is fine (or empty). */
export function recordsRetentionError(value: string | undefined): string {
  return retentionError(value, 'closed cards and ended mutes');
}

/** What is wrong with the timeline retention (the same forms as the history's), '' when it is fine (or empty). */
export function timelineRetentionError(value: string | undefined): string {
  return retentionError(value, 'the alert timeline');
}

function retentionError(value: string | undefined, what: string): string {
  const v = (value ?? '').trim();
  if (v === '' || GRAFANA_FORM.test(v) || GO_DURATION.test(v)) {
    return '';
  }
  return `Use a duration such as 400d, 2w, 12M or 8760h, or 0 to keep ${what} forever`;
}

/** What is wrong with the nesting depth, '' when it is fine (or empty): a whole number from 1 to 10. */
export function nestingDepthError(value: string | undefined): string {
  const v = (value ?? '').trim();
  if (v === '' || (/^\d+$/.test(v) && Number(v) >= 1 && Number(v) <= 10)) {
    return '';
  }
  return 'Use a whole number of levels from 1 to 10';
}

/** What is wrong with the flapping limit, '' when it is fine (or empty): a whole number of changes, 2 or more. */
export function flappingChangesError(value: string | undefined): string {
  const v = (value ?? '').trim();
  if (v === '' || (/^\d+$/.test(v) && Number(v) >= 2)) {
    return '';
  }
  return 'Use a whole number of state changes per hour, 2 or more';
}

/** What is wrong with the flapping cooldown, '' when it is fine (or empty): whole minutes, 0 (off) to 1440. */
export function reopenWithinError(value: string | undefined): string {
  const v = (value ?? '').trim();
  if (v === '' || (/^\d+$/.test(v) && Number(v) <= 24 * 60)) {
    return '';
  }
  return 'Use a whole number of minutes from 0 (off) to 1440';
}
