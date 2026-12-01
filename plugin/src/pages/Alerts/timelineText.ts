import { IconName } from '@grafana/ui';

import { STATE_COLORS } from '../../panel/data';
import { AlertStatus, endedStatus } from './AlertStatusBadge';
import { TimelineEvent } from './timelineResource';

/** An event as the drawer shows it: an icon, its name and a sentence (the title names the entity, so the text doesn't). */
export interface TimelineLine {
  icon: IconName;
  name: string;
  text: string;
  /** A health state's color: the row is about that state, and the drawer draws a dot of it before the name in place of the icon. */
  dot?: string;
  /** The message in the chat (Posted): an https address the icon links to, when the channel gave one. */
  link?: string;
}

/** "5 min", "1 h", "2 h 5 min", "3 d 4 h": a span, rounded to the minute. */
export function spanText(ms: number): string {
  const m = Math.round(ms / 60000);
  if (m < 1) {
    return 'less than a minute';
  }
  if (m < 60) {
    return `${m} min`;
  }
  if (m < 24 * 60) {
    return m % 60 === 0 ? `${m / 60} h` : `${Math.floor(m / 60)} h ${m % 60} min`;
  }
  return `${Math.floor(m / (24 * 60))} d ${Math.floor((m % (24 * 60)) / 60)} h`;
}

const str = (v: unknown): string => (typeof v === 'string' ? v : '');

const CHANNELS: Record<string, string> = { teams: 'Teams', email: 'Email', enriched: 'Contact point' };
const channelName = (kind: unknown) => CHANNELS[str(kind)] ?? (str(kind) || 'Chat');

const ROUTES: Record<string, string> = { assigned: 'assigned', following: 'following', owner: 'owner' };

const stateColor = (state: string): string | undefined =>
  state in STATE_COLORS ? STATE_COLORS[state as keyof typeof STATE_COLORS] : undefined;

/** "Degraded · Sev2": a state and, when known, its severity. */
const stateName = (state: string, severity: unknown) => (str(severity) ? `${state} · ${str(severity)}` : state);

/** The name of a card closed for a reason, by the event's why (the older events have the reason's text only). */
const CLOSED_NAMES: Record<string, string> = {
  off: 'Notifications turned off',
  paused: 'Alert rule paused',
  removed: 'Alert rule removed',
  gone: 'Alert no longer active',
  noalert: 'No alert for its state',
  aged: 'Test card expired',
};
const closedName = (d: Record<string, unknown>): string => CLOSED_NAMES[str(d.why)] ?? 'Closed';

const withReason = (text: string, reason: unknown) => (str(reason) ? `${text}: ${str(reason)}` : text);

/**
 * How an alert whose card is closed ended, for the drawer's Handle box: resolved manually (who and why), by recovery (the time,
 * which clock formats), or just closed. Empty when no event says it ended (an alert that never had a card).
 */
export function closedLine(events: TimelineEvent[], clock: (ms: number) => string): string {
  const resolved = events.find((e) => e.kind === 'resolved');
  if (resolved) {
    return withReason(`Resolved manually by ${resolved.actor}`, resolved.detail?.reason);
  }
  const recovered = events.find((e) => e.kind === 'recovered');
  if (recovered) {
    return `Recovered at ${clock(recovered.at)}`;
  }
  const closed = events.find((e) => e.kind === 'closed');
  if (closed && closedName(closed.detail ?? {}) !== 'Closed') {
    return `${closedName(closed.detail ?? {})} at ${clock(closed.at)}`;
  }
  return closed ? 'The card is closed' : '';
}

/**
 * The status of an alert whose card is closed, from its events: the last ending decides (Recovered, Resolved manually,
 * Paused for a paused rule, Closed for the other endings). Without events (not read yet, or none recorded) it is Recovered.
 */
