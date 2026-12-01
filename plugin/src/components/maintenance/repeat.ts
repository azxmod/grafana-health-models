/**
 * The rule of a repeating maintenance window (pkg/engine/healthmodels Repeat), shaped like Azure Update Manager's maintenance
 * configuration: every N days, weeks or months counted from a start date, on some weekdays or days of the month or on
 * an ordinal weekday plus an offset, from a time of day for a length, in a time zone, so that 02:00 stays 02:00 across a
 * daylight saving change. The pure parts: the rule in words and the next occurrence (the form's line under the fields;
 * the backend works out the real ones).
 */

import { userTimeZone } from '../../userTime';

export type RepeatUnit = 'day' | 'week' | 'month';

export interface Repeat {
  /** Every how many units, 1 or more. */
  interval: number;
  unit: RepeatUnit;
  /** 0 (Sunday) to 6 (Saturday): the days of a weekly rule, the one weekday of a monthly ordinal rule. */
  weekdays: number[];
  /** Monthly: 1 to 31, several allowed (a shorter month has no such day). */
  daysOfMonth?: number[];
  /** Monthly, instead of the days: 1 to 4 for the first to fourth weekday of the month, -1 for the last (several allowed). */
  ordinals?: number[];
  /** Monthly ordinal: days after that weekday, 0 to 6. */
  offsetDays?: number;
  /** The start time of day, "HH:MM", in the location. */
  at: string;
  minutes: number;
  /** An IANA time zone name. */
  location: string;
  /** The first date an occurrence may be on, "YYYY-MM-DD" in the location; the intervals count from it. */
  startsOn: string;
  /** The last date an occurrence may start on; empty: none. */
  until?: string;
}

/** The weekdays as the toggles show them, Monday first: [day number, short name]. */
export const WEEKDAYS: Array<[number, string]> = [
  [1, 'Mon'],
  [2, 'Tue'],
  [3, 'Wed'],
  [4, 'Thu'],
  [5, 'Fri'],
  [6, 'Sat'],
  [0, 'Sun'],
];

/** The weekday names in full, by day number (Sunday 0). */
export const WEEKDAY_NAMES = ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday'];

/** The ordinals of a monthly weekday rule. */
export const ORDINALS: Array<[number, string]> = [
  [1, 'first'],
  [2, 'second'],
  [3, 'third'],
  [4, 'fourth'],
  [-1, 'last'],
];

const MIN = 60_000;
const DAY = 86_400_000;
export const MAX_REPEAT_MINUTES = 90 * 24 * 60;
export const MAX_INTERVAL = 99;

/** The browser's time zone name. */
export const browserZone = (): string => Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC';

/** The wall clock of an instant in a zone. */
function wall(ms: number, zone: string) {
  const parts = new Intl.DateTimeFormat('en-US', {
    timeZone: zone,
    hourCycle: 'h23',
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
  }).formatToParts(new Date(ms));
  const get = (t: string) => Number(parts.find((p) => p.type === t)?.value);
  return { y: get('year'), m: get('month'), d: get('day'), h: get('hour') % 24, min: get('minute'), s: get('second') };
}

const pad = (n: number) => String(n).padStart(2, '0');
const dateText = (d: Date) => `${d.getUTCFullYear()}-${pad(d.getUTCMonth() + 1)}-${pad(d.getUTCDate())}`;

/** Today's date in a zone, "YYYY-MM-DD". */
export function todayIn(zone: string, now = Date.now()): string {
  const w = wall(now, zone);
  return `${w.y}-${pad(w.m)}-${pad(w.d)}`;
}

/** A new rule: every week on Sunday at 02:00 for two hours in the browser's zone, from today. */
export const defaultRepeat = (now = Date.now()): Repeat => ({
  interval: 1,
  unit: 'week',
  weekdays: [0],
  at: '02:00',
  minutes: 120,
  location: browserZone(),
  startsOn: todayIn(browserZone(), now),
});

/** How far the zone's wall clock is ahead of UTC at the instant, in ms. */
function offset(ms: number, zone: string): number {
  const w = wall(ms, zone);
  return Date.UTC(w.y, w.m - 1, w.d, w.h, w.min, w.s) - Math.floor(ms / 1000) * 1000;
}

/** The instant a wall clock time has in a zone (a time that doesn't exist that day is the hour after). */
function zonedMs(y: number, m: number, d: number, h: number, min: number, zone: string): number {
  const guess = Date.UTC(y, m - 1, d, h, min);
  let ms = guess - offset(guess, zone);
  ms = guess - offset(ms, zone);
  return ms;
}

/** The rule's dates in the month that `first` (a UTC date, the 1st) starts, as UTC calendar dates, unsorted. */
function daysIn(r: Repeat, first: Date): Date[] {
  const y = first.getUTCFullYear();
  const m = first.getUTCMonth();
  const out: Date[] = [];
  for (const n of r.daysOfMonth ?? []) {
    const d = new Date(Date.UTC(y, m, n));
    if (d.getUTCMonth() === m) {
      out.push(d);
    }
  }
  const wd = r.weekdays[0];
  for (const o of r.ordinals ?? []) {
    const base =
      o > 0
        ? Date.UTC(y, m, 1 + ((wd - first.getUTCDay() + 7) % 7) + 7 * (o - 1))
        : (() => {
            const last = Date.UTC(y, m + 1, 0);
            return last - ((new Date(last).getUTCDay() - wd + 7) % 7) * DAY;
          })();
    out.push(new Date(base + (r.offsetDays ?? 0) * DAY));
  }
  return out;
}

