import { appResource, getResource, postForm } from '../../resource';

/** What the page offers (pkg/features/resolve resource.go): the outcome for the card's link. */
export type Outcome = 'resolve' | 'keep' | 'reconnect' | 'closed' | 'replaced' | 'orphan';

/** The app's resolve resource: what a card's Resolve link finds. */
export interface ResolveState {
  outcome?: Outcome;
  team?: string;
  /** The user may act on it: a member of the card's team, or an org Admin. */
  canResolve: boolean;
  commitment?: string;
  model?: string;
  /** The Keep outcome's links: the Mute page's card key, the Azure alert Acknowledge acts on. */
  muteKey?: string;
  azureAlertId?: string;
  /** After a POST: it did what it was for. */
  done?: boolean;
  message?: string;
  /** After a POST: what went wrong without undoing it (the card is closed, its message not redrawn yet). */
  warning?: string;
}

/** The card: the signed token of its Resolve button, or a pasted Teams message link (no signature). */
export type CardRef = { token: string; link?: undefined } | { link: string; token?: undefined };

const param = (ref: CardRef): Record<string, string> => (ref.token ? { c: ref.token } : { link: ref.link ?? '' });

const RESOLVE_URL = appResource('resolve');

export function readResolve(ref: CardRef): Promise<ResolveState> {
  return getResource<ResolveState>(RESOLVE_URL, param(ref));
}

/** Closes the card (resolve), or takes it back (reconnect). */
export function actResolve(ref: CardRef, action: 'resolve' | 'reconnect'): Promise<ResolveState> {
  return postForm<ResolveState>(RESOLVE_URL, { ...param(ref), action });
}

/** The page's heading for the outcome. */
export function resolveTitle(s: ResolveState): string {
  const what = s.commitment || 'This card';
  switch (s.outcome) {
    case 'resolve':
      return `${what}: the alert has stopped`;
    case 'keep':
      return s.done ? `${what} is connected to Grafana again` : `${what}: the alert still fires`;
    case 'reconnect':
      return `${what}: the alert still fires, and Grafana lost track of this card`;
    case 'closed':
      return `${what}: the card is closed`;
    case 'replaced':
      return `${what}: a newer card replaced this one`;
    case 'orphan':
      return 'Grafana has no record of this message';
    default:
      return 'Resolve';
  }
}

/** The sentence under the heading that says what happens next. */
export function resolveHelp(s: ResolveState): string {
  switch (s.outcome) {
    case 'resolve':
      return 'Resolve closes the card in the channel: it is redrawn as closed and the thread says who closed it.';
    case 'keep':
      return 'A card of a firing alert is not closed. Acknowledge or mute it instead; it closes when the alert resolves.';
    case 'reconnect':
      return (
        'Reconnect makes Grafana take the card back from what fires now: it is updated from then on and closes ' +
        'when the alert resolves. What only the lost records held (the old images, a mute) stays lost.'
      );
    case 'closed':
      return 'Nothing to do.';
    case 'replaced':
      return 'The commitment has a newer open card in the channel; use that one.';
    case 'orphan':
      return (
        'Grafana cannot tell what alert this message was for. If the alert still fires, a new card comes with the ' +
        'next notification. Close replaces the message with a short closed card.'
      );
    default:
      return '';
  }
}
