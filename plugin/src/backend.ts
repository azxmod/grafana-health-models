import { lastValueFrom } from 'rxjs';
import { DataFrame } from '@grafana/data';
import { BackendDataSourceResponse, getBackendSrv, toDataQueryResponse } from '@grafana/runtime';

/** The plugin ID of the app's datasource (pkg/datasource), for the pages' datasource pickers. */
export const DATASOURCE_ID = 'azxmod-healthmodels-datasource';

/** The message of a failed backend call: the resource's own, else the HTTP error's. */
export function errorMessage(e: unknown): string {
  const err = e as { data?: { message?: string }; message?: string; statusText?: string } | undefined;
  return err?.data?.message || err?.message || err?.statusText || String(e);
}

/** The code of the 503 a replica without the plugin's state answers a save with (pkg/app NotHolderCode). */
const NOT_HOLDER = 'not-holder';
const NOT_HOLDER_TRIES = 4;
const NOT_HOLDER_WAIT_MS = 1000;
const NOT_HOLDER_WAIT_MAX_MS = 5000;

/**
 * Runs a save and, when a Grafana replica that doesn't hold the plugin's state refused it (503 with the code
 * `not-holder`, docs/install/replicas.md), sends it again: the load balancer may bring it to the replica that does.
 * Up to 4 tries, waiting the reply's Retry-After (1 s without one, at most 5 s). Any other failure, "No database" and the
 * 503 after the wait for a state that is being handed over included, is the caller's at once, and so is the last try's:
 * the page shows an error only when the last try failed. The call must not show an error of its own (showErrorAlert
 * false), or each try would.
 */
export async function retryNotHolder<T>(call: () => Promise<T>, sleep = delay): Promise<T> {
  for (let tries = 1; ; tries++) {
    try {
      return await call();
    } catch (e) {
      const err = e as { status?: number; data?: { code?: string }; headers?: { get?: (n: string) => string | null } };
      if (err?.status !== 503 || err.data?.code !== NOT_HOLDER || tries >= NOT_HOLDER_TRIES) {
        throw e;
      }
      const hint = Number(err.headers?.get?.('Retry-After'));
      await sleep(hint > 0 ? Math.min(hint * 1000, NOT_HOLDER_WAIT_MAX_MS) : NOT_HOLDER_WAIT_MS);
    }
  }
}

function delay(ms: number): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, ms));
}

/**
 * A save that lost against another (docs/contributing/design/state-layout.md, "Edits at the same time"): the 409 carries the
 * document as it is now (`current`, the same shape the page reads), its revision and who changed it last. The page
 * shows `current`, keeps what the person typed where it doesn't collide, and the message (errorMessage) says who.
 */
export interface Conflict<T> {
  rev: number;
  lastChange?: { by: string; at: string; what: string };
  current: T;
}

/** The conflict a failed save carries; undefined for any other failure (including a 409 for another reason). */
export function conflictOf<T>(e: unknown): Conflict<T> | undefined {
  const err = e as { status?: number; data?: { conflict?: Conflict<T> } } | undefined;
  return err?.status === 409 ? err.data?.conflict : undefined;
}

/**
 * Runs one query on the datasource dsUid through /api/ds/query; the query's error is thrown. showErrorAlert false
 * keeps Grafana's error toast away.
 */
export async function queryDatasource(
  dsUid: string,
  query: Record<string, unknown>,
  range: { from: string; to: string },
  showErrorAlert?: boolean
): Promise<DataFrame[]> {
  let res;
  try {
    res = await lastValueFrom(
      getBackendSrv().fetch<BackendDataSourceResponse>({
        url: '/api/ds/query',
        method: 'POST',
        data: { queries: [{ refId: 'A', datasource: { uid: dsUid }, ...query }], from: range.from, to: range.to },
        ...(showErrorAlert === undefined ? {} : { showErrorAlert }),
      })
    );
  } catch (e) {
    // Grafana answers a query that failed with an HTTP error whose body has the datasource's own message (Azure's, for a
    // downstream error): that text is the error, not the status text ("Bad Request")
    const results = (e as { data?: { results?: Record<string, { error?: string }> } })?.data?.results;
    const message = results && Object.values(results).find((r) => r?.error)?.error;
    throw message ? new Error(message) : e;
  }
  const r = toDataQueryResponse(res);
  if (r.errors?.length) {
    throw new Error(r.errors[0].message);
  }
  return r.data;
}