/** The rule's dates from `from` (a UTC date) on and not before its start date: enough of them to find the next occurrence. */
function dates(r: Repeat, fromDay: number, startsOn: number): Date[] {
  // nothing before the start date counts: look from there
  const from = Math.max(fromDay, startsOn);
  const out: Date[] = [];
  const add = (ms: number) => {
    if (ms >= startsOn && ms >= from) {
      out.push(new Date(ms));
    }
  };
  if (r.unit === 'day') {
    const k = Math.floor(Math.max(Math.round((from - startsOn) / DAY), 0) / r.interval);
    for (let i = 0; i < 20; i++) {
      add(startsOn + (k + i) * r.interval * DAY);
    }
  } else if (r.unit === 'week') {
    const monday = (ms: number) => ms - ((new Date(ms).getUTCDay() + 6) % 7) * DAY;
    const w0 = monday(startsOn);
    for (let i = 0; i < 7 * r.interval + 16; i++) {
      const d = from + i * DAY;
      const week = Math.round((monday(d) - w0) / DAY / 7);
      if (week >= 0 && week % r.interval === 0 && r.weekdays.includes(new Date(d).getUTCDay())) {
        add(d);
      }
    }
  } else {
    const f = new Date(from);
    const s = new Date(startsOn);
    for (let i = -1; i < 30 + 2 * r.interval; i++) {
      const first = new Date(Date.UTC(f.getUTCFullYear(), f.getUTCMonth() + i, 1));
      const idx = (first.getUTCFullYear() - s.getUTCFullYear()) * 12 + first.getUTCMonth() - s.getUTCMonth();
      if (idx >= 0 && idx % r.interval === 0) {
        daysIn(r, first).forEach((d) => add(d.getTime()));
      }
    }
  }
  return out.sort((a, b) => a.getTime() - b.getTime());
}

/** The next occurrence at `now` (the running one counts), starting after startAfter when given: start and end as ms; none when the rule has no more or isn't valid. */
export function nextOccurrence(
  r: Repeat,
  now: number,
  startAfter = -Infinity
): { start: number; end: number } | undefined {
  const [h, min] = r.at.split(':').map(Number);
  const startsOn = Date.parse(`${r.startsOn}T00:00:00Z`);
  if (!Number.isFinite(h) || !Number.isFinite(min) || r.minutes < 1 || !Number.isFinite(startsOn) || r.interval < 1) {
    return undefined;
  }
  try {
    // look from the later of now and the start to go after
    const today = wall(Math.max(now, startAfter), r.location);
    const from = Date.UTC(today.y, today.m - 1, today.d) - 8 * DAY;
    for (const day of dates(r, from, startsOn)) {
      const start = zonedMs(day.getUTCFullYear(), day.getUTCMonth() + 1, day.getUTCDate(), h, min, r.location);
      const end = start + r.minutes * MIN;
      if (end <= now || start <= startAfter) {
        continue;
      }
      return r.until && dateText(day) > r.until ? undefined : { start, end };
    }
  } catch {
    // an unknown zone
  }
  return undefined;
}

/** The weekdays as text: "Sun", "Mon, Wed", "Mon–Fri" for a run of three or more, "day" for all seven. */
export function daysText(days: number[]): string {
  const on = WEEKDAYS.filter(([d]) => days.includes(d));
  if (on.length === 7) {
    return 'day';
  }
  const index = (d: number) => WEEKDAYS.findIndex(([x]) => x === d);
  const out: string[] = [];
  for (let i = 0; i < on.length;) {
    // WEEKDAYS is Monday first, so a run is neighbors in the list
    let j = i;
    while (j + 1 < on.length && index(on[j + 1][0]) === index(on[j][0]) + 1) {
      j++;
    }
    out.push(
      j - i >= 2
        ? `${on[i][1]}–${on[j][1]}`
        : on
            .slice(i, j + 1)
            .map((x) => x[1])
            .join(', ')
    );
    i = j + 1;
  }
  return out.join(', ');
}

/** The end time of day of an occurrence, "04:00". */
function endClock(r: Repeat): string {
  const [h, m] = r.at.split(':').map(Number);
  const total = (h * 60 + m + r.minutes) % 1440;
  return `${pad(Math.floor(total / 60))}:${pad(total % 60)}`;
}

/** "1 and 15", "first, third and last": a list in words. */
const andList = (items: string[]) =>
  items.length > 1 ? `${items.slice(0, -1).join(', ')} and ${items[items.length - 1]}` : (items[0] ?? '');

