import { appResource, getResource } from '../../resource';

/** A commitment muted from its card (pkg/engine/notify mute.go). */
export interface Mute {
  /** The card's key: the mute resource's `card`. */
  card: string;
  commitment?: string;
  model?: string;
  /** When it ends (RFC 3339); none: when the card recovers. */
  until?: string;
  by: string;
  reason?: string;
  at: string;
}

/** What the app's backend says about posting cards (resource GET /notifications). */
export interface NotificationStatus {
  /** The Notifications setting as the backend runs it. */
  notifications: boolean;
  /** The channels it posts through ("Teams bot", "Teams Workflow link"); none: nothing can be posted. */
  channels: string[];
  /** The Image rendering setting as the backend runs it. */
  renderingOn: boolean;
  /** Whether the alert images storage account is set. */
  imageStorage: boolean;
  /** How many destinations need the images storage: the Teams bot or the email set to Linked images (set up), and Workflow links. */
  linkedImages?: number;
  /** Whether the app has its service account (renders and the dependencies need it). */
  serviceAccount: boolean;
  /** The cards waiting for their images (docs/contributing/design/rendering.md). */
  rendering?: { waiting: number };
  /** The active mutes, newest first. */
  mutes: Mute[];
}

/** What the backend sees of the connections (resource GET /connections). */
export interface ConnectionStatus {
  /** Which secrets the running plugin really has (Grafana also counts a secret saved empty as set). */
  secrets: Record<string, boolean>;
  /** The Teams bot's sign-in with Entra; absent when there's no bot. */
  bot?: { ok: boolean; message?: string };
  /** Present when the state encryption key is set but isn't a key; `message` says why. */
  stateKey?: { ok: boolean; message?: string };
  /** Present when the Grafana address setting is refused; `message` says why. */
  grafanaUrl?: { ok: boolean; message?: string };
  /** The Entra ID directory's check: Microsoft Graph signs in and answers; absent when the plugin has no directory setting. */
  directory?: { ok: boolean; message?: string };
  /** The SMTP server's check; absent when the plugin has no SMTP settings. */
  email?: { ok: boolean; message?: string };
  /** The Slack bot token's check (auth.test); absent when the plugin has no token. */
  slack?: { ok: boolean; message?: string };
  /** The plugin's own database: where it is and whether it answers. */
  database?: { engine: string; where: string; schemaVersion: number; ok: boolean; opening?: boolean; message?: string };
}

export function readConnectionStatus(): Promise<ConnectionStatus> {
  return getResource<ConnectionStatus>(appResource('connections'));
}

/** "until 14:00, 24 Oct" or "until it recovers". */
export function muteUntil(m: Mute): string {
  return m.until ? `until ${new Date(m.until).toLocaleString()}` : 'until it recovers';
}
