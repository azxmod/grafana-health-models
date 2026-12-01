import { appResource, getResource, postForm } from '../../resource';

import { Mute, muteUntil } from '../../components/AppConfig/posting';

/** The app's mute resource (pkg/features/mute resource.go): a card's commitment, its team and its mute. */
export interface MuteState {
  /** The card's key, from the card's Mute link. */
  card: string;
  /** The Grafana team whose card it is (its ID). */
  team?: string;
  /** The user may mute it: a member of its team, or an org Admin. */
  canMute?: boolean;
  commitment?: string;
  model?: string;
  /** The current mute; none: not muted. */
  mute?: Omit<Mute, 'card'>;
  /** The card has recovered, so "until it recovers" isn't offered. */
  recovered: boolean;
  /** After muting or unmuting: what happened. */
  message?: string;
  /** After muting or unmuting: what didn't work (the card not redrawn, notifications off). */
  warning?: string;
}

export type Duration = '1h' | '4h' | '24h' | 'recovered';

const DURATIONS: Array<{ label: string; value: Duration }> = [
  { label: '1h', value: '1h' },
  { label: '4h', value: '4h' },
  { label: '24h', value: '24h' },
  { label: 'Until it recovers', value: 'recovered' },
];

/** How long a commitment can be muted; not "until it recovers" once its card has recovered. */
export function durationOptions(recovered: boolean) {
  return DURATIONS.filter((d) => !recovered || d.value !== 'recovered');
}

const MUTE_URL = appResource('mute');

export function readMute(card: string): Promise<MuteState> {
  return getResource<MuteState>(MUTE_URL, { card });
}

/**
 * Mutes (for a duration, with an optional reason) or unmutes (no duration) the card's commitment. seen is the start of the
 * mute the page showed (none: not muted): if another stands now, nothing is saved (409, see conflictOf).
 */
export function setMute(card: string, duration?: Duration, reason?: string, seen?: string): Promise<MuteState> {
  const form: Record<string, string> = duration
    ? { card, action: 'mute', for: duration, reason: (reason ?? '').trim(), seen: seen ?? 'none' }
    : { card, action: 'unmute', seen: seen ?? 'none' };
  // The page shows the result itself (Grafana would toast the answer's message too)
  return postForm<MuteState>(MUTE_URL, form);
}

/** The page's heading: "Mute Checkout?", or "Checkout is muted". */
export function muteTitle(s: MuteState): string {
  return s.mute ? `${s.commitment || 'This commitment'} is muted` : `Mute ${s.commitment || 'this commitment'}?`;
}

/** "until 24/10/2026, 14:00:00, by editor" or "until it recovers, by editor"; undefined when not muted. */
export function mutedText(s: MuteState): string | undefined {
  if (!s.mute) {
    return undefined;
  }
  const until = muteUntil({ ...s.mute, card: s.card });
  // No login with anonymous access
  return s.mute.by ? `${until}, by ${s.mute.by}` : until;
}
