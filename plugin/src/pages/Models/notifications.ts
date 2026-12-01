/**
 * The home page's Notifications column, and the one rule for whether a model's alerts are posted: the alert rule's
 * decision (pkg/datasource/alerts firedAlerts) from a model's alert counts (modelStatus) and the app's settings. Pure, so the Configuration page's posting status uses the same rule.
 */
import { AlertSettings, ModelStatus } from '../../components/AppConfig/status';
import { formatUserTime } from '../../userTime';

/** Whether a model's alerts are posted as cards. */
export type NotificationState = 'notified' | 'notNotified' | 'paused' | 'unknown';

export interface Notification {
  state: NotificationState;
  /** Why, for the cell's tooltip. */
  reason: string;
  /** Who raises the model's alerts (ModelStatus.alertsSource); absent: the model's source has no alerts, or unknown. */
  source?: 'azure' | 'grafana';
  /** A maintenance window is active on the model: the line the cell shows under the state (a link to the Maintenance page). */
  maintenance?: string;
}

/**
 * The alert rule's decision for a model: nothing is posted with the model's Notifications switch off (on by default);
 * otherwise its alerts are posted when it has entities with alerts: entities that define alerts for Degraded or
 * Unhealthy, as set in Azure or in the custom model's file, whoever raises them (the alerts source).
 * Unknown when a setting is missing (the backend couldn't read the app's settings); undefined for a model that can't
 * be read.
 */
export function notificationOf(
  m: ModelStatus,
  settings: AlertSettings = { notifications: m.notifications }
): Notification | undefined {
  let n = decide(m, settings);
  const source = m.alertsSource === 'azure' || m.alertsSource === 'grafana' ? m.alertsSource : undefined;
  n = n && source ? { ...n, source } : n;
  const maintenance = maintenanceLine(m);
  if (n && maintenance) {
    // A window on the model holds every notification back, whatever else the rule decides
    n = m.maintenanceModel && n.state === 'notified' ? { ...n, state: 'paused', reason: maintenance } : n;
    return { ...n, maintenance };
  }
  return n;
}

/** "Paused: maintenance until 25/10, 14:00" for a window on the model, "Maintenance on 2 entities until …" otherwise; undefined without one. */
export function maintenanceLine(m: ModelStatus): string | undefined {
  if (!m.maintenanceWindows || !m.maintenanceUntil) {
    return undefined;
  }
  const until = formatUserTime(m.maintenanceUntil);
  if (m.maintenanceModel) {
    return `Paused: maintenance until ${until}`;
  }
  return `Maintenance on part of the model until ${until}`;
}

function decide(m: ModelStatus, settings: AlertSettings): Notification | undefined {
  if (m.error) {
    return undefined;
  }
  const { notifications } = settings;
  if (notifications === undefined) {
    return { state: 'unknown', reason: "the alert settings couldn't be read" };
  }
  if (!notifications) {
    return {
      state: 'notNotified',
      reason: "silent: notifications are off (switched on in the model's settings)",
    };
  }
  if (m.withAlerts === 0) {
    return { state: 'notNotified', reason: 'no entities with alerts' };
  }
  return { state: 'notified', reason: `${m.withAlerts} ${m.withAlerts === 1 ? 'entity has' : 'entities have'} alerts` };
}

const RANK: NotificationState[] = ['notified', 'notNotified', 'paused', 'unknown'];

/** Sort order of the column: the states as listed, unknown then models that can't be read last. */
export function notificationRank(n: Notification | undefined): number {
  return n ? RANK.indexOf(n.state) : RANK.length;
}