export function closedStatus(events: TimelineEvent[]): AlertStatus {
  const last = [...events].reverse().find((e) => ['recovered', 'resolved', 'closed'].includes(e.kind));
  if (!last) {
    return 'Recovered';
  }
  return last.kind === 'closed'
    ? endedStatus(str(last.detail?.why))
    : endedStatus(last.kind === 'resolved' ? 'resolved' : 'recovered');
}

/**
 * Where the span of the timeline ends (ms): the last event while the alert is open; once it is closed the event that ended
 * it (recovered, resolved, closed), not a row that came after.
 */
export function spanEnd(events: TimelineEvent[], open: boolean): number {
  const last = events[events.length - 1];
  const ending = [...events].reverse().find((e) => ['recovered', 'resolved', 'closed'].includes(e.kind));
  return (open ? last : (ending ?? last)).at;
}

const HELD_RELEASE_MS = 90_000;

/**
 * The events as rows: a held notification's Released and the Posted that came with it are one row (the Posted one, which
 * has the link; it says it was held), a Released with no post beside it stays.
 */
export function foldReleased(events: TimelineEvent[]): TimelineEvent[] {
  const posts = new Set<TimelineEvent>();
  const folded = new Set<TimelineEvent>();
  for (const r of events.filter((e) => e.kind === 'released')) {
    const p = events.find(
      (e) =>
        e.kind === 'posted' &&
        !posts.has(e) &&
        (e.team ?? '') === (r.team ?? '') &&
        Math.abs(e.at - r.at) <= HELD_RELEASE_MS
    );
    if (p) {
      posts.add(p);
      folded.add(r);
    }
  }
  return events
    .filter((e) => !folded.has(e))
    .map((e) => (posts.has(e) ? { ...e, detail: { ...e.detail, afterHold: true } } : e));
}

/**
 * The line of an event. teamName names a team by its ID when the event doesn't carry the name (the one kept with it when it
 * was written); the actor is shown with the sentence where it says who did it ("by admin").
 */
