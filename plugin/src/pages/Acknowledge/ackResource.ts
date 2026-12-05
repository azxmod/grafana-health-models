import { appResource, dsResource, getResource, postForm } from '../../resource';

import { appDatasources } from '../../datasourceRoute';

/** The acknowledge resource's answer: the alert (none when it can't be read), its model and what happened. */
export interface AckResult {
  alert?: {
    id: string;
    description?: string;
    severity?: string;
    /** New, Acknowledged, Closed */
    state?: string;
    /** Fired, Resolved */
    condition?: string;
  };
  model?: string;
  message?: string;
  /** The datasource that has the alert, which the acknowledge goes through (set by readAlert). */
  dsUid?: string;
}

const ackUrl = (dsUid: string) => dsResource(dsUid, 'acknowledge');

/**
 * Reads the alert (pkg/datasource/alerts/acknowledge.go) through the datasources in the route's order: the first that has
 * it (an alert is one datasource's identity's, the card's link names only the alert) is the one to acknowledge through.
 * When none has it, the first one's answer (its reason) stands.
 */
export async function readAlert(id: string): Promise<AckResult> {
  const uids = appDatasources().map((d) => d.uid);
  let first: AckResult | undefined;
  let failure: unknown;
  for (const uid of uids) {
    try {
      const r = await getResource<AckResult>(ackUrl(uid), { alert: id });
      if (r?.alert) {
        return { ...r, dsUid: uid };
      }
      first ??= { ...r, dsUid: uid };
    } catch (e) {
      failure ??= e;
    }
  }
  if (first) {
    return first;
  }
  throw failure ?? new Error('No AzX Health Models datasource');
}

/** Acknowledges the alert in Azure through the datasource that has it, as its identity (Editors and Admins). */
export function acknowledgeAlert(id: string, dsUid: string): Promise<AckResult> {
  // The page shows the result itself (Grafana would toast the answer's message too)
  return postForm<AckResult>(ackUrl(dsUid), { alert: id });
}

/**
 * Tells the app that the user acknowledged the alert, for its timeline (who did it; Azure's state shows on the card
 * about a minute later). Best effort: the acknowledge itself is done, a failure here is not the user's.
 */
export function noteAcknowledged(id: string): Promise<unknown> {
  return postForm(appResource('timeline/acknowledged'), { alert: id }).catch(() => undefined);
}

/** Why the alert can't be acknowledged any more (already acknowledged, closed); undefined when it can. */
export function notAcknowledgeable(state?: string): string | undefined {
  switch ((state ?? '').toLowerCase()) {
    case 'acknowledged':
      return 'Already acknowledged';
    case 'closed':
      return 'Closed in Azure';
  }
  return undefined;
}

/** The answer of a failed call, when the resource sent one (a refusal still names the alert). */
export function failedResult(e: unknown): AckResult {
  const err = e as { data?: AckResult; message?: string; statusText?: string } | undefined;
  const data = err?.data && typeof err.data === 'object' ? err.data : {};
  return { ...data, message: data.message || err?.message || err?.statusText || String(e) };
}
