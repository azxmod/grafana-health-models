/**
 * The one client for the app's and the datasource's resources (and Grafana's own API where a page reads it). Every
 * call is quiet: Grafana's error and success toasts stay away, the page shows the outcome itself. A read is one call; a
 * save (POST, PUT, DELETE) goes through `retryNotHolder`, so a replica that doesn't hold the plugin's state is tried
 * again (docs/install/replicas.md). A failed call rejects with Grafana's fetch error (`errorMessage`, `conflictOf`).
 * A read may take `quiet: false` to get Grafana's toasts back; a save never does, because a retried call would show one
 * per try (the types leave it out).
 */
import { getBackendSrv } from '@grafana/runtime';

import { retryNotHolder } from './backend';
import pluginJson from './plugin.json';

/** The URL of one of the app's resources (`path` without a leading slash: `model`, `teams/12/test`). */
export const appResource = (path: string): string => `/api/plugins/${pluginJson.id}/resources/${path}`;

/** The URL of one of a datasource's resources, by the datasource's UID. */
export const dsResource = (uid: string, path: string): string => `/api/datasources/uid/${uid}/resources/${path}`;

export interface SaveOptions {
  headers?: Record<string, string>;
}

export interface ReadOptions extends SaveOptions {
  /** Grafana's toasts stay away (the default); false gives them back. */
  quiet?: boolean;
}

const FORM = { 'Content-Type': 'application/x-www-form-urlencoded' };

function requestOptions(o: ReadOptions | undefined, save = true) {
  return {
    // A read has no success toast to keep away
    ...(o?.quiet === false
      ? {}
      : save
        ? { showErrorAlert: false, showSuccessAlert: false }
        : { showErrorAlert: false }),
    ...(o?.headers ? { headers: o.headers } : {}),
  };
}

/** GET; `params` become the query string. */
export function getResource<T>(url: string, params?: Record<string, unknown>, o?: ReadOptions): Promise<T> {
  return getBackendSrv().get<T>(url, params, undefined, requestOptions(o, false));
}

/** POST a JSON body (none: `{}`) as a save. */
export function postResource<T>(url: string, body: unknown = {}, o?: SaveOptions): Promise<T> {
  return retryNotHolder(() => getBackendSrv().post<T>(url, body, requestOptions(o)));
}

/** POST a form (`application/x-www-form-urlencoded`: the resources the card's links open) as a save. */
export function postForm<T>(url: string, form: Record<string, string>, o?: SaveOptions): Promise<T> {
  return postResource<T>(url, new URLSearchParams(form).toString(), { ...o, headers: { ...FORM, ...o?.headers } });
}

/** PUT a JSON body as a save. */
export function putResource<T>(url: string, body: unknown, o?: SaveOptions): Promise<T> {
  return retryNotHolder(() => getBackendSrv().put<T>(url, body, requestOptions(o)));
}

/** DELETE as a save. */
export function deleteResource<T>(url: string, o?: SaveOptions): Promise<T> {
  return retryNotHolder(() => getBackendSrv().delete<T>(url, undefined, requestOptions(o)));
}