export function timelineLine(e: TimelineEvent, teamName: (id: string) => string): TimelineLine {
  const d = e.detail ?? {};
  const team = e.teamName || (e.team ? teamName(e.team.replace(/^follow:/, '')) : 'a team');
  switch (e.kind) {
    case 'fired': {
      if (d.readError) {
        return {
          icon: 'exclamation-triangle',
          name: "Can't read",
          text: str(d.readError),
          dot: STATE_COLORS.Unhealthy,
        };
      }
      const state = str(d.state);
      const cause = str(d.cause);
      return {
        icon: 'circle-mono',
        name: state ? stateName(state, d.severity) : 'Fired',
        text: cause && !cause.startsWith('Cause:') ? `Cause: ${cause}` : cause,
        dot: stateColor(state),
      };
    }
    case 'state': {
      // The severities are on events written since they were kept; an older one shows the states alone. One that stayed
      // the same shows once, on the new state.
      const from = str(d.from) || 'a state';
      const to = str(d.to) || 'another state';
      const fromSeverity = str(d.fromSeverity) === str(d.toSeverity) ? '' : d.fromSeverity;
      return {
        icon: 'circle-mono',
        name: stateName(to, d.toSeverity),
        text: `from ${stateName(from, fromSeverity)}`,
        dot: stateColor(to),
      };
    }
    case 'posted': {
      if (d.updated) {
        // The card was already there (a "can't read" card that fired again): it is updated in place
        return {
          icon: 'sync',
          name: 'Updated',
          text: `${team} · ${channelName(d.channel)}: the card is open again`,
          link: str(d.link).startsWith('https://') ? str(d.link) : undefined,
        };
      }
      const mentions = Array.isArray(d.mentions) ? (d.mentions as string[]) : [];
      const route = ROUTES[str(d.route)];
      return {
        icon: 'external-link-alt',
        name: 'Posted',
        text:
          `${team}${route ? ` (${route})` : ''} · ${channelName(d.channel)}` +
          (d.afterHold ? ' · held back, then released' : '') +
          (mentions.length ? ` · mentioning ${mentions.join(', ')}` : ''),
        link: str(d.link).startsWith('https://') ? str(d.link) : undefined,
      };
    }
    case 'updated':
      return { icon: 'sync', name: 'Cause changed', text: str(d.text) || 'The card was updated' };
    case 'acknowledged':
      return { icon: 'check', name: 'Acknowledged', text: e.actor === 'Azure' ? 'in Azure' : `by ${e.actor} in Azure` };
    case 'muted': {
      const until = str(d.until);
      const t = until && !until.startsWith('0001') ? Date.parse(until) : NaN;
      const length = Number.isNaN(t) ? 'until it recovers' : spanText(t - e.at);
      return { icon: 'bell-slash', name: 'Muted', text: withReason(`${length}, by ${e.actor}`, d.reason) };
    }
    case 'unmuted':
      if (d.resolved) {
        return { icon: 'bell', name: 'Unmuted', text: `the mute ended when ${e.actor} resolved the alert manually` };
      }
      if (d.recovered) {
        return { icon: 'bell', name: 'Unmuted', text: 'the mute ended with the alert' };
      }
      return { icon: 'bell', name: 'Unmuted', text: d.expired ? 'the mute ran out' : `by ${e.actor}` };
    case 'held': {
      const by = str(d.by) === 'maintenance' ? `the maintenance window ${str(d.name)}`.trim() : 'a mute';
      return { icon: 'pause', name: 'Held', text: `${team}: held back by ${by}` };
    }
    case 'released':
      return { icon: 'play', name: 'Released', text: `${team}: the held notification was posted` };
    case 'resolved':
      return { icon: 'check', name: 'Resolved manually', text: withReason(`by ${e.actor}`, d.reason) };
    case 'delivery_failed':
      return {
        icon: 'times-circle',
        name: 'Delivery failed',
        text: withReason(`${channelName(d.channel)} for ${team}`, d.error),
      };
    case 'delivered_after_retry':
      return { icon: 'check', name: 'Delivered', text: `${channelName(d.channel)} for ${team}, after a failure` };
    case 'recovered':
      if (d.readsAgain) {
        return {
          icon: 'heart',
          name: 'Reads again',
          text: typeof d.openSeconds === 'number' ? `after ${spanText(d.openSeconds * 1000)}` : '',
          dot: STATE_COLORS.Healthy,
        };
      }
      return {
        icon: 'heart',
        name: 'Healthy',
        text: [
          typeof d.openSeconds === 'number' ? `after ${spanText(d.openSeconds * 1000)}` : '',
          d.noticedLate ? 'recovery noticed late' : '',
        ]
          .filter(Boolean)
          .join(' · '),
        dot: STATE_COLORS.Healthy,
      };
    case 'back': {
      // The alert came back on a card closed for a reason, in the state it is in now: the incident goes on
      const state = str(d.state);
      return {
        icon: 'circle-mono',
        name: 'Alert back',
        text: `${stateName(state || 'Unknown', d.severity)}, after ${str(d.after) || 'the card was closed'}`,
        dot: stateColor(state),
      };
    }
    case 'flapping': {
      // The alert fired again within the cooldown of its card recovering: the same incident goes on
      const state = str(d.state);
      return {
        icon: 'sync',
        name: 'Flapping',
        text:
          `fired again after ${spanText(Number(d.afterSeconds ?? 0) * 1000)}` +
          (Number(d.count) > 1 ? ` (${d.count}×)` : ''),
        dot: stateColor(state),
      };
    }
    case 'closed': {
      const name = closedName(d);
      return {
        icon: 'lock',
        name,
        text: name === 'Closed' ? withReason('the card was closed', d.reason) : 'the card was closed',
      };
    }
    default:
      return { icon: 'info-circle', name: e.kind, text: '' };
  }
}
