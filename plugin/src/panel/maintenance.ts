import { dateTimeFormat } from '@grafana/data';
import { config } from '@grafana/runtime';

// The graph panel is a nested plugin and doesn't import the app's modules: the app's ID, as in plugin.json
const MAINTENANCE_PAGE = '/a/azxmod-healthmodels-app/maintenance';

/** "In maintenance until 2026-10-25 14:00:00" for the end (ms) of a maintenance window, in the user's time zone. */
export function maintenanceUntilText(until: number): string {
  const timeZone = config.bootData?.user?.timezone || 'browser';
  return `In maintenance until ${dateTimeFormat(until, { timeZone })}`;
}

/** "2 h 30 min maintenance left out of the objective" for the seconds the objective left out; "" for none. */
export function leftOutText(seconds?: number): string {
  if (!seconds || seconds < 60) {
    return seconds ? 'Less than a minute of maintenance left out of the objective' : '';
  }
  const h = Math.floor(seconds / 3600);
  const m = Math.floor((seconds % 3600) / 60);
  return `${[h ? `${h} h` : '', m ? `${m} min` : ''].filter(Boolean).join(' ')} maintenance left out of the objective`;
}

/** Scheduling maintenance is for Grafana Editors and Admins, like Mute; the page and the resource check it too. */
export function canScheduleMaintenance(orgRole: string | undefined): boolean {
  return orgRole === 'Editor' || orgRole === 'Admin';
}

/** The Maintenance page, which an entity in maintenance links to. */
export const MAINTENANCE_URL = MAINTENANCE_PAGE;
