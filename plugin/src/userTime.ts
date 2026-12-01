import { dateTimeFormat } from '@grafana/data';
import { config } from '@grafana/runtime';

/** The user's time zone setting in Grafana (their profile, else the browser's). */
export function userTimeZone(): string {
  try {
    return config.bootData?.user?.timezone || 'browser';
  } catch {
    return 'browser';
  }
}

/** A time (ms or ISO) in the user's time zone, in Grafana's default date format. */
export const formatUserTime = (t: string | number): string => dateTimeFormat(t, { timeZone: userTimeZone() });

/** A time the way the lists write it, "20 Nov 23:30", in the user's time zone. */
export const formatShortTime = (t: string | number): string =>
  dateTimeFormat(t, { timeZone: userTimeZone(), format: 'D MMM HH:mm' });
