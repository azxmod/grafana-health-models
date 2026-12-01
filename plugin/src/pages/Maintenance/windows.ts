import { dateTimeFormat } from '@grafana/data';

import type { MaintenanceWindow } from '../../components/maintenance/maintenanceResource';
import { userTimeZone } from '../../userTime';
import { ALL, matchesSearch, MINE, NONE, searchText } from '../HealthModels/filter';
import type { Row } from '../Models/row';

// The pure parts of the Maintenance page: the times as the list shows them, the order of the tabs and the Team filter.

const MIN = 60_000;
const DAY = 86_400_000;

/** The tabs: Scheduled (running and upcoming windows, the default) and Past. */
export type TabId = 'scheduled' | 'past';

/** The tab a `?tab=` value names: past, else Scheduled. */
export const parseTab = (param: string | null | undefined): TabId => (param === 'past' ? 'past' : 'scheduled');

/** A time as the list shows it: "Today 09:00", "Tomorrow 11:00", "Yesterday 22:30", "18 Nov 10:12" ("18 Nov 2025 10:12" in another year). */
export function whenText(t: string | number, now: number, timeZone = userTimeZone()): string {
  const at = (format: string, ms: number) => dateTimeFormat(ms, { timeZone, format });
  const ms = typeof t === 'number' ? t : Date.parse(t);
  const days = Math.round((Date.parse(at('YYYY-MM-DD', ms)) - Date.parse(at('YYYY-MM-DD', now))) / DAY);
  const time = at('HH:mm', ms);
  if (days === 0) {
    return `Today ${time}`;
  }
  if (days === 1) {
    return `Tomorrow ${time}`;
  }
  if (days === -1) {
    return `Yesterday ${time}`;
  }
  const sameYear = at('YYYY', ms) === at('YYYY', now);
  return `${at(sameYear ? 'D MMM' : 'D MMM YYYY', ms)} ${time}`;
}

/** A length of time: "45 min", "2 h", "2 h 10 min", "1 d 3 h"; under a minute: "< 1 min". Rounded up to the minute. */
export function lengthText(ms: number): string {
  const total = Math.ceil(Math.max(ms, 0) / MIN);
  if (total < 1) {
    return '< 1 min';
  }
  const d = Math.floor(total / 1440);
  const h = Math.floor((total % 1440) / 60);
  const m = total % 60;
  if (d > 0) {
    return `${d} d${h ? ` ${h} h` : ''}`;
  }
  return [h ? `${h} h` : '', m ? `${m} min` : ''].filter(Boolean).join(' ');
}

/** Whether a past window was ended by a person before its time (End now sets its end to that moment). */
export const endedEarly = (w: MaintenanceWindow): boolean => w.lastChange?.what === 'ended it';

/** The Left column: the time left of a running window, "in 2 h" (the time until it starts) for an upcoming one, how long a past one ran. */
export function leftText(w: MaintenanceWindow, now: number): string {
  const start = Date.parse(w.start);
  const end = Date.parse(w.end);
  if (w.status === 'active') {
    return lengthText(end - now);
  }
  if (w.status === 'upcoming') {
    return `in ${lengthText(start - now)}`;
  }
  const ran = lengthText(end - start);
  return w.status === 'past' && endedEarly(w) ? `${ran}, ended early` : ran;
}

/** The window list's sortable columns (`?sort=`). */
export const WINDOW_SORT_KEYS = ['window', 'from', 'to', 'left', 'by'] as const;

/** What each column sorts by; Left is the time left of a running window, until an upcoming one starts, or how long a past one ran. */
export const windowSortBy = (now: number): Record<string, (w: MaintenanceWindow) => string | number> => ({
  window: (w) => w.name,
  from: (w) => Date.parse(w.start),
  to: (w) => Date.parse(w.end),
  left: (w) =>
    w.status === 'active'
      ? Date.parse(w.end) - now
      : w.status === 'upcoming'
        ? Date.parse(w.start) - now
        : Date.parse(w.end) - Date.parse(w.start),
  by: (w) => w.by ?? '',
});

/**
 * The windows of a tab, in its order: Scheduled has the running ones first, the one ending soonest first, then the upcoming, soonest first; Past
 * has the ones that ended in the last `pastDays` days, latest first.
 */
export function tabWindows(list: MaintenanceWindow[], tab: TabId, now: number, pastDays: number): MaintenanceWindow[] {
  const start = (w: MaintenanceWindow) => Date.parse(w.start);
  const end = (w: MaintenanceWindow) => Date.parse(w.end);
  if (tab === 'past') {
    return list
      .filter((w) => w.status === 'past' && Date.parse(w.end) > now - pastDays * DAY)
      .sort((a, b) => Date.parse(b.end) - Date.parse(a.end));
  }
  const rank = (w: MaintenanceWindow) => (w.status === 'active' ? 0 : 1);
  return list
    .filter((w) => w.status === 'active' || w.status === 'upcoming')
    .sort((a, b) => rank(a) - rank(b) || (a.status === 'active' ? end(a) - end(b) : start(a) - start(b)));
}

/**
 * The windows the Tenant and Team filters keep: those with a target on a model of the tenant (none: any) that a team
 * owns, acts on or follows (as the root page's filter matches models). A model that is not listed has no owner and no
 * tenant. The search text keeps the windows whose name, reason or a target (the model's name, an entity's) contains it.
 */
export function filterWindows(
  list: MaintenanceWindow[],
  rows: Array<Pick<Row, 'status' | 'owner' | 'teamIds'> & { tenant?: string }>,
  team: string,
  myTeamIds: string[],
  tenant?: string,
  q?: string
): MaintenanceWindow[] {
  const byId = new Map(rows.map((r) => [r.status.id.toLowerCase(), r]));
  const text = searchText(q);
  const named = (w: MaintenanceWindow) =>
    matchesSearch(
      text,
      w.name,
      w.reason,
      ...w.targets.flatMap((t) => [
        t.model,
        byId.get(t.modelId.toLowerCase())?.status.name,
        ...(t.entities ?? []).flatMap((e) => [e.name, e.title]),
      ])
    );
  const searched = list.filter(named);
  if (team === ALL && !tenant) {
    return searched;
  }
  return searched.filter((w) =>
    w.targets.some((t) => {
      const r = byId.get(t.modelId.toLowerCase());
      if (tenant && r?.tenant !== tenant) {
        return false;
      }
      if (team === ALL) {
        return true;
      }
      if (team === NONE) {
        return !r?.owner;
      }
      const ids = r?.teamIds ?? [];
      return team === MINE ? ids.some((id) => myTeamIds.includes(id)) : ids.includes(team);
    })
  );
}