/** The days part of the rule in words: "Every Sun", "Every 2 weeks on Sun", "Every month, second Tue +4 days", "Every 3 days". */
function dayPart(r: Repeat): string {
  const every = (unit: string) => (r.interval > 1 ? `Every ${r.interval} ${unit}s` : `Every ${unit}`);
  if (r.unit === 'day') {
    return every('day');
  }
  if (r.unit === 'week') {
    return r.interval > 1 ? `${every('week')} on ${daysText(r.weekdays)}` : `Every ${daysText(r.weekdays)}`;
  }
  if (r.daysOfMonth?.length) {
    const days = [...r.daysOfMonth].sort((a, b) => a - b);
    const skips = days.some((d) => d > 28) ? ' (skips shorter months)' : '';
    return `${every('month')}, day${days.length > 1 ? 's' : ''} ${andList(days.map(String))}${skips}`;
  }
  const words = ORDINALS.filter(([o]) => r.ordinals?.includes(o)).map(([, w]) => w);
  const name = WEEKDAYS.find(([d]) => d === r.weekdays[0])?.[1] ?? '';
  const offset = r.offsetDays ? ` +${r.offsetDays} day${r.offsetDays > 1 ? 's' : ''}` : '';
  return `${every('month')}, ${andList(words)} ${name}${offset}`;
}

/** The viewer's time zone as a name (their Grafana profile, else the browser's). */
const viewerZone = (): string => {
  const z = userTimeZone();
  return z === 'browser' ? browserZone() : z;
};

/** The same zone by name: Grafana's own spelling of UTC ("utc") and the IANA names ("UTC", "Etc/UTC") are one zone. */
const sameZone = (a: string, b: string): boolean => {
  const norm = (z: string) =>
    ['utc', 'etc/utc', 'gmt', 'etc/gmt'].includes(z.toLowerCase()) ? 'utc' : z.toLowerCase();
  return norm(a) === norm(b);
};

/**
 * "Every Sun 02:00 – 04:00", "Every 2 weeks on Sun 02:00 – 04:00": the When of a repeating window's row. The times are in
 * the window's own zone (the rule's), which is named when it is not the viewer's: "Every Sun 03:00 – 05:00 (UTC)".
 */
export const repeatText = (r: Repeat, viewer = viewerZone()): string =>
  `${dayPart(r)} ${r.at} – ${endClock(r)}${r.location && !sameZone(r.location, viewer) ? ` (${r.location})` : ''}`;

/** The line under the form's fields: "Every Sun 02:00 – 04:00, next: 22 Nov" (or "running now, ends 04:00"). */
export function repeatLine(r: Repeat, now: number, viewer = viewerZone()): string {
  const next = nextOccurrence(r, now);
  let when = 'no more occurrences';
  if (next) {
    const w = wall(next.start, r.location);
    const month = new Date(Date.UTC(2000, w.m - 1, 1)).toLocaleString('en-US', { month: 'short', timeZone: 'UTC' });
    when = next.start <= now ? `running now, ends ${endClock(r)}` : `next: ${w.d} ${month}`;
  }
  return `${repeatText(r, viewer)}, ${when}`;
}

/** The problems with the rule (empty: usable), in words for the fields. */
export function repeatProblems(r: Repeat, now: number): string[] {
  const errors: string[] = [];
  if (!(r.interval >= 1 && r.interval <= MAX_INTERVAL)) {
    errors.push(`Every how many ${r.unit}s: from 1 to ${MAX_INTERVAL}.`);
  }
  if (r.unit === 'week' && r.weekdays.length === 0) {
    errors.push('Choose at least one weekday.');
  }
  if (r.unit === 'month' && !r.daysOfMonth?.length && !(r.ordinals?.length && r.weekdays.length === 1)) {
    errors.push('Choose the days of the month, or the weekday.');
  }
  if (!/^([01]\d|2[0-3]):[0-5]\d$/.test(r.at)) {
    errors.push('Set the start time.');
  }
  if (r.minutes < 1 || r.minutes > MAX_REPEAT_MINUTES) {
    errors.push('The duration must be from 1 minute to 90 days.');
  }
  if (!/^\d{4}-\d\d-\d\d$/.test(r.startsOn) || (r.until && !/^\d{4}-\d\d-\d\d$/.test(r.until))) {
    errors.push('Starts on and Ends are dates.');
  }
  if (errors.length === 0) {
    const first = nextOccurrence(r, now);
    if (!first) {
      errors.push('The window repeats until a date that has passed, or has no occurrence.');
    } else {
      // the shortest gap between the occurrences of the next year (from the later of now and the start date; a day
      // shortened by summer time counts): an occurrence must end before the next begins
      let gap = Infinity;
      let prev = first.start;
      const until = first.start + 366 * 86_400_000;
      for (let i = 0; i < 1000; i++) {
        const n = nextOccurrence(r, prev, prev);
        if (!n || n.start > until) {
          break;
        }
        gap = Math.min(gap, n.start - prev);
        prev = n.start;
      }
      if (r.minutes * MIN >= gap) {
        errors.push('The window lasts longer than the gap between occurrences: shorten it or repeat less often.');
      }
    }
  }
  return errors;
}
